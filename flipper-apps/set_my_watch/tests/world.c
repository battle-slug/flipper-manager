#include "world.h"

#include <furi_hal.h>
#include <gui/canvas.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "check.h"

int32_t set_my_watch_app(void* argument);

World world;

typedef struct {
    uint32_t at;
    bool on;
} Change;

static struct {
    uint32_t start; // the tick at the app's start
    const Step* steps;
    size_t count, next;
    // The queue.
    bool allocated;
    InputEvent events[8];
    uint32_t size, length;
    // The coil: its timer's registers, and the changes of the carrier.
    bool running, released;
    uint32_t period, pulse;
    Change changes[4096];
    size_t changed;
    int insomnia;
    FuriThreadPriority priority;
} own;

static void violate(const char* what) {
    fake.violations++;
    size_t length = strlen(fake.violation);
    snprintf(fake.violation + length, sizeof fake.violation - length, "%s; ", what);
}

static uint32_t now(void) {
    return fake.now - own.start;
}

// note_carrier notes a change of the carrier, unless a critical section hides
// it: nothing else runs then, and it lasts microseconds.
static void note_carrier(void) {
    bool on = own.running && own.pulse > 0;
    bool was = own.changed && own.changes[own.changed - 1].on;
    if(on == was || fake.critical) return;
    if(own.changed == sizeof own.changes / sizeof own.changes[0]) violate("too many changes of the carrier");
    else own.changes[own.changed++] = (Change){now(), on};
}

bool world_carrier(uint32_t at) {
    bool on = false;
    for(size_t i = 0; i < own.changed && own.changes[i].at <= at; i++) on = own.changes[i].on;
    return on;
}

// A call that waits: only from the app's thread, never in a critical section.
static void waits(void) {
    if(fake.context != FakeMain || fake.critical) violate("a wait in the wrong place");
}

// draw_screen is the GUI thread's turn. While the app writes its text, a draw shows none.
static void draw_screen(char* screen, size_t size) {
    fake.mutex_held++;
    flipper_draw();
    if(fake.row_count) violate("a draw of a text that is being written");
    fake.mutex_held--;
    flipper_draw();
    *screen = 0;
    for(uint32_t i = 0; i < fake.row_count; i++) {
        size_t length = strlen(screen);
        snprintf(screen + length, size - length, "%s%s", i ? "\n" : "", fake.rows[i]);
    }
}

// canvas_draw_glyph adds a character to the rows that a draw leaves. The screen
// holds 7 rows of 21 characters, 9 pixels high and 6 wide, without a gap.
void canvas_draw_glyph(Canvas* canvas, int32_t x, int32_t y, uint16_t ch) {
    (void)canvas;
    if(fake.font != FontKeyboard) violate("a character in another font");
    if(fake.row_count == 0 || fake.row_y[fake.row_count - 1] != y) {
        if(fake.row_count == 7 || y != 8 + 9 * (int32_t)fake.row_count) {
            violate("a row in another place, or below the screen");
            return;
        }
        fake.rows[fake.row_count][0] = 0;
        fake.row_y[fake.row_count++] = y;
    }
    char* row = fake.rows[fake.row_count - 1];
    size_t length = strlen(row);
    if(length == 21 || x != 1 + 6 * (int32_t)length) violate("a character in another place, or beside the screen");
    else snprintf(row + length, 2, "%c", ch);
}

// The clock.

void furi_delay_tick(uint32_t ticks) {
    waits();
    if(now() == 0) draw_screen(world.first_screen, sizeof world.first_screen);
    fake.now += ticks;
}

void furi_hal_rtc_get_datetime(DateTime* datetime) {
    waits();
    uint32_t second = 14 * 3600 + 5 * 60 + 8 + (world.clock_stands ? 0 : (now() + 10) / 1000);
    *datetime = (DateTime){second / 3600, second / 60 % 60, second % 60, 25, 12, 2026, 5};
}

uint32_t datetime_datetime_to_timestamp(DateTime* d) {
    if(d->year != 2026 || d->month != 12 || d->day != 25) violate("another date than the clock's");
    return 20812u * 86400 + d->hour * 3600u + d->minute * 60u + d->second;
}

// The queue and the thread.

FuriMessageQueue* furi_message_queue_alloc(uint32_t msg_count, uint32_t msg_size) {
    waits();
    if(own.allocated || msg_count > 8 || msg_size != sizeof(InputEvent)) violate("another queue");
    own.allocated = true;
    own.size = msg_count;
    return (FuriMessageQueue*)&own;
}

void furi_message_queue_free(FuriMessageQueue* instance) {
    waits();
    if(instance != (FuriMessageQueue*)&own || !own.allocated) violate("a queue freed twice");
    if(fake.view_port_added) violate("a queue freed that the input callback still uses");
    own.allocated = false;
}

FuriStatus furi_message_queue_put(FuriMessageQueue* instance, const void* msg_ptr, uint32_t timeout) {
    if(instance != (FuriMessageQueue*)&own || !own.allocated) violate("a put into no queue");
    if(timeout != 0) violate("a wait in the input callback, which stalls the GUI");
    if(own.length == own.size) return FuriStatusErrorResource;
    own.events[own.length++] = *(const InputEvent*)msg_ptr;
    return FuriStatusOk;
}

FuriStatus furi_message_queue_get(FuriMessageQueue* instance, void* msg_ptr, uint32_t timeout) {
    waits();
    note_carrier();
    if(instance != (FuriMessageQueue*)&own || !own.allocated) violate("a get from no queue");
    if(timeout == 0 || timeout > 1000) violate("a wait of no time, or past the next second");
    if(own.length == 0) {
        if(own.next == own.count) {
            printf("the app didn't leave at the last step\n");
            exit(1);
        }
        const Step* step = &own.steps[own.next];
        if(step->at > now() + timeout) {
            fake.now += timeout;
            return FuriStatusErrorTimeout;
        }
        if(step->at > now()) fake.now = own.start + step->at;
        char screen[256];
        draw_screen(screen, sizeof screen);
        test_row(screen);
        if(step->screen) CHECK(strcmp(screen, step->screen) == 0);
        test_row(NULL);
        own.next++;
        flipper_input(step->key, InputTypePress);
        flipper_input(step->key, InputTypeShort);
        flipper_input(step->key, InputTypeRelease);
        if(own.length != 1) violate("a key press that isn't one event");
    }
    if(own.length == 0) return FuriStatusErrorTimeout;
    *(InputEvent*)msg_ptr = own.events[0];
    memmove(own.events, own.events + 1, --own.length * sizeof own.events[0]);
    return FuriStatusOk;
}

void furi_thread_set_current_priority(FuriThreadPriority priority) {
    if(own.pulse) violate("a carrier on that nobody keyed");
    own.priority = priority;
}

// The coil. A second start and a stop without a start reboot the Flipper.

bool furi_hal_bus_is_enabled(FuriHalBus bus) {
    return bus == FuriHalBusTIM1 && (world.coil_taken || own.running);
}

void furi_hal_power_insomnia_enter(void) {
    own.insomnia++;
}

void furi_hal_power_insomnia_exit(void) {
    own.insomnia--;
}

void furi_hal_rfid_tim_read_start(float freq, float duty_cycle) {
    if(own.running || world.coil_taken) violate("the timer started twice, a reboot");
    if(!fake.critical) violate("a start outside a critical section, which sends a pulse");
    if(!own.insomnia) violate("a carrier on a Flipper that may sleep");
    own.running = true;
    own.period = (uint32_t)(64000000.0f / freq) - 1;
    own.pulse = (uint32_t)((float)own.period * duty_cycle); // the carrier is on
    world.starts++;
}

// registers says that the timer's registers are written only while it runs.
static void registers(void) {
    if(!own.running) violate("a write to a timer that is off");
}

void furi_hal_rfid_set_read_period(uint32_t period) {
    registers();
    own.period = period;
}

void furi_hal_rfid_set_read_pulse(uint32_t pulse) {
    registers();
    if(pulse && (pulse != 533 || own.period != 1066 || !own.released)) violate("another carrier than 59,981 Hz at half duty");
    if(pulse && own.priority != FuriThreadPriorityHigh) violate("a carrier keyed at normal priority");
    own.pulse = pulse;
    note_carrier();
}

void furi_hal_rfid_pin_pull_release(void) {
    registers();
    own.released = true;
}

void furi_hal_rfid_tim_read_stop(void) {
    if(!own.running) violate("a stop without a start, a reboot");
    if(own.pulse) violate("a stop with the carrier on");
    own.running = false;
    world.stops++;
    world.stopped_at = now();
}

void furi_hal_rfid_pins_reset(void) {
    if(own.running) violate("the pins reset under a running timer");
    own.released = false;
}

void world_reset(void) {
    fake_reset(0);
    memset(&own, 0, sizeof own);
    world = (World){0};
    own.priority = FuriThreadPriorityNormal;
}

void world_run(const char* argument, const Step* steps, size_t count) {
    own.start = fake.now;
    own.steps = steps;
    own.count = count;
    CHECK(set_my_watch_app((void*)argument) == 0);
    world.left_at = now();
    CHECK_EQ(own.next, count);
    if(own.running || own.insomnia || own.released) violate("the coil left on, its pins, or the insomnia");
    if(own.priority != FuriThreadPriorityNormal) violate("the priority left high");
    if(own.allocated || !fake.mutex_freed || !fake.view_port_freed || fake.records_open || fake.critical) {
        violate("something not given back");
    }
    test_row(fake.violation);
    CHECK_EQ(fake.violations, 0);
    test_row(NULL);
}
