// The wrappers of Bulk-Only Transport 1.0, row by row from the specification:
// the CBW (sections 5.1 and 6.2) and the CSW (5.2). Expected bytes are written
// out as the specification lays them out, never computed.

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "../core/bot.h"
#include "check.h"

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
