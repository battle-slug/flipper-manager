// The SCSI commands that macOS sends to a USB disk: the command layer under
// the Bulk-Only transport (bot.h). One logical unit of 512-byte blocks. The
// sources are SPC-4 and SBC-3, through Seagate's SCSI Commands Reference
// Manual, and the plan's command table.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#include "bot.h"

// INQUIRY's names (decision D3), padded with spaces to 8, 16 and 4 bytes.
#define SCSI_VENDOR   "Flipper"
#define SCSI_PRODUCT  "SD Card Reader"
#define SCSI_REVISION "0.1"

#define SCSI_INQUIRY_SIZE 36 // the standard INQUIRY data
#define SCSI_SENSE_SIZE   18 // fixed-format sense data

// Sense data (SPC-4 4.5): the sense key, the additional sense code and its
// qualifier, and the INFORMATION field if valid: the block of a medium error.
typedef struct {
    uint8_t key, asc, ascq;
    bool valid;
    uint32_t information;
} ScsiSense;

// What the lend hears after each CSW, as bits (scsi_finished).
typedef enum {
    ScsiNoticeAccess = 1 << 0, // a READ (10) or WRITE (10) of at least one block
    ScsiNoticePrevent = 1 << 1, // PREVENT ALLOW MEDIUM REMOVAL: removal prevented
    ScsiNoticeAllow = 1 << 2, // PREVENT ALLOW MEDIUM REMOVAL: removal allowed
    ScsiNoticeEject = 1 << 3, // START STOP UNIT unloaded the medium
    ScsiNoticeGone = 1 << 4, // the card was gone when called: no medium now
} ScsiNotice;

// An entry of the SCSI log (the plan: debug builds show the last commands
// after a lend): 12 bytes.
typedef struct {
    uint32_t lba; // the LBA field, as the CDB's usual layout places it
    uint16_t length; // the transfer or allocation length, its low 16 bits
    uint8_t op, flags; // the operation code and byte 1
    uint8_t status; // the command's BotStatus, or SCSI_LOG_CUT
    uint8_t key, asc, ascq; // the sense data it left
} ScsiLogEntry;

// The status of a logged command that never ended: a reset or an internal
// error of the transport cut it off before its CSW. Its line says "cut".
#define SCSI_LOG_CUT 0xff

// A log line, "2800 000003E8 0001 5/21/00" at most, and its NUL: the longest
// line fits a row of the screen, TEXTS_LINE_CHARS (texts.h).
#define SCSI_LOG_LINE_SIZE 27

typedef struct {
    uint8_t* buffer; // shared with the transport
    uint32_t buffer_size;
    // The medium: whether one is offered now, and was ever, its size, and
    // whether the lend is read-only.
    bool present, offered, read_only;
    uint32_t blocks;
    // A unit attention waits: the card was offered again (SPC-4).
    bool attention;
    // The lend took the medium away (scsi_remove) since the command under
    // way started: it makes no further card call, even if the card is
    // offered again first.
    bool removed;
    bool prevented; // PREVENT ALLOW MEDIUM REMOVAL's last word
    unsigned notices; // ScsiNotice bits not yet taken
    ScsiSense sense; // of the last command, until REQUEST SENSE
    // The command under way: the step that next() follows, the bytes of a
    // reply's one Send, and for READ (10) and WRITE (10) the next block, the
    // blocks left, those of the card call under way, and the bytes moved.
    uint8_t phase;
    uint32_t reply;
    uint32_t lba, left, chunk, processed;
    // The log: its entries, how many, where the next goes, how many are
    // kept, and the entry of the command under way (none without a log).
    ScsiLogEntry* log;
    uint32_t log_size, log_next, log_count;
    ScsiLogEntry* logging;
} Scsi;

// scsi_init starts the command layer over the transport's buffer, which
// holds at least one block.
void scsi_init(Scsi* scsi, uint8_t* buffer, uint32_t size);
// scsi_commands gives the command layer for bot_init.
BotCommands scsi_commands(Scsi* scsi);
// scsi_offer shows the card to the Mac as a medium of blocks blocks. Each
// offer after the first brings a unit attention, once: the medium may have
// changed. A card of no blocks is no medium.
void scsi_offer(Scsi* scsi, uint32_t blocks, bool read_only);
// scsi_remove takes the medium away: NOT READY, MEDIUM NOT PRESENT. A READ
// (10) or WRITE (10) under way makes no further card call: it ends with that
// sense, after a card call that is under way.
void scsi_remove(Scsi* scsi);
// scsi_finished gives the notices of the commands since its last call, and
// clears them. The reader (reader.h) calls it after each event of the
// transport, so that the lend hears of a command as it runs, and tells the
// lend of an eject's CSW apart, once that has gone out.
unsigned scsi_finished(Scsi* scsi);
// scsi_log_init gives the log size entries, 0 for none, which is what
// scsi_init starts with.
void scsi_log_init(Scsi* scsi, ScsiLogEntry* entries, uint32_t size);
// scsi_log_count says how many commands the log keeps now.
uint32_t scsi_log_count(const Scsi* scsi);
// scsi_log_line writes the log's entry i, the oldest kept being 0, as a line
// of SCSI_LOG_LINE_SIZE bytes at most, or an empty line past the last.
void scsi_log_line(const Scsi* scsi, uint32_t i, char* line);
