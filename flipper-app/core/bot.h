// The wrappers of USB Mass Storage Class Bulk-Only Transport 1.0 (BOT): the
// command block wrapper (CBW) that the host sends, and the command status
// wrapper (CSW) that the device answers with. Their fields are little endian.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define BOT_CBW_SIZE 31
#define BOT_CSW_SIZE 13
#define BOT_CB_SIZE  16

// What a CBW is worth (BOT 6.2). The device may only run a meaningful one.
// Whether it came at the right time, after a CSW or a reset, is up to the
// transport.
typedef enum {
    // Not 31 bytes, or not the signature 43425355h (6.2.1).
    BotCbwInvalid,
    // A reserved bit set, a LUN other than 0, or a CB length outside 1-16 (6.2.2).
    BotCbwNotMeaningful,
    BotCbwMeaningful,
} BotCbwCheck;

// The data that the host expects (5.1).
typedef enum {
    BotDataNone, // dCBWDataTransferLength is 0: the direction bit doesn't count
    BotDataIn, // from the device to the host
    BotDataOut, // from the host to the device
} BotData;

typedef struct {
    uint32_t tag; // only to be copied into the CSW (6.2)
    uint32_t length; // dCBWDataTransferLength
    BotData data;
    uint8_t cb_length; // 1 to 16 in a meaningful CBW, otherwise 0
    uint8_t cb[BOT_CB_SIZE]; // the command block; bytes past cb_length are 0
} BotCbw;

// The status of a CSW (5.2). Values from 3 on are reserved.
typedef enum {
    BotStatusPassed = 0,
    BotStatusFailed = 1,
    BotStatusPhaseError = 2,
} BotStatus;

// bot_cbw_parse checks what the host sent. For a valid CBW it fills cbw: all of
// it if the CBW is meaningful, otherwise all but the command block. An invalid
// CBW leaves cbw as it was.
BotCbwCheck bot_cbw_parse(BotCbw* cbw, const uint8_t* bytes, size_t size);

// bot_csw_build writes a CSW. It refuses a reserved status and then writes
// nothing.
bool bot_csw_build(uint8_t csw[BOT_CSW_SIZE], uint32_t tag, uint32_t residue, BotStatus status);

// The class requests of BOT 3 come to the glue's control callback as the 8
// bytes of a setup packet (USB 2.0 9.3).
#define BOT_SETUP_SIZE 8
// The answer to Get Max LUN: one logical unit, number 0 (3.2).
#define BOT_MAX_LUN 0

typedef enum {
    // Not a request of this class and interface, or a field that doesn't fit:
    // a request error, which stalls the control pipe (USB 2.0 9.2.7).
    BotRequestStall,
    // Get Max LUN (3.2): answer with the one byte BOT_MAX_LUN.
    BotRequestMaxLun,
    // Bulk-Only Mass Storage Reset (3.1): give the transport BotEventReset,
    // then end the request's status stage.
    BotRequestReset,
} BotRequest;

// bot_request says how to answer a class request. It keeps no state, so the
// glue may call it in its control callback.
BotRequest bot_request(const uint8_t setup[BOT_SETUP_SIZE]);

// The transport (BOT 5.3 and 6) runs one command at a time through its three
// stages, the CBW, the data and the CSW, between the USB glue and a command
// layer. The glue gives it events and carries out the actions it returns. It
// never waits, and its state is the plain struct Bot, which the caller owns.

// What the command layer means to move for a command: the device's side of
// the thirteen cases (6.7), Dn, Di or Do.
typedef struct {
    BotData data; // BotDataNone, BotDataIn or BotDataOut
    uint32_t length; // the bytes it means to move; a length of 0 means Dn
} BotPlan;

// How a card call ended.
typedef enum {
    BotCardOk,
    BotCardFailed, // the card couldn't read or write
    BotCardRemoved, // there is no card
} BotCard;

typedef enum {
    BotStepSend, // send the buffer's first size bytes as Data-In
    BotStepReceive, // receive the next size bytes of Data-Out into the buffer
    BotStepRead, // read count blocks from lba into the buffer
    BotStepWrite, // write count blocks at lba from the buffer
    BotStepDone, // the command is over, with status
} BotStepKind;

typedef struct {
    BotStepKind kind;
    uint32_t size; // Send and Receive
    uint32_t lba, count; // Read and Write
    BotStatus status; // Done: BotStatusPassed or BotStatusFailed
    // Done: the bytes of relevant data that the command sent or took, for
    // the CSW's residue (5.2): the host's length minus these.
    uint32_t processed;
} BotStep;

// The command layer. Its steps keep to these rules, or the transport stops
// the command as an internal error (6.6.2):
// - a Send only in a Data-In plan, a Receive only in a Data-Out plan, never 0
//   bytes, never more than the buffer at once, nor more in all than the plan;
// - every Receive, and every Send but one that ends the plan's data, is a
//   whole number of packets (DESCRIPTORS_PACKET_SIZE);
// - a Read only in a Data-In plan, of at least one block and no more than
//   the buffer holds (BOT_BLOCK_SIZE);
// - a Write only right after a Receive, of exactly the blocks it brought;
// - Done has status Passed or Failed, and counts no more bytes than moved.
typedef struct {
    void* context;
    // plan says what the command block means to move. It changes nothing, as
    // the transport may still refuse the command (a phase error, 6.7).
    BotPlan (*plan)(void* context, const uint8_t* cb, uint8_t cb_length);
    // start runs the command and gives its first step.
    BotStep (*start)(void* context, const uint8_t* cb, uint8_t cb_length);
    // next gives the step after one that ended: card says how a Read or a
    // Write ended, and is BotCardOk after a Send or a Receive.
    BotStep (*next)(void* context, BotCard card);
    // phase_error says that the transport didn't run a command, whose data
    // the host and the device disagree on (6.7): its CSW has status 02h.
    void (*phase_error)(void* context, const uint8_t* cb, uint8_t cb_length);
    // fault says that the transport met an internal error (6.6.2) and
    // stalled both endpoints until the reset recovery: the command under
    // way, if any, ended without a CSW.
    void (*fault)(void* context);
    // reset says that a bus reset or a new configuration reset the device:
    // the command under way, if any, ended without a CSW.
    void (*reset)(void* context);
} BotCommands;

#define BOT_BLOCK_SIZE 512

typedef enum {
    BotEventConfigured, // the host set the configuration (USB 2.0 9.4.7)
    BotEventBusReset, // a bus reset, or the configuration set to 0
    BotEventReceived, // the packet that BotActionReceive asked for: size bytes
    BotEventSent, // the packet that BotActionSend armed went out
    BotEventReset, // a Bulk-Only Mass Storage Reset (3.1)
    BotEventClearHaltIn, // Clear Feature HALT on Bulk-In (USB 2.0 9.4.1)
    BotEventClearHaltOut, // the same on Bulk-Out
    BotEventCard, // the card call with id ended with card
    BotEventInternalError, // for example a signal that the glue lost (6.6.2)
} BotEventKind;

typedef struct {
    BotEventKind kind;
    uint32_t size; // BotEventReceived
    uint32_t id; // BotEventCard
    BotCard card; // BotEventCard
} BotEvent;

typedef enum {
    // Read one Bulk-Out packet into data, at most size bytes. Until the glue
    // reads it, the endpoint answers NAK. BotEventReceived follows.
    BotActionReceive,
    // Arm one Bulk-In packet of size bytes from data. BotEventSent follows.
    BotActionSend,
    BotActionStallIn, // halt the Bulk-In endpoint
    BotActionStallOut, // halt the Bulk-Out endpoint
    // Read count blocks from lba into data, the buffer, or write them from it.
    // BotEventCard with the same id follows.
    BotActionRead,
    BotActionWrite,
    // A command's CSW went out. Nothing for the glue to do; after an eject,
    // the lend may end now.
    BotActionFinished,
} BotActionKind;

typedef struct {
    BotActionKind kind;
    uint8_t* data; // Receive, Send, Read and Write
    uint32_t size; // Receive and Send
    uint32_t id, lba, count; // Read and Write
} BotAction;

// The most actions that one event returns.
#define BOT_ACTIONS 4

typedef struct {
    BotCommands commands;
    uint8_t* buffer;
    uint32_t buffer_size;
    int stage;
    // The id of the command under way, in its card calls. Each command starts
    // a new one, so after a reset, a bus reset or a new configuration a late
    // card result never answers the next command: it is dropped when its id
    // isn't current, or when no card call is under way.
    uint32_t id;
    BotCbw cbw; // the command
    BotPlan plan; // what the command layer means to move
    // Bytes of the host's data stage moved so far, zeros and dropped bytes
    // included; bytes of the command's own data moved so far.
    uint32_t done, moved;
    // The Send or Receive under way: its size, the bytes of it moved, and the
    // size of the packet armed or asked for.
    uint32_t step, offset, asked;
    BotStatus status; // for the CSW
    uint32_t processed; // for the CSW's residue
    // Until the reset recovery: the endpoints still to be cleared, and
    // whether the Bulk-Only Mass Storage Reset came.
    bool halt_in, halt_out, reset_seen;
    // A CBW, or a packet of Data-Out to drop. 64 bytes: DESCRIPTORS_PACKET_SIZE.
    uint8_t packet[64];
    uint8_t csw[BOT_CSW_SIZE];
} Bot;

// bot_init starts a transport, unconfigured, over the caller's buffer, which
// it shares with the command layer.
void bot_init(Bot* bot, BotCommands commands, uint8_t* buffer, uint32_t size);
// bot_event takes an event and returns how many actions it wrote, at most
// BOT_ACTIONS, for the glue to carry out in order.
size_t bot_event(Bot* bot, BotEvent event, BotAction actions[BOT_ACTIONS]);
