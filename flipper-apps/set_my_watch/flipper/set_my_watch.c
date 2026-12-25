// The Set My Watch app: the clock, the coil, the screen and the keys. One
// thread does it all. It waits for a key until the carrier next changes.

#include <furi.h>
#include <furi_hal.h>
#include <gui/canvas.h>
#include <gui/gui.h>

#include "../core/session.h"
#include "../core/wwvb.h"

// The coil's own timer divides 64 MHz by 1,067, which gives 59,981 Hz.
#define FREQUENCY 59981.0f
#define PERIOD    1066 // the timer's register holds one less than the divisor
#define ON        533 // counts of a period with the pin high: half. 0 is off.

#define CLOCK_WAIT 1500 // ms for the Flipper's clock to change its second

typedef struct {
    FuriMessageQueue* keys;
    FuriMutex* mutex; // for the text, which the GUI thread draws
    char text[SESSION_TEXT_SIZE];
    uint32_t tick; // at which the Flipper's clock changed its second
    uint64_t utc; // the time then, in ms since 1970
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

static void input_callback(InputEvent* event, void* context) {
    App* app = context;
    if(event->type == InputTypePress) furi_message_queue_put(app->keys, event, 0);
}

// clock_start waits for the Flipper's clock to change its second, because it
// tells no less than that. From then on the app counts ticks.
static bool clock_start(App* app, const Session* session) {
    DateTime first, next;
    furi_hal_rtc_get_datetime(&first);
    uint32_t begin = furi_get_tick();
    do {
        furi_delay_tick(1);
        furi_hal_rtc_get_datetime(&next);
        app->tick = furi_get_tick();
        if(next.second != first.second) {
            app->utc = session_utc(session, datetime_datetime_to_timestamp(&next));
            return true;
        }
    } while(app->tick - begin < CLOCK_WAIT);
    return false;
}

// carrier_start takes the coil, with the carrier off. It returns false if
// something else has it. A second start or a stop without one would reboot the
// Flipper, so each start that returns true needs one carrier_end.
static bool carrier_start(void) {
    if(furi_hal_bus_is_enabled(FuriHalBusTIM1)) return false;
    furi_hal_power_insomnia_enter();
    // The first call returns with the carrier on.
    FURI_CRITICAL_ENTER();
    furi_hal_rfid_tim_read_start(FREQUENCY, 0.5f);
    furi_hal_rfid_set_read_pulse(0);
    furi_hal_rfid_pin_pull_release();
    furi_hal_rfid_set_read_period(PERIOD);
    FURI_CRITICAL_EXIT();
    furi_thread_set_current_priority(FuriThreadPriorityHigh);
    return true;
}

static void carrier_end(void) {
    furi_hal_rfid_set_read_pulse(0);
    furi_hal_rfid_tim_read_stop();
    furi_hal_rfid_pins_reset();
    furi_hal_power_insomnia_exit();
    furi_thread_set_current_priority(FuriThreadPriorityNormal);
}

// run is the app from the start argument until the owner leaves. It leaves
// only from a screen that sends nothing, so the carrier is off by then.
static void run(App* app, ViewPort* view_port, const char* argument) {
    static const SessionKey keys[InputKeyMAX] = {
        [InputKeyLeft] = SessionLeft,
        [InputKeyRight] = SessionRight,
        [InputKeyOk] = SessionOk,
        [InputKeyBack] = SessionBack,
    };
    Session session;
    session_start(&session, argument);
    if(session.state == SessionNoClock && clock_start(app, &session)) session.state = SessionReady;
    bool sending = false, stay = true;
    uint32_t shown = UINT32_MAX; // the second on the screen
    while(stay) {
        uint64_t utc = app->utc + (furi_get_tick() - app->tick);
        session_tick(&session, utc);
        if(session.state == SessionSending && !sending) {
            sending = carrier_start();
            if(!sending) session.state = SessionCoilBusy;
        } else if(session.state != SessionSending && sending) {
            carrier_end();
            sending = false;
        }
        if(sending) furi_hal_rfid_set_read_pulse(wwvb_carrier(utc) ? ON : 0);
        if(shown != (uint32_t)(utc / 1000)) {
            shown = (uint32_t)(utc / 1000);
            furi_mutex_acquire(app->mutex, FuriWaitForever);
            session_text(&session, utc, app->text);
            furi_mutex_release(app->mutex);
            view_port_update(view_port);
        }
        // The wait counts from the time that set the carrier. From a later one,
        // it could pass over an edge. The next whole second is an edge too.
        InputEvent event;
        if(furi_message_queue_get(app->keys, &event, wwvb_next_edge(utc)) == FuriStatusOk) {
            stay = session_key(&session, keys[event.key], utc);
            shown = UINT32_MAX;
        }
    }
}

int32_t set_my_watch_app(void* argument) {
    App app = {.text = "Reading the clock"};
    app.keys = furi_message_queue_alloc(8, sizeof(InputEvent));
    app.mutex = furi_mutex_alloc(FuriMutexTypeNormal);
    ViewPort* view_port = view_port_alloc();
    view_port_draw_callback_set(view_port, draw_callback, &app);
    view_port_input_callback_set(view_port, input_callback, &app);
    Gui* gui = furi_record_open(RECORD_GUI);
    gui_add_view_port(gui, view_port, GuiLayerFullscreen);
    run(&app, view_port, argument);
    gui_remove_view_port(gui, view_port);
    furi_record_close(RECORD_GUI);
    view_port_free(view_port);
    furi_mutex_free(app.mutex);
    furi_message_queue_free(app.keys);
    return 0;
}
