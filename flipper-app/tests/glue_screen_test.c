// Tests of the glue's screen (flipper/sd_card_reader.c) against the fakes of
// the SDK (decision D10): the wrap by pixel widths, every screen of the lend
// within the display, and the SCSI log's page (notes E; brief, part 2).

#include <stdio.h>
#include <string.h>

#include "check.h"
#include "fake_sdk/fake.h"
#include "glue_world.h"

// Ten pixels a character, and 'x' and the space eight: 16 of those fill a
// row of 128.
static size_t ten(void* context, char glyph) {
    (void)context;
    return glyph == 'x' || glyph == ' ' ? 8 : 10;
}

static size_t secondary(void* context, char glyph) {
    (void)context;
    char text[2] = {glyph, 0};
    return fake_text_width(text);
}

// rows_of wraps text with ten and joins its rows with '|'.
static const char* rows_of(const char* text, size_t max, size_t* count) {
    static char out[256];
    GlueRow rows[8];
    *count = glue_wrap(text, ten, NULL, rows, max);
    out[0] = 0;
    for(size_t i = 0; i < *count && i < max; i++) {
        snprintf(out + strlen(out), sizeof out - strlen(out), "%s%.*s", i ? "|" : "", (int)rows[i].length, rows[i].start);
    }
    return out;
}

TEST(glue_wraps_text_at_spaces_by_pixel_width) {
    static const struct {
        const char* text;
        const char* rows;
    } rows[] = {
        {"", ""},
        {"abc def", "abc def"},
        {"aaaa bbbb cccc dddd", "aaaa bbbb|cccc dddd"},
        {"  ab\n  cd", "  ab|  cd"},
        {"a\n\nb", "a||b"},
        {"aaaaaaaaaaaaaaa b", "aaaaaaaaaaaaaaa|b"},
        {"b aaaaaaaaaaaaaaa", "b|aaaaaaaaaaaaaaa"},
        {"xxxxxxxx xxxxxxx", "xxxxxxxx xxxxxxx"},
        {"xxxxxxxx xxxxxxxx", "xxxxxxxx|xxxxxxxx"},
        {"            aaaa", "            aaaa"},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].text);
        size_t count;
        CHECK_TEXT(rows_of(rows[i].text, 8, &count), rows[i].rows);
    }
    test_row("more rows than room: the count, and only the room filled");
    size_t count;
    CHECK_TEXT(rows_of("a\nb\nc", 2, &count), "a|b");
    CHECK_EQ(count, 3);
    CHECK_TEXT(rows_of("aaaa bbbb cccc dddd eeee ffff", 1, &count), "aaaa bbbb");
    CHECK_EQ(count, 3);
}

static void check_screen(TextsScreen screen, const char* file, int line) {
    texts_screen(world_app.text, sizeof world_app.text, &screen);
    GlueRow rows[16];
    size_t count = glue_wrap(world_app.text, secondary, NULL, rows, 16);
    check_true(count <= TEXTS_LINES, file, line, world_app.text);
    flipper_draw();
    check_true(fake.row_count == count, file, line, "a row per row");
    check_true(fake.violations == 0, file, line, fake.violation);
}
#define CHECK_SCREEN(text, note, errors) check_screen((TextsScreen){(text), (note), (errors)}, __FILE__, __LINE__)

// Every screen of the lend, as the core's own fit test lists them
// (lend_test.c), fits the display in FontSecondary's real widths.
TEST(glue_draws_every_screen_of_the_lend_within_the_display) {
    world_open(NULL);
    glue_start(&world_app);
    for(TextId id = TextNone; id < TextCount; id++) {
        test_row(texts_get(id));
        CHECK_SCREEN(id, TextNone, 0);
    }
    test_row("the lent texts with notes and errors");
    for(TextId note = TextNameNoVolume; note < TextCount; note++) {
        CHECK_SCREEN(TextLent, note, 4294967295u);
        CHECK_SCREEN(TextLentReadOnly, note, 4294967295u);
    }
    CHECK_SCREEN(TextLent, TextNone, 4294967295u);
    CHECK_SCREEN(TextLentReadOnly, TextNone, 4294967295u);
    test_row("the warning and its note");
    CHECK_SCREEN(TextWarn, TextUsingNow, 0);

    test_row("the rows: FontSecondary, 9 pixels apart from 7");
    CHECK_SCREEN(TextAskReadWrite, TextNone, 0);
    CHECK_EQ(fake.font, FontSecondary);
    for(uint32_t i = 0; i < fake.row_count; i++) {
        CHECK_EQ(fake.row_x[i], 0);
        CHECK_EQ(fake.row_y[i], 7 + 9 * (int32_t)i);
    }
    test_row("a text of more rows than fit: the first TEXTS_LINES");
    strcpy(world_app.text, "1\n2\n3\n4\n5\n6\n7\n8\n9");
    flipper_draw();
    CHECK_EQ(fake.row_count, TEXTS_LINES);
    CHECK_TEXT(fake.rows[TEXTS_LINES - 1], "7");
    CHECK_EQ(fake.violations, 0);
}

// The draw callback runs in the GUI thread, holding the ViewPort's mutex, and
// must not wait for a lock that the worker holds (notes E). A draw that finds
// the worker copying the text draws nothing; the worker's update right after
// its copy brings the next frame.
TEST(glue_draws_without_waiting_for_the_worker) {
    world_open(NULL);
    glue_start(&world_app);
    flipper_draw();
    CHECK(fake.row_count > 0);

    test_row("the worker holds the mutex: no wait, nothing drawn");
    furi_mutex_acquire(world_app.mutex, FuriWaitForever);
    flipper_draw();
    CHECK_EQ(fake.row_count, 0);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
    furi_mutex_release(world_app.mutex);

    test_row("the worker's draw after its copy: an update, and the text");
    uint32_t updates = fake.updates;
    glue_draw(&world_app);
    CHECK_EQ(fake.updates, updates + 1);
    flipper_draw();
    CHECK(fake.row_count > 0);
    CHECK_EQ(fake.mutex_held, 0);
    CHECK_EQ(fake.violations, 0);
}

// The SCSI log's page (debug builds) in the glue's own font of 3 by 5 dots,
// 4 pixels a character and 10 a line: the reader's page after a lend, and a
// full page of the longest lines.
TEST(glue_draws_the_log_page_in_its_small_font) {
    world_lend("lend");
    mac_add((const uint8_t[]){0x1B, 0, 0, 0, 0x02, 0}, 6, 0);
    world_serve();
    world_run(40);
    CHECK(fake.usb_if == &fake.console);
    CHECK(world_app.reader.log);
    fake.now += READER_DRAW_MS;
    world_run(1);
    flipper_draw();
    CHECK_EQ(fake.row_count, 0);
    CHECK(fake.dots > 0);
    CHECK_EQ(fake.dot_y_max, 2 + 4);

    test_row("six of the longest lines");
    world_app.log_screen = true;
    strcpy(world_app.text, "2800 000003E8 0001 5/21/00\n2800 000003E8 0001 5/21/00\n2800 000003E8 0001 phase\n"
                           "1E00 00000000 0001 cut\n2A00 FFFFFFFF FFFF B/CD/EF\n0000 00000000 0000 ok");
    flipper_draw();
    CHECK_EQ(fake.row_count, 0);
    CHECK_EQ(fake.dot_y_max, 2 + 5 * 10 + 4);
    CHECK_EQ(fake.dot_x_max, 4 * 25 + 2);

    test_row("a line past 32 characters, and a seventh line: not drawn");
    strcpy(world_app.text, "0000000000000000000000000000000000000000\n\n\n\n\n\n8");
    flipper_draw();
    CHECK_EQ(fake.dot_x_max, 4 * 31 + 2);
    CHECK_EQ(fake.dot_y_max, 2 + 4);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}
