#include "world.h"

#include <furi.h>
#include <furi_hal.h>
#include <gui/canvas.h>
#include <gui/gui.h>
#include <lib/subghz/devices/cc1101_configs.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <storage/storage.h>
#include <string.h>

#include "check.h"
#include "receiver.h"

#undef malloc
#undef free

int32_t signal_scanner_app(void* argument);

World world;

#define NEVER UINT64_MAX
#define QUIET (-100) // dBm

// The app's threads. Only one runs at a time, until it waits.
enum { Main, Radio, Threads };

// Where a call comes from.
typedef enum { Thread, Interrupt, Gui_ } From;

typedef struct {
    char path[64];
    char* text;
    size_t size;
} Stored;

struct FuriThread {
    FuriThreadCallback callback;
    void* context;
    pthread_t id;
    FuriThreadPriority priority;
    bool allocated, running;
};
struct FuriMessageQueue {
    bool allocated;
    uint32_t room, size, length;
    uint8_t items[4][16];
};
struct FuriMutex {
    bool allocated;
    int held;
};
struct File {
    bool allocated;
    size_t open; // 1 more than the number of the stored file, or 0
    uint64_t since; // the last time it was opened or written
};
struct Storage {
    int unused;
};
struct Gui {
    int unused;
};
struct Canvas {
    int unused;
};
struct ViewPort {
    bool allocated, added;
    ViewPortDrawCallback draw;
    ViewPortInputCallback input;
    void* draw_context;
    void* input_context;
};

static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t changed = PTHREAD_COND_INITIALIZER;
static _Thread_local int me = Main;

static struct Storage storage;
static struct Gui gui;
static struct Canvas canvas;

static struct {
    uint64_t now; // us since the app's start
    int turn; // the thread that runs
    uint64_t wakes[Threads]; // when each goes on
    FuriMessageQueue* waits[Threads]; // for what
    From from;
    int critical, records, insomnia, uncharged;
    bool pressed;
    struct FuriThread thread;
    struct FuriMessageQueue queues[2];
    struct FuriMutex mutex;
    struct ViewPort view_port;
    struct File file;
    int memory; // pieces that the app has
    // The receiver.
    bool set, fm, calibrates, receiving, async, asleep;
    uint32_t frequency;
    Meter meter;
    Noise noise;
    uint64_t edge;
    bool level;
    FuriHalSubGhzCaptureCallback captured;
    void* captured_context;
} own;

// The SD card outlives a run of the app.
static Stored* stored;
static size_t stored_count;
static char folder[64];

static void violate(const char* what) {
    world.violations++;
    size_t length = strlen(world.violation);
    snprintf(world.violation + length, sizeof world.violation - length, "%s; ", what);
}

// only checks that a thread makes a call which can wait, and outside a
// critical section.
static void only(int thread, const char* what) {
    if(me != thread || own.from != Thread || own.critical) violate(what);
}

// The air. Between the sounds there is noise, which the receiver gives as
// lengths too.

// sound_at finds what is on the air at the receiver's frequency, and how far
// into its lengths it is.
static const Sound* sound_at(uint64_t at, uint32_t* into) {
    for(size_t i = 0; i < world.sound_count; i++) {
        const Sound* sound = &world.sounds[i];
        uint64_t start = sound->at * 1000ull;
        if(sound->frequency != own.frequency || at < start) continue;
        uint32_t length = 0;
        for(size_t n = 0; n < sound->count; n++) length += sound->lengths[n];
        if(at - start >= (uint64_t)length * sound->times) continue;
        *into = (uint32_t)((at - start) % length);
        return sound;
    }
    return NULL;
}

static bool on_at(const Sound* sound, uint32_t into) {
    size_t n = 0;
    while(into >= sound->lengths[n]) into -= sound->lengths[n++];
    return n % 2 == 0;
}

static bool level_at(uint64_t at) {
    uint32_t into;
    const Sound* sound = sound_at(at, &into);
    if(sound == NULL || (own.fm && !sound->fm)) return noise_level(&own.noise, at);
    return sound->fm == own.fm ? on_at(sound, into) : true;
}

static int strength_at(uint64_t at) {
    uint32_t into;
    const Sound* sound = sound_at(at, &into);
    if(sound && (sound->fm || on_at(sound, into))) return -60;
    return QUIET + (int)((uint32_t)(at / 70) * 2654435761u >> 30);
}

// advance lets time pass. The receiver's interrupt comes at every edge.
static void advance(uint64_t to) {
    while(own.async && own.now < to) {
        own.now += to - own.now < 10 ? to - own.now : 10;
        bool level = level_at(own.now);
        if(level == own.level) continue;
        own.level = level;
        From was = own.from;
        own.from = Interrupt;
        own.captured(!level, (uint32_t)(own.now - own.edge), own.captured_context);
        own.from = was;
        own.edge = own.now;
    }
    if(own.now < to) own.now = to;
}

static void press_back(void) {
    From was = own.from;
    own.from = Gui_;
    InputEvent event = {.key = InputKeyBack};
    static const InputType types[] = {InputTypePress, InputTypeShort, InputTypeRelease};
    // The owner presses more often than needed.
    for(int i = 0; i < 9; i++) {
        event.type = types[i % 3];
        own.view_port.input(&event, own.view_port.input_context);
    }
    event = (InputEvent){.key = InputKeyOk, .type = InputTypePress};
    own.view_port.input(&event, own.view_port.input_context);
    own.from = was;
}

// next_turn lets time pass until a thread goes on. The radio's comes first,
// because its priority is higher.
static int next_turn(void) {
    while(true) {
        int next = own.wakes[Radio] <= own.wakes[Main] ? Radio : Main;
        if(!own.pressed && world.leave * 1000ull <= own.wakes[next]) {
            advance(world.leave * 1000ull);
            own.pressed = true;
            press_back();
            continue;
        }
        if(own.wakes[next] == NEVER || own.now > (world.leave + 60000) * 1000ull) {
            printf("the app doesn't end: %s\n", world.violation);
            exit(1);
        }
        advance(own.wakes[next]);
        return next;
    }
}

static void wait_until(uint64_t wake) {
    own.wakes[me] = wake;
    int next = next_turn();
    if(next == me) return;
    own.turn = next;
    pthread_cond_broadcast(&changed);
    while(own.turn != me) pthread_cond_wait(&changed, &lock);
}

// The clock.

uint32_t furi_get_tick(void) {
    return world.first_tick + (uint32_t)(own.now / 1000);
}

void furi_delay_tick(uint32_t ticks) {
    only(me, "a wait in the wrong place");
    if(ticks == 0) violate("a wait of no time");
    wait_until((own.now / 1000 + ticks) * 1000);
}

// A thread that waits this way keeps the processor.
void furi_delay_us(uint32_t microseconds) {
    if(microseconds >= 1000) violate("a busy wait of a ms or more");
    advance(own.now + microseconds);
}

FuriHalCortexTimer furi_hal_cortex_timer_get(uint32_t timeout_us) {
    return (FuriHalCortexTimer){(uint32_t)own.now * 64, timeout_us * 64};
}

uint32_t furi_hal_cortex_instructions_per_microsecond(void) {
    return 64;
}

void furi_hal_rtc_get_datetime(DateTime* datetime) {
    only(Main, "the clock read elsewhere");
    uint32_t second = 10 * 3600 + 42 * 60 + 7 + (uint32_t)(own.now / 1000000);
    *datetime = (DateTime){second / 3600 % 24, second / 60 % 60, second % 60, 25, 12, 2026, 5};
}

FakeCritical fake_critical_enter(void) {
    return (FakeCritical){++own.critical};
}

void fake_critical_exit(FakeCritical critical) {
    if(critical.depth != own.critical--) violate("critical sections left out of order");
}

// The thread.

static void* thread_main(void* context) {
    FuriThread* thread = context;
    me = Radio;
    pthread_mutex_lock(&lock);
    while(own.turn != Radio) pthread_cond_wait(&changed, &lock);
    thread->callback(thread->context);
    if(own.critical) violate("a thread that ends in a critical section");
    thread->running = false;
    own.wakes[Radio] = NEVER;
    own.turn = next_turn();
    pthread_cond_broadcast(&changed);
    pthread_mutex_unlock(&lock);
    return NULL;
}

FuriThread* furi_thread_alloc_ex(const char* name, uint32_t stack_size, FuriThreadCallback callback, void* context) {
    only(Main, "a thread made elsewhere");
    if(own.thread.allocated || !*name || stack_size % 4 || stack_size < 1024) violate("another thread than one");
    own.thread = (struct FuriThread){.callback = callback, .context = context, .allocated = true};
    return &own.thread;
}

void furi_thread_set_priority(FuriThread* thread, FuriThreadPriority priority) {
    if(thread->running) violate("the priority of a running thread");
    thread->priority = priority;
}

void furi_thread_start(FuriThread* thread) {
    only(Main, "a thread started elsewhere");
    if(thread->running || thread->priority != FuriThreadPriorityHigh) violate("a radio that waits for others");
    thread->running = true;
    own.wakes[Radio] = own.now;
    pthread_create(&thread->id, NULL, thread_main, thread);
}

bool furi_thread_join(FuriThread* thread) {
    only(Main, "a thread joined elsewhere");
    while(thread->running) wait_until((own.now / 1000 + 2) * 1000);
    return pthread_join(thread->id, NULL) == 0;
}

void furi_thread_free(FuriThread* thread) {
    if(!thread->allocated || thread->running) violate("a running thread freed");
    thread->allocated = false;
}

size_t memmgr_get_free_heap(void) {
    return 62500;
}

size_t memmgr_get_minimum_free_heap(void) {
    return 58000;
}

// The queues.

FuriMessageQueue* furi_message_queue_alloc(uint32_t msg_count, uint32_t msg_size) {
    FuriMessageQueue* queue = own.queues[0].allocated ? &own.queues[1] : &own.queues[0];
    if(queue->allocated || msg_count > 4 || msg_size > 16) violate("another queue");
    *queue = (struct FuriMessageQueue){.allocated = true, .room = msg_count, .size = msg_size};
    return queue;
}

void furi_message_queue_free(FuriMessageQueue* instance) {
    if(!instance->allocated || own.thread.running) violate("a queue freed that a thread still uses");
    if(instance == own.queues && own.view_port.added) violate("a queue freed that the input callback still uses");
    instance->allocated = false;
}

FuriStatus furi_message_queue_put(FuriMessageQueue* instance, const void* msg_ptr, uint32_t timeout) {
    if(!instance->allocated || own.from == Interrupt || own.critical) violate("a put in the wrong place");
    if(timeout) violate("a put that waits");
    if(instance->length == instance->room) {
        violate("a queue without room");
        return FuriStatusErrorResource;
    }
    memcpy(instance->items[instance->length++], msg_ptr, instance->size);
    for(int i = 0; i < Threads; i++) {
        if(own.waits[i] == instance) own.wakes[i] = own.now;
    }
    return FuriStatusOk;
}

FuriStatus furi_message_queue_get(FuriMessageQueue* instance, void* msg_ptr, uint32_t timeout) {
    if(!instance->allocated || own.from != Thread || own.critical) violate("a get in the wrong place");
    if(instance->length == 0) {
        if(timeout == 0) return FuriStatusErrorResource;
        if(me == Radio) violate("a radio that waits for others");
        own.waits[me] = instance;
        wait_until((own.now / 1000 + timeout) * 1000);
        own.waits[me] = NULL;
        if(instance->length == 0) return FuriStatusErrorTimeout;
    }
    memcpy(msg_ptr, instance->items[0], instance->size);
    memmove(instance->items[0], instance->items[1], --instance->length * sizeof instance->items[0]);
    return FuriStatusOk;
}

// The screen. It holds 7 rows of 21 characters, 9 pixels high and 6 wide.

static uint32_t rows, columns;
static size_t drawn;
static Font font;

static void draw(void) {
    From was = own.from;
    own.from = Gui_;
    rows = columns = 0;
    drawn = 0;
    own.view_port.draw(&canvas, own.view_port.draw_context);
    own.from = was;
}

void canvas_clear(Canvas* c) {
    (void)c;
    world.screen[0] = 0;
}

void canvas_set_font(Canvas* c, Font f) {
    (void)c;
    font = f;
}

void canvas_draw_glyph(Canvas* c, int32_t x, int32_t y, uint16_t ch) {
    (void)c;
    if(own.mutex.held > 1) violate("a draw of a text that is being written");
    if(font != FontKeyboard || ch < ' ' || ch > '~') violate("a character in another font");
    if(y == 8 + 9 * (int32_t)(rows + 1)) {
        world.screen[drawn++] = '\n';
        rows++;
        columns = 0;
    }
    if(rows > 6 || columns > 20 || y != 8 + 9 * (int32_t)rows || x != 1 + 6 * (int32_t)columns) {
        violate("a character in another place, or beside the screen");
        return;
    }
    world.screen[drawn++] = (char)ch;
    world.screen[drawn] = 0;
    columns++;
}

FuriMutex* furi_mutex_alloc(FuriMutexType type) {
    if(own.mutex.allocated || type != FuriMutexTypeNormal) violate("another mutex");
    own.mutex = (struct FuriMutex){.allocated = true};
    return &own.mutex;
}

void furi_mutex_free(FuriMutex* instance) {
    if(!instance->allocated || instance->held || own.view_port.added) violate("a mutex freed in use");
    instance->allocated = false;
}

FuriStatus furi_mutex_acquire(FuriMutex* instance, uint32_t timeout) {
    if(own.from == Gui_ && timeout) violate("a wait in the GUI's thread");
    if(instance->held) {
        if(own.from != Gui_) violate("a mutex taken twice");
        return FuriStatusErrorResource;
    }
    instance->held++;
    // The GUI may want to draw just now.
    if(own.from == Thread && own.view_port.added) {
        instance->held++;
        draw();
        instance->held--;
    }
    return FuriStatusOk;
}

FuriStatus furi_mutex_release(FuriMutex* instance) {
    if(instance->held != 1) violate("a mutex released that isn't held");
    instance->held--;
    return FuriStatusOk;
}

ViewPort* view_port_alloc(void) {
    own.view_port = (struct ViewPort){.allocated = true};
    return &own.view_port;
}

void view_port_free(ViewPort* view_port) {
    if(!view_port->allocated || view_port->added) violate("a ViewPort freed while attached");
    view_port->allocated = false;
}

void view_port_draw_callback_set(ViewPort* view_port, ViewPortDrawCallback callback, void* context) {
    view_port->draw = callback;
    view_port->draw_context = context;
}

void view_port_input_callback_set(ViewPort* view_port, ViewPortInputCallback callback, void* context) {
    view_port->input = callback;
    view_port->input_context = context;
}

void view_port_update(ViewPort* view_port) {
    only(Main, "an update from elsewhere");
    if(!view_port->added) violate("an update of a ViewPort that isn't there");
    draw();
}

void gui_add_view_port(Gui* g, ViewPort* view_port, GuiLayer layer) {
    if(g != &gui || layer != GuiLayerFullscreen || !view_port->draw || !view_port->input) violate("another ViewPort");
    view_port->added = true;
    draw();
}

void gui_remove_view_port(Gui* g, ViewPort* view_port) {
    if(g != &gui || !view_port->added) violate("a ViewPort removed that isn't there");
    view_port->added = false;
}

void* furi_record_open(const char* name) {
    only(Main, "a record opened elsewhere");
    own.records++;
    if(strcmp(name, RECORD_STORAGE) == 0) return &storage;
    if(strcmp(name, RECORD_GUI) != 0) violate("an unknown record");
    return &gui;
}

void furi_record_close(const char* name) {
    (void)name;
    own.records--;
}

// The power.

void furi_hal_power_insomnia_enter(void) {
    own.insomnia++;
}

void furi_hal_power_insomnia_exit(void) {
    own.insomnia--;
}

void furi_hal_power_suppress_charge_enter(void) {
    only(Main, "a talk with the charger in the wrong place");
    own.uncharged++;
}

void furi_hal_power_suppress_charge_exit(void) {
    only(Main, "a talk with the charger in the wrong place");
    own.uncharged--;
}

// The receiver. Made-up settings, with the registers that matter: 0x18 says
// whether it calibrates by itself, 0x12 AM or FM, and 0x10 the data rate.

const uint8_t subghz_device_cc1101_preset_ook_650khz_async_regs[] =
    {0x02, 0x0D, 0x12, 0x30, 0x10, 0x17, 0x18, 0x18, 0x1B, 0x07, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0};
const uint8_t subghz_device_cc1101_preset_2fsk_dev47_6khz_async_regs[] =
    {0x02, 0x0D, 0x12, 0x04, 0x10, 0x67, 0x15, 0x47, 0x18, 0x18, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0};

static void receiver(const char* what) {
    only(Radio, what);
    if(own.asleep) violate("a call to a receiver that sleeps");
}

void furi_hal_subghz_load_custom_preset(const uint8_t* preset_data) {
    receiver("a setting from elsewhere");
    if(own.async) violate("a setting loaded while recording");
    const uint8_t* at = preset_data;
    uint32_t seen = 0, rate = 0;
    for(; at[0]; at += 2) {
        if(at[0] == 0x02 && at[1] == 0x0D) seen++;
        if(at[0] == 0x18) own.calibrates = at[1] & 0x30;
        if(at[0] == 0x12) own.fm = !(at[1] & 0x30);
        if(at[0] == 0x10) rate = at[1];
    }
    if(at[1] || seen != 1) violate("another setting");
    // The bytes for sending come next, and must be the firmware's.
    const uint8_t* original = own.fm ? subghz_device_cc1101_preset_2fsk_dev47_6khz_async_regs :
                                       subghz_device_cc1101_preset_ook_650khz_async_regs;
    if(memcmp(at, original + (at - preset_data), 10) != 0) violate("a setting without its end");
    if(rate != (own.fm ? 0x69 : 0x17)) violate("another data rate");
    if(own.calibrates) violate("a receiver that calibrates twice");
    own.set = true;
    own.receiving = false;
    own.frequency = 0;
    advance(own.now + 400);
}

uint32_t furi_hal_subghz_set_frequency_and_path(uint32_t value) {
    receiver("the frequency set elsewhere");
    if(!own.set || own.receiving || own.async) violate("a calibration of a receiver that isn't idle");
    if(!(value >= 299999755 && value <= 348000335) && !(value >= 386999938 && value <= 464000000) &&
       !(value >= 778999847 && value <= 928000000)) {
        violate("a frequency that crashes the Flipper");
    }
    own.frequency = value;
    advance(own.now + 1140);
    return value;
}

void furi_hal_subghz_idle(void) {
    receiver("the receiver stopped elsewhere");
    if(own.async) violate("a receiver stopped while recording");
    own.receiving = false;
    advance(own.now + 20);
}

void furi_hal_subghz_rx(void) {
    receiver("the receiver started elsewhere");
    if(!own.set || !own.frequency) violate("a receiver without a setting or a frequency");
    advance(own.now + 90);
    if(!own.receiving) meter_start(&own.meter, own.now, own.fm);
    own.receiving = true;
}

float furi_hal_subghz_get_rssi(void) {
    receiver("the strength read elsewhere");
    if(!own.receiving) violate("the strength of a receiver that is off");
    advance(own.now + 30);
    return (float)meter_read(&own.meter, own.now, strength_at) + 0.5f;
}

static const GpioPin data = {0};

const GpioPin* furi_hal_subghz_get_data_gpio(void) {
    return &data;
}

// Unless the receiver records, the firmware has turned the pin off.
bool furi_hal_gpio_read(const GpioPin* gpio) {
    receiver("the data read elsewhere");
    if(gpio != &data) violate("another pin");
    return own.async && own.level;
}

void furi_hal_subghz_start_async_rx(FuriHalSubGhzCaptureCallback callback, void* context) {
    receiver("a recording started elsewhere");
    if(own.async) violate("the timer started twice, a crash");
    furi_hal_subghz_rx();
    own.async = true;
    own.captured = callback;
    own.captured_context = context;
    own.edge = own.now;
    own.level = level_at(own.now);
}

void furi_hal_subghz_stop_async_rx(void) {
    receiver("a recording stopped elsewhere");
    if(!own.async) violate("a stop without a start, a crash");
    own.async = own.receiving = false;
    advance(own.now + 20);
}

void furi_hal_subghz_sleep(void) {
    receiver("the receiver sent to sleep elsewhere");
    if(own.async || own.receiving) violate("a receiver sent to sleep at work");
    own.asleep = true;
}

// Memory.

void* counted_malloc(size_t size) {
    own.memory++;
    return malloc(size);
}

void counted_free(void* memory) {
    if(memory) own.memory--;
    free(memory);
}

// The SD card.

// card is a call to the storage service, which works while the caller waits.
static bool card(uint32_t ms) {
    only(Main, "a wait for the SD card in the wrong place");
    world.storage_calls++;
    if(ms) wait_until(own.now + ms * 1000ull);
    if(world.fails_once) return world.storage_calls != world.fails_from;
    return world.fails_from == 0 || world.storage_calls < world.fails_from;
}

File* storage_file_alloc(Storage* s) {
    if(s != &storage) violate("another storage");
    if(own.file.allocated) violate("a file too many");
    own.file = (struct File){.allocated = true};
    return &own.file;
}

void storage_file_free(File* file) {
    if(!file->allocated) violate("a file freed twice");
    if(file->open) violate("a file freed before it was closed");
    file->allocated = false;
}

bool storage_file_open(File* file, const char* path, FS_AccessMode access_mode, FS_OpenMode open_mode) {
    if(file->open) violate("a file opened twice");
    if(access_mode != FSAM_WRITE || (open_mode != FSOM_CREATE_NEW && open_mode != FSOM_OPEN_APPEND)) {
        violate("a file opened in another way");
    }
    if(!card(0)) return false;
    size_t length = strlen(folder);
    if(!length || strncmp(path, folder, length) != 0 || path[length] != '/') violate("a file outside the folder");
    file->since = own.now;
    for(size_t i = 0; i < stored_count; i++) {
        if(strcmp(stored[i].path, path) != 0) continue;
        if(open_mode == FSOM_OPEN_APPEND) file->open = i + 1;
        return file->open;
    }
    if(open_mode == FSOM_OPEN_APPEND) violate("lines for a table without its first one");
    stored = realloc(stored, (stored_count + 1) * sizeof *stored);
    stored[stored_count] = (Stored){.text = calloc(1, 1)};
    snprintf(stored[stored_count].path, sizeof stored->path, "%s", path);
    file->open = ++stored_count;
    return true;
}

// time_lines notes how long the lines of stops.csv have waited. Their second
// field is the time of the signal, in ms since the start.
static void time_lines(const char* text) {
    for(const char* at = text; *at; at = strchr(at, '\n') + 1) {
        uint32_t ms = (uint32_t)atoi(strchr(at, ',') + 1), waited = (uint32_t)(own.now / 1000) - ms;
        if(ms && waited > world.waited) world.waited = waited;
    }
}

size_t storage_file_write(File* file, const void* buff, size_t bytes_to_write) {
    if(!card(world.write_ms) || !file->open) return 0;
    Stored* to = &stored[file->open - 1];
    to->text = realloc(to->text, to->size + bytes_to_write + 1);
    memcpy(to->text + to->size, buff, bytes_to_write);
    to->text[to->size + bytes_to_write] = 0;
    if(strstr(to->path, "stops.csv")) time_lines(to->text + to->size);
    to->size += bytes_to_write;
    file->since = own.now;
    return bytes_to_write;
}

bool storage_file_close(File* file) {
    bool ok = card(0) && file->open;
    // On the Flipper, whoever wants to read it waits until now.
    if(file->open && own.now - file->since > 100000) violate("a file kept open");
    file->open = 0;
    return ok;
}

bool storage_simply_mkdir(Storage* s, const char* path) {
    if(s != &storage || strncmp(path, "/data/", 6) != 0) violate("a folder elsewhere");
    if(!card(0)) return false;
    snprintf(folder, sizeof folder, "%s", path);
    return true;
}

// The world.

void world_reset(void) {
    for(size_t i = 0; i < stored_count; i++) free(stored[i].text);
    free(stored);
    stored = NULL;
    stored_count = 0;
    folder[0] = 0;
    memset(&own, 0, sizeof own);
    own.wakes[Radio] = NEVER;
    world = (World){.leave = 1000};
}

void world_run(void) {
    pthread_mutex_lock(&lock);
    CHECK(signal_scanner_app(NULL) == 0);
    pthread_mutex_unlock(&lock);
    world.left = (uint32_t)(own.now / 1000);
    if(!own.asleep || own.insomnia || own.uncharged) violate("the receiver left on, or the power changed");
    if(own.thread.allocated || own.queues[0].allocated || own.queues[1].allocated || own.mutex.allocated ||
       own.view_port.allocated || own.records || own.critical || own.memory || own.file.allocated) {
        violate("something not given back");
    }
    test_row(world.violation);
    CHECK_EQ(world.violations, 0);
    test_row(NULL);
}

const char* world_file(const char* name) {
    size_t length = strlen(folder);
    for(size_t i = 0; i < stored_count; i++) {
        if(strlen(stored[i].path) > length && strcmp(stored[i].path + length + 1, name) == 0) return stored[i].text;
    }
    return NULL;
}

const char* world_folder(void) {
    return folder;
}

size_t world_files(void) {
    return stored_count;
}
