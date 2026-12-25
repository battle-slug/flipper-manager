// Tests of the glue's card and storage calls (flipper/card.c and
// flipper/sd_card_reader.c) against the fakes of the SDK (decision D10): the
// pin checked before each call, and the answers mapped as reader.h asks.

#include <string.h>

#include "check.h"
#include "fake_sdk/fake.h"
#include "glue_world.h"

static uint32_t block_buffer[2 * 512 / 4];

// A read or write checks the pin first; with the card in, one HAL call;
// a failure is BotCardFailed with the card in, BotCardRemoved without it
// (reader.h; notes C1, C2).
TEST(glue_reads_and_writes_the_card_only_with_the_card_in) {
    world_reset();
    fake.mounted = false; // the lend unmounted it
    for(int i = 0; i < 1024; i++) fake.card[3 * 512 + i] = (uint8_t)(i * 7);
    uint8_t* data = (uint8_t*)block_buffer;
    ReaderAction read = {.kind = ReaderActionRead, .data = data, .block = 3, .count = 2};
    ReaderAction write = {.kind = ReaderActionWrite, .data = data, .block = 10, .count = 2};

    test_row("a read and a write: one call each");
    size_t mark = fake.log_length;
    CHECK_EQ(glue_card_io(&read), BotCardOk);
    CHECK_BYTES(data, fake.card + 3 * 512, 1024);
    CHECK_EQ(glue_card_io(&write), BotCardOk);
    CHECK_BYTES(fake.card + 10 * 512, data, 1024);
    CHECK_TEXT(fake_log_since(mark), "sd_read:3+2 sd_write:10+2 ");

    test_row("a call that fails with the card in");
    fake.card_fails = true;
    CHECK_EQ(glue_card_io(&read), BotCardFailed);
    CHECK_EQ(glue_card_io(&write), BotCardFailed);
    fake.card_fails = false;

    test_row("a call during which the card leaves");
    fake.card_pull_in_call = true;
    CHECK_EQ(glue_card_io(&read), BotCardRemoved);

    test_row("no card: no call");
    mark = fake.log_length;
    CHECK_EQ(glue_card_io(&read), BotCardRemoved);
    CHECK_EQ(glue_card_io(&write), BotCardRemoved);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// Each storage call: the pin first, and with no card no call and the answer
// .no_card alone; the service's answers mapped (reader.h; D9 rules 4 and 6;
// notes C3).
TEST(glue_checks_the_pin_before_each_storage_call) {
    world_reset();
    world_app.storage = furi_record_open(RECORD_STORAGE);
    size_t mark = fake.log_length;
    ReaderEvent answer;

    test_row("unmount: done, with the card's capacity in blocks of 512");
    answer = glue_unmount(&world_app);
    CHECK_EQ(answer.kind, ReaderEventUnmount);
    CHECK_EQ(answer.unmount, LendUnmountDone);
    CHECK_EQ(answer.blocks, 64);
    CHECK(!answer.no_card);
    CHECK(!fake.mounted);
    CHECK_TEXT(fake_log_since(mark), "sd_unmount sd_info ");

    test_row("unmount of an unmounted card: not ready");
    CHECK_EQ(glue_unmount(&world_app).unmount, LendUnmountNotReady);
    fake.mounted = true;

    test_row("unmount with a file open: denied");
    fake.open_files = 1;
    CHECK_EQ(glue_unmount(&world_app).unmount, LendUnmountDenied);
    fake.open_files = 0;

    test_row("an answer the service doesn't give: not ready");
    fake.unmount_answer = FSE_INTERNAL;
    CHECK_EQ(glue_unmount(&world_app).unmount, LendUnmountNotReady);
    fake.unmount_answer = FSE_OK;

    test_row("a capacity that can't be read: not ready, the card left unmounted");
    fake.info_fails = true;
    CHECK_EQ(glue_unmount(&world_app).unmount, LendUnmountNotReady);
    CHECK(!fake.mounted);
    fake.info_fails = false;

    test_row("mount of an unmounted card: the status, then the mount");
    mark = fake.log_length;
    answer = glue_mount(&world_app);
    CHECK_EQ(answer.kind, ReaderEventMount);
    CHECK(answer.ok);
    CHECK(fake.mounted);
    CHECK_TEXT(fake_log_since(mark), "sd_status sd_mount ");

    test_row("mount of a mounted card: the status alone");
    mark = fake.log_length;
    CHECK(glue_mount(&world_app).ok);
    CHECK_TEXT(fake_log_since(mark), "sd_status ");

    test_row("a mount that fails: the status again, not mounted");
    fake.mounted = false;
    fake.mount_fails = true;
    mark = fake.log_length;
    CHECK(!glue_mount(&world_app).ok);
    CHECK_TEXT(fake_log_since(mark), "sd_status sd_mount sd_status ");
    fake.mount_fails = false;

    test_row("the service mounts the card first: refused, but mounted, so ok");
    fake.mount_race = true;
    CHECK(glue_mount(&world_app).ok);

    test_row("the empty files, none there: each made");
    fake.has_never_index = fake.has_fseventsd = fake.has_no_log = false;
    mark = fake.log_length;
    answer = glue_make_files(&world_app);
    CHECK_EQ(answer.kind, ReaderEventFilesMade);
    CHECK(!answer.no_card);
    CHECK_TEXT(fake_log_since(mark), "exists open close exists mkdir open close ");
    CHECK(fake.has_never_index && fake.has_fseventsd && fake.has_no_log);
    CHECK_EQ(fake.open_files, 0);

    test_row("the empty files, there: only the checks");
    mark = fake.log_length;
    glue_make_files(&world_app);
    CHECK_TEXT(fake_log_since(mark), "exists exists ");

    test_row("a file that won't open: the free closes it, so that no file stays open to refuse the unmount, and the lend goes on");
    fake.has_never_index = false;
    fake.open_fails = true;
    mark = fake.log_length;
    CHECK_EQ(glue_make_files(&world_app).kind, ReaderEventFilesMade);
    CHECK_TEXT(fake_log_since(mark), "exists open close exists ");
    CHECK_EQ(fake.open_files, 0);
    fake.open_fails = false;
    CHECK_EQ(glue_unmount(&world_app).unmount, LendUnmountDone);
    CHECK(glue_mount(&world_app).ok);

    test_row("no card: no storage call, and .no_card");
    fake.card_in = false;
    mark = fake.log_length;
    answer = glue_unmount(&world_app);
    CHECK(answer.no_card);
    CHECK_EQ(answer.kind, ReaderEventUnmount);
    answer = glue_mount(&world_app);
    CHECK(answer.no_card);
    CHECK_EQ(answer.kind, ReaderEventMount);
    answer = glue_make_files(&world_app);
    CHECK(answer.no_card);
    CHECK_EQ(answer.kind, ReaderEventFilesMade);
    glue_mount_back(&world_app);
    CHECK_TEXT(fake_log_since(mark), "");

    test_row("the way out: the status, and the mount unless mounted");
    fake.card_in = true;
    fake.mounted = false;
    mark = fake.log_length;
    glue_mount_back(&world_app);
    CHECK(fake.mounted);
    glue_mount_back(&world_app);
    CHECK_TEXT(fake_log_since(mark), "sd_status sd_mount sd_status ");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// The card leaves between two calls of one action: the pin read right before
// the next call finds it gone, and no further call is made (D9 rule 6).
TEST(glue_stops_an_action_at_the_pin_read_that_finds_the_card_gone) {
    static const char* const files[] = {
        "", "exists ", "exists open close ", "exists open close exists ", "exists open close exists mkdir ",
    };
    for(uint32_t at = 1; at <= 5; at++) {
        test_row(files[at - 1]);
        world_reset();
        world_app.storage = furi_record_open(RECORD_STORAGE);
        fake.card_leaves_at = at;
        size_t mark = fake.log_length;
        ReaderEvent answer = glue_make_files(&world_app);
        CHECK(answer.no_card);
        CHECK_TEXT(fake_log_since(mark), files[at - 1]);
        CHECK_EQ(fake.open_files, 0);
    }
    static const char* const mounts[] = {"", "sd_status ", "sd_status sd_mount "};
    for(uint32_t at = 1; at <= 3; at++) {
        test_row(mounts[at - 1]);
        world_reset();
        world_app.storage = furi_record_open(RECORD_STORAGE);
        fake.mounted = false;
        fake.mount_fails = true;
        fake.card_leaves_at = at;
        size_t mark = fake.log_length;
        ReaderEvent answer = glue_mount(&world_app);
        CHECK(answer.no_card);
        CHECK(!answer.ok);
        CHECK_TEXT(fake_log_since(mark), mounts[at - 1]);
        if(at < 3) {
            world_reset();
            world_app.storage = furi_record_open(RECORD_STORAGE);
            fake.mounted = false;
            fake.card_leaves_at = at;
            mark = fake.log_length;
            glue_mount_back(&world_app);
            CHECK_TEXT(fake_log_since(mark), mounts[at - 1]);
        }
    }
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}
