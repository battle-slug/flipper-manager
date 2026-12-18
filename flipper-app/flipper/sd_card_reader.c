// The SD Card Reader app (plan U5, sd_card_reader.c): the entry point, the
// screen and the buttons, and the card's mount on the way out.

#include "glue.h"

#include <string.h>

#include <furi_hal_sd.h>

// The app's state, the block buffer among it, from the fap's own memory.
static App app_state;

// The screen: FontSecondary, a row every 9 pixels, its minimum leading, so
// that TEXTS_LINES rows fit the 64 (notes E).
#define ROW_FIRST   7 // the first row's baseline
#define ROW_LEADING 9

size_t glue_wrap(const char* text, GlueWidth width, void* context, GlueRow* rows, size_t max) {
    size_t count = 0;
    const char* line = text;
    for(;;) {
        const char* end = line + strcspn(line, "\n");
        // A row holds the line's leading spaces, then words and the spaces
        // after them while the next word fits.
        const char* start = line;
        const char* at = line;
        size_t used = 0;
        bool words = false;
        while(at < end && *at == ' ') used += width(context, *at++);
        while(at < end) {
            const char* word = at;
            size_t word_width = 0;
            while(at < end && *at != ' ') word_width += width(context, *at++);
            if(words && used + word_width > GLUE_SCREEN_WIDTH) {
                // The word starts the next row, without the space before it.
                if(count < max) rows[count] = (GlueRow){start, (size_t)(word - 1 - start)};
                count++;
                start = word;
                used = 0;
            }
            used += word_width;
            words = true;
            if(at < end) used += width(context, *at++);
        }
        if(count < max) rows[count] = (GlueRow){start, (size_t)(end - start)};
        count++;
        if(*end == 0) return count;
        line = end + 1;
    }
}

// The SCSI log's page (debug builds) is drawn in the glue's own font of 3
// by 5 dots, 4 pixels a character: no font of the SDK fits a line of 26 in
// 128 pixels (notes E). A glyph is five rows of three dots, top row first,
// each row an octal digit whose 4 is the left dot. A character without one
// is left blank.
#define LOG_TOP     2
#define LOG_LEADING 10
#define LOG_PITCH   4
#define LOG_CHARS   (GLUE_SCREEN_WIDTH / LOG_PITCH)
static const struct {
    char glyph;
    uint16_t dots;
} log_font[] = {
    {'0', 075557}, {'1', 026227}, {'2', 071747}, {'3', 071717}, {'4', 055711}, {'5', 074717},
    {'6', 074757}, {'7', 071111}, {'8', 075757}, {'9', 075717}, {'A', 075755}, {'B', 065656},
    {'C', 074447}, {'D', 065556}, {'E', 074747}, {'F', 074744}, {'/', 011244}, {'a', 003553},
    {'c', 000747}, {'e', 006743}, {'h', 044755}, {'k', 045665}, {'o', 000757}, {'p', 007574},
    {'s', 003416}, {'t', 027223}, {'u', 000557},
};

static void draw_glyph(Canvas* canvas, int32_t x, int32_t y, char glyph) {
    for(size_t i = 0; i < sizeof log_font / sizeof log_font[0]; i++) {
        if(log_font[i].glyph != glyph) continue;
        for(int32_t dot = 0; dot < 15; dot++) {
            if(log_font[i].dots & (1u << (14 - dot))) canvas_draw_dot(canvas, x + dot % 3, y + dot / 3);
        }
        return;
    }
}

static void draw_log(Canvas* canvas, const char* text) {
    for(int32_t line = 0; line < READER_LOG_LINES; line++) {
        int32_t y = LOG_TOP + LOG_LEADING * line;
        for(int32_t i = 0; *text && *text != '\n'; i++, text++) {
            if(i < LOG_CHARS) draw_glyph(canvas, LOG_PITCH * i, y, *text);
        }
        if(*text == 0) return;
        text++;
    }
}

static size_t glyph_width(void* canvas, char glyph) {
    return canvas_glyph_width(canvas, (uint8_t)glyph);
}

// The draw callback, in the GUI thread, which holds the ViewPort's mutex: it
// never waits for the worker (notes E). If the worker is copying the text,
// this frame stays blank, and the worker's update after the copy brings the
// next one.
static void draw_callback(Canvas* canvas, void* context) {
    App* app = context;
    if(furi_mutex_acquire(app->mutex, 0) != FuriStatusOk) return;
    canvas_clear(canvas);
    canvas_set_font(canvas, FontSecondary);
    if(app->log_screen) {
        draw_log(canvas, app->text);
        furi_mutex_release(app->mutex);
        return;
    }
    GlueRow rows[TEXTS_LINES];
    size_t count = glue_wrap(app->text, glyph_width, canvas, rows, TEXTS_LINES);
    // Each row is drawn in place, its end made the string's end for the
    // call: no copy on the GUI thread's stack.
    for(size_t i = 0; i < count && i < TEXTS_LINES; i++) {
        char* end = app->text + (rows[i].start - app->text) + rows[i].length;
        char kept = *end;
        *end = 0;
        canvas_draw_str(canvas, 0, (int32_t)(ROW_FIRST + ROW_LEADING * i), rows[i].start);
        *end = kept;
    }
    furi_mutex_release(app->mutex);
}

void glue_draw(App* app) {
    furi_mutex_acquire(app->mutex, FuriWaitForever);
    reader_text(&app->reader, app->text, sizeof app->text);
    app->log_screen = app->reader.log;
    furi_mutex_release(app->mutex);
    view_port_update(app->view_port);
}

// The keys the reader knows, as LendButton, or -1.
static int button_of(InputKey key) {
    switch(key) {
    case InputKeyOk:
        return LendButtonOk;
    case InputKeyBack:
        return LendButtonBack;
    case InputKeyUp:
        return LendButtonUp;
    case InputKeyDown:
        return LendButtonDown;
    default:
        return -1;
    }
}

// The input callback, in the GUI thread: a flag, and the word of the keys
// that are down, written first, so that the worker can tell a tap from a
// key released and pressed again within one wake (brief, part 2).
static void input_callback(InputEvent* event, void* context) {
    App* app = context;
    int button = button_of(event->key);
    if(button < 0) return;
    if(event->type == InputTypePress) {
        app->keys_down |= 1u << button;
        furi_thread_flags_set(app->worker_id, (uint32_t)GlueFlagPress << button);
    }
    if(event->type == InputTypeRelease) {
        app->keys_down &= ~(1u << button);
        furi_thread_flags_set(app->worker_id, (uint32_t)GlueFlagRelease << button);
    }
}

// The storage service. Each call is a message that keeps the service from
// its card check, so with no card in right before it, none is made (D9 rule
// 6; reader.h).

static bool card_in(void) {
    return furi_hal_sd_is_present();
}

// make_file makes an empty file: OPEN_ALWAYS keeps one that exists. A file
// that opened is always closed, even if the card left: an open file would
// refuse every unmount. The free is never skipped: it closes a file whose
// open failed, which the service still lists as open (notes C3).
static bool make_file(App* app, const char* path) {
    if(!card_in()) return false;
    File* file = storage_file_alloc(app->storage);
    if(storage_file_open(file, path, FSAM_WRITE, FSOM_OPEN_ALWAYS)) storage_file_close(file);
    storage_file_free(file);
    return true;
}

// The empty files that keep Spotlight and FSEvents off the card, if they are
// missing (plan, step 2). Made or not, the lend goes on.
ReaderEvent glue_make_files(App* app) {
    ReaderEvent answer = {.kind = ReaderEventFilesMade, .no_card = true};
    if(!card_in()) return answer;
    if(!storage_common_exists(app->storage, EXT_PATH(".metadata_never_index")) &&
       !make_file(app, EXT_PATH(".metadata_never_index"))) {
        return answer;
    }
    if(!card_in()) return answer;
    if(!storage_common_exists(app->storage, EXT_PATH(".fseventsd/no_log"))) {
        if(!card_in()) return answer;
        storage_common_mkdir(app->storage, EXT_PATH(".fseventsd"));
        if(!make_file(app, EXT_PATH(".fseventsd/no_log"))) return answer;
    }
    answer.no_card = false;
    return answer;
}

// The unmount: done with the card's capacity, refused while a file is open,
// or not ready. The service answers nothing else (notes C3); a card whose
// capacity can't be read can't be offered, so it counts as not ready.
ReaderEvent glue_unmount(App* app) {
    if(!card_in()) return (ReaderEvent){.kind = ReaderEventUnmount, .no_card = true};
    ReaderEvent answer = {.kind = ReaderEventUnmount, .unmount = LendUnmountNotReady};
    FS_Error error = storage_sd_unmount(app->storage);
    if(error == FSE_DENIED) answer.unmount = LendUnmountDenied;
    if(error == FSE_OK) {
        answer.blocks = glue_card_blocks();
        if(answer.blocks > 0) answer.unmount = LendUnmountDone;
    }
    return answer;
}

// The mount (D9 rule 4): the status, then the mount unless mounted. The
// service may have mounted the card first and then refuses: so after a
// refusal the status says whether the card ended up mounted.
ReaderEvent glue_mount(App* app) {
    const ReaderEvent gone = {.kind = ReaderEventMount, .no_card = true};
    ReaderEvent answer = {.kind = ReaderEventMount, .ok = true};
    if(!card_in()) return gone;
    if(storage_sd_status(app->storage) == FSE_OK) return answer;
    if(!card_in()) return gone;
    if(storage_sd_mount(app->storage) == FSE_OK) return answer;
    if(!card_in()) return gone;
    answer.ok = storage_sd_status(app->storage) == FSE_OK;
    return answer;
}

void glue_mount_back(App* app) {
    if(card_in() && storage_sd_status(app->storage) != FSE_OK && card_in()) storage_sd_mount(app->storage);
}

void glue_open(App* app, const char* argument) {
    memset(app, 0, sizeof *app);
    app->argument = argument;
    app->mutex = furi_mutex_alloc(FuriMutexTypeNormal);
    app->gui = furi_record_open(RECORD_GUI);
    app->storage = furi_record_open(RECORD_STORAGE);
    app->view_port = view_port_alloc();
    view_port_draw_callback_set(app->view_port, draw_callback, app);
    view_port_input_callback_set(app->view_port, input_callback, app);
}

void glue_close(App* app) {
    glue_mount_back(app);
    view_port_free(app->view_port);
    furi_record_close(RECORD_STORAGE);
    furi_record_close(RECORD_GUI);
    furi_mutex_free(app->mutex);
}

int32_t sd_card_reader_app(void* p) {
    App* app = &app_state;
    glue_open(app, p);
    app->worker = furi_thread_alloc_ex("SdCardReader", GLUE_WORKER_STACK, glue_worker, app);
    app->worker_id = furi_thread_get_id(app->worker);
    furi_thread_start(app->worker);
    furi_thread_join(app->worker);
    // The worker restored USB before it ended: no USB callback of the app's
    // can raise a flag on it any more (notes F2, step 5).
    furi_thread_free(app->worker);
    glue_close(app);
    return 0;
}
