#include "scsi.h"

#include <string.h>

// Operation codes (SPC-4, SBC-3).
enum {
    OpTestUnitReady = 0x00,
    OpRequestSense = 0x03,
    OpInquiry = 0x12,
    OpModeSense6 = 0x1a,
    OpStartStopUnit = 0x1b,
    OpPreventAllow = 0x1e, // PREVENT ALLOW MEDIUM REMOVAL
    OpReadCapacity10 = 0x25,
    OpRead10 = 0x28,
    OpWrite10 = 0x2a,
    OpVerify10 = 0x2f,
    OpSynchronizeCache10 = 0x35,
    OpModeSense10 = 0x5a,
    OpServiceActionIn16 = 0x9e, // its service action 10h: READ CAPACITY (16)
};

#define READ_CAPACITY_16    0x10
#define READ_CAPACITY_10_SIZE 8
#define READ_CAPACITY_16_SIZE 32
// The mode parameter headers (6) and (10), without block descriptors or pages.
#define MODE_SENSE_6_SIZE  4
#define MODE_SENSE_10_SIZE 8
#define WRITE_PROTECT      0x80 // WP in the device-specific parameter (SBC-3)

// Sense keys (SPC-4 4.5.6) and additional sense codes (SPC-4 annex D).
enum {
    KeyUnitAttention = 0x06,
};
static const ScsiSense NoSense = {.key = 0x00, .asc = 0x00, .ascq = 0x00};
static const ScsiSense NotPresent = {.key = 0x02, .asc = 0x3a, .ascq = 0x00}; // NOT READY, MEDIUM NOT PRESENT
static const ScsiSense InvalidOpcode = {.key = 0x05, .asc = 0x20, .ascq = 0x00}; // ILLEGAL REQUEST
static const ScsiSense InvalidField = {.key = 0x05, .asc = 0x24, .ascq = 0x00}; // ILLEGAL REQUEST, INVALID FIELD IN CDB
static const ScsiSense OutOfRange = {.key = 0x05, .asc = 0x21, .ascq = 0x00}; // ILLEGAL REQUEST, LBA OUT OF RANGE
static const ScsiSense Protected = {.key = 0x07, .asc = 0x27, .ascq = 0x00}; // DATA PROTECT, WRITE PROTECTED
// ILLEGAL REQUEST, MEDIUM REMOVAL PREVENTED: an unload while PREVENT holds
// (SPC-3's PREVENT ALLOW MEDIUM REMOVAL, quoted in T10 04-349r1: a source
// outside D1's list, which has neither the command nor 53/02; the
// coordinator accepts it or names a D1 one).
static const ScsiSense RemovalPrevented = {.key = 0x05, .asc = 0x53, .ascq = 0x02};
#define MEDIUM_ERROR 0x03
#define READ_ERROR   0x11 // UNRECOVERED READ ERROR
#define WRITE_ERROR  0x0c
// UNIT ATTENTION, NOT READY TO READY CHANGE, MEDIUM MAY HAVE CHANGED
static const ScsiSense Changed = {.key = KeyUnitAttention, .asc = 0x28, .ascq = 0x00};

static uint32_t min32(uint32_t a, uint32_t b) {
    return a < b ? a : b;
}

static uint16_t get_be16(const uint8_t* bytes) {
    return (uint16_t)(bytes[0] << 8 | bytes[1]);
}

static uint32_t get_be32(const uint8_t* bytes) {
    return (uint32_t)bytes[0] << 24 | (uint32_t)bytes[1] << 16 | (uint32_t)bytes[2] << 8 | bytes[3];
}

static void put_be32(uint8_t* bytes, uint32_t value) {
    bytes[0] = (uint8_t)(value >> 24);
    bytes[1] = (uint8_t)(value >> 16);
    bytes[2] = (uint8_t)(value >> 8);
    bytes[3] = (uint8_t)value;
}

// What a command block asks for, decided before anything changes: plan()
// and start() decide alike, so a command refused before its data plans no
// data (BOT 6.7, cases 1, 4 and 9).
typedef struct {
    ScsiSense refuse; // a sense key other than 0 refuses the command
    BotPlan plan;
    uint32_t lba, count; // READ (10) and WRITE (10)
} Decision;

static Decision refuse(ScsiSense sense) {
    return (Decision){.refuse = sense};
}

// reply plans a Send of size bytes of response data.
static Decision reply(uint32_t size) {
    return (Decision){.plan = {BotDataIn, size}};
}

// medium decides a command that needs the medium and nothing else.
static Decision medium(const Scsi* scsi) {
    return scsi->present ? (Decision){0} : refuse(NotPresent);
}

// capacity decides READ CAPACITY (10) and (16) (SBC-3): the medium, then
// the LBA field, which must be 0 without PMI.
static Decision capacity(const Scsi* scsi, bool lba, bool pmi, uint32_t size) {
    if(!scsi->present) return refuse(NotPresent);
    if(lba && !pmi) return refuse(InvalidField);
    return reply(size);
}

// transfer decides READ (10) and WRITE (10) (SBC-3): RDPROTECT or WRPROTECT
// (byte 1, bits 7-5), which must be 000b without protection information
// (Seagate 3.16 and 3.60, the footnotes of their PROTECT tables), the
// medium, then the range. Its end is computed in 64 bits, so that LBA
// FFFFFFFFh with length 2 doesn't wrap to block 1. The LBA must be on the
// medium even with length 0.
static Decision transfer(const Scsi* scsi, const uint8_t* cdb, BotData data) {
    if(cdb[1] & 0xe0) return refuse(InvalidField);
    if(!scsi->present) return refuse(NotPresent);
    uint32_t lba = get_be32(cdb + 2), count = get_be16(cdb + 7);
    if(lba >= scsi->blocks || (uint64_t)lba + count > scsi->blocks) return refuse(OutOfRange);
    return (Decision){.plan = {data, count * BOT_BLOCK_SIZE}, .lba = lba, .count = count};
}

// writable decides WRITE (10): the medium and the range, then read-only
// mode, in which the card sees no write call (the plan's table).
static Decision writable(const Scsi* scsi, const uint8_t* cdb) {
    Decision decision = transfer(scsi, cdb, BotDataOut);
    return !decision.refuse.key && scsi->read_only ? refuse(Protected) : decision;
}

// unload says whether a START STOP UNIT unloads the medium: POWER CONDITION
// (byte 4, bits 7-4) 0, LOEJ 1 and START 0. Any other POWER CONDITION
// ignores LOEJ and START (SBC-3; Seagate 3.49).
static bool unload(const uint8_t* cdb) {
    return (cdb[4] & 0xf3) == 0x02;
}

// quiet says whether a command neither reports nor clears a unit attention:
// INQUIRY (Seagate 3.6.1), REQUEST SENSE, which reports it as its data
// (3.37), and MODE SENSE, which the plan never lets fail.
static bool quiet(uint8_t op) {
    return op == OpInquiry || op == OpRequestSense || op == OpModeSense6 || op == OpModeSense10;
}

// read_cdb copies a command block, with zero bytes past its length as in the
// CBW, whose command block field is 16 bytes long.
static void read_cdb(uint8_t* cdb, const uint8_t* cb, uint8_t cb_length) {
    memset(cdb, 0, BOT_CB_SIZE);
    memcpy(cdb, cb, min32(cb_length, BOT_CB_SIZE));
}

// decide reads a command block that read_cdb copied. A waiting unit
// attention comes first, except for quiet commands.
static Decision decide(const Scsi* scsi, const uint8_t* cdb) {
    uint8_t op = cdb[0];
    if(scsi->attention && !quiet(op)) return refuse(Changed);
    switch(op) {
    case OpRead10:
        return transfer(scsi, cdb, BotDataIn);
    case OpWrite10:
        return writable(scsi, cdb);
    case OpTestUnitReady:
    case OpSynchronizeCache10: // writes go straight to the card
        return medium(scsi);
    case OpPreventAllow: // with or without a medium, as a lock would
        return (Decision){0};
    case OpStartStopUnit:
        return unload(cdb) && scsi->prevented ? refuse(RemovalPrevented) : (Decision){0};
    case OpVerify10:
        // BYTCHK 00b: nothing to compare. Any other asks for a comparison
        // with the Mac's data that the app doesn't make (01b, 11b) or is
        // reserved (10b).
        if(!scsi->present) return refuse(NotPresent);
        return cdb[1] & 0x06 ? refuse(InvalidField) : (Decision){0};
    case OpInquiry:
        // Standard data only: no vital product data (EVPD), no command
        // support data (CMDDT, obsolete), no page code without EVPD.
        if((cdb[1] & 0x03) || cdb[2]) return refuse(InvalidField);
        return reply(min32(get_be16(cdb + 3), SCSI_INQUIRY_SIZE));
    case OpRequestSense:
        if(cdb[1] & 0x01) return refuse(InvalidField); // DESC: fixed format only
        return reply(min32(cdb[4], SCSI_SENSE_SIZE));
    case OpModeSense6:
        return reply(min32(cdb[4], MODE_SENSE_6_SIZE));
    case OpModeSense10:
        return reply(min32(get_be16(cdb + 7), MODE_SENSE_10_SIZE));
    case OpReadCapacity10:
        return capacity(scsi, get_be32(cdb + 2), cdb[8] & 0x01, READ_CAPACITY_10_SIZE);
    case OpServiceActionIn16:
        if((cdb[1] & 0x1f) != READ_CAPACITY_16) return refuse(InvalidField);
        return capacity(
            scsi,
            get_be32(cdb + 2) || get_be32(cdb + 6),
            cdb[14] & 0x01,
            min32(get_be32(cdb + 10), READ_CAPACITY_16_SIZE));
    default:
        return refuse(InvalidOpcode);
    }
}

static BotPlan plan(void* context, const uint8_t* cb, uint8_t cb_length) {
    uint8_t cdb[BOT_CB_SIZE];
    read_cdb(cdb, cb, cb_length);
    return decide(context, cdb).plan;
}

// put_padded writes text, padded with spaces to size bytes.
static void put_padded(uint8_t* bytes, const char* text, size_t size) {
    memset(bytes, ' ', size);
    memcpy(bytes, text, strlen(text));
}

static void put_inquiry(uint8_t* data) {
    memset(data, 0, SCSI_INQUIRY_SIZE);
    data[1] = 0x80; // RMB: removable
    // VERSION 00h claims no standard: SPC-3 and SPC-4 make REPORT LUNS and
    // the Device Identification VPD page mandatory, and the plan serves
    // neither.
    data[3] = 0x02; // RESPONSE DATA FORMAT
    data[4] = SCSI_INQUIRY_SIZE - 5; // ADDITIONAL LENGTH
    put_padded(data + 8, SCSI_VENDOR, 8);
    put_padded(data + 16, SCSI_PRODUCT, 16);
    put_padded(data + 32, SCSI_REVISION, 4);
}

static void put_sense(uint8_t* data, ScsiSense sense) {
    memset(data, 0, SCSI_SENSE_SIZE);
    data[0] = (sense.valid ? 0x80 : 0) | 0x70; // VALID; current error, fixed format
    data[2] = sense.key;
    put_be32(data + 3, sense.information);
    data[7] = SCSI_SENSE_SIZE - 8; // ADDITIONAL SENSE LENGTH
    data[12] = sense.asc;
    data[13] = sense.ascq;
}

static BotStep done(BotStatus status, uint32_t processed) {
    return (BotStep){.kind = BotStepDone, .status = status, .processed = processed};
}

// log_command writes a command that start() runs into the log, as cut off
// until logged() writes its result. The LBA and length come from the CDB's
// usual layout for its group (SPC-4 4.3).
static void log_command(Scsi* scsi, const uint8_t* cdb) {
    scsi->logging = NULL;
    if(scsi->log_size == 0) return;
    ScsiLogEntry* entry = &scsi->log[scsi->log_next];
    *entry = (ScsiLogEntry){.op = cdb[0], .flags = cdb[1], .status = SCSI_LOG_CUT};
    switch(cdb[0] >> 5) {
    case 0: // 6-byte
        entry->lba = get_be16(cdb + 2);
        entry->length = cdb[4];
        break;
    case 4: // 16-byte: the low bytes of each field
        entry->lba = get_be32(cdb + 6);
        entry->length = get_be16(cdb + 12);
        break;
    default: // 10-byte, and any other group read as one
        entry->lba = get_be32(cdb + 2);
        entry->length = get_be16(cdb + 7);
        break;
    }
    scsi->logging = entry;
    scsi->log_next = scsi->log_next + 1 == scsi->log_size ? 0 : scsi->log_next + 1;
    if(scsi->log_count < scsi->log_size) scsi->log_count++;
}

// What next() follows.
enum {
    PhaseReply, // the Send of a reply
    PhaseRead, // a card read
    PhaseSend, // the Send of what it read
    PhaseReceive, // the Receive of blocks to write
    PhaseWrite, // a card write
};

// send gives the Send of a reply that start() put in the buffer.
static BotStep send(Scsi* scsi, uint32_t size) {
    if(size == 0) return done(BotStatusPassed, 0); // a plan of no data
    scsi->phase = PhaseReply;
    scsi->reply = size;
    return (BotStep){.kind = BotStepSend, .size = size};
}

// stop ends a READ (10) or WRITE (10) with sense: the runs moved before
// count as processed.
static BotStep stop(Scsi* scsi, ScsiSense sense) {
    scsi->sense = sense;
    return done(BotStatusFailed, scsi->processed);
}

// blocks starts the next run of a READ (10) or WRITE (10), as many blocks as
// the buffer holds: a card read, or the Receive of the blocks to write. With
// no block left, the command is done. A removal by the lend (scsi_remove)
// ends it, so that no card call follows a card removal (the plan's events
// table and U4).
static BotStep blocks(Scsi* scsi, uint8_t phase, BotStepKind kind) {
    if(scsi->left == 0) return done(BotStatusPassed, scsi->processed);
    if(scsi->removed) return stop(scsi, NotPresent);
    scsi->chunk = min32(scsi->left, scsi->buffer_size / BOT_BLOCK_SIZE);
    scsi->phase = phase;
    return (BotStep){
        .kind = kind, .size = scsi->chunk * BOT_BLOCK_SIZE, .lba = scsi->lba, .count = scsi->chunk};
}

// moved counts a run whose blocks were sent or written.
static void moved(Scsi* scsi) {
    scsi->processed += scsi->chunk * BOT_BLOCK_SIZE;
    scsi->lba += scsi->chunk;
    scsi->left -= scsi->chunk;
}

// failed ends a READ (10) or WRITE (10) whose card call failed. A card that
// is gone takes the medium away; otherwise a medium error names the call's
// first block. The bytes moved before that call count as processed.
static BotStep failed(Scsi* scsi, BotCard card, uint8_t asc) {
    if(card != BotCardRemoved) {
        return stop(scsi, (ScsiSense){.key = MEDIUM_ERROR, .asc = asc, .valid = true, .information = scsi->lba});
    }
    scsi->present = false;
    scsi->notices |= ScsiNoticeGone;
    return stop(scsi, NotPresent);
}

// run_command runs a command block: its first step.
static BotStep run_command(Scsi* scsi, const uint8_t* cb, uint8_t cb_length) {
    uint8_t cdb[BOT_CB_SIZE];
    read_cdb(cdb, cb, cb_length);
    Decision decision = decide(scsi, cdb);
    scsi->removed = false;
    log_command(scsi, cdb);
    uint8_t op = cdb[0];
    if(op != OpRequestSense) scsi->sense = NoSense;
    if(decision.refuse.key) {
        if(decision.refuse.key == KeyUnitAttention) scsi->attention = false;
        scsi->sense = decision.refuse;
        return done(BotStatusFailed, 0);
    }
    switch(op) {
    case OpInquiry:
        put_inquiry(scsi->buffer);
        return send(scsi, decision.plan.length);
    case OpModeSense6:
        memset(scsi->buffer, 0, MODE_SENSE_6_SIZE);
        scsi->buffer[0] = MODE_SENSE_6_SIZE - 1; // MODE DATA LENGTH
        scsi->buffer[2] = scsi->read_only ? WRITE_PROTECT : 0;
        return send(scsi, decision.plan.length);
    case OpModeSense10:
        memset(scsi->buffer, 0, MODE_SENSE_10_SIZE);
        scsi->buffer[1] = MODE_SENSE_10_SIZE - 2; // MODE DATA LENGTH
        scsi->buffer[3] = scsi->read_only ? WRITE_PROTECT : 0;
        return send(scsi, decision.plan.length);
    case OpReadCapacity10:
        put_be32(scsi->buffer, scsi->blocks - 1); // the last LBA
        put_be32(scsi->buffer + 4, BOT_BLOCK_SIZE);
        return send(scsi, decision.plan.length);
    case OpServiceActionIn16:
        memset(scsi->buffer, 0, READ_CAPACITY_16_SIZE);
        put_be32(scsi->buffer + 4, scsi->blocks - 1); // bytes 0 to 3 stay 0
        put_be32(scsi->buffer + 8, BOT_BLOCK_SIZE);
        return send(scsi, decision.plan.length);
    case OpRead10:
    case OpWrite10:
        scsi->lba = decision.lba;
        scsi->left = decision.count;
        scsi->processed = 0;
        if(decision.count) scsi->notices |= ScsiNoticeAccess;
        return op == OpRead10 ? blocks(scsi, PhaseRead, BotStepRead) :
                                blocks(scsi, PhaseReceive, BotStepReceive);
    case OpRequestSense:
        put_sense(scsi->buffer, scsi->attention ? Changed : scsi->sense);
        scsi->attention = false;
        scsi->sense = NoSense;
        return send(scsi, decision.plan.length);
    case OpPreventAllow:
        // Bit 0 of the PREVENT field: 01b prevents, as does 11b, which SPC-3
        // defined as preventing too; 00b and 10b allow.
        scsi->prevented = cdb[4] & 0x01;
        scsi->notices |= scsi->prevented ? ScsiNoticePrevent : ScsiNoticeAllow;
        return done(BotStatusPassed, 0);
    case OpStartStopUnit:
        if(unload(cdb)) {
            scsi->present = false;
            scsi->notices |= ScsiNoticeEject;
        }
        return done(BotStatusPassed, 0);
    default: // TEST UNIT READY, SYNCHRONIZE CACHE (10), VERIFY (10)
        return done(BotStatusPassed, 0);
    }
}

// next_step gives the step after one that ended.
static BotStep next_step(Scsi* scsi, BotCard card) {
    switch(scsi->phase) {
    case PhaseRead:
        if(card != BotCardOk) return failed(scsi, card, READ_ERROR);
        scsi->phase = PhaseSend;
        return (BotStep){.kind = BotStepSend, .size = scsi->chunk * BOT_BLOCK_SIZE};
    case PhaseSend:
        moved(scsi);
        return blocks(scsi, PhaseRead, BotStepRead);
    case PhaseReceive:
        if(scsi->removed) return stop(scsi, NotPresent); // as in blocks()
        scsi->phase = PhaseWrite;
        return (BotStep){.kind = BotStepWrite, .lba = scsi->lba, .count = scsi->chunk};
    case PhaseWrite:
        // The CSW waits for this: durability, decision D4.
        if(card != BotCardOk) return failed(scsi, card, WRITE_ERROR);
        moved(scsi);
        return blocks(scsi, PhaseReceive, BotStepReceive);
    default: // PhaseReply
        return done(BotStatusPassed, scsi->reply);
    }
}

// logged writes a command's result into its log entry once the command is
// done: its status and the sense data it left. Until then the entry says
// the command was cut off, as it stays if a reset or an internal error ends
// the command first.
static BotStep logged(Scsi* scsi, BotStep step) {
    if(step.kind == BotStepDone && scsi->logging) {
        scsi->logging->status = (uint8_t)step.status;
        scsi->logging->key = scsi->sense.key;
        scsi->logging->asc = scsi->sense.asc;
        scsi->logging->ascq = scsi->sense.ascq;
        scsi->logging = NULL;
    }
    return step;
}

static BotStep start(void* context, const uint8_t* cb, uint8_t cb_length) {
    return logged(context, run_command(context, cb, cb_length));
}

static BotStep next(void* context, BotCard card) {
    return logged(context, next_step(context, card));
}

// phase_error logs a command that the transport didn't run, for a phase
// error (BOT 6.7). Nothing else changes: not the medium, the sense data or
// the notices.
static void phase_error(void* context, const uint8_t* cb, uint8_t cb_length) {
    Scsi* scsi = context;
    uint8_t cdb[BOT_CB_SIZE];
    read_cdb(cdb, cb, cb_length);
    log_command(scsi, cdb);
    if(scsi->logging) scsi->logging->status = BotStatusPhaseError;
    scsi->logging = NULL;
}

// fault follows an internal error of the transport (BOT 6.6.2): the plan
// reports the medium gone.
static void fault(void* context) {
    Scsi* scsi = context;
    scsi->present = false;
    scsi->notices |= ScsiNoticeGone;
}

// reset follows a bus reset or a new configuration, a reset of the device:
// the prevention of medium removal ends (SPC-3 as T10 04-349r1 quotes it:
// "upon a logical unit reset", and cleared by default after a hard reset;
// outside D1's list, as RemovalPrevented).
static void reset(void* context) {
    Scsi* scsi = context;
    scsi->prevented = false;
}

void scsi_init(Scsi* scsi, uint8_t* buffer, uint32_t size) {
    *scsi = (Scsi){.buffer = buffer, .buffer_size = size};
}

BotCommands scsi_commands(Scsi* scsi) {
    return (BotCommands){scsi, plan, start, next, phase_error, fault, reset};
}

void scsi_remove(Scsi* scsi) {
    scsi->present = scsi->attention = false;
    scsi->removed = true;
}

unsigned scsi_finished(Scsi* scsi) {
    unsigned notices = scsi->notices;
    scsi->notices = 0;
    return notices;
}

void scsi_offer(Scsi* scsi, uint32_t blocks, bool read_only) {
    if(blocks == 0) {
        scsi_remove(scsi);
        return;
    }
    scsi->attention = scsi->offered;
    scsi->offered = scsi->present = true;
    scsi->blocks = blocks;
    scsi->read_only = read_only;
}

void scsi_log_init(Scsi* scsi, ScsiLogEntry* entries, uint32_t size) {
    scsi->log = entries;
    scsi->log_size = size;
    scsi->log_next = scsi->log_count = 0;
    scsi->logging = NULL;
}

uint32_t scsi_log_count(const Scsi* scsi) {
    return scsi->log_count;
}

// put_hex writes the low digits hex digits of value.
static char* put_hex(char* text, uint32_t value, unsigned digits) {
    while(digits-- > 0) *text++ = "0123456789ABCDEF"[(value >> (4 * digits)) & 0x0f];
    return text;
}

void scsi_log_line(const Scsi* scsi, uint32_t i, char* line) {
    if(i >= scsi->log_count) {
        line[0] = 0;
        return;
    }
    // The oldest kept entry is log_count entries before the next.
    uint64_t at = (uint64_t)scsi->log_next + scsi->log_size - scsi->log_count + i;
    const ScsiLogEntry* entry = &scsi->log[at % scsi->log_size];
    // The operation code and byte 1 make one group, so that the longest line
    // fits a row of the screen (texts.h).
    char* text = put_hex(line, entry->op, 2);
    text = put_hex(text, entry->flags, 2);
    *text++ = ' ';
    text = put_hex(text, entry->lba, 8);
    *text++ = ' ';
    text = put_hex(text, entry->length, 4);
    *text++ = ' ';
    if(entry->status == BotStatusPassed) {
        memcpy(text, "ok", 3);
        return;
    }
    if(entry->status == SCSI_LOG_CUT) {
        memcpy(text, "cut", 4);
        return;
    }
    if(entry->status == BotStatusPhaseError) {
        memcpy(text, "phase", 6);
        return;
    }
    text = put_hex(text, entry->key, 1);
    *text++ = '/';
    text = put_hex(text, entry->asc, 2);
    *text++ = '/';
    text = put_hex(text, entry->ascq, 2);
    *text = 0;
}
