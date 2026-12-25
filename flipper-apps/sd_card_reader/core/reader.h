// The SD Card Reader's core in one piece (plan U5, decision D4): it owns the
// transport (bot.h) with its command layer (scsi.h) and the SCSI log, and the
// lending machine (lend.h) with the FAT32 module inside it, and routes between
// them. The glue turns what happens into events and carries out the actions
// that come back, in order, reporting each result as a later event. Nothing
// here waits, and nothing comes from the heap: the state is the plain struct
// Reader, which the glue owns, as it owns the block buffer and the log.
//
// What the glue does that the reader can't (plan, the glue; firmware notes
// A6):
// - It gives a Bulk-Only reset, a bus reset, a new configuration and its
//   interface's deinit (ReaderEventBusReset) before any other USB signal that
//   waits, and on each of them it drops a Bulk-In packet that is armed but
//   not yet sent.
// - It reports suspend and resume only from the state callback that it sets
//   once the switch to our device has returned: the old mode's suspend during
//   the switch is not the Mac's, and never comes as ReaderEventSuspend.
// - It polls the card's presence every 100 ms and right before it gives
//   ReaderEventReceived, so that each command finds the card as it is (plan:
//   "before every command and every 100 ms"). Right before each card call it
//   checks again: with no card, it reports the call BotCardRemoved without
//   making it; a call that fails with the card in is BotCardFailed, never
//   BotCardRemoved. The reader takes BotCardRemoved as a poll that found no
//   card: the next poll that finds one tells the lend that the card came
//   back (D9). ReaderActionCheckCard asks the card-detect pin too, and its
//   answer counts as a poll. So does each storage call: right before it, the
//   glue checks the pin, and with no card it makes no call and answers with
//   .no_card and nothing else (D9, rule 6).
// - It makes no storage call of its own while the reader runs: it polls the
//   card's presence with the HAL, not the storage service. The storage
//   service checks the card only once a second passes with no storage call,
//   and only that check mounts a card that it saw gone (D9; firmware notes
//   C3). So the lend's storage calls, which the glue makes as asked, are the
//   only ones: a card that comes back gets none until it has been back
//   LEND_SETTLE_MS with none (D9, rule 1), and by then the service has
//   mounted it if it saw it gone, and won't later while it stays in.
// - It carries ReaderActionMount out as two storage calls: the card's status,
//   then the mount unless the card is mounted already (D9, rule 4). The
//   service's own mount may have come first. The answer is ok if the card
//   ends up mounted.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "bot.h"
#include "descriptors.h"
#include "fat32.h"
#include "lend.h"
#include "scsi.h"
#include "texts.h"

// The block buffer of 8 blocks (the plan's memory budget).
#define READER_BUFFER_SIZE FAT32_BUFFER_SIZE

// The screen is drawn at most this often, because the display shares the SD
// card's SPI bus (plan, the glue: at most twice a second).
#define READER_DRAW_MS 500

// The SCSI log's lines on a page of its screen, which a debug build shows
// after a lend (plan, the glue).
#define READER_LOG_LINES 6

// The glue's text buffer for reader_text: every screen fits whole, each text
// with any note and the largest error count, and a page of the log.
#define READER_TEXT_SIZE 288

// What a screen shows: the lend's screen, or the SCSI log's page from its
// line first.
typedef struct {
    bool log;
    uint32_t first;
    TextsScreen texts;
} ReaderScreen;

// What the glue does, and the event that reports how it ended, if any. The
// glue carries the actions out in order; a card read or write moves its data
// when the glue carries it out, and only its result may come later.
typedef enum {
    // USB, on the endpoints of descriptors.h.
    ReaderActionReceive, // read one Bulk-Out packet into .data, .size at most: ReaderEventReceived
    ReaderActionSend, // arm one Bulk-In packet of .size bytes from .data: ReaderEventSent
    ReaderActionStallIn, // halt Bulk-In
    ReaderActionStallOut, // halt Bulk-Out
    // The card.
    ReaderActionRead, // .count blocks from .block into .data: ReaderEventCard
    ReaderActionWrite, // .count blocks from .data to .block: ReaderEventCard
    ReaderActionCheckCard, // is a card in the Flipper? ReaderEventChecked
    // Make the empty files /.metadata_never_index and /.fseventsd/no_log if
    // they are missing: ReaderEventFilesMade.
    ReaderActionMakeFiles,
    ReaderActionUnmount, // ReaderEventUnmount
    ReaderActionMount, // the status, then the mount unless mounted (above): ReaderEventMount
    // USB's mode.
    ReaderActionUsbSave, // remember USB's mode
    ReaderActionUsbUnlock,
    ReaderActionUsbSwitch, // to the reader's device: ReaderEventSwitch
    ReaderActionUsbLock,
    ReaderActionUsbCheck, // is USB still the reader's and locked? ReaderEventUsbCheck
    ReaderActionUsbRestore, // switch USB back to the saved mode
    // The app.
    ReaderActionDraw, // draw reader_text
    ReaderActionExit, // leave the app: the reader takes no more events
} ReaderActionKind;

typedef struct {
    ReaderActionKind kind;
    uint8_t* data; // Receive, Send, Read and Write
    uint32_t size; // Receive and Send
    uint32_t block, count; // Read and Write
} ReaderAction;

// The most actions one event gives, which the struct holds: the transport's
// for the event itself (BOT_ACTIONS); those of two steps of the lend
// (LEND_ACTIONS_MAX each, one glue action at most for each of the lend's), as
// a card result of the lend's, or a change of the card's presence while the
// lend's card call waits, from a poll or from the transport's card call that
// found no card, gives two, the card gone and then the blocks, or the
// change and then the answer of a call not made, and any other event one
// at most, since the notices of one event of the transport come from one
// command; the transport's for its call that waited
// once that call is made or, at a withdrawal, answered (BOT_ACTIONS); the
// lend's card action that waited (1); and a draw (1).
#define READER_ACTIONS (2 * BOT_ACTIONS + 2 * LEND_ACTIONS_MAX + 2)

typedef struct {
    size_t count;
    // Last, so that a write past the end leaves the struct.
    ReaderAction action[READER_ACTIONS];
} ReaderActions;

typedef enum {
    // USB, from the glue's callbacks.
    ReaderEventConfigured, // the host set the configuration (USB 2.0 9.4.7)
    // A bus reset, the configuration set to 0, or the interface's deinit,
    // when another USB mode takes over or the HAL re-inits ours (firmware
    // notes A6). The transport then arms and stalls nothing until the next
    // ReaderEventConfigured.
    ReaderEventBusReset,
    ReaderEventReset, // a Bulk-Only Mass Storage Reset (BOT 3.1)
    ReaderEventClearHaltIn, // Clear Feature HALT on Bulk-In (USB 2.0 9.4.1)
    ReaderEventClearHaltOut, // the same on Bulk-Out
    ReaderEventReceived, // .size: the Bulk-Out packet that ReaderActionReceive asked for
    ReaderEventSent, // the Bulk-In packet that ReaderActionSend armed went out
    ReaderEventLost, // a signal that the glue couldn't post (BOT 6.6.2)
    ReaderEventSuspend, // USB suspended, from the state callback set after the switch
    ReaderEventResume,
    // The Flipper, polled every 100 ms, and the card also before each received
    // packet; the lend hears of a change only.
    ReaderEventPresence, // .present: whether a card is in the Flipper
    ReaderEventCable, // .plugged: whether USB power is there
    ReaderEventTick, // the clock
    ReaderEventPress, // .button went down
    ReaderEventRelease, // .button came up
    // The answers to the actions.
    ReaderEventCard, // .card: how the card read or write ended, its presence checked first
    ReaderEventChecked, // .present
    ReaderEventFilesMade,
    ReaderEventUnmount, // .unmount, and .blocks
    ReaderEventMount, // .ok
    ReaderEventSwitch, // .ok
    ReaderEventUsbCheck, // .usb
} ReaderEventKind;

typedef struct {
    ReaderEventKind kind;
    uint32_t now; // the clock in milliseconds; it may wrap
    union {
        uint32_t size;
        BotCard card;
        bool present;
        bool plugged;
        bool ok;
        struct {
            LendUnmount unmount;
            uint32_t blocks; // with LendUnmountDone: the card's capacity in blocks
        };
        LendUsb usb;
        LendButton button;
    };
    // An answer to a storage call (ReaderEventFilesMade, ReaderEventUnmount,
    // ReaderEventMount): the glue found no card right before it, and made
    // none (above).
    bool no_card;
} ReaderEvent;

typedef struct {
    Bot bot;
    Scsi scsi;
    Lend lend;
    bool usb; // USB runs our device: its events go to the transport
    // The host configured our device since the last bus reset: only then
    // does the transport have bulk endpoints to stall.
    bool configured;
    bool offered; // the lend offered the medium: the notices go to the lend
    // The card's presence and USB power, as the glue last polled them.
    bool present, plugged;
    // The transport's card call is outstanding, with its id, and whether its
    // command still runs: a reset ends it, and the transport then drops the
    // call's result.
    bool bot_card, bot_live;
    uint32_t bot_id;
    // The card call of the transport's next command, after a reset cut the
    // last one, waits for that one to end, with its id.
    bool bot_waiting;
    ReaderAction bot_wait;
    uint32_t bot_wait_id;
    // The lend's action that the glue is to answer, by the event that answers
    // it. Other answers are dropped.
    bool asking;
    ReaderEventKind answer;
    // A card action of the lend's waits for that call to end: one card call at
    // a time, and both use the one block buffer.
    bool waiting;
    LendAction wait;
    Fat32Action wait_io;
    // After the lend: the SCSI log's screen, from its line first, until Back.
    bool log;
    uint32_t first;
    // The app exits: the reader takes no more events.
    bool exited;
    // The screen last drawn, and when.
    ReaderScreen drawn;
    uint32_t drawn_at;
    // The lend heard of an eject: the CSW of the command with this id, the
    // transport's, ends the lend.
    bool eject;
    uint32_t eject_id;
} Reader;

// How the glue's control callback answers a setup packet (USB 2.0 9.3).
typedef enum {
    // Not the reader's: the USB stack answers it, as it answers the standard
    // requests.
    ReaderSetupOther,
    // A class request of the interface whose fields don't fit: stall it (BOT 3;
    // USB 2.0 9.2.7).
    ReaderSetupStall,
    // Get Max LUN: answer with the one byte BOT_MAX_LUN (BOT 3.2).
    ReaderSetupMaxLun,
    // Bulk-Only Mass Storage Reset: give the reader ReaderEventReset, then end
    // the status stage (BOT 3.1).
    ReaderSetupReset,
    // CLEAR_FEATURE (ENDPOINT_HALT) of Bulk-In or Bulk-Out: the glue takes the
    // halt off in the same request, as the USB stack would, unless a reset
    // recovery still waits for its Bulk-Only reset (BOT 5.3.4); then it gives
    // the reader ReaderEventClearHaltIn or ReaderEventClearHaltOut, so that the
    // transport halts the endpoint again during a reset recovery (BOT 6.6.1;
    // USB 2.0 9.4.1). The transport halts only for a reset recovery.
    ReaderSetupClearHaltIn,
    ReaderSetupClearHaltOut,
} ReaderSetup;

// reader_setup says how to answer a setup packet. It keeps no state, so the
// glue may call it in the USB interrupt.
ReaderSetup reader_setup(const uint8_t setup[BOT_SETUP_SIZE]);

// reader_start starts the reader as the app's argument says: "lend" lends the
// card at once, read-write, "lend-ro" read-only, and anything else, NULL
// included, shows the start screen (plan, Start). buffer is the glue's block
// buffer, and log the SCSI log's log_size entries, or NULL and 0 for none.
// now is the clock in milliseconds.
ReaderActions reader_start(
    Reader* reader,
    const char* argument,
    uint8_t buffer[READER_BUFFER_SIZE],
    ScsiLogEntry* log,
    uint32_t log_size,
    uint32_t now);

// reader_event takes one event and gives the actions it calls for, in order.
// The reader holds pointers into itself, so it stays where reader_start put
// it.
ReaderActions reader_event(Reader* reader, const ReaderEvent* event);

// reader_text writes what the screen shows, as snprintf does: at most size
// bytes, the closing zero included. It returns the whole text's length.
size_t reader_text(const Reader* reader, char* out, size_t size);
