// The SCSI commands (plan U3) through the Bulk-Only transport and the USB
// recorder, onto the memory card. Sources: SPC-4 and SBC-3, through Seagate's
// SCSI Commands Reference Manual (Rev. J), and the plan's command table.

#include <stdio.h>
#include <string.h>

#include "../core/scsi.h"
#include "check.h"
#include "mem_card.h"
#include "usb_recorder.h"

// The memory card, the double that the other tests stand on.
TEST(mem_card_reads_writes_fails_and_counts) {
    static MemCard card;
    mem_card_init(&card, 4);
    uint8_t buffer[2 * BOT_BLOCK_SIZE];
    CHECK_EQ(mem_card_call(&card, BotActionRead, 1, 2, buffer), BotCardOk);
    uint32_t differ = 0;
    for(uint32_t i = 0; i < sizeof buffer; i++) differ += buffer[i] != mem_card_byte(1 + i / 512, i % 512);
    CHECK_EQ(differ, 0);
    memset(buffer, 0xa5, sizeof buffer);
    CHECK_EQ(mem_card_call(&card, BotActionWrite, 2, 1, buffer), BotCardOk);
    CHECK_EQ(card.wrong, 1); // no write was expected
    CHECK_EQ(card.data[2 * 512], 0xa5);
    uint8_t expect[2 * BOT_BLOCK_SIZE];
    memcpy(expect, buffer, sizeof expect);
    card.expect = expect;
    card.expect_lba = 2;
    card.expect_count = 2;
    CHECK_EQ(mem_card_call(&card, BotActionWrite, 2, 2, buffer), BotCardOk);
    CHECK_EQ(card.wrong, 1);
    CHECK_EQ(mem_card_call(&card, BotActionWrite, 1, 1, buffer), BotCardOk);
    CHECK_EQ(card.wrong, 2); // outside the range
    buffer[600] = 0; // block 3's bytes aren't the host's any more
    CHECK_EQ(mem_card_call(&card, BotActionWrite, 2, 2, buffer), BotCardOk);
    CHECK_EQ(card.wrong, 3);
    memset(buffer, 0x5a, sizeof buffer);
    memset(expect, 0x5a, sizeof expect);
    card.fail_write[3] = true;
    CHECK_EQ(mem_card_call(&card, BotActionWrite, 2, 2, buffer), BotCardFailed);
    CHECK_EQ(card.data[2 * 512], 0x5a); // the block before the failing one
    CHECK_EQ(card.data[3 * 512], 0xa5);
    card.fail_read[0] = true;
    CHECK_EQ(mem_card_call(&card, BotActionRead, 0, 1, buffer), BotCardFailed);
    unsigned wrong = card.wrong;
    CHECK_EQ(mem_card_call(&card, BotActionRead, 3, 2, buffer), BotCardFailed);
    CHECK_EQ(card.wrong, wrong + 1); // past the end
    card.removed = true;
    CHECK_EQ(mem_card_call(&card, BotActionWrite, 1, 1, buffer), BotCardRemoved);
    CHECK_EQ(card.data[1 * 512], 0xa5);
    CHECK_EQ(card.reads, 3);
    CHECK_EQ(card.writes, 6);
}

static Scsi scsi;
static Recorder rec;
static MemCard card;
static uint32_t tag;

#define IN  0x80
#define OUT 0x00
// CDB(...) gives a command block and its length.
#define CDB(...) (const uint8_t[]){__VA_ARGS__}, (uint8_t)sizeof((const uint8_t[]){__VA_ARGS__})

// begin makes the SCSI layer on a configured transport, with a memory card of
// blocks blocks behind the card calls. The card isn't offered yet.
static void begin(uint32_t blocks) {
    mem_card_init(&card, blocks);
    scsi_init(&scsi, rec.buffer, RECORDER_BUFFER);
    recorder_init(&rec, scsi_commands(&scsi));
    rec.card_call = mem_card_call;
    rec.card_context = &card;
    recorder_event(&rec, (BotEvent){.kind = BotEventConfigured});
}

// run has the host send a command block with a data stage of length bytes,
// in or out as flags say, from out for Data-Out.
static RecorderReply
    run(const uint8_t* cb, uint8_t cb_length, uint8_t flags, uint32_t length, const uint8_t* out) {
    return recorder_command(&rec, ++tag, cb, cb_length, flags, length, out);
}

// The sense data that REQUEST SENSE gives, fixed format (SPC-4 4.5.3,
// Seagate, fixed format sense data): response code 70h, the sense key, 10 more bytes, and the
// additional sense code and qualifier.
static void check_sense(uint8_t key, uint8_t asc, uint8_t ascq) {
    RecorderReply reply = run(CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    if(!CHECK(reply.csw && reply.status == BotStatusPassed && reply.size == 18)) return;
    CHECK_EQ(reply.data[0] & 0x7f, 0x70);
    CHECK_EQ(reply.data[2], key);
    CHECK_EQ(reply.data[7], 10);
    CHECK_EQ(reply.data[12], asc);
    CHECK_EQ(reply.data[13], ascq);
}

// SPC-4 INQUIRY, the standard data (Seagate 3.6.2): a direct-access device,
// removable (RMB), VERSION 00h (no claim of conformance, see scsi.c), response
// data format 2, 31 more bytes, and the names of decision D3 padded with
// spaces.
static const uint8_t inquiry_data[36] = {
    0x00, 0x80, 0x00, 0x02, 0x1f, 0x00, 0x00, 0x00, 'F', 'l', 'i', 'p',
    'p',  'e',  'r',  ' ',  'S',  'D',  ' ',  'C',  'a', 'r', 'd', ' ',
    'R',  'e',  'a',  'd',  'e',  'r',  ' ',  ' ',  '0', '.', '1', ' '};

TEST(spc4_inquiry_gives_the_standard_data) {
    begin(64);
    RecorderReply reply = run(CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusPassed);
    CHECK_EQ(reply.residue, 0);
    CHECK_EQ(reply.size, 36);
    CHECK_BYTES(reply.data, inquiry_data, 36);
    check_sense(0, 0, 0);
}

// SPC-4: an operation code that the device doesn't know gets CHECK CONDITION
// (status 01h in the CSW, BOT 6.6.4), ILLEGAL REQUEST, INVALID COMMAND
// OPERATION CODE (20/00). REQUEST SENSE gives it once, then NO SENSE.
TEST(spc4_an_unknown_command_is_refused_and_its_sense_given_once) {
    begin(64);
    RecorderReply reply = run(CDB(0x23, 0, 0, 0, 0, 0, 0, 0, 252, 0), IN, 252, NULL);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 252);
    check_sense(0x05, 0x20, 0x00);
    check_sense(0, 0, 0);
}

// A table of commands and answers (the plan's command table). Each row sets
// the medium up, has the host send its command, and checks the CSW, the
// Data-In before the zeros that pad it, and what REQUEST SENSE then gives.

enum {
    None, // no card offered
    Offered, // offered read-write
    ReadOnly, // offered read-only
    Attention, // offered, removed and offered again: a unit attention waits
};

#define BLOCKS 1000 // the card's size in the table (last LBA 3E7h)

typedef struct {
    const char* name;
    int medium;
    uint8_t cb[BOT_CB_SIZE];
    uint8_t cb_length;
    uint8_t flags;
    uint32_t length;
    BotStatus status;
    uint32_t residue;
    const uint8_t* data; // the Data-In that matters, before the zero bytes
    uint32_t size;
    ScsiSense sense; // what REQUEST SENSE gives after the command
} Row;

#define CB6(...)  {__VA_ARGS__}, 6
#define CB10(...) {__VA_ARGS__}, 10
#define CB16(...) {__VA_ARGS__}, 16
#define PASSED    BotStatusPassed
#define FAILED    BotStatusFailed
#define PHASE     BotStatusPhaseError
#define NO_SENSE  {.key = 0x00, .asc = 0x00, .ascq = 0x00}
// SPC-4 annex D and the plan's table: sense key, ASC, ASCQ.
#define NOT_PRESENT    {.key = 0x02, .asc = 0x3a, .ascq = 0x00} // NOT READY, MEDIUM NOT PRESENT
#define CHANGED        {.key = 0x06, .asc = 0x28, .ascq = 0x00} // UNIT ATTENTION, NOT READY TO READY CHANGE
#define INVALID_OPCODE {.key = 0x05, .asc = 0x20, .ascq = 0x00} // ILLEGAL REQUEST
#define INVALID_FIELD  {.key = 0x05, .asc = 0x24, .ascq = 0x00} // ILLEGAL REQUEST, INVALID FIELD IN CDB

// prepare begins with a card of BLOCKS blocks and offers it as medium says.
static void prepare(int medium) {
    begin(BLOCKS);
    if(medium == None) return;
    scsi_offer(&scsi, BLOCKS, medium == ReadOnly);
    if(medium == Attention) {
        scsi_remove(&scsi);
        scsi_offer(&scsi, BLOCKS, false);
    }
}

static uint8_t zeros[16 * BOT_BLOCK_SIZE]; // the host's Data-Out in the table

static void run_row(const Row* row) {
    test_row(row->name);
    prepare(row->medium);
    RecorderReply reply = run(row->cb, row->cb_length, row->flags, row->length, zeros);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, row->status);
    CHECK_EQ(reply.residue, row->residue);
    CHECK_EQ(reply.size, row->flags & IN ? row->length : 0);
    if(row->size) CHECK_BYTES(reply.data, row->data, row->size);
    uint32_t padding = 0;
    for(uint32_t i = row->size; i < reply.size; i++) padding += reply.data[i] != 0;
    CHECK_EQ(padding, 0);
    CHECK_EQ(rec.overflows, 0);
    CHECK_EQ(rec.out_taken, rec.out_queued); // every Data-Out packet read
    CHECK_EQ(card.reads + card.writes, 0); // no row of the table reaches the card
    check_sense(row->sense.key, row->sense.asc, row->sense.ascq);
}

static void run_rows(const Row* rows, size_t count) {
    for(size_t i = 0; i < count; i++) run_row(&rows[i]);
}

// The unit attention's sense data, as REQUEST SENSE gives it.
static const uint8_t changed_sense[18] = {0x70, 0, 0x06, 0, 0, 0, 0, 10, 0, 0, 0, 0, 0x28, 0x00};
static const uint8_t no_sense[18] = {0x70, 0, 0x00, 0, 0, 0, 0, 10};

// SPC-4: TEST UNIT READY, unit attention, INQUIRY and REQUEST SENSE. A card
// that is back and offered again gives UNIT ATTENTION, NOT READY TO READY
// CHANGE, MEDIUM MAY HAVE CHANGED (28/00) once: INQUIRY neither reports nor
// clears it (Seagate 3.6.1), REQUEST SENSE reports and clears it.
static const Row medium_rows[] = {
    {"TEST UNIT READY without a card", None, CB6(0x00), 0x00, 0, FAILED, 0, NULL, 0, NOT_PRESENT},
    {"TEST UNIT READY with the card", Offered, CB6(0x00), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"TEST UNIT READY on a card offered again", Attention, CB6(0x00), 0x00, 0, FAILED, 0, NULL, 0, CHANGED},
    {"INQUIRY on a card offered again keeps the unit attention", Attention, CB6(0x12, 0, 0, 0, 36), IN, 36, PASSED, 0, inquiry_data, 36, CHANGED},
    {"REQUEST SENSE on a card offered again", Attention, CB6(0x03, 0, 0, 0, 18), IN, 18, PASSED, 0, changed_sense, 18, NO_SENSE},
    {"an unknown command on a card offered again", Attention, CB10(0x23, 0, 0, 0, 0, 0, 0, 0, 252), IN, 252, FAILED, 252, NULL, 0, CHANGED},
    {"INQUIRY without a card", None, CB6(0x12, 0, 0, 0, 36), IN, 36, PASSED, 0, inquiry_data, 36, NO_SENSE},
    {"INQUIRY with EVPD: no vital product data", Offered, CB6(0x12, 0x01, 0x00, 0, 255), IN, 255, FAILED, 255, NULL, 0, INVALID_FIELD},
    {"INQUIRY with EVPD for page 80h", Offered, CB6(0x12, 0x01, 0x80, 0, 255), IN, 255, FAILED, 255, NULL, 0, INVALID_FIELD},
    {"INQUIRY with a page code but no EVPD", Offered, CB6(0x12, 0x00, 0x80, 0, 255), IN, 255, FAILED, 255, NULL, 0, INVALID_FIELD},
    {"INQUIRY with CMDDT, obsolete", Offered, CB6(0x12, 0x02, 0x00, 0, 255), IN, 255, FAILED, 255, NULL, 0, INVALID_FIELD},
    {"INQUIRY cut short by its allocation length", Offered, CB6(0x12, 0, 0, 0, 5), IN, 5, PASSED, 0, inquiry_data, 5, NO_SENSE},
    {"INQUIRY's allocation length is bytes 3 and 4", Offered, CB6(0x12, 0, 0, 0x01, 0x00), IN, 256, PASSED, 220, inquiry_data, 36, NO_SENSE},
    {"INQUIRY with an allocation length of 0", Offered, CB6(0x12, 0, 0, 0, 0), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"REQUEST SENSE with nothing to report", Offered, CB6(0x03, 0, 0, 0, 252), IN, 252, PASSED, 234, no_sense, 18, NO_SENSE},
    {"REQUEST SENSE cut short", Offered, CB6(0x03, 0, 0, 0, 8), IN, 8, PASSED, 0, no_sense, 8, NO_SENSE},
    {"REQUEST SENSE with DESC: no descriptor format", Offered, CB6(0x03, 0x01, 0, 0, 18), IN, 18, FAILED, 18, NULL, 0, INVALID_FIELD},
};

TEST(spc4_medium_unit_attention_inquiry_and_request_sense) {
    run_rows(medium_rows, sizeof medium_rows / sizeof medium_rows[0]);
}

// SPC-4: the sense data belongs to the last command. One that passes clears
// it, and so does REQUEST SENSE with any allocation length (Seagate 3.37).
TEST(spc4_sense_data_is_the_last_commands_only) {
    prepare(None);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    CHECK_EQ(run(CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL).status, BotStatusPassed);
    check_sense(0, 0, 0);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    CHECK_EQ(run(CDB(0x03, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusPassed);
    check_sense(0, 0, 0);
}

// The medium comes and goes as the lend offers and removes it. A card of no
// blocks is no medium. Only an offer after the first brings the unit
// attention; a removal before it was reported takes it away.
TEST(scsi_the_medium_follows_offers_and_removals) {
    prepare(None);
    scsi_offer(&scsi, 0, false);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x02, 0x3a, 0x00);
    scsi_offer(&scsi, BLOCKS, false);
    scsi_remove(&scsi);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x02, 0x3a, 0x00);
    scsi_offer(&scsi, BLOCKS, false);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x06, 0x28, 0x00);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusPassed);
    // Removed again while its unit attention waits: no medium, not a change.
    scsi_remove(&scsi);
    scsi_offer(&scsi, BLOCKS, false);
    scsi_remove(&scsi);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x02, 0x3a, 0x00);
    scsi_offer(&scsi, BLOCKS, false);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x06, 0x28, 0x00);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusPassed);
}

// SBC-3 READ CAPACITY (10), and READ CAPACITY (16), the service action 10h of
// SERVICE ACTION IN (16) (Seagate 3.22, 3.23): the last block and the block
// length, big-endian. Without PMI the LBA field must be 0. Another service
// action gets INVALID FIELD IN CDB (the plan's table).
static const uint8_t capacity10[8] = {0x00, 0x00, 0x03, 0xe7, 0x00, 0x00, 0x02, 0x00};
static const uint8_t capacity16[32] = {0, 0, 0, 0, 0x00, 0x00, 0x03, 0xe7, 0x00, 0x00, 0x02, 0x00};

static const Row capacity_rows[] = {
    {"READ CAPACITY (10)", Offered, CB10(0x25), IN, 8, PASSED, 0, capacity10, 8, NO_SENSE},
    {"READ CAPACITY (10) without a card", None, CB10(0x25), IN, 8, FAILED, 8, NULL, 0, NOT_PRESENT},
    {"READ CAPACITY (10) on a card offered again", Attention, CB10(0x25), IN, 8, FAILED, 8, NULL, 0, CHANGED},
    {"READ CAPACITY (10) with an LBA but no PMI", Offered, CB10(0x25, 0, 0, 0, 0, 1), IN, 8, FAILED, 8, NULL, 0, INVALID_FIELD},
    {"READ CAPACITY (10) with an LBA in byte 2, no PMI", Offered, CB10(0x25, 0, 1), IN, 8, FAILED, 8, NULL, 0, INVALID_FIELD},
    {"READ CAPACITY (10) with PMI and an LBA", Offered, CB10(0x25, 0, 0, 0, 0, 5, 0, 0, 0x01), IN, 8, PASSED, 0, capacity10, 8, NO_SENSE},
    {"READ CAPACITY (16)", Offered, CB16(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32), IN, 32, PASSED, 0, capacity16, 32, NO_SENSE},
    {"READ CAPACITY (16) cut short", Offered, CB16(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 12), IN, 12, PASSED, 0, capacity16, 12, NO_SENSE},
    {"READ CAPACITY (16)'s allocation length is bytes 10 to 13", Offered, CB16(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x01, 0x00), IN, 256, PASSED, 224, capacity16, 32, NO_SENSE},
    {"READ CAPACITY (16) with an allocation length of 0", Offered, CB16(0x9e, 0x10), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"READ CAPACITY (16) without a card", None, CB16(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32), IN, 32, FAILED, 32, NULL, 0, NOT_PRESENT},
    {"READ CAPACITY (16) with an LBA but no PMI", Offered, CB16(0x9e, 0x10, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32), IN, 32, FAILED, 32, NULL, 0, INVALID_FIELD},
    {"READ CAPACITY (16) with an LBA in byte 9, no PMI", Offered, CB16(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 32), IN, 32, FAILED, 32, NULL, 0, INVALID_FIELD},
    {"READ CAPACITY (16) with PMI and an LBA", Offered, CB16(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 7, 0, 0, 0, 32, 0x01), IN, 32, PASSED, 0, capacity16, 32, NO_SENSE},
    {"SERVICE ACTION IN (16), another service action", Offered, CB16(0x9e, 0x11, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32), IN, 32, FAILED, 32, NULL, 0, INVALID_FIELD},
    {"SERVICE ACTION IN (16), another service action, no card", None, CB16(0x9e, 0x12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32), IN, 32, FAILED, 32, NULL, 0, INVALID_FIELD},
    {"SERVICE ACTION IN (16), the service action is 5 bits", Offered, CB16(0x9e, 0x30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32), IN, 32, PASSED, 0, capacity16, 32, NO_SENSE},
    {"SERVICE ACTION IN (16) on a card offered again", Attention, CB16(0x9e, 0x11), 0x00, 0, FAILED, 0, NULL, 0, CHANGED},
};

TEST(sbc3_read_capacity) {
    run_rows(capacity_rows, sizeof capacity_rows / sizeof capacity_rows[0]);
}

// Every byte of the last LBA in its place: a card of 04030202h blocks.
TEST(sbc3_read_capacity_is_big_endian) {
    prepare(None);
    scsi_offer(&scsi, 0x04030202, false);
    static const uint8_t want10[8] = {0x04, 0x03, 0x02, 0x01, 0x00, 0x00, 0x02, 0x00};
    RecorderReply reply = run(CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL);
    if(CHECK_EQ(reply.size, 8)) CHECK_BYTES(reply.data, want10, 8);
    static const uint8_t want16[12] = {0, 0, 0, 0, 0x04, 0x03, 0x02, 0x01, 0x00, 0x00, 0x02, 0x00};
    reply = run(CDB(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 32, 0, 0), IN, 32, NULL);
    if(CHECK_EQ(reply.size, 32)) CHECK_BYTES(reply.data, want16, 12);
}

// SPC-4 MODE SENSE (6) and (10) (Seagate 3.11, 3.12, 5.3.3): the mode
// parameter header without block descriptors or pages, for any page, with
// the write-protect bit (SBC-3) set in read-only mode. It never fails, not
// even without a card or with a unit attention waiting, which it leaves for
// the next command: macOS mounts read-only when MODE SENSE fails (plan,
// fact 16).
static const uint8_t mode6[4] = {0x03, 0x00, 0x00, 0x00};
static const uint8_t mode6_wp[4] = {0x03, 0x00, 0x80, 0x00};
static const uint8_t mode10[8] = {0x00, 0x06, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00};
static const uint8_t mode10_wp[8] = {0x00, 0x06, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00};

static const Row mode_rows[] = {
    {"MODE SENSE (6), all pages", Offered, CB6(0x1a, 0, 0x3f, 0, 192), IN, 192, PASSED, 188, mode6, 4, NO_SENSE},
    {"MODE SENSE (6), read-only: WP", ReadOnly, CB6(0x1a, 0, 0x3f, 0, 192), IN, 192, PASSED, 188, mode6_wp, 4, NO_SENSE},
    {"MODE SENSE (6) cut short", ReadOnly, CB6(0x1a, 0, 0x3f, 0, 3), IN, 3, PASSED, 0, mode6_wp, 3, NO_SENSE},
    {"MODE SENSE (6) of the caching page", Offered, CB6(0x1a, 0, 0x08, 0, 192), IN, 192, PASSED, 188, mode6, 4, NO_SENSE},
    {"MODE SENSE (6) of saved values", Offered, CB6(0x1a, 0, 0xff, 0, 192), IN, 192, PASSED, 188, mode6, 4, NO_SENSE},
    {"MODE SENSE (6) with DBD", Offered, CB6(0x1a, 0x08, 0x3f, 0, 192), IN, 192, PASSED, 188, mode6, 4, NO_SENSE},
    {"MODE SENSE (6) without a card", None, CB6(0x1a, 0, 0x3f, 0, 192), IN, 192, PASSED, 188, mode6, 4, NO_SENSE},
    {"MODE SENSE (6) on a card offered again", Attention, CB6(0x1a, 0, 0x3f, 0, 192), IN, 192, PASSED, 188, mode6, 4, CHANGED},
    {"MODE SENSE (10), all pages", Offered, CB10(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8), IN, 8, PASSED, 0, mode10, 8, NO_SENSE},
    {"MODE SENSE (10), read-only: WP", ReadOnly, CB10(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8), IN, 8, PASSED, 0, mode10_wp, 8, NO_SENSE},
    {"MODE SENSE (10)'s allocation length is bytes 7 and 8", ReadOnly, CB10(0x5a, 0, 0x3f, 0, 0, 0, 0, 0x01, 0x00), IN, 256, PASSED, 248, mode10_wp, 8, NO_SENSE},
    {"MODE SENSE (10) with LLBAA and DBD", Offered, CB10(0x5a, 0x18, 0x3f, 0, 0, 0, 0, 0, 8), IN, 8, PASSED, 0, mode10, 8, NO_SENSE},
    {"MODE SENSE (10) without a card", None, CB10(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8), IN, 8, PASSED, 0, mode10, 8, NO_SENSE},
    {"MODE SENSE (10) on a card offered again", Attention, CB10(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8), IN, 8, PASSED, 0, mode10, 8, CHANGED},
};

TEST(spc4_mode_sense_never_fails) {
    run_rows(mode_rows, sizeof mode_rows / sizeof mode_rows[0]);
}

// SBC-3 SYNCHRONIZE CACHE (10) (Seagate 3.51): GOOD whatever its fields say,
// as writes go straight to the card (the plan's table). VERIFY (10) (3.55):
// GOOD with BYTCHK 00b, whatever its other fields say. BYTCHK 01b and 11b ask
// to compare the Mac's data with the card and 10b is reserved: INVALID FIELD
// IN CDB, so the app never reports a comparison it didn't make (decided
// 2026-12-17). Its Data-Out is that of a command refused before its data, BOT
// 6.7 case 9: taken and dropped, residue the host's length. The card sees no
// call either way.
static const Row cache_and_verify_rows[] = {
    {"SYNCHRONIZE CACHE (10)", Offered, CB10(0x35), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"SYNCHRONIZE CACHE (10), whatever its fields", Offered, CB10(0x35, 0x06, 0xff, 0xff, 0xff, 0xff, 0x1f, 0xff, 0xff), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"SYNCHRONIZE CACHE (10) without a card", None, CB10(0x35), 0x00, 0, FAILED, 0, NULL, 0, NOT_PRESENT},
    {"SYNCHRONIZE CACHE (10) on a card offered again", Attention, CB10(0x35), 0x00, 0, FAILED, 0, NULL, 0, CHANGED},
    {"VERIFY (10), BYTCHK 00b", Offered, CB10(0x2f, 0, 0, 0, 0, 0, 0, 0, 8), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"VERIFY (10), BYTCHK 00b, whatever its other fields", Offered, CB10(0x2f, 0xf1, 0xff, 0xff, 0xff, 0xff, 0x1f, 0xff, 0xff), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"VERIFY (10), BYTCHK 01b, with the Mac's data", Offered, CB10(0x2f, 0x02, 0, 0, 0, 0, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, INVALID_FIELD},
    {"VERIFY (10), BYTCHK 11b, with one block of the Mac's", Offered, CB10(0x2f, 0x06, 0, 0, 0, 0, 0, 0, 4), OUT, 512, FAILED, 512, NULL, 0, INVALID_FIELD},
    {"VERIFY (10), BYTCHK 10b, reserved", Offered, CB10(0x2f, 0x04, 0, 0, 0, 0, 0, 0, 1), 0x00, 0, FAILED, 0, NULL, 0, INVALID_FIELD},
    {"VERIFY (10) without a card", None, CB10(0x2f, 0, 0, 0, 0, 0, 0, 0, 8), 0x00, 0, FAILED, 0, NULL, 0, NOT_PRESENT},
    {"VERIFY (10) on a card offered again", Attention, CB10(0x2f, 0, 0, 0, 0, 0, 0, 0, 8), 0x00, 0, FAILED, 0, NULL, 0, CHANGED},
};

TEST(sbc3_synchronize_cache_and_verify) {
    run_rows(cache_and_verify_rows, sizeof cache_and_verify_rows / sizeof cache_and_verify_rows[0]);
}

// SBC-3 READ (10) and WRITE (10) (Seagate 3.16, 3.60): range checks that
// never reach the card. The end is LBA plus length in 64 bits, so LBA
// FFFFFFFFh with length 2 doesn't wrap to block 1. An LBA past the last block
// is out of range even with length 0 (Seagate 3.16: "If the specified LBA
// exceeds the capacity of the medium"). A refused READ is case 4 of BOT 6.7
// (zeros, residue the host's length), a refused WRITE case 9 (the data taken
// and dropped). Read-only: DATA PROTECT, WRITE PROTECTED.
#define OUT_OF_RANGE {.key = 0x05, .asc = 0x21, .ascq = 0x00} // ILLEGAL REQUEST, LBA OUT OF RANGE
#define PROTECTED    {.key = 0x07, .asc = 0x27, .ascq = 0x00} // DATA PROTECT, WRITE PROTECTED

static const Row range_rows[] = {
    {"READ (10) one block past the end", Offered, CB10(0x28, 0, 0, 0, 0x03, 0xe8, 0, 0, 1), IN, 512, FAILED, 512, NULL, 0, OUT_OF_RANGE},
    {"READ (10) the last block with length 2", Offered, CB10(0x28, 0, 0, 0, 0x03, 0xe7, 0, 0, 2), IN, 1024, FAILED, 1024, NULL, 0, OUT_OF_RANGE},
    {"READ (10) LBA FFFFFFFFh with length 1", Offered, CB10(0x28, 0, 0xff, 0xff, 0xff, 0xff, 0, 0, 1), IN, 512, FAILED, 512, NULL, 0, OUT_OF_RANGE},
    {"READ (10) LBA FFFFFFFFh with length 2", Offered, CB10(0x28, 0, 0xff, 0xff, 0xff, 0xff, 0, 0, 2), IN, 1024, FAILED, 1024, NULL, 0, OUT_OF_RANGE},
    {"READ (10) a length of 65535 from block 0", Offered, CB10(0x28, 0, 0, 0, 0, 0, 0, 0xff, 0xff), IN, 4096, FAILED, 4096, NULL, 0, OUT_OF_RANGE},
    {"READ (10) of no block", Offered, CB10(0x28, 0, 0, 0, 0, 5, 0, 0, 0), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"READ (10) of no block at the last block", Offered, CB10(0x28, 0, 0, 0, 0x03, 0xe7, 0, 0, 0), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"READ (10) of no block past the end", Offered, CB10(0x28, 0, 0, 0, 0x03, 0xe8, 0, 0, 0), 0x00, 0, FAILED, 0, NULL, 0, OUT_OF_RANGE},
    {"READ (10) without a card", None, CB10(0x28, 0, 0, 0, 0, 0, 0, 0, 1), IN, 512, FAILED, 512, NULL, 0, NOT_PRESENT},
    {"READ (10) on a card offered again", Attention, CB10(0x28, 0, 0, 0, 0, 0, 0, 0, 1), IN, 512, FAILED, 512, NULL, 0, CHANGED},
    {"READ (10) the host asks for less: case 7", Offered, CB10(0x28, 0, 0, 0, 0, 0, 0, 0, 2), IN, 512, PHASE, 512, NULL, 0, NO_SENSE},
    {"READ (10) the host sends data: case 10", Offered, CB10(0x28, 0, 0, 0, 0, 0, 0, 0, 1), OUT, 512, PHASE, 512, NULL, 0, NO_SENSE},
    // RDPROTECT (byte 1, bits 7-5) other than 000b asks for protection
    // information, which the card doesn't have (INQUIRY's PROTECT is 0):
    // INVALID FIELD IN CDB (Seagate 3.16, footnote to table 98). DPO and FUA
    // ask nothing that a card without a cache can't do.
    {"READ (10) with RDPROTECT 001b", Offered, CB10(0x28, 0x20, 0, 0, 0, 0, 0, 0, 1), IN, 512, FAILED, 512, NULL, 0, INVALID_FIELD},
    {"READ (10) with RDPROTECT 111b", Offered, CB10(0x28, 0xe0, 0, 0, 0, 0, 0, 0, 1), IN, 512, FAILED, 512, NULL, 0, INVALID_FIELD},
    {"READ (10) with DPO and FUA", Offered, CB10(0x28, 0x18, 0, 0, 0, 5, 0, 0, 0), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
};

TEST(sbc3_read_range_checks) {
    run_rows(range_rows, sizeof range_rows / sizeof range_rows[0]);
}

// The plan is the whole length: 65535 blocks are 33,553,920 bytes.
TEST(sbc3_read_plans_a_length_of_65535) {
    prepare(None);
    scsi_offer(&scsi, 0x10000, false);
    BotCommands commands = scsi_commands(&scsi);
    static const uint8_t cb[10] = {0x28, 0, 0, 0, 0, 1, 0, 0xff, 0xff, 0};
    BotPlan plan = commands.plan(commands.context, cb, 10);
    CHECK_EQ(plan.data, BotDataIn);
    CHECK_EQ(plan.length, 65535u * 512);
}

// read10 has the host read count blocks from lba, with length bytes of Data-In.
static RecorderReply read10(uint32_t lba, uint16_t count, uint32_t length) {
    uint8_t cb[10] = {0x28, 0, (uint8_t)(lba >> 24), (uint8_t)(lba >> 16), (uint8_t)(lba >> 8), (uint8_t)lba, 0, (uint8_t)(count >> 8), (uint8_t)count, 0};
    return run(cb, 10, IN, length, NULL);
}

// card_bytes_differ counts the bytes of data that differ from the card's
// count blocks from lba.
static uint32_t card_bytes_differ(const uint8_t* data, uint32_t lba, uint32_t count) {
    uint32_t differ = 0;
    for(uint32_t i = 0; i < count * BOT_BLOCK_SIZE; i++) differ += data[i] != card.data[lba * BOT_BLOCK_SIZE + i];
    return differ;
}

// SBC-3 READ (10): the blocks, as many per card call as the buffer holds (8),
// each call's blocks sent before the next call. The first and the last block.
TEST(sbc3_read_moves_whole_blocks_through_the_buffer) {
    static const struct {
        const char* name;
        uint32_t lba;
        uint16_t count;
        uint32_t length;
        uint32_t calls[3][2]; // lba and count of each card call
        size_t call_count;
    } rows[] = {
        {"the first block", 0, 1, 512, {{0, 1}}, 1},
        {"the last block", 999, 1, 512, {{999, 1}}, 1},
        {"the buffer's 8 blocks in one call", 100, 8, 4096, {{100, 8}}, 1},
        {"20 blocks: calls of 8, 8 and 4", 300, 20, 10240, {{300, 8}, {308, 8}, {316, 4}}, 3},
        {"the last 9 blocks", 991, 9, 4608, {{991, 8}, {999, 1}}, 2},
        {"the host asks for more: case 5", 7, 3, 2000, {{7, 3}}, 1},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        prepare(Offered);
        RecorderReply reply = read10(rows[i].lba, rows[i].count, rows[i].length);
        uint32_t size = rows[i].count * 512u;
        CHECK(reply.csw);
        CHECK_EQ(reply.status, BotStatusPassed);
        CHECK_EQ(reply.residue, rows[i].length - size);
        CHECK_EQ(reply.size, rows[i].length);
        CHECK_EQ(card_bytes_differ(reply.data, rows[i].lba, rows[i].count), 0);
        CHECK_EQ(rec.call_count, rows[i].call_count);
        for(size_t c = 0; c < rows[i].call_count && c < rec.call_count; c++) {
            CHECK_EQ(rec.calls[c].kind, BotActionRead);
            CHECK_EQ(rec.calls[c].lba, rows[i].calls[c][0]);
            CHECK_EQ(rec.calls[c].count, rows[i].calls[c][1]);
        }
        CHECK_EQ(card.writes, 0);
        CHECK_EQ(card.wrong, 0);
        CHECK_EQ(rec.overruns + rec.overflows, 0);
        check_sense(0, 0, 0);
    }
}

// The sense data of a medium error, in full: VALID and the INFORMATION field,
// the first block of the card call that failed (Seagate, fixed format sense data: for a
// direct-access device, the LBA associated with the sense key).
static void check_medium_error(uint8_t asc, uint32_t lba) {
    uint8_t want[18] = {0xf0, 0, 0x03, (uint8_t)(lba >> 24), (uint8_t)(lba >> 16), (uint8_t)(lba >> 8), (uint8_t)lba, 10, 0, 0, 0, 0, asc, 0x00};
    RecorderReply reply = run(CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    if(CHECK_EQ(reply.size, 18)) CHECK_BYTES(reply.data, want, 18);
}

// SBC-3: a block that fails gives MEDIUM ERROR, UNRECOVERED READ ERROR
// (11/00). What was read before the failing call is sent, then zeros up to
// the host's length (BOT 6.7 case 5), with the residue for the rest. No call
// follows the one that failed.
TEST(sbc3_read_a_failing_block) {
    prepare(Offered);
    card.fail_read[310] = true;
    RecorderReply reply = read10(300, 20, 10240);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240 - 4096);
    CHECK_EQ(reply.size, 10240);
    CHECK_EQ(card_bytes_differ(reply.data, 300, 8), 0);
    uint32_t padding = 0;
    for(uint32_t i = 4096; i < reply.size; i++) padding += reply.data[i] != 0;
    CHECK_EQ(padding, 0);
    CHECK_EQ(rec.call_count, 2);
    check_medium_error(0x11, 308);
    check_sense(0, 0, 0);
}

// The card leaves in the middle of a READ (10): the call that finds no card
// gives NOT READY, MEDIUM NOT PRESENT, and the medium is gone for the next
// commands until the lend offers it again.
TEST(sbc3_read_the_card_removed_in_the_middle) {
    prepare(Offered);
    rec.hold_card = true;
    read10(300, 20, 10240);
    CHECK_EQ(rec.call_count, 1);
    card.removed = true;
    rec.hold_card = false;
    recorder_release_card(&rec);
    RecorderReply reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240 - 4096);
    CHECK_EQ(rec.call_count, 2);
    check_sense(0x02, 0x3a, 0x00);
    card.removed = false;
    CHECK_EQ(read10(0, 1, 512).status, BotStatusFailed);
    check_sense(0x02, 0x3a, 0x00);
    CHECK_EQ(rec.call_count, 2); // no call for a medium that is gone
}

// The lend takes the medium away (scsi_remove) while a READ (10) runs: the
// plan's events table, "Card leaves the Flipper: stop all card access at
// once and report medium gone", and U4's rule that no card call follows a
// card removal. What the card read before is sent; then the command ends
// NOT READY, MEDIUM NOT PRESENT, with the residue of the runs not sent.
TEST(scsi_a_removal_stops_a_read_under_way) {
    prepare(Offered);
    rec.hold_card = true;
    read10(300, 20, 10240);
    CHECK_EQ(rec.call_count, 1);
    scsi_remove(&scsi);
    rec.hold_card = false;
    recorder_release_card(&rec);
    RecorderReply reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240 - 4096);
    CHECK_EQ(reply.size, 10240);
    CHECK_EQ(card_bytes_differ(reply.data, 300, 8), 0);
    CHECK_EQ(rec.call_count, 1);
    CHECK_EQ(card.reads, 1);
    check_sense(0x02, 0x3a, 0x00);
}

static const Row write_rows[] = {
    {"WRITE (10) one block past the end", Offered, CB10(0x2a, 0, 0, 0, 0x03, 0xe8, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, OUT_OF_RANGE},
    {"WRITE (10) the last block with length 2", Offered, CB10(0x2a, 0, 0, 0, 0x03, 0xe7, 0, 0, 2), OUT, 1024, FAILED, 1024, NULL, 0, OUT_OF_RANGE},
    {"WRITE (10) LBA FFFFFFFFh with length 2", Offered, CB10(0x2a, 0, 0xff, 0xff, 0xff, 0xff, 0, 0, 2), OUT, 1024, FAILED, 1024, NULL, 0, OUT_OF_RANGE},
    {"WRITE (10) of no block", Offered, CB10(0x2a, 0, 0, 0, 0, 5, 0, 0, 0), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
    {"WRITE (10) of no block past the end", Offered, CB10(0x2a, 0, 0, 0, 0x03, 0xe8, 0, 0, 0), 0x00, 0, FAILED, 0, NULL, 0, OUT_OF_RANGE},
    {"WRITE (10) read-only", ReadOnly, CB10(0x2a, 0, 0, 0, 0, 0, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, PROTECTED},
    {"WRITE (10) read-only, 16 blocks", ReadOnly, CB10(0x2a, 0, 0, 0, 0, 9, 0, 0, 16), OUT, 8192, FAILED, 8192, NULL, 0, PROTECTED},
    {"WRITE (10) read-only, of no block", ReadOnly, CB10(0x2a, 0, 0, 0, 0, 0, 0, 0, 0), 0x00, 0, FAILED, 0, NULL, 0, PROTECTED},
    {"WRITE (10) read-only, past the end: the range first", ReadOnly, CB10(0x2a, 0, 0, 0, 0x03, 0xe8, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, OUT_OF_RANGE},
    {"WRITE (10) without a card", None, CB10(0x2a, 0, 0, 0, 0, 0, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, NOT_PRESENT},
    {"WRITE (10) on a card offered again", Attention, CB10(0x2a, 0, 0, 0, 0, 0, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, CHANGED},
    {"WRITE (10) the host sends less: case 13", Offered, CB10(0x2a, 0, 0, 0, 0, 0, 0, 0, 2), OUT, 512, PHASE, 512, NULL, 0, NO_SENSE},
    {"WRITE (10) the host expects Data-In: case 8", Offered, CB10(0x2a, 0, 0, 0, 0, 0, 0, 0, 1), IN, 512, PHASE, 512, NULL, 0, NO_SENSE},
    // WRPROTECT (byte 1, bits 7-5), as RDPROTECT (Seagate 3.60, footnote).
    {"WRITE (10) with WRPROTECT 001b", Offered, CB10(0x2a, 0x20, 0, 0, 0, 0, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, INVALID_FIELD},
    {"WRITE (10) with WRPROTECT 101b", Offered, CB10(0x2a, 0xa0, 0, 0, 0, 0, 0, 0, 1), OUT, 512, FAILED, 512, NULL, 0, INVALID_FIELD},
    {"WRITE (10) with DPO and FUA", Offered, CB10(0x2a, 0x18, 0, 0, 0, 5, 0, 0, 0), 0x00, 0, PASSED, 0, NULL, 0, NO_SENSE},
};

TEST(sbc3_write_range_checks_and_read_only) {
    run_rows(write_rows, sizeof write_rows / sizeof write_rows[0]);
}

// The host's data for a write, different from every block on the card.
static uint8_t host_data[24 * BOT_BLOCK_SIZE];

static void fill_host_data(uint8_t seed) {
    for(uint32_t i = 0; i < sizeof host_data; i++) host_data[i] = (uint8_t)(i * 7 + seed);
}

// write10 has the host write count blocks at lba from host_data, with length
// bytes of Data-Out. The card may take exactly those bytes for those blocks.
static RecorderReply write10(uint32_t lba, uint16_t count, uint32_t length) {
    uint8_t cb[10] = {0x2a, 0, (uint8_t)(lba >> 24), (uint8_t)(lba >> 16), (uint8_t)(lba >> 8), (uint8_t)lba, 0, (uint8_t)(count >> 8), (uint8_t)count, 0};
    card.expect = host_data;
    card.expect_lba = lba;
    card.expect_count = count;
    return run(cb, 10, OUT, length, host_data);
}

// card_blocks_differ counts the blocks from lba that hold neither their
// first content nor the host's data for them; and the blocks that hold the
// host's data.
static uint32_t card_blocks_differ(uint32_t lba, uint32_t count, uint32_t* written) {
    uint32_t differ = 0;
    *written = 0;
    for(uint32_t b = 0; b < count; b++) {
        const uint8_t* block = card.data + (lba + b) * BOT_BLOCK_SIZE;
        bool old = true;
        for(uint32_t at = 0; at < BOT_BLOCK_SIZE; at++) old = old && block[at] == mem_card_byte(lba + b, at);
        bool new = memcmp(block, host_data + b * BOT_BLOCK_SIZE, BOT_BLOCK_SIZE) == 0;
        differ += !old && !new;
        *written += new;
    }
    return differ;
}

// SBC-3 WRITE (10): the blocks reach the card whole, as many per call as the
// buffer holds, each call after its Data-Out came. Blocks outside the
// command's range keep their content (the memory card counts any other
// write as wrong). Data-Out beyond the command's is taken and dropped (BOT
// 6.7 case 11).
TEST(sbc3_write_puts_whole_blocks_on_the_card) {
    static const struct {
        const char* name;
        uint32_t lba;
        uint16_t count;
        uint32_t length;
        uint32_t calls[3][2];
        size_t call_count;
    } rows[] = {
        {"the first block", 0, 1, 512, {{0, 1}}, 1},
        {"the last block", 999, 1, 512, {{999, 1}}, 1},
        {"20 blocks: calls of 8, 8 and 4", 300, 20, 10240, {{300, 8}, {308, 8}, {316, 4}}, 3},
        {"the host sends more: case 11", 40, 2, 2048, {{40, 2}}, 1},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        prepare(Offered);
        fill_host_data((uint8_t)i);
        RecorderReply reply = write10(rows[i].lba, rows[i].count, rows[i].length);
        CHECK(reply.csw);
        CHECK_EQ(reply.status, BotStatusPassed);
        CHECK_EQ(reply.residue, rows[i].length - rows[i].count * 512u);
        CHECK_EQ(rec.call_count, rows[i].call_count);
        for(size_t c = 0; c < rows[i].call_count && c < rec.call_count; c++) {
            CHECK_EQ(rec.calls[c].kind, BotActionWrite);
            CHECK_EQ(rec.calls[c].lba, rows[i].calls[c][0]);
            CHECK_EQ(rec.calls[c].count, rows[i].calls[c][1]);
        }
        uint32_t written;
        CHECK_EQ(card_blocks_differ(rows[i].lba, rows[i].count, &written), 0);
        CHECK_EQ(written, rows[i].count);
        CHECK_EQ(card.wrong, 0);
        CHECK_EQ(rec.out_taken, rec.out_queued);
        CHECK_EQ(rec.overruns + rec.overflows, 0);
        check_sense(0, 0, 0);
    }
}

// Durability (decision D4): macOS never sends SYNCHRONIZE CACHE to a
// removable disk, so a WRITE (10)'s CSW waits until the card says its blocks
// are written.
TEST(sbc3_write_csw_waits_for_the_card) {
    prepare(Offered);
    fill_host_data(9);
    rec.hold_card = true;
    write10(10, 2, 1024);
    CHECK_EQ(rec.call_count, 1);
    CHECK(!recorder_reply(&rec).csw);
    CHECK_EQ(rec.finished, 0);
    rec.hold_card = false;
    recorder_release_card(&rec);
    RecorderReply reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusPassed);
    CHECK_EQ(rec.finished, 1);
}

// SBC-3: a WRITE (10) whose card call fails part way: MEDIUM ERROR, WRITE
// ERROR (0C/00) naming the call's first block, no further card write, the
// rest of its Data-Out taken and dropped, and a residue that counts only the
// blocks of calls that succeeded: a multi-block call that fails counts none.
// Each block holds its old content or the host's, never part of a block.
TEST(sbc3_write_that_fails_part_way) {
    prepare(Offered);
    fill_host_data(3);
    card.fail_write[310] = true;
    RecorderReply reply = write10(300, 20, 10240);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240 - 4096);
    CHECK_EQ(rec.call_count, 2);
    CHECK_EQ(rec.out_taken, rec.out_queued);
    uint32_t written;
    CHECK_EQ(card_blocks_differ(300, 20, &written), 0);
    CHECK_EQ(written, 10); // 300-307, and 308-309 before the failing block
    CHECK_EQ(card.wrong, 0);
    check_medium_error(0x0c, 308);
}

// The card leaves in the middle of a WRITE (10): NOT READY, MEDIUM NOT
// PRESENT; the rest of the Data-Out is dropped and nothing more is written.
TEST(sbc3_write_the_card_removed_in_the_middle) {
    prepare(Offered);
    fill_host_data(5);
    rec.hold_card = true;
    write10(300, 20, 10240);
    CHECK_EQ(rec.call_count, 1);
    card.removed = true;
    rec.hold_card = false;
    recorder_release_card(&rec);
    RecorderReply reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240 - 4096);
    CHECK_EQ(rec.call_count, 2);
    CHECK_EQ(rec.out_taken, rec.out_queued);
    uint32_t written;
    CHECK_EQ(card_blocks_differ(300, 20, &written), 0);
    CHECK_EQ(written, 8);
    check_sense(0x02, 0x3a, 0x00);
}

// The lend takes the medium away (scsi_remove) while a WRITE (10) of 20
// blocks runs (the plan's events table; U4: no card call follows a card
// removal). A card write already under way may end; no other follows, the
// rest of the Data-Out is taken and dropped (BOT 6.7 case 11), and the
// command ends NOT READY, MEDIUM NOT PRESENT, with a residue for the blocks
// not written.
TEST(scsi_a_removal_stops_a_write_under_way) {
    static const struct {
        const char* name;
        uint32_t first; // the bytes of Data-Out that the host sends before the removal
        bool hold; // whether the first run's card write is under way at the removal
        uint32_t written; // the blocks on the card at the end
    } rows[] = {
        {"during a card write", 10240, true, 8},
        {"during the first run's Data-Out", 2048, false, 0},
        {"during a later run's Data-Out", 5120, false, 8},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        prepare(Offered);
        fill_host_data((uint8_t)(20 + i));
        card.expect = host_data;
        card.expect_lba = 300;
        card.expect_count = 20;
        rec.hold_card = rows[i].hold;
        run(CDB(0x2a, 0, 0, 0, 0x01, 0x2c, 0, 0, 20, 0), OUT, 10240, NULL);
        recorder_host_out(&rec, host_data, rows[i].first);
        scsi_remove(&scsi);
        rec.hold_card = false;
        recorder_release_card(&rec);
        recorder_host_out(&rec, host_data + rows[i].first, 10240 - rows[i].first);
        RecorderReply reply = recorder_reply(&rec);
        CHECK(reply.csw);
        CHECK_EQ(reply.status, BotStatusFailed);
        CHECK_EQ(reply.residue, 10240 - rows[i].written * 512);
        CHECK_EQ(card.writes, rows[i].written / 8);
        uint32_t written;
        CHECK_EQ(card_blocks_differ(300, 20, &written), 0);
        CHECK_EQ(written, rows[i].written);
        CHECK_EQ(card.wrong, 0);
        CHECK_EQ(rec.out_taken, rec.out_queued);
        CHECK_EQ(rec.overruns + rec.overflows, 0);
        check_sense(0x02, 0x3a, 0x00);
    }
}

// A card that the lend removes and offers again before the command's next
// card call may be another card (the plan offers it "as a new medium"), so
// the command under way still ends without a card call. The next command
// gets the unit attention, and the one after it runs.
TEST(scsi_a_removal_stops_the_command_even_if_the_card_is_back) {
    prepare(Offered);
    rec.hold_card = true;
    read10(300, 20, 10240);
    scsi_remove(&scsi);
    scsi_offer(&scsi, BLOCKS, false);
    rec.hold_card = false;
    recorder_release_card(&rec);
    RecorderReply reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240 - 4096);
    CHECK_EQ(card.reads, 1);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed); // the unit attention

    fill_host_data(7);
    run(CDB(0x2a, 0, 0, 0, 0x01, 0x2c, 0, 0, 20, 0), OUT, 10240, NULL);
    CHECK(!recorder_reply(&rec).csw); // the WRITE runs: it waits for its Data-Out
    recorder_host_out(&rec, host_data, 2048);
    scsi_remove(&scsi);
    scsi_offer(&scsi, BLOCKS, false);
    recorder_host_out(&rec, host_data + 2048, 10240 - 2048);
    reply = recorder_reply(&rec);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 10240);
    CHECK_EQ(card.writes, 0);

    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x06, 0x28, 0x00);
    CHECK_EQ(read10(300, 1, 512).status, BotStatusPassed);
}

// A removal during the last card call of a READ (10) or WRITE (10), which
// then succeeds: every block moved, so the command passes, and only the
// commands after it find no medium.
TEST(scsi_a_removal_during_the_last_card_call_lets_the_command_pass) {
    for(int writing = 0; writing < 2; writing++) {
        test_row(writing ? "WRITE (10)" : "READ (10)");
        prepare(Offered);
        fill_host_data(11);
        rec.hold_card = true;
        if(writing) {
            write10(40, 8, 4096);
        } else {
            read10(40, 8, 4096);
        }
        CHECK_EQ(rec.call_count, 1);
        scsi_remove(&scsi);
        rec.hold_card = false;
        recorder_release_card(&rec);
        RecorderReply reply = recorder_reply(&rec);
        CHECK(reply.csw);
        CHECK_EQ(reply.status, BotStatusPassed);
        CHECK_EQ(reply.residue, 0);
        if(!writing) CHECK_EQ(card_bytes_differ(reply.data, 40, 8), 0);
        uint32_t written;
        CHECK_EQ(card_blocks_differ(40, 8, &written), 0);
        CHECK_EQ(written, writing ? 8u : 0u);
        CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
        check_sense(0x02, 0x3a, 0x00);
    }
}

// The notices for the lend: the test plays the glue, which takes them on
// each BotActionFinished, once a CSW went out.
static unsigned noticed;

static void take_notices(void* context) {
    (void)context;
    noticed |= scsi_finished(&scsi);
}

static void listen(void) {
    rec.on_finished = take_notices;
    noticed = 0;
}

// SBC-3 PREVENT ALLOW MEDIUM REMOVAL (T10 04-349r1, quoting SPC-3: it enables
// or disables removal "by a START STOP UNIT command"): GOOD, and the PREVENT
// field of byte 4 is kept for the eject and the lend's Back warning. Bit 0
// prevents: 01b, and 11b, which SPC-3 and MMC defined as preventing too.
// These sources are outside D1's list, whose Seagate manual has neither the
// command nor 53/02: the coordinator accepts them or names a D1 one.
// START STOP UNIT (Seagate 3.49): with POWER CONDITION 0, LOEJ 1 and START 0
// unloads the medium, which is then gone, and the lend hears of it after the
// CSW; while removal is prevented, CHECK CONDITION, ILLEGAL REQUEST, MEDIUM
// REMOVAL PREVENTED (53/02). Any other POWER CONDITION ignores LOEJ and
// START. Other combinations are GOOD.
#define REMOVAL_PREVENTED {.key = 0x05, .asc = 0x53, .ascq = 0x02}

static const struct {
    const char* name;
    int medium;
    uint8_t prevent; // byte 4 of a PREVENT ALLOW MEDIUM REMOVAL first, if not 0xff
    uint8_t cb[6];
    BotStatus status;
    ScsiSense sense;
    bool ejects;
    unsigned notices; // what the lend hears after the command's CSW
} lock_rows[] = {
    {"PREVENT: removal prevented", Offered, 0xff, {0x1e, 0, 0, 0, 0x01}, PASSED, NO_SENSE, false, ScsiNoticePrevent},
    {"PREVENT: removal allowed", Offered, 0xff, {0x1e, 0, 0, 0, 0x00}, PASSED, NO_SENSE, false, ScsiNoticeAllow},
    {"PREVENT 11b prevents", Offered, 0xff, {0x1e, 0, 0, 0, 0x03}, PASSED, NO_SENSE, false, ScsiNoticePrevent},
    {"PREVENT 10b allows", Offered, 0xff, {0x1e, 0, 0, 0, 0x02}, PASSED, NO_SENSE, false, ScsiNoticeAllow},
    {"PREVENT without a card", None, 0xff, {0x1e, 0, 0, 0, 0x01}, PASSED, NO_SENSE, false, ScsiNoticePrevent},
    {"PREVENT on a card offered again", Attention, 0xff, {0x1e, 0, 0, 0, 0x01}, FAILED, CHANGED, false, 0},
    {"eject: LOEJ 1, START 0", Offered, 0xff, {0x1b, 0, 0, 0, 0x02}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"eject with IMMED", Offered, 0xff, {0x1b, 0x01, 0, 0, 0x02}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"eject with NO_FLUSH (byte 4, bit 2)", Offered, 0xff, {0x1b, 0, 0, 0, 0x06}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"eject after the removal was allowed", Offered, 0x00, {0x1b, 0, 0, 0, 0x02}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"eject while removal is prevented", Offered, 0x01, {0x1b, 0, 0, 0, 0x02}, FAILED, REMOVAL_PREVENTED, false, 0},
    {"eject after PREVENT 10b", Offered, 0x02, {0x1b, 0, 0, 0, 0x02}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"the PREVENT field is byte 4, not byte 3", Offered, 0xfe, {0x1b, 0, 0, 0, 0x02}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"eject with POWER CONDITION ACTIVE: no eject", Offered, 0xff, {0x1b, 0, 0, 0, 0x12}, PASSED, NO_SENSE, false, 0},
    {"eject with POWER CONDITION STANDBY: no eject", Offered, 0xff, {0x1b, 0, 0, 0, 0x32}, PASSED, NO_SENSE, false, 0},
    {"load: LOEJ 1, START 1", Offered, 0xff, {0x1b, 0, 0, 0, 0x03}, PASSED, NO_SENSE, false, 0},
    {"start: LOEJ 0, START 1", Offered, 0xff, {0x1b, 0, 0, 0, 0x01}, PASSED, NO_SENSE, false, 0},
    {"stop: LOEJ 0, START 0", Offered, 0xff, {0x1b, 0, 0, 0, 0x00}, PASSED, NO_SENSE, false, 0},
    {"eject without a card", None, 0xff, {0x1b, 0, 0, 0, 0x02}, PASSED, NO_SENSE, true, ScsiNoticeEject},
    {"eject on a card offered again", Attention, 0xff, {0x1b, 0, 0, 0, 0x02}, FAILED, CHANGED, false, 0},
};

TEST(sbc3_prevent_allow_medium_removal_and_start_stop_unit) {
    for(size_t i = 0; i < sizeof lock_rows / sizeof lock_rows[0]; i++) {
        test_row(lock_rows[i].name);
        prepare(lock_rows[i].medium);
        listen();
        if(lock_rows[i].prevent == 0xfe) {
            // PREVENT with byte 3 set and byte 4 clear: removal allowed.
            CHECK_EQ(run(CDB(0x1e, 0, 0, 0x01, 0, 0), 0x00, 0, NULL).status, BotStatusPassed);
        } else if(lock_rows[i].prevent != 0xff) {
            CHECK_EQ(run(CDB(0x1e, 0, 0, 0, lock_rows[i].prevent, 0), 0x00, 0, NULL).status, BotStatusPassed);
        }
        noticed = 0;
        RecorderReply reply = run(lock_rows[i].cb, 6, 0x00, 0, NULL);
        CHECK(reply.csw);
        CHECK_EQ(reply.status, lock_rows[i].status);
        CHECK_EQ(noticed, lock_rows[i].notices);
        ScsiSense sense = lock_rows[i].sense;
        check_sense(sense.key, sense.asc, sense.ascq);
        if(lock_rows[i].medium == Offered) {
            // An eject leaves no medium; otherwise the card is still there.
            CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, lock_rows[i].ejects ? BotStatusFailed : BotStatusPassed);
        }
    }
}

// The prevention of medium removal ends on a reset of the device: SPC-3,
// as T10 04-349r1 quotes it, ends it "Upon a logical unit reset", and its
// default after power-on or a hard reset is cleared (a source outside D1's
// list; review F10). A bus reset and a new configuration reset the device:
// after the cable comes back, the card can be ejected without an ALLOW. A
// Bulk-Only Mass Storage Reset only readies the device for the next CBW
// (BOT 3.1), so the PREVENT holds.
TEST(sbc3_a_reset_of_the_device_ends_the_prevention) {
    static const struct {
        const char* name;
        BotEventKind events[2];
        size_t count;
        bool ejects;
    } rows[] = {
        {"a bus reset, then the configuration", {BotEventBusReset, BotEventConfigured}, 2, true},
        {"a new configuration", {BotEventConfigured}, 1, true},
        {"a Bulk-Only Mass Storage Reset", {BotEventReset}, 1, false},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        prepare(Offered);
        CHECK_EQ(run(CDB(0x1e, 0, 0, 0, 0x01, 0), 0x00, 0, NULL).status, BotStatusPassed);
        for(size_t e = 0; e < rows[i].count; e++) recorder_event(&rec, (BotEvent){.kind = rows[i].events[e]});
        RecorderReply reply = run(CDB(0x1b, 0, 0, 0, 0x02, 0), 0x00, 0, NULL);
        CHECK(reply.csw);
        CHECK_EQ(reply.status, rows[i].ejects ? BotStatusPassed : BotStatusFailed);
        if(rows[i].ejects) {
            check_sense(0x00, 0x00, 0x00);
        } else {
            check_sense(0x05, 0x53, 0x02);
        }
    }
}

// A new medium doesn't end the prevention: SPC-3, as T10 04-349r1 quotes
// it, ends it only "After all initiator ports with application clients that
// previously prevented medium removal issue PREVENT ALLOW MEDIUM REMOVAL
// commands with a PREVENT field of 00b or 10b" or "Upon a logical unit
// reset" (outside D1's list, as above). A card the lend removed and offered
// again is still locked until the Mac allows its removal, which macOS does
// before each eject (plan fact 15).
TEST(sbc3_a_new_medium_keeps_the_prevention) {
    prepare(Offered);
    CHECK_EQ(run(CDB(0x1e, 0, 0, 0, 0x01, 0), 0x00, 0, NULL).status, BotStatusPassed);
    scsi_remove(&scsi);
    scsi_offer(&scsi, BLOCKS, false);
    CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x06, 0x28, 0x00);
    CHECK_EQ(run(CDB(0x1b, 0, 0, 0, 0x02, 0), 0x00, 0, NULL).status, BotStatusFailed);
    check_sense(0x05, 0x53, 0x02);
    CHECK_EQ(run(CDB(0x1e, 0, 0, 0, 0x00, 0), 0x00, 0, NULL).status, BotStatusPassed);
    CHECK_EQ(run(CDB(0x1b, 0, 0, 0, 0x02, 0), 0x00, 0, NULL).status, BotStatusPassed);
}

// The lend hears of an eject only once its CSW went out (plan step 6).
TEST(scsi_an_eject_reaches_the_lend_after_its_csw) {
    prepare(Offered);
    listen();
    rec.hold_in = true;
    run(CDB(0x1b, 0, 0, 0, 0x02, 0), 0x00, 0, NULL);
    CHECK(rec.armed != NULL);
    CHECK_EQ(noticed, 0);
    rec.hold_in = false;
    recorder_release_in(&rec);
    CHECK_EQ(noticed, ScsiNoticeEject);
    CHECK_EQ(scsi_finished(&scsi), 0); // taken once
}

// The Mac's reads and writes reach the lend as access, after their CSW;
// commands that don't touch the card don't.
TEST(scsi_reads_and_writes_reach_the_lend_as_access) {
    prepare(Offered);
    listen();
    run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL);
    run(CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    run(CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL);
    read10(5000, 1, 512); // out of range
    read10(3, 0, 0); // no block
    CHECK_EQ(noticed, 0);
    read10(3, 1, 512);
    CHECK_EQ(noticed, ScsiNoticeAccess);
    noticed = 0;
    fill_host_data(1);
    write10(4, 1, 512);
    CHECK_EQ(noticed, ScsiNoticeAccess);
}

// A card call that finds no card tells the lend the medium is gone.
TEST(scsi_a_card_gone_during_a_command_reaches_the_lend) {
    prepare(Offered);
    listen();
    card.removed = true;
    read10(0, 1, 512);
    CHECK_EQ(noticed, ScsiNoticeAccess | ScsiNoticeGone);
}

// SPC-4: every operation code outside the plan's table, READ FORMAT
// CAPACITIES (23h, a command of the UFI specification) included, gets
// ILLEGAL REQUEST, INVALID COMMAND OPERATION CODE, before any data: with the
// host expecting Data-In, BOT 6.7 case 4 (zeros, residue the host's length).
TEST(spc4_every_operation_code_outside_the_table_is_refused) {
    static const uint8_t table[] = {0x00, 0x03, 0x12, 0x1a, 0x1b, 0x1e, 0x25, 0x28, 0x2a, 0x2f, 0x35, 0x5a, 0x9e};
    unsigned refused = 0;
    for(unsigned op = 0; op < 256; op++) {
        if(memchr(table, (int)op, sizeof table)) continue;
        prepare(Offered);
        uint8_t cb[16] = {(uint8_t)op};
        RecorderReply reply = run(cb, 16, IN, 512, NULL);
        bool right = reply.csw && reply.status == BotStatusFailed && reply.residue == 512 && rec.call_count == 0;
        RecorderReply sense = run(CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
        right = right && sense.size == 18 && sense.data[2] == 0x05 && sense.data[12] == 0x20 && sense.data[13] == 0x00;
        if(!CHECK(right)) printf("  operation code %02xh\n", op);
        refused += right;
    }
    CHECK_EQ(refused, 256 - sizeof table);
}

// The command block field of a CBW is 16 bytes (BOT 5.1): a longer block is
// read as its first 16, and a shorter one no further than its length, with
// zero bytes past it, as the transport gives it.
TEST(scsi_reads_a_command_block_within_its_length) {
    prepare(Offered);
    BotCommands commands = scsi_commands(&scsi);
    static const uint8_t inquiry20[20] = {0x12, 0, 0, 0, 36};
    BotPlan plan = commands.plan(commands.context, inquiry20, 20);
    CHECK_EQ(plan.data, BotDataIn);
    CHECK_EQ(plan.length, 36);
    BotStep step = commands.start(commands.context, inquiry20, 20);
    CHECK_EQ(step.kind, BotStepSend);
    CHECK_EQ(step.size, 36);
    static const uint8_t inquiry1[1] = {0x12}; // its allocation length is 0
    plan = commands.plan(commands.context, inquiry1, 1);
    CHECK_EQ(plan.length, 0); // no data: the transport makes it Dn
    step = commands.start(commands.context, inquiry1, 1);
    CHECK_EQ(step.kind, BotStepDone);
    CHECK_EQ(step.status, BotStatusPassed);
}

// BOT 6.6.2: after an internal error the transport stalls until the reset
// recovery, and the plan reports the medium gone: the next command finds no
// medium, and the lend hears of it after that command's CSW.
TEST(scsi_an_internal_error_reports_the_medium_gone) {
    prepare(Offered);
    listen();
    rec.hold_card = true;
    read10(10, 4, 2048);
    CHECK_EQ(rec.call_count, 1);
    recorder_event(&rec, (BotEvent){.kind = BotEventInternalError});
    CHECK(rec.stalled_in && rec.stalled_out);
    recorder_event(&rec, (BotEvent){.kind = BotEventReset});
    recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltIn});
    recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltOut});
    rec.hold_card = false;
    recorder_release_card(&rec); // a card result from before the reset: dropped
    RecorderReply reply = run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL);
    CHECK(reply.csw);
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(noticed, ScsiNoticeAccess | ScsiNoticeGone);
    check_sense(0x02, 0x3a, 0x00);
    CHECK_EQ(rec.call_count, 1);
}

// The plan's SCSI log (U3): the last N commands, for any N the glue chooses,
// 0 included, each 12 bytes, and each as one line of screen text: operation
// code and byte 1 as one group of four digits, so that a line fits a row of
// the screen (texts.h), the LBA and the length as the CDB's usual layout
// places them (SPC-4 4.3: bytes 2-3 and 4 of a 6-byte block, 2-5 and 7-8 of
// a 10-byte one, the low bytes 6-9 and 12-13 of a 16-byte one), then "ok",
// the sense key, ASC and ASCQ, "phase" for a command refused for a phase
// error, which never ran, or "cut" for one that a reset or an internal error
// cut off.
static ScsiLogEntry log_entries[4];

static void check_line(uint32_t i, const char* want) {
    char line[SCSI_LOG_LINE_SIZE];
    memset(line, 'x', sizeof line);
    scsi_log_line(&scsi, i, line);
    if(!CHECK(strcmp(line, want) == 0)) printf("  line %u: got \"%.*s\", want \"%s\"\n", (unsigned)i, (int)sizeof line, line, want);
}

TEST(scsi_the_log_keeps_the_last_commands) {
    CHECK_EQ(sizeof(ScsiLogEntry), 12);
    prepare(Offered);
    memset(log_entries, 0xff, sizeof log_entries); // no line may come from an unused entry
    scsi_log_init(&scsi, log_entries, 3);
    CHECK_EQ(scsi_log_count(&scsi), 0);
    check_line(0, "");
    run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL);
    CHECK_EQ(scsi_log_count(&scsi), 1);
    check_line(0, "0000 00000000 0000 ok");
    run(CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    check_line(0, "0000 00000000 0000 ok"); // before the ring is full, the first is the oldest
    check_line(1, "1200 00000000 0024 ok");
    check_line(2, "");
    read10(0x3e7, 1, 512);
    read10(0x3e8, 1, 512);
    run(CDB(0x23, 0, 0, 0, 0, 0, 0, 0, 0xfc, 0), IN, 252, NULL);
    CHECK_EQ(scsi_log_count(&scsi), 3);
    check_line(0, "2800 000003E7 0001 ok");
    check_line(1, "2800 000003E8 0001 5/21/00");
    check_line(2, "2300 00000000 00FC 5/20/00");
    check_line(3, "");
}

TEST(scsi_the_log_reads_each_layout_and_card_failures) {
    prepare(Offered);
    scsi_log_init(&scsi, log_entries, 4);
    run(CDB(0x1a, 0x08, 0x3f, 0, 0xc0, 0), IN, 192, NULL);
    run(CDB(0x9e, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x20, 0, 0), IN, 32, NULL);
    card.fail_read[308] = true;
    read10(300, 20, 10240);
    run(CDB(0x1e, 0, 0, 0, 0x01, 0), 0x00, 0, NULL);
    CHECK_EQ(scsi_log_count(&scsi), 4);
    check_line(0, "1A08 00003F00 00C0 ok");
    check_line(1, "9E10 00000000 0020 ok");
    check_line(2, "2800 0000012C 0014 3/11/00");
    check_line(3, "1E00 00000000 0001 ok");
    run(CDB(0x1b, 0, 0, 0, 0x02, 0), 0x00, 0, NULL);
    check_line(3, "1B00 00000000 0002 5/53/02");
}

TEST(scsi_a_log_of_no_entries_keeps_none) {
    prepare(Offered);
    scsi_log_init(&scsi, NULL, 0);
    run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL);
    card.fail_read[0] = true;
    read10(0, 1, 512);
    CHECK_EQ(scsi_log_count(&scsi), 0);
    check_line(0, "");
    check_sense(0x03, 0x11, 0x00);
}

// A command that never ended, cut off before its CSW by an internal error
// (BOT 6.6.2), a Bulk-Only Mass Storage Reset (3.1) or a bus reset, says
// "cut" in the log, not the result it was heading for: U6 reads the log for
// the Mac's anomalies (the plan's glue section).
TEST(scsi_the_log_shows_a_command_that_was_cut_off) {
    static const struct {
        const char* name;
        BotEventKind events[3];
        size_t count;
    } rows[] = {
        {"an internal error", {BotEventInternalError, BotEventReset, BotEventClearHaltIn}, 3},
        {"a Bulk-Only Mass Storage Reset", {BotEventReset}, 1},
        {"a bus reset", {BotEventBusReset, BotEventConfigured}, 2},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        prepare(Offered);
        scsi_log_init(&scsi, log_entries, 4);
        rec.hold_card = true;
        read10(10, 4, 2048);
        for(size_t e = 0; e < rows[i].count; e++) recorder_event(&rec, (BotEvent){.kind = rows[i].events[e]});
        recorder_event(&rec, (BotEvent){.kind = BotEventClearHaltOut});
        rec.hold_card = false;
        recorder_release_card(&rec); // dropped: the command is over
        CHECK_EQ(scsi_log_count(&scsi), 1);
        check_line(0, "2800 0000000A 0004 cut");
        run(CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
        check_line(1, "1200 00000000 0024 ok");
    }
}

// A command that the transport refused for a phase error (BOT 6.7) never
// ran, but it is logged, with "phase": the host and the device disagreed on
// its data, an anomaly that U6 looks for.
TEST(scsi_the_log_shows_a_phase_error) {
    prepare(Offered);
    scsi_log_init(&scsi, log_entries, 4);
    RecorderReply reply = read10(10, 8, 512); // case 7, Hi < Di
    CHECK_EQ(reply.status, BotStatusPhaseError);
    run(CDB(0x12, 0, 0, 0, 36, 0), 0x00, 0, NULL); // case 2, Hn < Di
    CHECK_EQ(scsi_log_count(&scsi), 2);
    check_line(0, "2800 0000000A 0008 phase");
    check_line(1, "1200 00000000 0024 phase");
    CHECK_EQ(card.reads, 0);
}

// SBC-3 READ (10) and WRITE (10): the end is computed in 64 bits even on a
// medium of nearly 2^32 blocks, where LBA plus length would wrap in 32 bits
// and pass the check (the plan's list of mistakes).
TEST(sbc3_the_end_is_computed_in_64_bits) {
    prepare(None);
    scsi_offer(&scsi, 0xffffffff, false); // the last LBA is FFFFFFFEh
    BotCommands commands = scsi_commands(&scsi);
    static const uint8_t last16[10] = {0x28, 0, 0xff, 0xff, 0xff, 0xef, 0, 0, 16, 0};
    CHECK_EQ(commands.plan(commands.context, last16, 10).length, 16 * 512);
    RecorderReply reply = read10(0xffffffef, 32, 16384); // ends at 1_0000_000Fh
    CHECK_EQ(reply.status, BotStatusFailed);
    CHECK_EQ(reply.residue, 16384);
    CHECK_EQ(rec.call_count, 0);
    check_sense(0x05, 0x21, 0x00);
}

// A card offered again may be another card, of another size (the plan
// offers a returned card "as a new medium"): READ CAPACITY and the range
// checks follow the last offer (SBC-3; Seagate 3.22, 3.16).
TEST(scsi_a_card_offered_again_brings_its_own_size) {
    static const struct {
        uint32_t blocks;
        uint8_t last[4]; // READ CAPACITY (10)'s last LBA, big-endian
    } cards[] = {{600, {0x00, 0x00, 0x02, 0x57}}, {1500, {0x00, 0x00, 0x05, 0xdb}}};
    prepare(Offered);
    for(size_t i = 0; i < sizeof cards / sizeof cards[0]; i++) {
        uint32_t blocks = cards[i].blocks;
        test_row(blocks == 600 ? "a smaller card" : "a larger card");
        scsi_remove(&scsi);
        mem_card_init(&card, blocks);
        scsi_offer(&scsi, blocks, false);
        CHECK_EQ(run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL).status, BotStatusFailed); // the unit attention
        RecorderReply capacity = run(CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL);
        if(CHECK_EQ(capacity.size, 8)) CHECK_BYTES(capacity.data, cards[i].last, 4);
        RecorderReply last = read10(blocks - 1, 1, 512);
        CHECK_EQ(last.status, BotStatusPassed);
        CHECK_EQ(card_bytes_differ(last.data, blocks - 1, 1), 0);
        CHECK_EQ(read10(blocks, 1, 512).status, BotStatusFailed);
        check_sense(0x05, 0x21, 0x00);
        CHECK_EQ(card.wrong, 0);
    }
}

// SPC-4 unit attention: reported once. The command that reports it fails and
// clears it, so the next command runs, with no REQUEST SENSE in between.
TEST(spc4_a_unit_attention_is_reported_once) {
    prepare(Attention);
    RecorderReply first = run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL);
    CHECK_EQ(first.status, BotStatusFailed);
    RecorderReply second = run(CDB(0x00, 0, 0, 0, 0, 0), 0x00, 0, NULL);
    CHECK_EQ(second.status, BotStatusPassed);
    check_sense(0, 0, 0);
}
