// Signal Scanner, the early build: it listens to six bands, records what it
// hears, and shows how the listening goes. The radio has a thread of its own.
// This one saves the takes and writes the screen.

#include <furi.h>
#include <furi_hal.h>
#include <gui/canvas.h>
#include <gui/gui.h>

#include "files.h"
#include "radio.h"

int32_t signal_scanner_app(void* argument);

typedef struct {
    // Finished takes, and NULL when the owner presses Back.
    FuriMessageQueue* events;
    bool leaving;
    FuriMutex* mutex; // for the text, which the GUI thread draws
    char text[REPORT_TEXT];
    ViewPort* view_port;
} App;

// The GUI thread runs the two callbacks, so they never wait. A draw that comes
// while the text is being written shows nothing, and the next one follows.
static void draw_callback(Canvas* canvas, void* context) {
    App* app = context;
    if(furi_mutex_acquire(app->mutex, 0) != FuriStatusOk) return;
    canvas_clear(canvas);
    // All characters of this font are 6 pixels wide. 7 rows of 21 fit.
    canvas_set_font(canvas, FontKeyboard);
    int32_t x = 1, y = 8;
    for(const char* c = app->text; *c; c++) {
        if(*c == '\n') {
            x = 1;
            y += 9;
        } else {
            canvas_draw_glyph(canvas, x, y, *c);
            x += 6;
        }
    }
    furi_mutex_release(app->mutex);
}

// Only the first Back counts, so the queue has room for it beside all takes.
static void input_callback(InputEvent* event, void* context) {
    App* app = context;
    if(event->key != InputKeyBack || app->leaving) return;
    app->leaving = true;
    Take* back = NULL;
    furi_message_queue_put(app->events, &back, 0);
}

static uint32_t clock_now(DateTime* now) {
    furi_hal_rtc_get_datetime(now);
    return now->hour * 3600u + now->minute * 60u + now->second;
}

static void save(Files* files, Report* report, const Take* take, uint32_t start) {
    DateTime now;
    files_take(files, take, clock_now(&now), take->stop.since - start);
    report->stops[take->stop.band]++;
}

// count brings the report up to date.
static void count(Report* report, const Radio* radio, const Files* files, uint32_t start) {
    DateTime now;
    radio_count(radio, report);
    report->clock = clock_now(&now);
    report->ms = furi_get_tick() - start;
    report->saved = files->saved;
    report->saving = files->ok;
    report->free = memmgr_get_free_heap();
    report->least = memmgr_get_minimum_free_heap();
}

static void show(App* app, const Report* report) {
    furi_mutex_acquire(app->mutex, FuriWaitForever);
    report_text(app->text, report);
    furi_mutex_release(app->mutex);
    view_port_update(app->view_port);
}

static void run(App* app) {
    DateTime now;
    Files files;
    Report report = {0};
    clock_now(&now);
    files_open(&files, &now);
    uint32_t start = furi_get_tick(), seconds = 0;
    Radio* radio = radio_start(app->events);
    Take* take;
    while(true) {
        uint32_t ms = (furi_get_tick() - start) % 1000;
        if(furi_message_queue_get(app->events, &take, 1000 - ms) == FuriStatusOk) {
            if(take == NULL) break;
            save(&files, &report, take, start);
            radio_reuse(radio, take);
        }
        uint32_t last = seconds;
        seconds = (furi_get_tick() - start) / 1000;
        if(seconds == last) continue;
        count(&report, radio, &files, start);
        // A crash can take no more than 10 seconds of lines.
        if(seconds / 10 != last / 10) files_keep(&files);
        if(seconds / 60 != last / 60) files_minute(&files, &report);
        show(app, &report);
    }
    radio_stop(radio);
    while(furi_message_queue_get(app->events, &take, 0) == FuriStatusOk) save(&files, &report, take, start);
    count(&report, radio, &files, start);
    files_minute(&files, &report);
    show(app, &report);
    radio_free(radio);
    files_close(&files);
}

int32_t signal_scanner_app(void* argument) {
    UNUSED(argument);
    App app = {.text = "Listening"};
    app.events = furi_message_queue_alloc(RADIO_TAKES + 1, sizeof(Take*));
    app.mutex = furi_mutex_alloc(FuriMutexTypeNormal);
    app.view_port = view_port_alloc();
    view_port_draw_callback_set(app.view_port, draw_callback, &app);
    view_port_input_callback_set(app.view_port, input_callback, &app);
    Gui* gui = furi_record_open(RECORD_GUI);
    gui_add_view_port(gui, app.view_port, GuiLayerFullscreen);
    run(&app);
    gui_remove_view_port(gui, app.view_port);
    furi_record_close(RECORD_GUI);
    view_port_free(app.view_port);
    furi_mutex_free(app.mutex);
    furi_message_queue_free(app.events);
    return 0;
}
