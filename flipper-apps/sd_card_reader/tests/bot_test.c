// The wrappers of Bulk-Only Transport 1.0, row by row from the specification:
// the CBW (sections 5.1 and 6.2) and the CSW (5.2). Expected bytes are written
// out as the specification lays them out, never computed.

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "../core/bot.h"
#include "check.h"
#include "usb_recorder.h"

// BOT 5.2: signature 53425355h, the tag, the residue, then the status, each
// little endian.
TEST(csw_holds_the_tag_the_residue_and_the_status) {
    static const struct {
        const char* name;
        uint32_t tag, residue;
        BotStatus status;
        uint8_t want[BOT_CSW_SIZE];
    } rows[] = {
        {"passed",
         0x12345678,
         0,
         BotStatusPassed,
         {0x55, 0x53, 0x42, 0x53, 0x78, 0x56, 0x34, 0x12, 0x00, 0x00, 0x00, 0x00, 0x00}},
        {"failed, with a residue of one block",
         0x00000001,
         512,
         BotStatusFailed,
         {0x55, 0x53, 0x42, 0x53, 0x01, 0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x01}},
        {"phase error",
         0xfedcba98,
         0x01020304,
         BotStatusPhaseError,
         {0x55, 0x53, 0x42, 0x53, 0x98, 0xba, 0xdc, 0xfe, 0x04, 0x03, 0x02, 0x01, 0x02}},
        {"the highest tag and residue",
         0xffffffff,
         0xffffffff,
         BotStatusPassed,
         {0x55, 0x53, 0x42, 0x53, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x00}},
        {"only the top bits",
         0x80000000,
         0x80000000,
         BotStatusFailed,
         {0x55, 0x53, 0x42, 0x53, 0x00, 0x00, 0x00, 0x80, 0x00, 0x00, 0x00, 0x80, 0x01}},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        uint8_t csw[BOT_CSW_SIZE];
        memset(csw, 0xaa, sizeof csw);
        CHECK(bot_csw_build(csw, rows[i].tag, rows[i].residue, rows[i].status));
        CHECK_BYTES(csw, rows[i].want, BOT_CSW_SIZE);
    }
}

// BOT table 5.3: 03h and 04h are reserved (obsolete), 05h to FFh reserved.
TEST(csw_refuses_reserved_statuses) {
    static const struct {
        const char* name;
        unsigned status;
    } rows[] = {{"03h", 0x03}, {"04h", 0x04}, {"05h", 0x05}, {"80h", 0x80}, {"FFh", 0xff}};
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        uint8_t csw[BOT_CSW_SIZE], untouched[BOT_CSW_SIZE];
        memset(csw, 0xaa, sizeof csw);
        memset(untouched, 0xaa, sizeof untouched);
        CHECK(!bot_csw_build(csw, 0x12345678, 0, (BotStatus)rows[i].status));
        CHECK_BYTES(csw, untouched, BOT_CSW_SIZE);
    }
}

// The signature of a CBW, 43425355h, as it comes on the wire: "USBC".
#define USBC 0x55, 0x53, 0x42, 0x43

// BOT 5.1: signature, tag, data transfer length, flags, LUN, CB length, then
// 16 bytes of command block.
static const struct {
    const char* name;
    uint8_t bytes[BOT_CBW_SIZE];
    BotCbw want;
} meaningful[] = {
    {"TEST UNIT READY, no data",
     {USBC, 0x04, 0x03, 0x02, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x06,
      0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 0x01020304, .length = 0, .data = BotDataNone, .cb_length = 6}},
    {"INQUIRY, 36 bytes in",
     {USBC, 0x02, 0x00, 0x00, 0x00, 0x24, 0x00, 0x00, 0x00, 0x80, 0x00, 0x06,
      0x12, 0x00, 0x00, 0x00, 0x24, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 2, .length = 36, .data = BotDataIn, .cb_length = 6, .cb = {0x12, 0, 0, 0, 0x24, 0}}},
    {"READ(10), 8 blocks in",
     {USBC, 0x98, 0xba, 0xdc, 0xfe, 0x00, 0x10, 0x00, 0x00, 0x80, 0x00, 0x0a,
      0x28, 0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 0xfedcba98,
      .length = 4096,
      .data = BotDataIn,
      .cb_length = 10,
      .cb = {0x28, 0, 0, 0, 0x10, 0, 0, 0, 0x08, 0}}},
    {"WRITE(10), 1 block out",
     {USBC, 0x00, 0x00, 0x00, 0x80, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x0a,
      0x2a, 0x00, 0x7f, 0xff, 0xff, 0xff, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 0x80000000,
      .length = 512,
      .data = BotDataOut,
      .cb_length = 10,
      .cb = {0x2a, 0, 0x7f, 0xff, 0xff, 0xff, 0, 0, 0x01, 0}}},
    {"the longest command block, the highest tag and length",
     {USBC, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x80, 0x00, 0x10,
      0x88, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0xff},
     {.tag = 0xffffffff,
      .length = 0xffffffff,
      .data = BotDataIn,
      .cb_length = 16,
      .cb = {0x88, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 0xff}}},
    {"the shortest command block",
     {USBC, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01,
      0xa5, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 1, .length = 0, .data = BotDataNone, .cb_length = 1, .cb = {0xa5}}},
    // 5.1: the device ignores the direction bit when no data is expected.
    {"the direction bit without data",
     {USBC, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x80, 0x00, 0x06,
      0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 3, .length = 0, .data = BotDataNone, .cb_length = 6}},
    // 6.2.2 counts reserved bits only. Bit 6 is obsolete, not reserved.
    {"the obsolete bit, data out",
     {USBC, 0x04, 0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x40, 0x00, 0x0a,
      0x2a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 4, .length = 512, .data = BotDataOut, .cb_length = 10, .cb = {0x2a, 0, 0, 0, 0, 0, 0, 0, 1, 0}}},
    {"the obsolete bit, data in",
     {USBC, 0x05, 0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0xc0, 0x00, 0x0a,
      0x28, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 5, .length = 512, .data = BotDataIn, .cb_length = 10, .cb = {0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0}}},
    // 5.1: the device ignores the CBWCB past bCBWCBLength.
    {"bytes past the command block",
     {USBC, 0x06, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x06,
      0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
     {.tag = 6, .length = 0, .data = BotDataNone, .cb_length = 6}},
    // 5.1: any length above 0 has a direction.
    {"the least data in, 1 byte",
     {USBC, 0x07, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x80, 0x00, 0x06,
      0x03, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 7, .length = 1, .data = BotDataIn, .cb_length = 6, .cb = {0x03, 0, 0, 0, 0x01, 0}}},
    {"the least data out, 1 byte",
     {USBC, 0x08, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x06,
      0x15, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
     {.tag = 8, .length = 1, .data = BotDataOut, .cb_length = 6, .cb = {0x15, 0, 0, 0, 0x01, 0}}},
};

// check_cbw compares every field of a parsed CBW.
static void check_cbw(const BotCbw* got, const BotCbw* want) {
    CHECK_EQ(got->tag, want->tag);
    CHECK_EQ(got->length, want->length);
    CHECK_EQ(got->data, want->data);
    CHECK_EQ(got->cb_length, want->cb_length);
    CHECK_BYTES(got->cb, want->cb, BOT_CB_SIZE);
}

TEST(cbw_meaningful_gives_every_field) {
    for(size_t i = 0; i < sizeof meaningful / sizeof meaningful[0]; i++) {
        test_row(meaningful[i].name);
        BotCbw cbw;
        memset(&cbw, 0xaa, sizeof cbw);
        CHECK_EQ(bot_cbw_parse(&cbw, meaningful[i].bytes, BOT_CBW_SIZE), BotCbwMeaningful);
        check_cbw(&cbw, &meaningful[i].want);
    }
}

// expect_invalid parses bytes and wants BotCbwInvalid, with cbw as it was.
static void expect_invalid(const uint8_t* bytes, size_t size) {
    BotCbw cbw, untouched;
    memset(&cbw, 0xaa, sizeof cbw);
    memset(&untouched, 0xaa, sizeof untouched);
    CHECK_EQ(bot_cbw_parse(&cbw, bytes, size), BotCbwInvalid);
    CHECK_BYTES((const uint8_t*)&cbw, (const uint8_t*)&untouched, sizeof cbw);
}

// check_invalid does the same with a copy of size bytes in a buffer of just
// that size, so that AddressSanitizer sees a read past its end.
static void check_invalid(const uint8_t* bytes, size_t size) {
    uint8_t* packet = malloc(size);
    if(!CHECK(packet != NULL)) return;
    memcpy(packet, bytes, size);
    expect_invalid(packet, size);
    free(packet);
}

// BOT 6.2.1: a valid CBW is exactly 31 bytes. Each row sends the bytes of a
// meaningful CBW, cut short or followed by zeros.
TEST(cbw_invalid_by_size) {
    static const struct {
        const char* name;
        size_t size;
    } rows[] = {
        {"an empty packet", 0},
        {"1 byte", 1},
        {"13 bytes, as a CSW", 13},
        {"30 bytes", 30},
        {"32 bytes", 32},
        {"a full packet of 64 bytes", 64},
        {"287 bytes, 31 in the low byte", 287},
        {"512 bytes, a high-speed packet", 512},
    };
    static uint8_t packet[512];
    memcpy(packet, meaningful[0].bytes, BOT_CBW_SIZE);
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        check_invalid(packet, rows[i].size);
    }
}

// The same for a size whose low 32 bits are 31. No buffer that big fits, so
// this parses a meaningful CBW in place.
TEST(cbw_invalid_by_a_size_past_32_bits) {
    expect_invalid(meaningful[0].bytes, ((size_t)1 << 32) | BOT_CBW_SIZE);
}

// BOT 6.2.1: a valid CBW starts with the signature 43425355h, little endian.
TEST(cbw_invalid_by_signature) {
    static const struct {
        const char* name;
        uint8_t signature[4];
    } rows[] = {
        {"the first byte wrong", {0x54, 0x53, 0x42, 0x43}},
        {"the second byte wrong", {0x55, 0x52, 0x42, 0x43}},
        {"the third byte wrong", {0x55, 0x53, 0x43, 0x43}},
        {"the last byte wrong", {0x55, 0x53, 0x42, 0x42}},
        {"the top bit of the last byte", {0x55, 0x53, 0x42, 0xc3}},
        {"a CSW's signature", {0x55, 0x53, 0x42, 0x53}},
        {"big endian", {0x43, 0x42, 0x53, 0x55}},
        {"zeros", {0x00, 0x00, 0x00, 0x00}},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        uint8_t bytes[64] = {0};
        memcpy(bytes, meaningful[0].bytes, BOT_CBW_SIZE);
        memcpy(bytes, rows[i].signature, 4);
        check_invalid(bytes, BOT_CBW_SIZE);
    }
}

// BOT 5.1 and 6.2.2: bit 7 of bmCBWFlags is the direction, bit 6 is obsolete,
// and bits 5 to 0 are reserved.
static bool flags_meaningful(uint8_t flags) {
    return flags == 0x00 || flags == 0x40 || flags == 0x80 || flags == 0xc0;
}

// Bits 7 to 4 of bCBWLUN are reserved, and this device has only LUN 0.
static bool lun_meaningful(uint8_t lun) {
    return lun == 0;
}

// Bits 7 to 5 of bCBWCBLength are reserved, and the legal lengths are 1 to 16.
static bool cb_length_meaningful(uint8_t length) {
    return length >= 1 && length <= 16;
}

// BOT 6.2.2, every value of each byte: a valid CBW is meaningful only if no
// reserved bit is set, its LUN is one the device has, and its CB length is
// legal. A CBW that is not meaningful still gives what its CSW needs, but no
// command block.
TEST(cbw_meaningful_only_without_reserved_bits_with_lun_0_and_a_legal_length) {
    static const struct {
        const char* name;
        size_t at;
        bool (*meaningful)(uint8_t value);
    } fields[] = {
        {"bmCBWFlags", 12, flags_meaningful},
        {"bCBWLUN", 13, lun_meaningful},
        {"bCBWCBLength", 14, cb_length_meaningful},
    };
    static char name[40];
    const BotCbw* read10 = &meaningful[2].want;
    for(size_t f = 0; f < sizeof fields / sizeof fields[0]; f++) {
        for(unsigned value = 0; value <= 0xff; value++) {
            snprintf(name, sizeof name, "%s %02Xh", fields[f].name, value);
            test_row(name);
            uint8_t bytes[BOT_CBW_SIZE];
            memcpy(bytes, meaningful[2].bytes, BOT_CBW_SIZE);
            bytes[fields[f].at] = (uint8_t)value;
            BotCbw cbw;
            memset(&cbw, 0xaa, sizeof cbw);
            BotCbwCheck got = bot_cbw_parse(&cbw, bytes, BOT_CBW_SIZE);
            if(fields[f].meaningful((uint8_t)value)) {
                CHECK_EQ(got, BotCbwMeaningful);
                continue;
            }
            CHECK_EQ(got, BotCbwNotMeaningful);
            BotCbw want = {.tag = read10->tag, .length = read10->length, .data = BotDataIn};
            if(fields[f].at == 12 && !(value & 0x80)) want.data = BotDataOut;
            check_cbw(&cbw, &want);
        }
    }
}

// BOT 6.2: the device copies dCBWTag into dCSWTag and uses it for nothing else.
TEST(csw_copies_the_tag_of_its_cbw) {
    for(size_t i = 0; i < sizeof meaningful / sizeof meaningful[0]; i++) {
        test_row(meaningful[i].name);
        BotCbw cbw;
        uint8_t csw[BOT_CSW_SIZE];
        CHECK_EQ(bot_cbw_parse(&cbw, meaningful[i].bytes, BOT_CBW_SIZE), BotCbwMeaningful);
        CHECK(bot_csw_build(csw, cbw.tag, 0, BotStatusPassed));
        CHECK_BYTES(csw + 4, meaningful[i].bytes + 4, 4);
    }
}

// BOT 3.1 and 3.2, as the 8 bytes of a setup packet (USB 2.0 9.3):
// bmRequestType, bRequest, then wValue, wIndex and wLength, little endian. The
// interface is number 0.
static const uint8_t reset_request[BOT_SETUP_SIZE] = {0x21, 0xff, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00};
static const uint8_t max_lun_request[BOT_SETUP_SIZE] = {0xa1, 0xfe, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00};

TEST(bot_3_1_reset_and_3_2_get_max_lun) {
    CHECK_EQ(bot_request(reset_request), BotRequestReset);
    CHECK_EQ(bot_request(max_lun_request), BotRequestMaxLun);
    CHECK_EQ(BOT_MAX_LUN, 0);
}

// USB 2.0 9.2.7: a request whose fields don't fit is a request error, and the
// device stalls it. Each row changes one byte of a class request. No change of
// one byte turns one request into the other: they differ in three bytes.
TEST(bot_3_class_request_with_a_wrong_field_stalls) {
    static const struct {
        const char* name;
        const uint8_t* setup;
    } requests[] = {{"reset", reset_request}, {"Get Max LUN", max_lun_request}};
    static const char* const fields[BOT_SETUP_SIZE] = {
        "bmRequestType", "bRequest", "wValue low", "wValue high",
        "wIndex low", "wIndex high", "wLength low", "wLength high"};
    static const uint8_t flips[] = {0x01, 0x02, 0x04, 0x08, 0x10, 0x20, 0x40, 0x80, 0xff};
    static char name[64];
    for(size_t r = 0; r < 2; r++) {
        for(size_t at = 0; at < BOT_SETUP_SIZE; at++) {
            for(size_t f = 0; f < sizeof flips; f++) {
                snprintf(name, sizeof name, "%s, %s ^ %02Xh", requests[r].name, fields[at], flips[f]);
                test_row(name);
                uint8_t setup[BOT_SETUP_SIZE];
                memcpy(setup, requests[r].setup, BOT_SETUP_SIZE);
                setup[at] ^= flips[f];
                CHECK_EQ(bot_request(setup), BotRequestStall);
            }
        }
    }
}

// The transport, BOT 5.3 and 6, through the USB recorder.

// A command layer that follows a script: its plan, then its steps in order.
// Before each Send that doesn't follow a Read, it fills the buffer with the
// next bytes of its data stream, script_byte. After each Receive it keeps what
// came. It records every call.
typedef struct {
    BotPlan plan;
    BotStep steps[16];
    size_t step_count, at;
    uint8_t* buffer;
    uint32_t streamed;
    BotStepKind last;
    uint8_t received[RECORDER_BYTES];
    size_t received_size;
    unsigned plans, starts, nexts, phase_errors, faults, resets;
    BotCard cards[16];
    uint8_t cb[BOT_CB_SIZE];
    uint8_t cb_length;
} Script;

static Script script;
static Recorder rec;

static void script_phase_error(void* context, const uint8_t* cb, uint8_t length) {
    Script* s = context;
    s->phase_errors++;
    CHECK_EQ(length, s->cb_length);
    CHECK_BYTES(cb, s->cb, length);
}

static void script_fault(void* context) {
    Script* s = context;
    s->faults++;
}

static void script_reset(void* context) {
    Script* s = context;
    s->resets++;
}

static uint8_t script_byte(uint32_t at) {
    return (uint8_t)(at * 5 + 0x31);
}

static BotPlan script_plan(void* context, const uint8_t* cb, uint8_t length) {
    Script* s = context;
    s->plans++;
    memcpy(s->cb, cb, length);
    s->cb_length = length;
    return s->plan;
}

static BotStep script_step(Script* s) {
    if(s->at == s->step_count) return (BotStep){.kind = BotStepDone, .status = BotStatusPassed};
    BotStep step = s->steps[s->at++];
    if(step.kind == BotStepSend && s->last != BotStepRead) {
        for(uint32_t i = 0; i < step.size; i++) s->buffer[i] = script_byte(s->streamed++);
    }
    s->last = step.kind;
    return step;
}

static BotStep script_start(void* context, const uint8_t* cb, uint8_t length) {
    Script* s = context;
    s->starts++;
    CHECK_EQ(length, s->cb_length);
    CHECK_BYTES(cb, s->cb, length);
    s->last = BotStepDone;
    return script_step(s);
}

static BotStep script_next(void* context, BotCard card) {
    Script* s = context;
    s->cards[s->nexts++ % 16] = card;
    if(s->last == BotStepReceive) {
        uint32_t size = s->steps[s->at - 1].size;
        memcpy(s->received + s->received_size, s->buffer, size);
        s->received_size += size;
    }
    return script_step(s);
}

// BOT 5.3.1 and 6.2.1: once configured, the transport waits for a CBW, one
// Bulk-Out packet of up to 64 bytes. Before that, and after a bus reset, it
// waits for the configuration and asks for nothing.
TEST(bot_5_3_1_configured_waits_for_a_cbw) {
    memset(&script, 0, sizeof script);
    recorder_init(&rec, (BotCommands){&script, script_plan, script_start, script_next, script_phase_error, script_fault, script_reset});
    recorder_event(&rec, (BotEvent){.kind = BotEventSent});
    recorder_event(&rec, (BotEvent){.kind = BotEventReceived, .size = 31});
    CHECK_EQ(rec.actions, 0);
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    CHECK_EQ(rec.actions, 1);
    CHECK(rec.receiving);
    CHECK(rec.receive != NULL);
    CHECK_EQ(rec.receive_size, 64);
    recorder_event(&rec, (BotEvent){.kind = BotEventBusReset});
    CHECK_EQ(rec.actions, 1);
    CHECK(!rec.receiving);
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    CHECK_EQ(rec.actions, 2);
    CHECK(rec.receiving);
    CHECK_EQ(script.plans, 0);
}

// begin sets up the recorder and a script with a plan and steps, and gives
// the transport its configuration.
static void begin(BotPlan plan, const BotStep* steps, size_t count) {
    memset(&script, 0, sizeof script);
    script.plan = plan;
    if(count) memcpy(script.steps, steps, count * sizeof *steps);
    script.step_count = count;
    recorder_init(&rec, (BotCommands){&script, script_plan, script_start, script_next, script_phase_error, script_fault, script_reset});
    script.buffer = rec.buffer;
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
}

// put_cbw writes a CBW for LUN 0 with a 10-byte command block, as BOT 5.1
// lays it out.
static void put_cbw(uint8_t bytes[BOT_CBW_SIZE], uint32_t tag, uint32_t length, uint8_t flags) {
    static const uint8_t head[] = {USBC};
    memset(bytes, 0, BOT_CBW_SIZE);
    memcpy(bytes, head, 4);
    for(int i = 0; i < 4; i++) {
        bytes[4 + i] = (uint8_t)(tag >> (8 * i));
        bytes[8 + i] = (uint8_t)(length >> (8 * i));
    }
    bytes[12] = flags;
    bytes[14] = 10;
    bytes[15] = 0x28; // any operation code: the script ignores it
    bytes[19] = (uint8_t)tag;
}

// stalled checks that both endpoints are halted, and that no command ran.
static void check_stalled(void) {
    CHECK(rec.stalled_in);
    CHECK(rec.stalled_out);
    CHECK(!rec.receiving);
    CHECK_EQ(script.plans, 0);
    CHECK_EQ(rec.in_count, 0);
}

// BOT 6.6.1, and 6.4 for a CBW that is valid but not meaningful (the plan's
// choice): both bulk endpoints stall.
TEST(bot_6_6_1_cbw_not_valid_or_not_meaningful_stalls_both_endpoints) {
    static const struct {
        const char* name;
        size_t size; // of the packet
        size_t at; // a byte to change, or 0
        uint8_t value;
    } rows[] = {
        {"30 bytes", 30, 0, 0},
        {"32 bytes", 32, 0, 0},
        {"64 bytes", 64, 0, 0},
        {"1 byte", 1, 0, 0},
        {"a wrong signature", 31, 3, 0x42},
        {"LUN 1", 31, 13, 0x01},
        {"a CB length of 0", 31, 14, 0x00},
        {"a CB length of 17", 31, 14, 17},
        {"a reserved bit in the flags", 31, 12, 0x81},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        begin((BotPlan){0}, NULL, 0);
        uint8_t bytes[64] = {0};
        put_cbw(bytes, 7, 512, 0x80);
        if(rows[i].at) bytes[rows[i].at] = rows[i].value;
        recorder_host_out(&rec, bytes, rows[i].size);
        CHECK_EQ(rec.stalls_in, 1);
        CHECK_EQ(rec.stalls_out, 1);
        check_stalled();
        CHECK_EQ(script.faults, 0); // the host's mistake, not an internal error
    }
}

// BOT 5.3.4 and 6.6.1: the stalls last until the reset recovery: a Bulk-Only
// Mass Storage Reset, then Clear Feature HALT on Bulk-In and on Bulk-Out. A
// Clear Feature HALT before the reset doesn't end them: the transport halts
// the endpoint again. The reset itself leaves the stalls as they are (3.1).
TEST(bot_5_3_4_stalls_last_until_reset_recovery) {
    static const struct {
        const char* name;
        BotEventKind first, second;
    } rows[] = {
        {"Bulk-In first, as 5.3.4 orders", BotEventClearHaltIn, BotEventClearHaltOut},
        {"Bulk-Out first", BotEventClearHaltOut, BotEventClearHaltIn},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        begin((BotPlan){0}, NULL, 0);
        uint8_t bad[30] = {0};
        recorder_host_out(&rec, bad, sizeof bad);
        check_stalled();
        unsigned actions = rec.actions;
        recorder_event(&rec, (BotEvent){.kind = BotEventReceived, .size = 31});
        recorder_event(&rec, (BotEvent){.kind = BotEventSent});
        CHECK_EQ(rec.actions, actions);
        recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltIn});
        recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltOut});
        CHECK_EQ(rec.stalls_in, 2);
        CHECK_EQ(rec.stalls_out, 2);
        check_stalled();
        actions = rec.actions;
        recorder_event(&rec, (BotEvent){.kind = BotEventReset});
        CHECK_EQ(rec.actions, actions);
        check_stalled();
        recorder_event(&rec, (BotEvent){.kind = rows[i].first});
        CHECK_EQ(rec.actions, actions);
        CHECK(!rec.receiving);
        recorder_event(&rec, (BotEvent){.kind = rows[i].second});
        CHECK(!rec.stalled_in);
        CHECK(!rec.stalled_out);
        CHECK_EQ(rec.stalls_in, 2);
        CHECK_EQ(rec.stalls_out, 2);
        CHECK(rec.receiving);
        CHECK_EQ(rec.receive_size, 64);
    }
}

// send_cbw has the host send a CBW.
static void send_cbw(uint32_t tag, uint32_t length, uint8_t flags) {
    uint8_t bytes[BOT_CBW_SIZE];
    put_cbw(bytes, tag, length, flags);
    recorder_host_out(&rec, bytes, BOT_CBW_SIZE);
}

// check_csw checks the CSW at the end of what the host got (BOT 5.2).
static void check_csw(uint32_t tag, uint32_t residue, BotStatus status) {
    uint8_t want[BOT_CSW_SIZE] = {0x55, 0x53, 0x42, 0x53};
    for(int i = 0; i < 4; i++) {
        want[4 + i] = (uint8_t)(tag >> (8 * i));
        want[8 + i] = (uint8_t)(residue >> (8 * i));
    }
    want[12] = (uint8_t)status;
    if(!CHECK(rec.in_count > 0 && rec.in_packets[rec.in_count - 1] == BOT_CSW_SIZE)) return;
    CHECK_BYTES(rec.in + rec.in_size - BOT_CSW_SIZE, want, BOT_CSW_SIZE);
}

// BOT 6.7.1 case 1, Hn = Dn: the command runs, then its CSW goes out as one
// short packet of 13 bytes (5.3.3) with the CBW's tag, a residue of 0 and the
// command's status (6.6.4 for a failure). Then the transport reads the next
// CBW.
TEST(bot_6_7_1_case_1_runs_the_command_then_sends_its_csw) {
    static const BotStatus statuses[] = {BotStatusPassed, BotStatusFailed};
    for(size_t i = 0; i < 2; i++) {
        test_row(i ? "failed" : "passed");
        BotStep done = {.kind = BotStepDone, .status = statuses[i]};
        begin((BotPlan){BotDataNone, 0}, &done, 1);
        send_cbw(0x12345678, 0, 0x00);
        CHECK_EQ(script.plans, 1);
        CHECK_EQ(script.starts, 1);
        CHECK_EQ(script.cb_length, 10);
        CHECK_EQ(script.cb[0], 0x28);
        CHECK_EQ(rec.in_count, 1);
        check_csw(0x12345678, 0, statuses[i]);
        CHECK_EQ(rec.finished, 1);
        CHECK(rec.receiving);
        CHECK_EQ(rec.receive_size, 64);
    }
}

// BOT 6.2.1: a CBW is valid only after the CSW went out. Until then the
// transport reads no Bulk-Out packet, so a CBW that the host sends early waits.
TEST(bot_6_2_1_the_next_cbw_only_after_the_csw_went_out) {
    BotStep done = {.kind = BotStepDone, .status = BotStatusPassed};
    begin((BotPlan){BotDataNone, 0}, &done, 1);
    rec.hold_in = true;
    send_cbw(1, 0, 0x00);
    CHECK(rec.armed != NULL);
    CHECK_EQ(rec.armed_size, BOT_CSW_SIZE);
    CHECK(!rec.receiving);
    send_cbw(2, 0, 0x00);
    CHECK_EQ(script.plans, 1);
    CHECK_EQ(rec.finished, 0);
    rec.hold_in = false;
    recorder_release_in(&rec);
    CHECK_EQ(rec.finished, 2);
    CHECK_EQ(script.plans, 2);
    CHECK_EQ(rec.in_count, 2);
    check_csw(2, 0, BotStatusPassed);
}

// The host's Data-Out bytes in the tests.
static uint8_t host_byte(uint32_t at) {
    return (uint8_t)(at * 3 + 0x11);
}

#define SEND(n)    {.kind = BotStepSend, .size = (n)}
#define RECEIVE(n) {.kind = BotStepReceive, .size = (n)}
#define DONE(s, n) {.kind = BotStepDone, .status = (s), .processed = (n)}
#define DN         {BotDataNone, 0}
#define DI(n)      {BotDataIn, (n)}
#define DO(n)      {BotDataOut, (n)}
#define HN         0x00, 0
#define HI(n)      0x80, (n)
#define HO(n)      0x00, (n)
#define PASSED     BotStatusPassed
#define FAILED     BotStatusFailed
#define PHASE      BotStatusPhaseError

// A row of the thirteen cases: the host's flags and length in the CBW, the
// command layer's plan and steps, then what the host must see.
typedef struct {
    const char* name;
    uint8_t flags;
    uint32_t length;
    BotPlan plan;
    BotStep steps[4];
    size_t step_count;
    BotStatus status;
    uint32_t residue;
    uint32_t data; // Data-In: the command's bytes before the zeros
    uint32_t taken; // Data-Out: the bytes the command took
    bool runs; // whether the command runs at all
} Case;

// BOT 6.7, with the choices of the plan's table (Technical Approach): Data-In
// padded with zeros and Data-Out dropped up to the host's length, no stall,
// and a phase error that never runs the command. A residue is the host's
// length minus the bytes processed (5.2), none for a phase error.
static const Case cases[] = {
    {"case 1, Hn = Dn", HN, DN, {DONE(PASSED, 0)}, 1, PASSED, 0, 0, 0, true},
    {"case 1, failed", HN, DN, {DONE(FAILED, 0)}, 1, FAILED, 0, 0, 0, true},
    {"case 2, Hn < Di", HN, DI(36), {SEND(36)}, 1, PHASE, 0, 0, 0, false},
    {"case 3, Hn < Do", HN, DO(512), {RECEIVE(512)}, 1, PHASE, 0, 0, 0, false},
    {"case 4, Hi > Dn, a READ refused before its data", HI(200), DN, {DONE(FAILED, 0)}, 1, FAILED, 200, 0, 0, true},
    {"case 4, one whole packet", HI(64), DN, {DONE(PASSED, 0)}, 1, PASSED, 64, 0, 0, true},
    {"case 5, Hi > Di", HI(200), DI(36), {SEND(36), DONE(PASSED, 36)}, 2, PASSED, 164, 36, 0, true},
    {"case 5, a READ that fails part way", HI(1024), DI(1024), {SEND(512), DONE(FAILED, 512)}, 2, FAILED, 512, 512, 0, true},
    {"case 6, Hi = Di, one short packet", HI(36), DI(36), {SEND(36), DONE(PASSED, 36)}, 2, PASSED, 0, 36, 0, true},
    {"case 6, two Sends", HI(1024), DI(1024), {SEND(512), SEND(512), DONE(PASSED, 1024)}, 3, PASSED, 0, 1024, 0, true},
    {"case 6, a whole packet and a short one", HI(100), DI(100), {SEND(100), DONE(PASSED, 100)}, 2, PASSED, 0, 100, 0, true},
    {"case 7, Hi < Di", HI(200), DI(512), {SEND(512)}, 1, PHASE, 200, 0, 0, false},
    {"case 8, Hi <> Do", HI(200), DO(512), {RECEIVE(512)}, 1, PHASE, 200, 0, 0, false},
    {"case 9, Ho > Dn, a WRITE refused before its data", HO(512), DN, {DONE(FAILED, 0)}, 1, FAILED, 512, 0, 0, true},
    {"case 9, a short last packet", HO(100), DN, {DONE(PASSED, 0)}, 1, PASSED, 100, 0, 0, true},
    {"case 10, Ho <> Di", HO(512), DI(36), {SEND(36)}, 1, PHASE, 512, 0, 0, false},
    {"case 11, Ho > Do", HO(1024), DO(512), {RECEIVE(512), DONE(PASSED, 512)}, 2, PASSED, 512, 0, 512, true},
    {"case 11, a WRITE that fails part way", HO(1024), DO(1024), {RECEIVE(512), DONE(FAILED, 0)}, 2, FAILED, 1024, 0, 512, true},
    {"case 12, Ho = Do", HO(1024), DO(1024), {RECEIVE(1024), DONE(PASSED, 1024)}, 2, PASSED, 0, 0, 1024, true},
    {"case 12, two Receives", HO(1024), DO(1024), {RECEIVE(512), RECEIVE(512), DONE(PASSED, 1024)}, 3, PASSED, 0, 0, 1024, true},
    {"case 13, Ho < Do", HO(512), DO(1024), {RECEIVE(1024)}, 1, PHASE, 512, 0, 0, false},
    {"case 1, a plan of 0 bytes in is Dn", HN, DI(0), {DONE(PASSED, 0)}, 1, PASSED, 0, 0, 0, true},
    {"case 4, a plan of 0 bytes out is Dn", HI(64), DO(0), {DONE(PASSED, 0)}, 1, PASSED, 64, 0, 0, true},
};

// run_case has the host send the row's CBW and Data-Out, and checks what it
// got: the data in packets of 64 bytes and a short last one (USB 2.0 5.8.3),
// the CSW, no stall, and every Data-Out packet read.
static void run_case(const Case* row) {
    begin(row->plan, row->steps, row->step_count);
    // Bytes that a Send doesn't fill hold old data, as after a card read:
    // padding and fill bytes must be zeros all the same (the plan's table).
    memset(rec.buffer, 0xa5, sizeof rec.buffer);
    static uint8_t data[2048];
    for(uint32_t i = 0; i < sizeof data; i++) data[i] = host_byte(i);
    send_cbw(0x0a0b0c0d, row->length, row->flags);
    if(!(row->flags & 0x80)) recorder_host_out(&rec, data, row->length);
    CHECK_EQ(rec.stalls_in + rec.stalls_out, 0);
    CHECK_EQ(script.starts, row->runs);
    CHECK_EQ(script.phase_errors, !row->runs); // a command that doesn't run is a phase error
    uint32_t in = row->flags & 0x80 ? row->length : 0;
    CHECK_EQ(rec.in_size, in + BOT_CSW_SIZE);
    uint32_t wrong = 0;
    for(uint32_t i = 0; i < in && i < rec.in_size; i++) {
        wrong += rec.in[i] != (i < row->data ? script_byte(i) : 0);
    }
    CHECK_EQ(wrong, 0);
    size_t packets = (in + 63) / 64;
    CHECK_EQ(rec.in_count, packets + 1);
    for(size_t p = 0; p < packets && p < rec.in_count; p++) {
        CHECK_EQ(rec.in_packets[p], p + 1 < packets ? 64 : in - 64 * p);
    }
    check_csw(0x0a0b0c0d, row->residue, row->status);
    CHECK_EQ(script.received_size, row->taken);
    CHECK_BYTES(script.received, data, row->taken);
    CHECK_EQ(rec.out_taken, rec.out_queued);
    CHECK_EQ(rec.finished, 1);
    CHECK(rec.receiving);
    CHECK_EQ(rec.overruns, 0);
}

TEST(bot_6_7_the_thirteen_cases) {
    for(size_t i = 0; i < sizeof cases / sizeof cases[0]; i++) {
        test_row(cases[i].name);
        run_case(&cases[i]);
    }
}

// BOT 5.2: the residue of a phase error is the host's length: nothing of
// the command was processed, whatever the command before it moved, and
// dCSWDataResidue never exceeds dCBWDataTransferLength.
TEST(bot_5_2_a_phase_error_counts_nothing_of_the_command_before) {
    static const BotStep reading[] = {SEND(512), DONE(PASSED, 512)};
    begin((BotPlan)DI(512), reading, 2);
    send_cbw(1, 512, 0x80);
    check_csw(1, 0, PASSED);
    script.at = 0;
    send_cbw(2, 200, 0x80); // case 7, Hi < Di
    check_csw(2, 200, PHASE);
}

#define READ(at, n)  {.kind = BotStepRead, .lba = (at), .count = (n)}
#define WRITE(at, n) {.kind = BotStepWrite, .lba = (at), .count = (n)}

// The plan's command ids: each card call carries the id of its command, and
// its end comes back to the command layer with the card's answer. A read fills
// the buffer that the next Send sends; a write takes what a Receive brought.
TEST(bot_card_calls_carry_their_command_id) {
    static const BotStep reading[] = {READ(5, 2), SEND(1024), DONE(PASSED, 1024)};
    begin((BotPlan)DI(1024), reading, 3);
    send_cbw(1, 1024, 0x80);
    CHECK_EQ(rec.call_count, 1);
    CHECK_EQ(rec.calls[0].kind, BotActionRead);
    CHECK_EQ(rec.calls[0].lba, 5);
    CHECK_EQ(rec.calls[0].count, 2);
    uint32_t wrong = 0;
    for(uint32_t i = 0; i < 1024; i++) wrong += rec.in[i] != recorder_block_byte(5 + i / 512, i % 512);
    CHECK_EQ(wrong, 0);
    check_csw(1, 0, PASSED);
    CHECK_EQ(script.cards[0], BotCardOk);

    static const BotStep writing[] = {RECEIVE(512), WRITE(9, 1), DONE(FAILED, 0)};
    uint8_t data[512];
    for(uint32_t i = 0; i < 512; i++) data[i] = host_byte(i);
    script.plan = (BotPlan)DO(512);
    memcpy(script.steps, writing, sizeof writing);
    script.at = 0;
    script.step_count = 3;
    rec.card = BotCardRemoved;
    send_cbw(2, 512, 0x00);
    recorder_host_out(&rec, data, sizeof data);
    CHECK_EQ(rec.call_count, 2);
    CHECK_EQ(rec.calls[1].kind, BotActionWrite);
    CHECK_EQ(rec.calls[1].lba, 9);
    CHECK_EQ(rec.calls[1].count, 1);
    CHECK(rec.calls[1].id != rec.calls[0].id);
    CHECK_EQ(rec.written_size, 512);
    CHECK_BYTES(rec.written, data, 512);
    if(CHECK(script.nexts > 0)) CHECK_EQ(script.cards[(script.nexts - 1) % 16], BotCardRemoved);
    check_csw(2, 512, FAILED);
}

// BOT 3.1 and 5.3.4, a bus reset and a new configuration in the middle of a
// command: the transport drops the command. None of its data reaches the
// host, a late card result is dropped, no further card call is made, and the
// next CBW is served as usual.
TEST(bot_3_1_a_reset_ends_the_command_under_way) {
    static const BotStep reading[] = {SEND(512), SEND(512), DONE(PASSED, 1024)};
    static const BotStep writing[] = {RECEIVE(512), WRITE(1, 1), DONE(PASSED, 512)};
    static const BotStep card_read[] = {READ(0, 1), SEND(512), DONE(PASSED, 512)};
    static const BotStep none[] = {DONE(PASSED, 0), DONE(PASSED, 0), DONE(PASSED, 0)};
    static const struct {
        const char* name;
        BotPlan plan;
        const BotStep* steps;
        uint8_t flags;
        uint32_t length;
        bool data_out, hold_in, hold_card;
        BotEventKind reset;
    } rows[] = {
        {"Bulk-Only reset during Data-In", DI(1024), reading, HI(1024), false, true, false, BotEventReset},
        {"Bulk-Only reset during Data-Out", DO(512), writing, HO(512), false, false, false, BotEventReset},
        {"Bulk-Only reset while a card write is under way", DO(512), writing, HO(512), true, false, true, BotEventReset},
        {"Bulk-Only reset while the CSW waits", DN, none, HN, false, true, false, BotEventReset},
        {"bus reset during a card read", DI(512), card_read, HI(512), false, false, true, BotEventBusReset},
        {"new configuration during Data-In", DI(1024), reading, HI(1024), false, true, false, BotEventConfigured},
        {"new configuration during a card read", DI(512), card_read, HI(512), false, false, true, BotEventConfigured},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        begin(rows[i].plan, rows[i].steps, 3);
        rec.hold_in = rows[i].hold_in;
        rec.hold_card = rows[i].hold_card;
        send_cbw(1, rows[i].length, rows[i].flags);
        if(rows[i].data_out) {
            uint8_t data[512] = {0};
            recorder_host_out(&rec, data, sizeof data);
        }
        size_t calls = rec.call_count;
        unsigned nexts = script.nexts;
        recorder_event(&rec, (BotEvent){.kind = rows[i].reset});
        if(rows[i].reset == BotEventBusReset) {
            CHECK(!rec.receiving);
            recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
        }
        CHECK(rec.receiving);
        rec.hold_in = rec.hold_card = false;
        recorder_release_in(&rec);
        recorder_release_card(&rec);
        CHECK_EQ(rec.in_count, 0);
        CHECK_EQ(rec.call_count, calls);
        CHECK_EQ(script.nexts, nexts);
        CHECK_EQ(rec.finished, 0);
        script.plan = (BotPlan)DN;
        script.at = script.step_count;
        send_cbw(2, 0, 0x00);
        CHECK_EQ(rec.in_count, 1);
        check_csw(2, 0, PASSED);
        CHECK_EQ(rec.finished, 1);
    }
}

// expect_internal_error checks that both endpoints stalled, that no CSW
// went out, and that the command layer heard of it, once: the plan reports
// the medium gone after an internal error.
static void expect_internal_error(void) {
    CHECK_EQ(rec.stalls_in, 1);
    CHECK_EQ(rec.stalls_out, 1);
    CHECK(rec.stalled_in && rec.stalled_out);
    CHECK_EQ(rec.finished, 0);
    CHECK_EQ(script.faults, 1);
}

// recover runs the reset recovery (5.3.4) and checks that a CBW is read.
static void recover(void) {
    recorder_event(&rec, (BotEvent){.kind = BotEventReset});
    recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltIn});
    recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltOut});
    CHECK(rec.receiving);
}

// BOT 5.3.4 and 6.6.1: each stall needs its own reset recovery. After a
// recovery that ended, a second CBW that isn't valid stalls again, and a
// Clear Feature HALT before its own reset still doesn't end it.
TEST(bot_5_3_4_each_stall_needs_its_own_reset) {
    begin((BotPlan){0}, NULL, 0);
    uint8_t bad[30] = {0};
    recorder_host_out(&rec, bad, sizeof bad);
    recover();
    recorder_host_out(&rec, bad, sizeof bad);
    check_stalled();
    recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltIn});
    recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltOut});
    CHECK_EQ(rec.stalls_in, 3);
    CHECK_EQ(rec.stalls_out, 3);
    check_stalled();
    recover();
    CHECK_EQ(rec.receive_size, 64);
}

// USB 2.0 9.4.5: a SetConfiguration clears the halt of every endpoint, so a
// new configuration ends a stall as the reset recovery would, and the
// transport reads the next CBW (5.3.1).
TEST(bot_a_new_configuration_ends_a_stall) {
    static const BotStep done[] = {DONE(PASSED, 0)};
    begin((BotPlan){0}, done, 1);
    uint8_t bad[30] = {0};
    recorder_host_out(&rec, bad, sizeof bad);
    check_stalled();
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    CHECK(rec.receiving);
    CHECK_EQ(rec.receive_size, 64);
    send_cbw(2, 0, 0x00);
    check_csw(2, 0, PASSED);
    CHECK_EQ(rec.stalls_in, 1);
}

// BOT 6.6.2: an internal error, such as a signal the glue lost, stalls both
// endpoints until the reset recovery, as the plan chooses.
TEST(bot_6_6_2_internal_error_stalls_until_reset_recovery) {
    static const BotStep reading[] = {SEND(512), DONE(PASSED, 512)};
    begin((BotPlan)DI(512), reading, 2);
    rec.hold_in = true;
    send_cbw(1, 512, 0x80);
    recorder_event(&rec, (BotEvent){.kind = BotEventInternalError});
    expect_internal_error();
    rec.hold_in = false;
    recorder_event(&rec, (BotEvent){.kind = BotEventSent});
    CHECK_EQ(script.nexts, 0);
    recover();
    script.plan = (BotPlan)DN;
    script.at = script.step_count;
    send_cbw(2, 0, 0x00);
    check_csw(2, 0, PASSED);
}

// The rules for the command layer's steps in bot.h. A step that breaks one is
// an internal error (6.6.2): the transport never sends or takes more than the
// plan and the host's length allow, or more than its buffer holds, reads the
// card only for Data-In, and writes it only with the host's data for exactly
// those blocks.
TEST(bot_6_6_2_a_step_that_breaks_the_rules_stalls) {
    static const struct {
        const char* name;
        BotPlan plan;
        uint8_t flags;
        uint32_t length;
        BotStep steps[3];
        size_t calls; // card calls before the step that breaks a rule
    } rows[] = {
        {"a Send in a Data-Out plan", DO(512), HO(512), {SEND(512)}, 0},
        {"a Send in a plan without data", DN, HI(512), {SEND(64)}, 0},
        {"a Send of 0 bytes", DI(512), HI(512), {SEND(0)}, 0},
        {"a Send past the plan", DI(512), HI(1024), {SEND(576)}, 0},
        {"a second Send past the plan", DI(512), HI(1024), {SEND(512), SEND(64)}, 0},
        {"a Send larger than the buffer", DI(8192), HI(8192), {SEND(4160)}, 0},
        {"a part of a packet before the plan's end", DI(1024), HI(1024), {SEND(100)}, 0},
        {"a Receive in a Data-In plan", DI(512), HI(512), {RECEIVE(512)}, 0},
        {"a Receive of 0 bytes", DO(512), HO(512), {RECEIVE(0)}, 0},
        {"a Receive past the plan", DO(512), HO(1024), {RECEIVE(576)}, 0},
        {"a Receive larger than the buffer", DO(8192), HO(8192), {RECEIVE(4160)}, 0},
        {"a Receive of part of a packet", DO(100), HO(100), {RECEIVE(100)}, 0},
        {"a Read of no block", DI(512), HI(512), {READ(0, 0)}, 0},
        {"a Read of more blocks than the buffer holds", DI(8192), HI(8192), {READ(0, 9)}, 0},
        {"a Write of no block", DO(512), HO(512), {WRITE(0, 0)}, 0},
        {"a Write of more blocks than the buffer holds", DO(8192), HO(8192), {WRITE(0, 9)}, 0},
        {"Done with a phase error", DN, HN, {DONE(PHASE, 0)}, 0},
        {"Done with a reserved status", DN, HN, {DONE((BotStatus)3, 0)}, 0},
        {"Done counting more than was sent", DI(512), HI(1024), {SEND(512), DONE(PASSED, 513)}, 0},
        {"Done counting bytes without data", DN, HN, {DONE(PASSED, 1)}, 0},
        {"a step of no known kind", DN, HN, {{.kind = (BotStepKind)7}}, 0},
        {"a Read in a Data-Out plan", DO(512), HO(512), {READ(0, 1)}, 0},
        {"a Read in a plan without data", DN, HN, {READ(0, 1)}, 0},
        {"a Write in a Data-In plan", DI(512), HI(512), {WRITE(0, 1)}, 0},
        {"a Write in a plan without data", DN, HN, {WRITE(0, 1)}, 0},
        {"a Write before any Receive", DO(512), HO(512), {WRITE(0, 1)}, 0},
        {"a Write of more blocks than the Receive brought", DO(1024), HO(1024), {RECEIVE(512), WRITE(0, 2)}, 0},
        {"a Write of fewer blocks than the Receive brought", DO(1024), HO(1024), {RECEIVE(1024), WRITE(0, 1)}, 0},
        {"a Write after a Receive of part of a block", DO(1024), HO(1024), {RECEIVE(576), WRITE(0, 1)}, 0},
        {"a second Write after one Receive", DO(1024), HO(1024), {RECEIVE(512), WRITE(0, 1), WRITE(1, 1)}, 1},
    };
    static uint8_t data[8192];
    for(uint32_t at = 0; at < sizeof data; at++) data[at] = host_byte(at);
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        begin(rows[i].plan, rows[i].steps, 3);
        send_cbw(1, rows[i].length, rows[i].flags);
        if(!(rows[i].flags & 0x80)) recorder_host_out(&rec, data, rows[i].length);
        expect_internal_error();
        CHECK(script.starts == 1);
        CHECK(rec.in_size <= 512);
        CHECK_EQ(rec.call_count, rows[i].calls);
    }
}

// The glue may only give a packet of the size asked for, or less. More is an
// internal error, whatever the stage that reads.
TEST(bot_6_6_2_a_packet_larger_than_asked_stalls) {
    static const BotStep writing[] = {RECEIVE(512), DONE(PASSED, 512)};
    static const BotStep none[] = {DONE(PASSED, 0), DONE(PASSED, 0)};
    static const struct {
        const char* name;
        BotPlan plan;
        const BotStep* steps;
        uint32_t length;
        uint32_t first, size; // bytes the host sends first, then the packet
    } rows[] = {
        {"a CBW", DN, none, 0, 0, 65},
        {"Data-Out", DO(512), writing, 512, 0, 65},
        {"Data-Out dropped", DN, none, 512, 0, 65},
        {"Data-Out dropped, a byte past its short last packet", DN, none, 100, 64, 37},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        begin(rows[i].plan, rows[i].steps, 2);
        if(rows[i].length) send_cbw(1, rows[i].length, 0x00);
        uint8_t data[64] = {0};
        recorder_host_out(&rec, data, rows[i].first);
        CHECK_EQ(rec.stalls_in + rec.stalls_out, 0);
        recorder_event(&rec, (BotEvent){.kind = BotEventReceived, .size = rows[i].size});
        expect_internal_error();
    }
}

// The plan's command ids: a card result that comes after a reset, while the
// next command's own card call is under way, is dropped by its id.
TEST(bot_a_late_card_result_never_answers_the_next_command) {
    static const BotStep reading[] = {READ(3, 1), SEND(512), DONE(PASSED, 512)};
    begin((BotPlan)DI(512), reading, 3);
    rec.hold_card = true;
    send_cbw(1, 512, 0x80);
    BotEvent late = rec.held;
    recorder_event(&rec, (BotEvent){.kind = BotEventReset});
    script.at = 0;
    send_cbw(2, 512, 0x80);
    CHECK_EQ(rec.call_count, 2);
    CHECK(rec.held.id != late.id);
    recorder_event(&rec, late);
    CHECK_EQ(script.nexts, 0);
    CHECK_EQ(rec.in_count, 0);
    rec.hold_card = false;
    recorder_release_card(&rec);
    CHECK_EQ(script.nexts, 2);
    check_csw(2, 0, PASSED);
}

// A bus reset in the middle of a card read, whose result comes before the
// new configuration: the command is over, so the result is dropped, no data
// reaches the host and nothing else happens (the plan's command ids, U2).
TEST(bot_a_card_result_between_a_bus_reset_and_the_configuration_is_dropped) {
    static const BotStep card_read[] = {READ(0, 1), SEND(512), DONE(PASSED, 512)};
    begin((BotPlan)DI(512), card_read, 3);
    rec.hold_card = true;
    send_cbw(1, 512, 0x80);
    CHECK_EQ(rec.call_count, 1);
    recorder_event(&rec, (BotEvent){.kind = BotEventBusReset});
    unsigned actions = rec.actions;
    rec.hold_card = false;
    recorder_release_card(&rec);
    CHECK_EQ(rec.actions, actions);
    CHECK_EQ(script.nexts, 0);
    CHECK_EQ(rec.in_count, 0);
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    CHECK(rec.receiving);
    script.plan = (BotPlan)DN;
    script.at = script.step_count;
    send_cbw(2, 0, 0x00);
    check_csw(2, 0, PASSED);
    CHECK_EQ(rec.call_count, 1);
}

// A bus reset and a new configuration reset the device: the transport tells
// the command layer, which ends what a reset ends there (the PREVENT state).
// A Bulk-Only Mass Storage Reset readies the device for the next CBW (BOT
// 3.1) and keeps the endpoints' state: the command layer hears nothing.
TEST(bot_a_bus_reset_or_a_new_configuration_resets_the_command_layer) {
    begin((BotPlan)DN, NULL, 0);
    CHECK_EQ(script.resets, 1); // the configuration in begin()
    recorder_event(&rec, (BotEvent){.kind = BotEventBusReset});
    CHECK_EQ(script.resets, 2);
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    CHECK_EQ(script.resets, 3);
    recorder_event(&rec, (BotEvent){.kind = BotEventReset});
    CHECK_EQ(script.resets, 3);
    send_cbw(1, 0, 0x00);
    check_csw(1, 0, PASSED);
    CHECK_EQ(script.resets, 3);
}

// BOT 6.2.1: a CBW is valid only after the CSW went out or after a reset, so
// Data-Out that looks like a CBW is still data: dropped where the command
// takes none (case 9), received where it takes it (case 12).
TEST(bot_6_2_1_data_out_that_looks_like_a_cbw_is_data) {
    static const BotStep writing[] = {RECEIVE(512), DONE(PASSED, 512)};
    static const BotStep none[] = {DONE(PASSED, 0)};
    static const struct {
        const char* name;
        BotPlan plan;
        const BotStep* steps;
        size_t step_count;
        uint32_t length, residue, taken;
    } rows[] = {
        {"dropped, case 9", DN, none, 1, 31, 31, 0},
        {"received, case 12", DO(512), writing, 2, 512, 0, 512},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        begin(rows[i].plan, rows[i].steps, rows[i].step_count);
        send_cbw(1, rows[i].length, 0x00);
        uint8_t data[512];
        for(uint32_t at = 0; at < sizeof data; at++) data[at] = host_byte(at);
        put_cbw(data, 2, 0, 0x00); // a CBW of tag 2, alone in its packet
        recorder_host_out(&rec, data, BOT_CBW_SIZE);
        recorder_host_out(&rec, data + BOT_CBW_SIZE, rows[i].length - BOT_CBW_SIZE);
        CHECK_EQ(script.plans, 1);
        CHECK_EQ(rec.in_count, 1);
        check_csw(1, rows[i].residue, PASSED);
        CHECK_EQ(script.received_size, rows[i].taken);
        CHECK_BYTES(script.received, data, rows[i].taken);
        CHECK_EQ(rec.out_taken, rec.out_queued);
        CHECK(rec.receiving);
    }
}

// Events that come where they mean nothing change nothing: no action.
TEST(bot_events_out_of_place_are_ignored) {
    static const BotStep reading[] = {SEND(512), DONE(PASSED, 512)};
    static const struct {
        const char* name;
        bool configure, hold_in;
        BotEvent event;
    } rows[] = {
        {"a reset before the configuration", false, false, {.kind = BotEventReset}},
        {"Clear Feature HALT on Bulk-In, no stall", true, false, {.kind = BotEventClearHaltIn}},
        {"Clear Feature HALT on Bulk-Out, no stall", true, false, {.kind = BotEventClearHaltOut}},
        {"a card result while waiting for a CBW", true, false, {.kind = BotEventCard, .id = 0}},
        {"a card result during Data-In", true, true, {.kind = BotEventCard, .id = 0}},
        {"a packet read during Data-In", true, true, {.kind = BotEventReceived, .size = 31}},
        {"an event of no known kind", true, true, {.kind = (BotEventKind)99}},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        memset(&script, 0, sizeof script);
        script.plan = (BotPlan)DI(512);
        memcpy(script.steps, reading, sizeof reading);
        script.step_count = 2;
        recorder_init(&rec, (BotCommands){&script, script_plan, script_start, script_next, script_phase_error, script_fault, script_reset});
        script.buffer = rec.buffer;
        if(rows[i].configure) recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
        rec.hold_in = rows[i].hold_in;
        if(rows[i].hold_in) send_cbw(1, 512, 0x80);
        BotEvent event = rows[i].event;
        event.id = rec.bot.id;
        unsigned actions = rec.actions;
        recorder_event(&rec, event);
        CHECK_EQ(rec.actions, actions);
        CHECK_EQ(script.nexts, 0);
    }
}

// A seeded random test (U2): random CBWs, plans, steps and card answers never
// crash the transport, never send more than the host asked for, and each
// command ends with a CSW that carries its tag, a status of 00h to 02h and a
// residue no larger than the host's length, or with both endpoints stalled.

static uint32_t seed;

static uint32_t random32(void) {
    seed = seed * 1664525u + 1013904223u;
    return seed >> 8;
}

// pick returns a random number below n.
static uint32_t pick(uint32_t n) {
    return random32() % n;
}

static BotStep random_step(void) {
    static const uint32_t sizes[] = {0, 1, 36, 64, 100, 512, 1024, 4096, 4160};
    BotStep step = {.kind = (BotStepKind)pick(6)};
    step.size = pick(4) ? sizes[pick(9)] : pick(5000);
    step.lba = random32();
    step.count = pick(10);
    step.status = (BotStatus)pick(4);
    step.processed = pick(3) ? 0 : pick(2048);
    return step;
}

TEST(bot_random_commands_end_with_a_csw_or_a_stall) {
    memset(&script, 0, sizeof script);
    recorder_init(&rec, (BotCommands){&script, script_plan, script_start, script_next, script_phase_error, script_fault, script_reset});
    script.buffer = rec.buffer;
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
    seed = 2026;
    static uint8_t data[4096];
    static char name[32];
    unsigned csws = 0, stalls = 0;
    for(unsigned n = 0; n < 3000; n++) {
        snprintf(name, sizeof name, "command %u", n);
        test_row(name);
        static const uint32_t lengths[] = {0, 1, 13, 31, 36, 64, 100, 512, 1024, 4096};
        uint32_t length = pick(3) ? lengths[pick(10)] : pick(4097);
        static const uint8_t flags[] = {0x00, 0x80, 0x40, 0xc0};
        uint8_t bytes[64];
        put_cbw(bytes, random32(), length, pick(8) ? flags[pick(4)] : (uint8_t)random32());
        if(!pick(8)) bytes[13] = (uint8_t)random32();
        bytes[14] = (uint8_t)(pick(8) ? 1 + pick(16) : random32());
        for(int i = 15; i < 31; i++) bytes[i] = (uint8_t)random32();
        if(!pick(16)) bytes[pick(4)] ^= (uint8_t)(1 + pick(255));
        uint32_t size = pick(16) ? BOT_CBW_SIZE : 1 + pick(64);
        script.plan = (BotPlan){(BotData)pick(3), pick(3) ? lengths[pick(10)] : pick(4097)};
        script.step_count = 1 + pick(5);
        for(size_t i = 0; i < script.step_count; i++) script.steps[i] = random_step();
        script.at = 0;
        script.received_size = 0;
        rec.card = (BotCard)pick(3);
        rec.in_size = rec.in_count = rec.call_count = rec.written_size = 0;
        rec.out_size = rec.out_at = rec.out_queued = rec.out_taken = 0;
        unsigned faults = script.faults;

        recorder_host_out(&rec, bytes, size);
        BotCbw cbw = {0};
        bool valid = bot_cbw_parse(&cbw, bytes, size) == BotCbwMeaningful;
        bool out = valid && cbw.data == BotDataOut;
        if(out && !rec.stalled_out) {
            for(uint32_t i = 0; i < length; i++) data[i] = host_byte(i);
            recorder_host_out(&rec, data, length);
        }
        if(rec.stalled_in || rec.stalled_out) {
            CHECK(rec.stalled_in && rec.stalled_out);
            // A CBW that isn't valid or meaningful stalls by itself; a valid
            // one only for an internal error (a step that breaks the rules),
            // which the command layer hears of (6.6.1, 6.6.2).
            CHECK_EQ(script.faults - faults, valid ? 1u : 0u);
            stalls++;
            recover();
            continue;
        }
        csws++;
        if(!CHECK(valid)) continue;
        uint32_t in = cbw.data == BotDataIn ? length : 0;
        CHECK_EQ(rec.in_size, in + BOT_CSW_SIZE);
        CHECK_EQ(rec.out_taken, rec.out_queued);
        for(size_t p = 0; p + 1 < rec.in_count; p++) CHECK(rec.in_packets[p] <= 64);
        if(!CHECK(rec.in_count > 0 && rec.in_packets[rec.in_count - 1] == BOT_CSW_SIZE)) continue;
        const uint8_t* csw = rec.in + rec.in_size - BOT_CSW_SIZE;
        CHECK_BYTES(csw + 4, bytes + 4, 4);
        CHECK(csw[12] <= BotStatusPhaseError);
        uint32_t residue = csw[8] | csw[9] << 8 | (uint32_t)csw[10] << 16 | (uint32_t)csw[11] << 24;
        CHECK(residue <= length);
        CHECK(rec.receiving);
        CHECK_EQ(rec.overruns, 0);
    }
    test_row(NULL);
    CHECK(csws > 300);
    CHECK(stalls > 300);
}

// USB 2.0 5.8.3: a short packet ends a transfer, so a host that sends one
// before its length is done breaks BOT 6.7. The transport still never reads
// past what the step has room for: here a short packet in the middle of a
// Receive of the whole buffer, then more bytes than the host announced.
TEST(bot_a_short_packet_never_makes_a_read_run_past_the_buffer) {
    static const BotStep writing[] = {RECEIVE(4096), DONE(PASSED, 4096)};
    begin((BotPlan)DO(4096), writing, 2);
    send_cbw(1, 4096, 0x00);
    static uint8_t data[4096 + 64];
    for(uint32_t i = 0; i < sizeof data; i++) data[i] = host_byte(i);
    recorder_host_out(&rec, data, 36);
    recorder_host_out(&rec, data + 36, 4096);
    CHECK_EQ(rec.overruns, 0);
    CHECK_EQ(script.received_size, 4096);
    CHECK_BYTES(script.received, data, 4096);
    check_csw(1, 0, PASSED);
}
