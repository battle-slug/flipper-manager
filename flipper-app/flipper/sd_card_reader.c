// The app's entry point on the Flipper. For now it shows the app's name and
// ends on Back. The core in ../core is built in too, with the SDK's flags.

#include <furi.h>
#include <gui/gui.h>
#include <input/input.h>

static void draw(Canvas* canvas, void* context) {
    UNUSED(context);
    canvas_clear(canvas);
    canvas_set_font(canvas, FontPrimary);
    canvas_draw_str_aligned(canvas, 64, 32, AlignCenter, AlignCenter, "SD Card Reader");
}

// input hands key events to the app's loop. The GUI calls it, so it never waits.
static void input(InputEvent* event, void* context) {
    furi_message_queue_put(context, event, 0);
}

int32_t sd_card_reader_app(void* arg) {
    UNUSED(arg);
    FuriMessageQueue* events = furi_message_queue_alloc(8, sizeof(InputEvent));
    ViewPort* view_port = view_port_alloc();
    view_port_draw_callback_set(view_port, draw, NULL);
    view_port_input_callback_set(view_port, input, events);
    Gui* gui = furi_record_open(RECORD_GUI);
    gui_add_view_port(gui, view_port, GuiLayerFullscreen);

    InputEvent event;
    while(furi_message_queue_get(events, &event, FuriWaitForever) == FuriStatusOk) {
        if(event.key == InputKeyBack &&
           (event.type == InputTypeShort || event.type == InputTypeLong)) {
            break;
        }
    }

    gui_remove_view_port(gui, view_port);
    furi_record_close(RECORD_GUI);
    view_port_free(view_port);
    furi_message_queue_free(events);
    return 0;
}
