// Tests of the whole app against the fakes of the SDK (decision D10): the
// entry point, its worker and the way out (notes D, F2), with the world
// playing the host, the card, the storage service and the buttons at each
// wait of the worker.

#include <string.h>

#include "check.h"
#include "fake_sdk/fake.h"
#include "glue_world.h"

int32_t sd_card_reader_app(void* p);

static void press(InputKey key) {
    flipper_input(key, InputTypePress);
    flipper_input(key, InputTypeShort);
    flipper_input(key, InputTypeRelease);
}

static void back_on_the_start_screen(void) {
    if(fake.waits == 2) {
        flipper_draw();
        press(InputKeyBack);
    }
}

// The start screen, and Back: the app leaves with USB and the card as they
// were, and frees what it took in the right order (notes F2).
TEST(glue_shows_the_start_screen_and_leaves_on_back) {
    fake_reset(64);
    fake.on_wait = back_on_the_start_screen;
    CHECK_EQ(sd_card_reader_app(NULL), 0);
    CHECK_TEXT(fake.log,
               "open:gui open:storage view_port_alloc thread_alloc:SdCardReader:3072 thread_start thread_join "
               "gui_add update view_port_off gui_remove thread_free sd_status view_port_free close:storage "
               "close:gui ");
    CHECK_TEXT(fake.rows[0], "Show this SD card on the");
    CHECK_TEXT(fake.rows[1], "computer?");
    CHECK_TEXT(fake.rows[2], "> Read and write");
    CHECK_TEXT(fake.rows[3], "  Read only");
    CHECK_EQ(fake.row_count, 4);
    CHECK_EQ(fake.font, FontSecondary);
    CHECK(fake.usb_if == &fake.console);
    CHECK(!fake.usb_locked);
    CHECK(fake.mounted);
    CHECK(fake.thread_freed && fake.view_port_freed && fake.mutex_freed);
    CHECK_EQ(fake.records_open, 0);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

static void back_once_given_back(void) {
    // The card back and USB the console's: Back leaves the log's screen.
    if(fake.usb_if == &fake.console && fake.mounted) press(InputKeyBack);
}

// A whole lend (plan, steps 1-7): the card handed over, the Mac's commands
// served through the endpoints, the eject's give-back, and the way out with
// USB the console's and the card mounted (notes F2).
TEST(glue_lends_the_card_and_gives_it_back_after_the_eject) {
    fake_reset(64);
    for(int i = 0; i < 512; i++) fake.card[5 * 512 + i] = (uint8_t)(i ^ 0x5A);
    mac_reset();
    MacCommand* ready = mac_add((const uint8_t[]){0x00, 0, 0, 0, 0, 0}, 6, 0);
    MacCommand* capacity = mac_add((const uint8_t[]){0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 10, 8);
    MacCommand* read = mac_add((const uint8_t[]){0x28, 0, 0, 0, 0, 5, 0, 0, 1, 0}, 10, 512);
    MacCommand* eject = mac_add((const uint8_t[]){0x1B, 0, 0, 0, 0x02, 0}, 6, 0);
    mac.after = back_once_given_back;
    fake.on_wait = mac_step;
    CHECK_EQ(sd_card_reader_app("lend"), 0);

    CHECK(ready->done && MAC_STATUS(ready) == 0);
    CHECK(capacity->done && MAC_STATUS(capacity) == 0);
    CHECK_BYTES(capacity->data, ((const uint8_t[]){0, 0, 0, 63, 0, 0, 2, 0}), 8);
    CHECK(read->done && MAC_STATUS(read) == 0);
    CHECK_BYTES(read->data, fake.card + 5 * 512, 512);
    CHECK(eject->done && MAC_STATUS(eject) == 0);
    CHECK(strstr(fake.log,
                 "exists open close exists mkdir open close sd_unmount sd_info sd_read:0+1 usb_unlock usb_set_config:app "
                 "console_deinit connect usb_state_callback usb_lock ") != NULL);
    CHECK(strstr(fake.log, "usb_unlock usb_state_callback:none usb_set_config:console ") != NULL);
    CHECK(fake.usb_if == &fake.console);
    CHECK(!fake.usb_locked);
    CHECK(fake.state_callback == NULL);
    CHECK(fake.mounted);
    CHECK(fake.has_never_index && fake.has_no_log);
    CHECK_EQ(fake.records_open, 0);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

static bool failed_once;

static void fail_the_wait_once_lent(void) {
    mac_step();
    if(mac.enumerated && !failed_once) {
        failed_once = true;
        fake.wait_error = FuriFlagErrorResource;
        fake.waits_max = fake.waits + 50;
    }
}

// Every way out restores USB and the card, the crash path through the
// worker included: a wait that fails ends the worker (notes F2; brief,
// part 2).
TEST(glue_restores_usb_and_the_card_when_its_wait_fails) {
    fake_reset(64);
    mac_reset();
    failed_once = false;
    fake.on_wait = fail_the_wait_once_lent;
    CHECK_EQ(sd_card_reader_app("lend"), 0);
    CHECK(failed_once);
    CHECK(fake.usb_if == &fake.console);
    CHECK(!fake.usb_locked);
    CHECK(fake.state_callback == NULL);
    CHECK(fake.mounted);
    CHECK_EQ(fake.records_open, 0);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}
