#include "reader.h"

#include <stdio.h>
#include <string.h>

static void act(ReaderActions* out, ReaderActionKind kind) {
    out->action[out->count++] = (ReaderAction){.kind = kind};
}

// The glue's action for each of the lend's.
static const ReaderActionKind lend_kinds[] = {
    [LendActionCheckCard] = ReaderActionCheckCard,
    [LendActionMakeFiles] = ReaderActionMakeFiles,
    [LendActionUnmount] = ReaderActionUnmount,
    [LendActionRead] = ReaderActionRead,
    [LendActionWrite] = ReaderActionWrite,
    [LendActionUsbSave] = ReaderActionUsbSave,
    [LendActionUsbUnlock] = ReaderActionUsbUnlock,
    [LendActionUsbSwitch] = ReaderActionUsbSwitch,
    [LendActionUsbLock] = ReaderActionUsbLock,
    [LendActionUsbCheck] = ReaderActionUsbCheck,
    [LendActionUsbRestore] = ReaderActionUsbRestore,
    [LendActionMount] = ReaderActionMount,
    [LendActionExit] = ReaderActionExit,
};

// The event that answers each of the lend's actions. ReaderEventConfigured
// answers none, so its value, 0, marks the actions without an answer.
static const ReaderEventKind answers[] = {
    [LendActionCheckCard] = ReaderEventChecked,
    [LendActionMakeFiles] = ReaderEventFilesMade,
    [LendActionUnmount] = ReaderEventUnmount,
    [LendActionRead] = ReaderEventCard,
    [LendActionWrite] = ReaderEventCard,
    [LendActionUsbSwitch] = ReaderEventSwitch,
    [LendActionUsbCheck] = ReaderEventUsbCheck,
    [LendActionMount] = ReaderEventMount,
    [LendActionExit] = ReaderEventConfigured,
};

// The answer to each of the lend's card calls that waited for the transport's
// and is never made, as the card left or came back meanwhile (D9, rule 6; F2):
// a failed read or write, a storage call that wasn't made. The lend, which
// heard of the card first, takes it as stale.
static const LendEvent not_made[] = {
    [LendActionMakeFiles] = {.type = LendEventFilesMade},
    [LendActionUnmount] = {.type = LendEventUnmount, .unmount = LendUnmountNotReady},
    [LendActionRead] = {.type = LendEventBlocks},
    [LendActionWrite] = {.type = LendEventBlocks},
    [LendActionMount] = {.type = LendEventMount},
};

// answered says whether an event answers the lend's action that the glue
// was given, and if so, that it has its answer.
static bool answered(Reader* reader, ReaderEventKind kind) {
    if(!reader->asking || reader->answer != kind) return false;
    reader->asking = false;
    return true;
}

static void bot(Reader* reader, BotEvent event, uint32_t now, ReaderActions* out);

// lend_action carries one of the lend's actions out, or hands it to the glue.
static void lend_action(Reader* reader, LendAction action, Fat32Action io, ReaderActions* out) {
    switch(action) {
    case LendActionOffer:
        reader->offered = true;
        scsi_offer(&reader->scsi, reader->lend.blocks, reader->lend.read_only);
        return;
    case LendActionWithdraw:
        reader->offered = false;
        scsi_remove(&reader->scsi);
        // A card call that waits is never made: its command ends as if the
        // card were gone.
        if(reader->bot_waiting) {
            reader->bot_waiting = false;
            bot(reader, (BotEvent){.kind = BotEventCard, .id = reader->bot_wait_id, .card = BotCardRemoved},
                reader->lend.now, out);
        }
        return;
    case LendActionMakeFiles:
    case LendActionUnmount:
    case LendActionRead:
    case LendActionWrite:
    case LendActionMount:
    case LendActionExit:
        // The card and the block buffer are the transport's until its call
        // ends, and the app exits only after it.
        if(reader->bot_card) {
            reader->waiting = true;
            reader->wait = action;
            reader->wait_io = io;
            return;
        }
        if(action != LendActionExit) break;
        // A debug build shows the SCSI log first, if the Mac sent a command.
        if(scsi_log_count(&reader->scsi) > 0) {
            reader->log = true;
            return;
        }
        reader->exited = true;
        break;
    case LendActionUsbSwitch:
        // USB runs our device from here on, unless the switch fails: the Mac
        // may enumerate it before the glue reports the answer.
        reader->usb = true;
        break;
    case LendActionUsbRestore:
        // USB no longer runs our device: the transport stops where it is, and a
        // late card result goes nowhere.
        reader->usb = false;
        bot(reader, (BotEvent){.kind = BotEventBusReset}, reader->lend.now, out);
        break;
    default:
        break;
    }
    if(answers[action] != ReaderEventConfigured) {
        reader->asking = true;
        reader->answer = answers[action];
    }
    ReaderAction glue = {.kind = lend_kinds[action]};
    if(action == LendActionRead || action == LendActionWrite) {
        glue.data = io.data;
        glue.block = io.block;
        glue.count = io.count;
    }
    out->action[out->count++] = glue;
}

static void lend_actions(Reader* reader, LendActions actions, ReaderActions* out) {
    for(size_t i = 0; i < actions.count; i++) lend_action(reader, actions.action[i], actions.card, out);
}

// The glue's action for each of the transport's but BotActionFinished.
static const ReaderActionKind bot_kinds[] = {
    [BotActionReceive] = ReaderActionReceive,
    [BotActionSend] = ReaderActionSend,
    [BotActionStallIn] = ReaderActionStallIn,
    [BotActionStallOut] = ReaderActionStallOut,
    [BotActionRead] = ReaderActionRead,
    [BotActionWrite] = ReaderActionWrite,
};

static void lend(Reader* reader, LendEvent event, uint32_t now, ReaderActions* out);

// presence tells the lend of a change of the card's presence: from a poll, or
// from a card call whose check found no card, which is a presence check too
// (reader.h). The lend's call that waits for the transport's card call was
// meant for the card as it was when asked: it is never made, as the card that
// is in when the transport's call ends may be another, or mounted by the
// storage service meanwhile (D9, rule 6). It is answered as not made, and the
// lend asks again when its rules allow. The exit still waits.
static void presence(Reader* reader, bool present, uint32_t now, ReaderActions* out) {
    // The lend hears only of a change.
    if(present == reader->present) return;
    reader->present = present;
    lend(reader, (LendEvent){.type = LendEventCard, .present = present}, now, out);
    if(reader->waiting && reader->wait != LendActionExit) {
        reader->waiting = false;
        lend(reader, not_made[reader->wait], now, out);
    }
}

// notices gives the lend the command layer's notices, as events, as soon as
// the command runs; and once the eject's CSW has gone out, that too. removed
// says that the transport's card call found the card gone.
static void notices(Reader* reader, bool finished, bool removed, uint32_t now, ReaderActions* out) {
    unsigned notices = scsi_finished(&reader->scsi);
    // Only for the medium that the lend offered.
    if(!reader->offered) notices = 0;
    if(notices & ScsiNoticeAccess) lend(reader, (LendEvent){.type = LendEventAccess}, now, out);
    if(notices & ScsiNoticePrevent) lend(reader, (LendEvent){.type = LendEventPrevent, .prevent = true}, now, out);
    if(notices & ScsiNoticeAllow) lend(reader, (LendEvent){.type = LendEventPrevent, .prevent = false}, now, out);
    if(notices & ScsiNoticeEject) {
        reader->eject = true;
        reader->eject_id = reader->bot.id;
        lend(reader, (LendEvent){.type = LendEventEject}, now, out);
    }
    if(notices & ScsiNoticeGone) {
        if(removed) {
            presence(reader, false, now, out);
        } else if(!reader->lend.ejected) {
            // An internal error of the transport (BOT 6.6.2): the card never
            // left, so it is offered again at once, as a new medium. Not
            // after the Mac's eject, which took the medium away for good.
            scsi_offer(&reader->scsi, reader->lend.blocks, reader->lend.read_only);
        }
    }
    if(finished && reader->eject && reader->bot.id == reader->eject_id) {
        reader->eject = false;
        lend(reader, (LendEvent){.type = LendEventEjectSent}, now, out);
    }
}

// The transport's events that end the command under way (bot.h): a Bulk-Only
// reset, a bus reset, a new configuration and an internal error.
static const bool ends_command[] = {
    [BotEventConfigured] = true,
    [BotEventBusReset] = true,
    [BotEventReset] = true,
    [BotEventInternalError] = true,
};

// bot gives the transport an event, and the glue its actions. The lend hears
// of the command's notices after them.
static void bot(Reader* reader, BotEvent event, uint32_t now, ReaderActions* out) {
    // An event that ends the command under way ends its card calls too: one
    // that waits is never made, as the next command may have put its own
    // bytes in the block buffer by then, and the result of one under way goes
    // nowhere (plan, command ids). The bulk endpoints are there from a
    // configuration until the next bus reset.
    if(ends_command[event.kind]) reader->bot_waiting = reader->bot_live = false;
    if(event.kind == BotEventConfigured) reader->configured = true;
    if(event.kind == BotEventBusReset) reader->configured = false;
    BotAction actions[BOT_ACTIONS];
    size_t count = bot_event(&reader->bot, event, actions);
    bool finished = false;
    for(size_t i = 0; i < count; i++) {
        const BotAction* action = &actions[i];
        if(action->kind == BotActionFinished) {
            finished = true;
            continue;
        }
        ReaderAction glue = {
            .kind = bot_kinds[action->kind],
            .data = action->data,
            .size = action->size,
            .block = action->lba,
            .count = action->count};
        if(action->kind == BotActionRead || action->kind == BotActionWrite) {
            if(reader->bot_card) {
                // A reset cut the command whose card call is still under way.
                reader->bot_waiting = true;
                reader->bot_wait = glue;
                reader->bot_wait_id = action->id;
                continue;
            }
            reader->bot_card = reader->bot_live = true;
            reader->bot_id = action->id;
        }
        out->action[out->count++] = glue;
    }
    // The command layer reports the medium gone after a card call only when
    // the call found the card gone.
    notices(reader, finished, event.kind == BotEventCard, now, out);
}

// usb gives the transport an event of USB's, while USB runs our device.
static void usb(Reader* reader, BotEvent event, uint32_t now, ReaderActions* out) {
    if(reader->usb) bot(reader, event, now, out);
}

// lend gives the lend an event, at the reader's clock.
static void lend(Reader* reader, LendEvent event, uint32_t now, ReaderActions* out) {
    event.now = now;
    lend_actions(reader, lend_step(&reader->lend, &event), out);
}

// how reads the app's argument (plan, Start).
static LendHow how(const char* argument) {
    if(argument && strcmp(argument, "lend") == 0) return LendHowReadWrite;
    if(argument && strcmp(argument, "lend-ro") == 0) return LendHowReadOnly;
    return LendHowAsk;
}

// screen gives what the screen shows now.
static ReaderScreen screen(const Reader* reader) {
    return (ReaderScreen){.log = reader->log, .first = reader->first, .texts = lend_screen(&reader->lend)};
}

static bool same(ReaderScreen a, ReaderScreen b) {
    return a.log == b.log && a.first == b.first && a.texts.text == b.texts.text && a.texts.note == b.texts.note &&
           a.texts.errors == b.texts.errors;
}

// draw asks the glue to draw a screen that changed, unless the last draw was
// less than READER_DRAW_MS ago: then a later event draws it.
static void draw(Reader* reader, uint32_t now, ReaderActions* out) {
    ReaderScreen shown = screen(reader);
    if(same(shown, reader->drawn)) return;
    if((uint32_t)(now - reader->drawn_at) < READER_DRAW_MS) return;
    reader->drawn = shown;
    reader->drawn_at = now;
    act(out, ReaderActionDraw);
}

// page takes a button on the log's screen: Up and Down page through the log,
// and Back exits.
static void page(Reader* reader, LendButton button, ReaderActions* out) {
    uint32_t count = scsi_log_count(&reader->scsi);
    if(button == LendButtonUp && reader->first > 0) reader->first -= READER_LOG_LINES;
    if(button == LendButtonDown && reader->first + READER_LOG_LINES < count) reader->first += READER_LOG_LINES;
    if(button == LendButtonBack) {
        reader->exited = true;
        act(out, ReaderActionExit);
    }
}

ReaderSetup reader_setup(const uint8_t setup[BOT_SETUP_SIZE]) {
    // A class request to an interface: the transport's (BOT 3).
    if((setup[0] & 0x7f) == 0x21) {
        static const ReaderSetup requests[] = {
            [BotRequestStall] = ReaderSetupStall,
            [BotRequestMaxLun] = ReaderSetupMaxLun,
            [BotRequestReset] = ReaderSetupReset,
        };
        return requests[bot_request(setup)];
    }
    // CLEAR_FEATURE (ENDPOINT_HALT) of a bulk endpoint, every field as USB 2.0
    // 9.4.1 has it.
    static const uint8_t clear_in[BOT_SETUP_SIZE] = {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_IN, 0, 0, 0};
    static const uint8_t clear_out[BOT_SETUP_SIZE] = {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_OUT, 0, 0, 0};
    if(memcmp(setup, clear_in, BOT_SETUP_SIZE) == 0) return ReaderSetupClearHaltIn;
    if(memcmp(setup, clear_out, BOT_SETUP_SIZE) == 0) return ReaderSetupClearHaltOut;
    return ReaderSetupOther;
}

ReaderActions reader_start(
    Reader* reader,
    const char* argument,
    uint8_t buffer[READER_BUFFER_SIZE],
    ScsiLogEntry* log,
    uint32_t log_size,
    uint32_t now) {
    ReaderActions out = {0};
    // A card is in and USB power is there, until a poll says otherwise.
    *reader = (Reader){.present = true, .plugged = true};
    scsi_init(&reader->scsi, buffer, READER_BUFFER_SIZE);
    scsi_log_init(&reader->scsi, log, log_size);
    bot_init(&reader->bot, scsi_commands(&reader->scsi), buffer, READER_BUFFER_SIZE);
    lend_actions(reader, lend_start(&reader->lend, how(argument), buffer), &out);
    reader->drawn = screen(reader);
    reader->drawn_at = now;
    act(&out, ReaderActionDraw);
    return out;
}

// answer gives the lend the glue's answer to one of its actions.
static void answer(Reader* reader, const ReaderEvent* event, ReaderActions* out) {
    // A storage call that the glue didn't make, as it found no card: that
    // check is a poll too. The lend hears of the card first, and so takes the
    // answer as stale (D9, rule 6).
    if(event->no_card) presence(reader, false, event->now, out);
    LendEvent answer;
    switch(event->kind) {
    case ReaderEventChecked:
        // The check asks the card-detect pin, as a poll does: a change that it
        // finds reaches the lend first, as from a poll (D9, rule 1).
        presence(reader, event->present, event->now, out);
        answer = (LendEvent){.type = LendEventChecked, .present = event->present};
        break;
    case ReaderEventFilesMade:
        answer = (LendEvent){.type = LendEventFilesMade};
        break;
    case ReaderEventUnmount:
        answer = (LendEvent){.type = LendEventUnmount, .unmount = event->unmount, .blocks = event->blocks};
        break;
    case ReaderEventMount:
        answer = (LendEvent){.type = LendEventMount, .ok = event->ok};
        break;
    case ReaderEventSwitch:
        answer = (LendEvent){.type = LendEventSwitch, .ok = event->ok};
        break;
    default: // ReaderEventUsbCheck
        // Another interface took over: the transport stops where it is, so that
        // a late card result sends nothing to endpoints that are gone. The lend
        // then switches back.
        if(event->usb == LendUsbOther) bot(reader, (BotEvent){.kind = BotEventBusReset}, event->now, out);
        answer = (LendEvent){.type = LendEventUsbCheck, .usb = event->usb};
        break;
    }
    lend(reader, answer, event->now, out);
}

ReaderActions reader_event(Reader* reader, const ReaderEvent* event) {
    ReaderActions out = {0};
    if(reader->exited) return out;
    switch(event->kind) {
    case ReaderEventConfigured:
        usb(reader, (BotEvent){.kind = BotEventConfigured}, event->now, &out);
        break;
    case ReaderEventBusReset:
        usb(reader, (BotEvent){.kind = BotEventBusReset}, event->now, &out);
        break;
    case ReaderEventReset:
        usb(reader, (BotEvent){.kind = BotEventReset}, event->now, &out);
        break;
    case ReaderEventClearHaltIn:
        usb(reader, (BotEvent){.kind = BotEventClearHaltIn}, event->now, &out);
        break;
    case ReaderEventClearHaltOut:
        usb(reader, (BotEvent){.kind = BotEventClearHaltOut}, event->now, &out);
        break;
    case ReaderEventReceived:
        usb(reader, (BotEvent){.kind = BotEventReceived, .size = event->size}, event->now, &out);
        break;
    case ReaderEventSent:
        usb(reader, (BotEvent){.kind = BotEventSent}, event->now, &out);
        break;
    case ReaderEventLost:
        // An internal error stalls both bulk endpoints (BOT 6.6.2), which our
        // device has only while configured: before that, after a bus reset or
        // the interface's deinit, they may be another interface's. The next
        // configuration starts the transport afresh anyway.
        if(reader->configured) bot(reader, (BotEvent){.kind = BotEventInternalError}, event->now, &out);
        break;
    case ReaderEventSuspend:
        lend(reader, (LendEvent){.type = LendEventSuspend}, event->now, &out);
        break;
    case ReaderEventResume:
        lend(reader, (LendEvent){.type = LendEventResume}, event->now, &out);
        break;
    case ReaderEventPresence:
        presence(reader, event->present, event->now, &out);
        break;
    case ReaderEventCable:
        if(event->plugged == reader->plugged) break;
        reader->plugged = event->plugged;
        lend(reader, (LendEvent){.type = LendEventCable, .plugged = event->plugged}, event->now, &out);
        break;
    case ReaderEventTick:
        lend(reader, (LendEvent){.type = LendEventTick}, event->now, &out);
        break;
    case ReaderEventPress:
        if(reader->log) {
            page(reader, event->button, &out);
            break;
        }
        lend(reader, (LendEvent){.type = LendEventPress, .button = event->button}, event->now, &out);
        break;
    case ReaderEventRelease:
        lend(reader, (LendEvent){.type = LendEventRelease, .button = event->button}, event->now, &out);
        break;
    case ReaderEventCard:
        if(reader->bot_card) {
            reader->bot_card = false;
            bool live = reader->bot_live;
            bot(reader, (BotEvent){.kind = BotEventCard, .id = reader->bot_id, .card = event->card}, event->now, &out);
            // A medium error for the Mac, counted on the screen; none for the
            // result of a command that a reset ended, which goes nowhere.
            if(live && event->card == BotCardFailed) lend(reader, (LendEvent){.type = LendEventCardError}, event->now, &out);
            // Its check found no card, even for a medium that isn't offered.
            if(event->card == BotCardRemoved) presence(reader, false, event->now, &out);
            // The lend's card action that waited for it.
            if(reader->waiting) {
                reader->waiting = false;
                lend_action(reader, reader->wait, reader->wait_io, &out);
            }
            // The transport's call that waited for it.
            if(reader->bot_waiting) {
                reader->bot_waiting = false;
                reader->bot_card = reader->bot_live = true;
                reader->bot_id = reader->bot_wait_id;
                out.action[out.count++] = reader->bot_wait;
            }
        } else if(answered(reader, ReaderEventCard)) {
            // A card that is gone makes the read stale: the lend hears that first.
            if(event->card == BotCardRemoved) presence(reader, false, event->now, &out);
            lend(reader, (LendEvent){.type = LendEventBlocks, .ok = event->card == BotCardOk}, event->now, &out);
        }
        break;
    case ReaderEventChecked:
    case ReaderEventFilesMade:
    case ReaderEventUnmount:
    case ReaderEventMount:
    case ReaderEventSwitch:
    case ReaderEventUsbCheck:
        // An answer counts only as the answer to what the glue was asked.
        if(answered(reader, event->kind)) answer(reader, event, &out);
        break;
    }
    if(!reader->exited) draw(reader, event->now, &out);
    return out;
}

size_t reader_text(const Reader* reader, char* out, size_t size) {
    if(!reader->log) {
        TextsScreen texts = lend_screen(&reader->lend);
        return texts_screen(out, size, &texts);
    }
    // The log's page, a line per command: each takes SCSI_LOG_LINE_SIZE bytes
    // at most, with its line break or the closing zero. A page fits the
    // screen's rows, and a line one row, so that the glue never wraps it.
    _Static_assert(READER_LOG_LINES <= TEXTS_LINES, "a log page fits the screen");
    _Static_assert(SCSI_LOG_LINE_SIZE - 1 <= TEXTS_LINE_CHARS, "a log line fits a row");
    char lines[READER_LOG_LINES * SCSI_LOG_LINE_SIZE] = "";
    char* end = lines;
    uint32_t count = scsi_log_count(&reader->scsi);
    for(uint32_t i = reader->first; i < reader->first + READER_LOG_LINES && i < count; i++) {
        if(end > lines) *end++ = '\n';
        scsi_log_line(&reader->scsi, i, end);
        end += strlen(end);
    }
    // Called as a function, not through the C library's checking macro, as in
    // texts.c: the macro's folded branches would count as untested.
    return (size_t)(snprintf)(out, size, "%s", lines);
}
