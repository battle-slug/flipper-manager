#include "bot.h"

#include <string.h>

#include "descriptors.h"

#define CBW_SIGNATURE 0x43425355u
#define CSW_SIGNATURE 0x53425355u

// put_le32 writes a number least significant byte first, whatever the byte
// order of the processor.
static void put_le32(uint8_t* bytes, uint32_t value) {
    bytes[0] = (uint8_t)value;
    bytes[1] = (uint8_t)(value >> 8);
    bytes[2] = (uint8_t)(value >> 16);
    bytes[3] = (uint8_t)(value >> 24);
}

// get_le32 reads a number least significant byte first, whatever the byte
// order of the processor.
static uint32_t get_le32(const uint8_t* bytes) {
    return (uint32_t)bytes[0] | (uint32_t)bytes[1] << 8 | (uint32_t)bytes[2] << 16 |
           (uint32_t)bytes[3] << 24;
}

// get_le16 reads a 16-bit number least significant byte first.
static uint16_t get_le16(const uint8_t* bytes) {
    return (uint16_t)(bytes[0] | bytes[1] << 8);
}

BotCbwCheck bot_cbw_parse(BotCbw* cbw, const uint8_t* bytes, size_t size) {
    if(size != BOT_CBW_SIZE || get_le32(bytes) != CBW_SIGNATURE) return BotCbwInvalid;
    *cbw = (BotCbw){.tag = get_le32(bytes + 4), .length = get_le32(bytes + 8)};
    uint8_t flags = bytes[12], lun = bytes[13], cb_length = bytes[14];
    if(cbw->length > 0) cbw->data = (flags & 0x80) ? BotDataIn : BotDataOut;
    // Bits 5 to 0 of the flags and the high bits of the LUN and the CB length
    // are reserved. Bit 6 of the flags is obsolete, which isn't reserved.
    if((flags & 0x3f) != 0 || lun != 0 || cb_length < 1 || cb_length > BOT_CB_SIZE) {
        return BotCbwNotMeaningful;
    }
    cbw->cb_length = cb_length;
    memcpy(cbw->cb, bytes + 15, cb_length);
    return BotCbwMeaningful;
}

bool bot_csw_build(uint8_t csw[BOT_CSW_SIZE], uint32_t tag, uint32_t residue, BotStatus status) {
    if(status > BotStatusPhaseError) return false;
    put_le32(csw, CSW_SIGNATURE);
    put_le32(csw + 4, tag);
    put_le32(csw + 8, residue);
    csw[12] = (uint8_t)status;
    return true;
}

BotRequest bot_request(const uint8_t setup[BOT_SETUP_SIZE]) {
    // Both go to this interface, with wValue 0 (3.1, 3.2).
    if(get_le16(setup + 2) != 0 || get_le16(setup + 4) != DESCRIPTORS_INTERFACE) return BotRequestStall;
    uint16_t length = get_le16(setup + 6);
    // Class, interface, host to device; no data.
    if(setup[0] == 0x21 && setup[1] == 0xff && length == 0) return BotRequestReset;
    // Class, interface, device to host; one byte.
    if(setup[0] == 0xa1 && setup[1] == 0xfe && length == 1) return BotRequestMaxLun;
    return BotRequestStall;
}

// Where the transport is.
enum {
    StageUnconfigured,
    StageCommand, // a read asked for, for the CBW
    StageSend, // Data-In: the packets of a Send
    StageReceive, // Data-Out: the packets of a Receive
    StageCard, // a card call under way
    StagePad, // Data-In: zeros up to the host's length
    StageDrop, // Data-Out: the host's bytes past the command's, dropped
    StageRecovery, // both endpoints halted until the reset recovery
    StageStatus, // the CSW armed
};

// The actions that an event returns.
typedef struct {
    BotAction* actions;
    size_t count;
} Out;

static void act(Out* out, BotAction action) {
    out->actions[out->count++] = action;
}

// ask_cbw reads the next packet as a CBW (5.3.1).
static void ask_cbw(Bot* bot, Out* out) {
    bot->stage = StageCommand;
    bot->asked = DESCRIPTORS_PACKET_SIZE;
    act(out, (BotAction){.kind = BotActionReceive, .data = bot->packet, .size = DESCRIPTORS_PACKET_SIZE});
}

// stall halts both bulk endpoints until the reset recovery (5.3.4, 6.6.1).
static void stall(Bot* bot, Out* out) {
    bot->stage = StageRecovery;
    bot->halt_in = bot->halt_out = true;
    bot->reset_seen = false;
    act(out, (BotAction){.kind = BotActionStallIn});
    act(out, (BotAction){.kind = BotActionStallOut});
}

// clear_halt follows a Clear Feature HALT on one endpoint. Before the reset,
// the endpoint stays halted. After it, the recovery ends once both are clear.
static void clear_halt(Bot* bot, Out* out, bool* halt, BotActionKind again) {
    if(bot->stage != StageRecovery) return;
    if(!bot->reset_seen) {
        act(out, (BotAction){.kind = again});
        return;
    }
    *halt = false;
    if(!bot->halt_in && !bot->halt_out) ask_cbw(bot, out);
}

#define PACKET DESCRIPTORS_PACKET_SIZE
_Static_assert(sizeof(((Bot*)0)->packet) == PACKET, "Bot.packet holds one bulk packet");

static uint32_t min32(uint32_t a, uint32_t b) {
    return a < b ? a : b;
}

// send_csw arms the CSW, one short packet (5.3.3). Its residue is the host's
// length minus the bytes processed (5.2).
static void send_csw(Bot* bot, Out* out) {
    bot->stage = StageStatus;
    uint32_t residue = bot->cbw.length - bot->processed;
    (void)bot_csw_build(bot->csw, bot->cbw.tag, residue, bot->status);
    act(out, (BotAction){.kind = BotActionSend, .data = bot->csw, .size = BOT_CSW_SIZE});
}

// pad sends zeros until the host has its length (6.7.2), then the CSW.
static void pad(Bot* bot, Out* out) {
    uint32_t left = bot->cbw.length - bot->done;
    if(left == 0) {
        send_csw(bot, out);
        return;
    }
    bot->asked = min32(PACKET, left);
    act(out, (BotAction){.kind = BotActionSend, .data = bot->packet, .size = bot->asked});
}

// drop takes and drops the host's bytes until it sent its length (6.7.3),
// then sends the CSW.
static void drop(Bot* bot, Out* out) {
    uint32_t left = bot->cbw.length - bot->done;
    if(left == 0) {
        send_csw(bot, out);
        return;
    }
    bot->asked = min32(PACKET, left);
    act(out, (BotAction){.kind = BotActionReceive, .data = bot->packet, .size = bot->asked});
}

// finish ends the data stage as the host's direction asks, then the CSW.
static void finish(Bot* bot, Out* out) {
    if(bot->cbw.data == BotDataOut) {
        bot->stage = StageDrop;
        drop(bot, out);
        return;
    }
    bot->stage = StagePad;
    memset(bot->packet, 0, PACKET);
    pad(bot, out);
}

// send_packet arms the next packet of a Send: a whole one straight from the
// buffer, or the Send's last bytes in a packet filled with zeros up to 64
// bytes or the host's length, so that only the data stage's last packet is
// short (USB 2.0 5.8.3).
static void send_packet(Bot* bot, Out* out) {
    uint32_t left = bot->step - bot->offset;
    uint8_t* data = bot->buffer + bot->offset;
    bot->asked = PACKET;
    if(left < PACKET) {
        memcpy(bot->packet, data, left);
        memset(bot->packet + left, 0, PACKET - left);
        data = bot->packet;
        bot->asked = min32(PACKET, bot->cbw.length - bot->done);
    }
    act(out, (BotAction){.kind = BotActionSend, .data = data, .size = bot->asked});
}

// receive_packet asks for the next packet of a Receive.
static void receive_packet(Bot* bot, Out* out) {
    bot->asked = min32(PACKET, bot->step - bot->offset);
    act(out, (BotAction){.kind = BotActionReceive, .data = bot->buffer + bot->offset, .size = bot->asked});
}

// fits says whether a step keeps to the rules in bot.h.
static bool fits(const Bot* bot, BotStep step) {
    uint32_t left = bot->plan.length - bot->moved;
    switch(step.kind) {
    case BotStepSend:
        return bot->plan.data == BotDataIn && step.size > 0 && step.size <= left &&
               step.size <= bot->buffer_size && (step.size % PACKET == 0 || step.size == left);
    case BotStepReceive:
        return bot->plan.data == BotDataOut && step.size > 0 && step.size <= left &&
               step.size <= bot->buffer_size && step.size % PACKET == 0;
    case BotStepRead:
        return bot->plan.data == BotDataIn && step.count > 0 && step.count <= bot->buffer_size / BOT_BLOCK_SIZE;
    case BotStepWrite:
        // Right after a Receive, and exactly the blocks it brought: only the
        // host's data for those blocks reaches the card.
        return bot->stage == StageReceive && (uint64_t)step.count * BOT_BLOCK_SIZE == bot->step;
    case BotStepDone:
        return (step.status == BotStatusPassed || step.status == BotStatusFailed) &&
               step.processed <= bot->moved;
    }
    return false;
}

// internal_error stalls as for a CBW that isn't valid, and tells the command
// layer, for which the plan reports the medium gone (6.6.2).
static void internal_error(Bot* bot, Out* out) {
    stall(bot, out);
    bot->commands.fault(bot->commands.context);
}

// apply carries out a step of the command layer, or stalls if it breaks the
// rules: an internal error (6.6.2).
static void apply(Bot* bot, Out* out, BotStep step) {
    if(!fits(bot, step)) {
        internal_error(bot, out);
        return;
    }
    switch(step.kind) {
    case BotStepSend:
        bot->stage = StageSend;
        bot->step = step.size;
        bot->offset = 0;
        send_packet(bot, out);
        break;
    case BotStepReceive:
        bot->stage = StageReceive;
        bot->step = step.size;
        bot->offset = 0;
        receive_packet(bot, out);
        break;
    case BotStepRead:
    case BotStepWrite:
        bot->stage = StageCard;
        act(out, (BotAction){
            .kind = step.kind == BotStepRead ? BotActionRead : BotActionWrite,
            .data = bot->buffer, .id = bot->id, .lba = step.lba, .count = step.count});
        break;
    default: // BotStepDone: fits() lets no other kind through
        bot->status = step.status;
        bot->processed = step.processed;
        finish(bot, out);
        break;
    }
}

// next asks the command layer for its next step, once the last one ended.
static void next(Bot* bot, Out* out, BotCard card) {
    apply(bot, out, bot->commands.next(bot->commands.context, card));
}

// phase_error says whether the host and the device disagree on the data so
// that the command mustn't run: cases 2, 3, 7, 8, 10 and 13 (6.7).
static bool phase_error(const BotCbw* cbw, BotPlan plan) {
    if(plan.data == BotDataNone) return false; // Dn: cases 1, 4 and 9
    if(cbw->data != plan.data) return true; // 2, 3, 8 and 10
    return plan.length > cbw->length; // 7 and 13; otherwise 5, 6, 11 and 12
}

// command checks the packet that came as a CBW (6.2), then runs it, unless
// the host and the device disagree.
static void command(Bot* bot, Out* out, uint32_t size) {
    if(bot_cbw_parse(&bot->cbw, bot->packet, size) != BotCbwMeaningful) {
        stall(bot, out);
        return;
    }
    BotCommands* commands = &bot->commands;
    bot->plan = commands->plan(commands->context, bot->cbw.cb, bot->cbw.cb_length);
    if(bot->plan.length == 0) bot->plan.data = BotDataNone;
    bot->done = bot->moved = 0;
    bot->id++;
    if(phase_error(&bot->cbw, bot->plan)) {
        commands->phase_error(commands->context, bot->cbw.cb, bot->cbw.cb_length);
        bot->status = BotStatusPhaseError;
        bot->processed = 0;
        finish(bot, out);
        return;
    }
    apply(bot, out, commands->start(commands->context, bot->cbw.cb, bot->cbw.cb_length));
}

// sent follows a Bulk-In packet that went out.
static void sent(Bot* bot, Out* out) {
    switch(bot->stage) {
    case StageSend:
        bot->done += bot->asked;
        bot->offset += PACKET; // past the step's end after its last bytes
        if(bot->offset < bot->step) {
            send_packet(bot, out);
            return;
        }
        bot->moved += bot->step;
        next(bot, out, BotCardOk);
        break;
    case StagePad:
        bot->done += bot->asked;
        pad(bot, out);
        break;
    case StageStatus:
        act(out, (BotAction){.kind = BotActionFinished});
        ask_cbw(bot, out);
        break;
    default:
        break;
    }
}

// received follows a Bulk-Out packet of size bytes that came. A packet larger
// than asked for breaks the glue's rule: an internal error (6.6.2).
static void received(Bot* bot, Out* out, uint32_t size) {
    if(bot->stage != StageCommand && bot->stage != StageReceive && bot->stage != StageDrop) return;
    if(size > bot->asked) {
        internal_error(bot, out);
        return;
    }
    if(bot->stage == StageCommand) {
        command(bot, out, size);
        return;
    }
    bot->done += size;
    if(bot->stage == StageDrop) {
        drop(bot, out);
        return;
    }
    bot->offset += size;
    if(bot->offset < bot->step) {
        receive_packet(bot, out);
        return;
    }
    bot->moved += bot->step;
    next(bot, out, BotCardOk);
}

void bot_init(Bot* bot, BotCommands commands, uint8_t* buffer, uint32_t size) {
    *bot = (Bot){.commands = commands, .buffer = buffer, .buffer_size = size};
}

size_t bot_event(Bot* bot, BotEvent event, BotAction actions[BOT_ACTIONS]) {
    Out out = {actions, 0};
    switch(event.kind) {
    case BotEventConfigured:
        bot->commands.reset(bot->commands.context);
        ask_cbw(bot, &out);
        break;
    case BotEventBusReset:
        bot->commands.reset(bot->commands.context);
        bot->stage = StageUnconfigured;
        break;
    case BotEventReceived:
        received(bot, &out, event.size);
        break;
    case BotEventSent:
        sent(bot, &out);
        break;
    case BotEventReset:
        // The Bulk-Only Mass Storage Reset readies the device for the next
        // CBW (3.1), but stalls stay until their Clear Feature HALT.
        if(bot->stage == StageRecovery) {
            bot->reset_seen = true;
        } else if(bot->stage != StageUnconfigured) {
            ask_cbw(bot, &out);
        }
        break;
    case BotEventCard:
        if(bot->stage == StageCard && event.id == bot->id) next(bot, &out, event.card);
        break;
    case BotEventInternalError:
        internal_error(bot, &out);
        break;
    case BotEventClearHaltIn:
        clear_halt(bot, &out, &bot->halt_in, BotActionStallIn);
        break;
    case BotEventClearHaltOut:
        clear_halt(bot, &out, &bot->halt_out, BotActionStallOut);
        break;
    default:
        break;
    }
    return out.count;
}
