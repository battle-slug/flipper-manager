// Whole sessions as a Mac runs them, through the transport (BOT), the
// command layer (SPC-4, SBC-3) and the memory card: the order of Apple's
// published driver (the plan's facts 15 and 16), with a made-up capacity and
// made-up block numbers.

#include <string.h>

#include "../core/scsi.h"
#include "check.h"
#include "mem_card.h"
#include "usb_recorder.h"

#define IN     0x80
#define OUT    0x00
#define BLOCKS 1536 // made up: 768 KiB
#define CDB(...) \
    (const uint8_t[]){__VA_ARGS__}, (uint8_t)sizeof((const uint8_t[]){__VA_ARGS__})

static Scsi scsi;
static Recorder rec;
static MemCard card;
static uint32_t tag;
static unsigned noticed; // what the lend heard, after each CSW

static void take_notices(void* context) {
    (void)context;
    noticed |= scsi_finished(&scsi);
}

// plug_in configures the device and lends the card, read-write.
static void plug_in(void) {
    mem_card_init(&card, BLOCKS);
    scsi_init(&scsi, rec.buffer, RECORDER_BUFFER);
    recorder_init(&rec, scsi_commands(&scsi));
    rec.card_call = mem_card_call;
    rec.card_context = &card;
    rec.on_finished = take_notices;
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    scsi_offer(&scsi, BLOCKS, false);
    noticed = 0;
}

static RecorderReply run(const uint8_t* cb, uint8_t cb_length, uint8_t flags, uint32_t length, const uint8_t* out) {
    return recorder_command(&rec, ++tag, cb, cb_length, flags, length, out);
}

static RecorderReply transfer(uint8_t op, uint32_t lba, uint16_t count, const uint8_t* out) {
    uint8_t cb[10] = {op, 0, (uint8_t)(lba >> 24), (uint8_t)(lba >> 16), (uint8_t)(lba >> 8), (uint8_t)lba, 0, (uint8_t)(count >> 8), (uint8_t)count, 0};
    return run(cb, 10, op == 0x28 ? IN : OUT, count * 512u, out);
}

// passed checks a command's CSW: status 00h, all its data moved.
static bool passed(RecorderReply reply) {
    bool csw = CHECK(reply.csw);
    bool status = CHECK_EQ(reply.status, BotStatusPassed);
    bool residue = CHECK_EQ(reply.residue, 0);
    return csw && status && residue;
}

// sense checks REQUEST SENSE's key, ASC and ASCQ.
static void sense(uint8_t key, uint8_t asc, uint8_t ascq) {
    RecorderReply reply = run(CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    if(CHECK_EQ(reply.size, 18)) {
        CHECK_EQ(reply.data[2], key);
        CHECK_EQ(reply.data[12], asc);
        CHECK_EQ(reply.data[13], ascq);
    }
}

// card_says counts the bytes of data that differ from the card's original
// content of count blocks from lba.
static uint32_t card_says(const uint8_t* data, uint32_t lba, uint32_t count) {
    uint32_t differ = 0;
    for(uint32_t i = 0; i < count * 512; i++) differ += data[i] != mem_card_byte(lba + i / 512, i % 512);
    return differ;
}

static void mount(void) {
    RecorderReply inquiry = run(CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    if(passed(inquiry)) {
        CHECK_EQ(inquiry.data[0], 0x00); // a direct-access block device
        CHECK_EQ(inquiry.data[1], 0x80); // removable
    }
    passed(run(CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(run(CDB(0x1e, 0, 0, 0, 0x01, 0), OUT, 0, NULL)); // the lock
    RecorderReply capacity = run(CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL);
    static const uint8_t last_and_size[8] = {0x00, 0x00, 0x05, 0xff, 0x00, 0x00, 0x02, 0x00};
    if(passed(capacity)) CHECK_BYTES(capacity.data, last_and_size, 8);
    // Write protection, MODE SENSE (10) first as for an INQUIRY VERSION of
    // 00h, then (6); neither may fail, or macOS mounts read-only.
    RecorderReply mode10 = run(CDB(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8, 0), IN, 8, NULL);
    if(passed(mode10)) CHECK_EQ(mode10.data[3], 0x00);
    RecorderReply mode6 = run(CDB(0x1a, 0, 0x3f, 0, 0xc0, 0), IN, 0xc0, NULL);
    CHECK_EQ(mode6.status, BotStatusPassed);
    CHECK_EQ(mode6.residue, 0xc0 - 4);
    // The header, then zero bytes up to the Mac's length, also once the
    // block buffer holds blocks of earlier reads.
    static const uint8_t header6[4] = {0x03, 0x00, 0x00, 0x00};
    if(CHECK_EQ(mode6.size, 0xc0)) {
        CHECK_BYTES(mode6.data, header6, 4);
        uint32_t padding = 0;
        for(uint32_t i = 4; i < mode6.size; i++) padding += mode6.data[i] != 0;
        CHECK_EQ(padding, 0);
    }
    // The partition table and what follows it, then the volume's start.
    RecorderReply first = transfer(0x28, 0, 8, NULL);
    if(passed(first)) CHECK_EQ(card_says(first.data, 0, 8), 0);
    RecorderReply volume = transfer(0x28, 63, 32, NULL);
    if(passed(volume)) CHECK_EQ(card_says(volume.data, 63, 32), 0);
}

// Apple's order: INQUIRY, TEST UNIT READY, PREVENT (lock), READ CAPACITY,
// MODE SENSE page 3Fh, reads and writes, PREVENT (allow), START STOP UNIT,
// then TEST UNIT READY every second (facts 15 and 16). The lend hears of the
// lock, the access and the eject after their CSWs.
TEST(mac_mount_write_read_back_and_eject) {
    plug_in();
    mount();
    CHECK_EQ(noticed, ScsiNoticePrevent | ScsiNoticeAccess);
    static uint8_t mine[3 * 512];
    for(uint32_t i = 0; i < sizeof mine; i++) mine[i] = (uint8_t)(i * 13 + 5);
    card.expect = mine;
    card.expect_lba = 1029;
    card.expect_count = 3;
    passed(transfer(0x2a, 1029, 3, mine));
    CHECK_EQ(card.wrong, 0);
    RecorderReply back = transfer(0x28, 1028, 5, NULL);
    if(passed(back)) {
        CHECK_EQ(card_says(back.data, 1028, 1), 0);
        CHECK_BYTES(back.data + 512, mine, sizeof mine);
        CHECK_EQ(card_says(back.data + 4 * 512, 1032, 1), 0);
    }
    noticed = 0;
    passed(run(CDB(0x1e, 0, 0, 0, 0x00, 0), OUT, 0, NULL)); // allow
    passed(run(CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL)); // eject
    CHECK_EQ(noticed, ScsiNoticeAllow | ScsiNoticeEject);
    for(int second = 0; second < 3; second++) {
        CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
        sense(0x02, 0x3a, 0x00);
    }
    CHECK_EQ(run(CDB(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8, 0), IN, 8, NULL).status, BotStatusPassed);
    CHECK_EQ(card.writes, 1);
    CHECK_EQ(rec.overruns + rec.overflows, 0);
}

// The card leaves while the Mac reads: NOT READY, MEDIUM NOT PRESENT until
// the lend offers it again, then UNIT ATTENTION, MEDIUM MAY HAVE CHANGED
// (28/00) once, and the Mac mounts it again.
TEST(mac_card_removed_in_the_middle_then_back) {
    plug_in();
    mount();
    rec.hold_card = true;
    transfer(0x28, 200, 24, NULL);
    card.removed = true;
    rec.hold_card = false;
    recorder_release_card(&rec);
    RecorderReply reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 24 * 512 - 8 * 512);
    CHECK(noticed & ScsiNoticeGone);
    sense(0x02, 0x3a, 0x00);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
    card.removed = false;
    scsi_offer(&scsi, BLOCKS, false);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
    sense(0x06, 0x28, 0x00);
    mount();
    CHECK_EQ(rec.overruns + rec.overflows, 0);
}

// A block that fails: MEDIUM ERROR with the failed call's first block, what
// came before it sent, and the medium still there for the Mac's next reads.
TEST(mac_a_failing_block) {
    plug_in();
    mount();
    card.fail_read[781] = true;
    RecorderReply reply = transfer(0x28, 770, 16, NULL);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 8 * 512);
    CHECK_EQ(card_says(reply.data, 770, 8), 0);
    RecorderReply error = run(CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    static const uint8_t want[18] = {0xf0, 0, 0x03, 0x00, 0x00, 0x03, 0x0a, 10, 0, 0, 0, 0, 0x11, 0x00};
    if(CHECK_EQ(error.size, 18)) CHECK_BYTES(error.data, want, 18);
    passed(run(CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    RecorderReply before = transfer(0x28, 770, 8, NULL);
    if(passed(before)) CHECK_EQ(card_says(before.data, 770, 8), 0);
    CHECK_EQ(rec.overruns + rec.overflows, 0);
}
