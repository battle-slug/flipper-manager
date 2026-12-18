#include "lend.h"

// The plan's seven lending steps, one function per state. Each takes the
// events it waits for and ignores the rest.

static void act(LendActions* out, LendAction action) {
    out->action[out->count++] = action;
}

// ask_card asks for a card action with an answer. A card that leaves before
// the answer makes the answer stale.
static void ask_card(Lend* lend, LendActions* out, LendAction action) {
    lend->moved = false;
    act(out, action);
}

static void stop(Lend* lend, TextId text) {
    lend->state = LendStateStopped;
    lend->stopped = text;
}

static void stop_app(Lend* lend, LendActions* out) {
    lend->state = LendStateExit;
    act(out, LendActionExit);
}

static bool pressed(const LendEvent* event, LendButton button) {
    return event->type == LendEventPress && event->button == button;
}

// held_for says whether a button that is down has been down long enough.
static bool held_for(bool down, uint32_t since, uint32_t now) {
    return down && (uint32_t)(now - since) >= LEND_HOLD_MS;
}

// check is step 1: is a card in?
static void check(Lend* lend, LendActions* out) {
    lend->state = LendStateCheck;
    ask_card(lend, out, LendActionCheckCard);
}

static void unmount(Lend* lend, LendActions* out) {
    lend->state = LendStateUnmount;
    ask_card(lend, out, LendActionUnmount);
}

// unmount_first asks for the unmount, and its 2 s start now.
static void unmount_first(Lend* lend, uint32_t now, LendActions* out) {
    lend->since = now;
    unmount(lend, out);
}

// take_usb is step 3: save USB's mode, unlock it and switch to our device.
static void take_usb(Lend* lend, LendActions* out) {
    lend->state = LendStateSwitch;
    act(out, LendActionUsbSave);
    act(out, LendActionUsbUnlock);
    act(out, LendActionUsbSwitch);
}

// card_io asks for the FAT32 module's read or write, and says whether it
// asked for one: once the module is done, it asks for none.
static bool card_io(Lend* lend, Fat32Action action, LendActions* out) {
    if(action.op == Fat32Done) return false;
    out->card = action;
    ask_card(lend, out, action.op == Fat32Read ? LendActionRead : LendActionWrite);
    return true;
}

// name_note maps the name step's result onto the lent screen (D8): nothing
// once the card is named, or already was; why the module left the name alone;
// that a read failed before the write, so the card is as it was; or that the
// write or its read-back failed, so the label's block may have changed.
static TextId name_note(const Fat32* fat) {
    if(fat->naming == Fat32Failed) {
        return fat->reason == Fat32ReasonReadError ? TextNameFailed : TextNameWriteFailed;
    }
    if(fat->naming != Fat32LeftAlone) return TextNone; // named, or named already
    if(fat->reason == Fat32ReasonNoVolume) return TextNameNoVolume;
    if(fat->reason == Fat32ReasonTwoLabels) return TextNameTwoLabels;
    // The root directory's first cluster holds no end, or no free slot.
    return TextNameNoRoom;
}

// name_io carries the name step on (D8): the module's next read or write, and
// once it is done, the note for the screen, then USB.
static void name_io(Lend* lend, Fat32Action action, LendActions* out) {
    if(card_io(lend, action, out)) return;
    lend->note = name_note(&lend->fat);
    take_usb(lend, out);
}

// offer gives the card to the Mac, unless the lend is ending, the Mac ejected
// it, the cable is out, USB isn't ours, or the card isn't the app's to give.
static void offer(Lend* lend, LendActions* out) {
    if(lend->offered || lend->ending || lend->ejected || lend->unplugged || lend->other ||
       lend->card_out || lend->card_back) {
        return;
    }
    lend->offered = true;
    lend->unoffered = false;
    act(out, LendActionOffer);
}

// lock_and_offer: USB is ours, so lock it and offer the card.
static void lock_and_offer(Lend* lend, LendActions* out) {
    act(out, LendActionUsbLock);
    offer(lend, out);
}

// withdraw: the Mac can't use the card any more.
static void withdraw(Lend* lend, LendActions* out) {
    if(!lend->offered) return;
    lend->offered = false;
    act(out, LendActionWithdraw);
}

// mount asks for the card's mount (step 7).
static void mount(Lend* lend, LendActions* out) {
    lend->state = LendStateMount;
    ask_card(lend, out, LendActionMount);
}

// bit_io carries the clean-shutdown read on (D4): the module's next read, and
// once it is done, the mount.
static void bit_io(Lend* lend, Fat32Action action, LendActions* out) {
    if(card_io(lend, action, out)) return;
    mount(lend, out);
}

// settled says whether a card that came back has been back long enough for
// its first storage call (D9, rule 1): the lend makes none before.
static bool settled(const Lend* lend, uint32_t now) {
    return (uint32_t)(now - lend->since) >= LEND_SETTLE_MS;
}

// settle mounts a card that came back once it has settled, and waits until
// then (D9, rule 3).
static void settle(Lend* lend, LendActions* out) {
    lend->state = LendStateSettle;
    if(settled(lend, lend->now)) mount(lend, out);
}

// swap_end ends a lend whose card left: one that is still out isn't mounted,
// and the screen shows text (D9, rule 5); one that is back is mounted without
// its bit once it has settled (rule 3).
static void swap_end(Lend* lend, TextId text, LendActions* out) {
    if(lend->card_out) {
        stop(lend, text);
    } else {
        lend->card_back = true;
        settle(lend, out);
    }
}

// give_back ends a lend (step 6): the medium goes, USB goes back, then the
// clean-shutdown bit is read before the mount (D4). After a swap, or for a
// returned card that the Mac never had, the bit isn't read (D9).
static void give_back(Lend* lend, LendActions* out) {
    withdraw(lend, out);
    act(out, LendActionUsbUnlock);
    act(out, LendActionUsbRestore);
    if(lend->card_out || lend->card_back || lend->unoffered) {
        swap_end(lend, TextDistrust, out);
    } else {
        lend->state = LendStateBit;
        bit_io(lend, fat32_clean(&lend->fat, lend->blocks, lend->buffer), out);
    }
}

// The start screen: Up and Down choose, OK lends, Back exits.
static void asking(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventPress) return;
    switch(event->button) {
    case LendButtonUp:
        lend->read_only = false;
        break;
    case LendButtonDown:
        lend->read_only = true;
        break;
    case LendButtonOk:
        check(lend, out);
        break;
    case LendButtonBack:
        stop_app(lend, out);
        break;
    }
}

// begin asks for step 2's first storage call: in a read-write lend the files
// go first, while the Flipper has the card; otherwise the unmount. A card that
// came back has settled by then (D9, rule 1).
static void begin(Lend* lend, LendActions* out) {
    lend->card_back = false;
    if(lend->read_only) {
        unmount_first(lend, lend->now, out);
    } else {
        lend->state = LendStateFiles;
        ask_card(lend, out, LendActionMakeFiles);
    }
}

// get_ready begins step 2 once a card that came back has settled, and waits
// until then (D9, rule 1). The card check that came first is no storage call:
// it asks the card-detect pin.
static void get_ready(Lend* lend, LendActions* out) {
    lend->state = LendStateReady;
    if(!lend->card_back || settled(lend, lend->now)) begin(lend, out);
}

// The hand-over, steps 1 to 3. Back there gives the card back once the answer
// that is outstanding is in (Back rule): `ending` is set, and each state then
// gives back what was taken, without asking the card for more. An answer from
// before the card left or came back is stale: the card is then as the last
// card event says.
static void checking(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventChecked) return;
    if(lend->card_out || (!lend->moved && !event->present)) {
        stop(lend, TextNoCard);
    } else if(lend->ending) {
        stop_app(lend, out); // nothing was taken yet
    } else {
        get_ready(lend, out);
    }
}

// getting_ready waits until a card that came back has settled, then begins
// step 2. The card is in while it settles, so a card event says that it left:
// then there is no card to lend. Back exits, as nothing was taken yet.
static void getting_ready(Lend* lend, const LendEvent* event, LendActions* out) {
    if(lend->ending) {
        stop_app(lend, out);
    } else if(event->type == LendEventCard) {
        stop(lend, TextNoCard);
    } else if(event->type == LendEventTick && settled(lend, event->now)) {
        begin(lend, out);
    }
}

static void making_files(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventFilesMade) return;
    if(lend->card_out) {
        stop(lend, TextNoCard);
    } else if(lend->ending) {
        stop_app(lend, out);
    } else if(lend->moved) {
        // The card came back: once it has settled, it gets its files.
        get_ready(lend, out);
    } else {
        unmount_first(lend, event->now, out);
    }
}

static void unmounting(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventUnmount) return;
    if(lend->moved) {
        // The answer is stale: the unmount may have been made before the
        // card left.
        lend->owed = true;
        swap_end(lend, TextNoCard, out);
    } else if(lend->ending) {
        // A card that the Flipper let go is mounted again.
        if(event->unmount == LendUnmountDone) {
            mount(lend, out);
        } else {
            stop_app(lend, out);
        }
    } else if(event->unmount == LendUnmountDenied) {
        // A file is open on the card, perhaps only for a moment.
        if((uint32_t)(event->now - lend->since) < LEND_UNMOUNT_MS) {
            lend->state = LendStateRetry;
        } else {
            stop(lend, TextBusy);
        }
    } else if(event->unmount == LendUnmountNotReady) {
        stop(lend, TextNotReady);
    } else {
        lend->owed = true;
        lend->blocks = event->blocks;
        if(lend->read_only) {
            take_usb(lend, out);
        } else {
            // D8: the name, now that neither the Flipper nor the Mac has the
            // card. The module also refuses a read-only lend, as a second guard.
            lend->state = LendStateName;
            name_io(lend, fat32_name(&lend->fat, lend->blocks, lend->buffer, lend->read_only), out);
        }
    }
}

static void retrying(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type == LendEventTick) {
        unmount(lend, out);
    } else if(pressed(event, LendButtonBack)) {
        stop_app(lend, out);
    } else if(event->type == LendEventCard && !event->present) {
        stop(lend, TextNoCard);
    }
}

static void naming(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventBlocks) return;
    if(lend->moved) {
        swap_end(lend, TextNoCard, out);
    } else if(lend->ending) {
        mount(lend, out); // the module's next read or write is never asked
    } else {
        name_io(lend, fat32_step(&lend->fat, event->ok), out);
    }
}

static void switching(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventSwitch) return;
    if(lend->moved) {
        // The card left before the Mac had it: USB goes back.
        act(out, LendActionUsbUnlock);
        act(out, LendActionUsbRestore);
        swap_end(lend, TextNoCard, out);
    } else if(event->ok && !lend->ending) {
        // Step 4.
        lend->state = LendStateLent;
        lend->checked = event->now;
        lock_and_offer(lend, out);
    } else {
        // The Mac never had the card, because the switch failed or Back came
        // first: USB goes back, then the mount. A failed switch still shows.
        lend->switch_failed = !event->ok;
        act(out, LendActionUsbUnlock);
        act(out, LendActionUsbRestore);
        mount(lend, out);
    }
}

// mac_lost: for the Mac the card is gone, through an unplug or another
// interface. The Mac no longer holds it; after an eject it is done with it,
// even if the eject's CSW never went out.
static void mac_lost(Lend* lend, LendActions* out) {
    withdraw(lend, out);
    lend->held = lend->warned = false;
    if(lend->ejected) lend->ending = true;
}

// lent_next asks for the next answer while lent, once none is outstanding:
// the end of the lend first, then the switch back to our device, then USB's
// check every second, then the unmount of a returned card once it settled.
static void lent_next(Lend* lend, uint32_t now, LendActions* out) {
    if(lend->wait != LendWaitNone) return;
    if(lend->ending) {
        give_back(lend, out);
    } else if(lend->switch_due) {
        // As in step 3: a lock that the other interface left would refuse
        // the switch.
        lend->switch_due = false;
        lend->wait = LendWaitSwitch;
        act(out, LendActionUsbUnlock);
        act(out, LendActionUsbSwitch);
    } else if((uint32_t)(now - lend->checked) >= LEND_CHECK_MS) {
        lend->wait = LendWaitCheck;
        act(out, LendActionUsbCheck);
    } else if(lend->card_back && settled(lend, now)) {
        lend->wait = LendWaitUnmount;
        ask_card(lend, out, LendActionUnmount);
    }
}

// lent takes the events of steps 4 and 5, while the Mac may use the card.
static void lent(Lend* lend, const LendEvent* event, LendActions* out) {
    switch(event->type) {
    case LendEventTick:
        // A held button gives the card back unchecked: Back (D4), except
        // after an unplug, where only OK does, as the unplugged text says
        // (Back rule, step 5). OK's hold lasts only while unplugged (below).
        if(held_for(lend->back_down && !lend->unplugged && !lend->other, lend->back_at, event->now) ||
           held_for(lend->ok_hold, lend->ok_at, event->now)) {
            // After an eject the Mac is done with the card: the hold only
            // ends the wait for the eject's CSW.
            if(!lend->ejected) lend->held_end = true;
            lend->ending = true;
        }
        // An eject's CSW that hasn't gone out after 2 s: as if it had.
        if(lend->ejected && (uint32_t)(event->now - lend->ejected_at) >= LEND_CSW_MS) lend->ending = true;
        if(lend->wait == LendWaitTick) lend->wait = LendWaitNone;
        break;
    case LendEventCard:
        if(!event->present) {
            // Stop all card access at once. Reported again, it changes
            // nothing: nothing is offered or held while the card is out.
            lend->card_out = true;
            lend->card_back = lend->held = lend->warned = false;
            withdraw(lend, out);
        } else if(lend->card_out) {
            lend->card_out = false;
            lend->card_back = true;
            lend->since = event->now;
            // With the cable out, the Flipper keeps the card (events table):
            // the lend ends, and the card is mounted once it has settled (D9).
            if(lend->unplugged) lend->ending = true;
        }
        break;
    case LendEventUnmount:
        if(lend->wait != LendWaitUnmount) break; // not asked for
        lend->wait = LendWaitNone;
        // A card that left again since makes the answer stale.
        if(lend->moved) break;
        if(event->unmount == LendUnmountDone) {
            // It may be another card. Until the Mac has it, the lend ends as
            // after a swap.
            lend->blocks = event->blocks;
            lend->card_back = false;
            lend->unoffered = true;
            offer(lend, out);
        } else if(event->unmount == LendUnmountNotReady) {
            // The storage service won't mount it: a swap that it didn't see,
            // or a mount of its own that failed. The lend ends, as with a
            // held Back (D9, rule 2).
            lend->ending = true;
        } else if((uint32_t)(event->now - lend->since) < LEND_SETTLE_MS + LEND_UNMOUNT_MS) {
            // Refused: D4's 2 s of retries, from the first try once settled.
            lend->wait = LendWaitTick;
        } else {
            lend->ending = true;
        }
        break;
    case LendEventCable:
        if(lend->unplugged) {
            mac_lost(lend, out);
        } else {
            offer(lend, out);
        }
        break;
    case LendEventUsbCheck:
        if(lend->wait != LendWaitCheck) break; // not asked for
        lend->wait = LendWaitNone;
        lend->checked = event->now;
        if(lend->ending) break; // USB goes back next
        if(event->usb == LendUsbUnlocked) {
            // The old session's unlock clears our lock too (fact 3).
            act(out, LendActionUsbLock);
        } else if(event->usb == LendUsbOther) {
            // For the Mac an unplug: switch back, so it sees the card again.
            lend->other = lend->switch_due = true;
            mac_lost(lend, out);
        }
        break;
    case LendEventSwitch:
        if(lend->wait != LendWaitSwitch) break; // not asked for
        lend->wait = LendWaitNone;
        // A failed switch is tried again after the next check.
        if(!event->ok || lend->ending) break;
        lend->other = false;
        lock_and_offer(lend, out);
        break;
    case LendEventSuspend:
        // Newer news than a warning: the screen says the Mac sleeps.
        lend->asleep = true;
        lend->warned = false;
        break;
    case LendEventResume:
        lend->asleep = false;
        break;
    case LendEventCardError:
        lend->errors++;
        break;
    case LendEventAccess:
        // The Mac holds only a card that it is offered (Back rule).
        if(!lend->offered) break;
        lend->held = lend->accessed = true;
        lend->accessed_at = event->now;
        break;
    case LendEventPrevent:
        if(event->prevent && lend->offered) lend->held = true;
        break;
    case LendEventEject:
        // The 2 s for its CSW count from the first eject.
        if(!lend->ejected) lend->ejected_at = event->now;
        lend->ejected = true;
        lend->held = lend->warned = false;
        break;
    case LendEventEjectSent:
        if(lend->ejected) lend->ending = true;
        break;
    case LendEventPress:
        if(event->button == LendButtonOk) {
            // The unplugged text asks for a held OK: it counts from now, and
            // only while unplugged (below).
            lend->ok_hold = true;
            lend->ok_at = event->now;
        }
        // After an eject, the eject's CSW gives the card back (step 6).
        if(event->button != LendButtonBack || lend->ejected) break;
        if(lend->card_out) {
            lend->ending = true;
        } else if(lend->other || lend->unplugged) {
            // After an unplug, only a held OK gives the card back, as the
            // screen says (Back rule).
        } else if(lend->held) {
            // The warning asks for Back to be held.
            lend->warned = true;
        } else {
            lend->ending = true;
        }
        break;
    case LendEventRelease:
        if(event->button == LendButtonOk) lend->ok_hold = false;
        break;
    default:
        break;
    }
    // OK's hold lasts only while the unplugged text asks for it. A press
    // without that text starts none.
    if(!lend->unplugged && !lend->other) lend->ok_hold = false;
    lent_next(lend, event->now, out);
}

static void reading_bit(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventBlocks) return;
    if(lend->moved) {
        swap_end(lend, TextDistrust, out);
    } else {
        bit_io(lend, fat32_step(&lend->fat, event->ok), out);
    }
}

// settling waits until a card that came back has settled, then mounts it
// (D9, rule 3). The card is in while it settles, so a card event says that it
// left: then it isn't mounted (rule 5).
static void settling(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type == LendEventTick && settled(lend, event->now)) {
        mount(lend, out);
    } else if(event->type == LendEventCard) {
        stop(lend, TextDistrust);
    }
}

// mounting is step 7: the mount's result, then the clean-shutdown bit says
// whether the Mac must check the card (Unchecked card). After a swap, nothing
// checked the card (D9, rule 3).
static void mounting(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventMount) return;
    if(lend->moved) {
        swap_end(lend, TextDistrust, out);
        return;
    }
    lend->owed = false;
    if(!event->ok) {
        stop(lend, TextMountFailed);
    } else if(lend->card_back) {
        stop(lend, TextDistrust);
    } else if(lend->switch_failed) {
        stop(lend, TextSwitchFailed);
    } else if(lend->fat.shutdown == Fat32Clear || (lend->fat.shutdown == Fat32NoVolume && lend->held_end)) {
        stop(lend, TextUnchecked);
    } else {
        stop_app(lend, out);
    }
}

// stopped shows the text the lend ended with, until Back. A card that comes
// back while the app's unmount may be in force is mounted once it has settled
// (D9, rule 3); that card is out meanwhile, so Back exits only once it has
// been out long enough for the storage service's check to have seen it gone,
// and the service then mounts it when it comes back (rule 5).
static void stopped(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type == LendEventCard && event->present && lend->card_out && lend->owed) {
        lend->card_back = true;
        lend->since = event->now;
        lend->leaving = false; // its text shows again, until Back
        settle(lend, out);
    } else if(pressed(event, LendButtonBack) || lend->leaving) {
        lend->leaving = true;
        if(!lend->owed || settled(lend, event->now)) stop_app(lend, out);
    } else if(pressed(event, LendButtonOk) && lend->stopped == TextMountFailed) {
        // Lend again, as before, so the Mac can check the card. A card that
        // came back still settles first (D9, rule 1).
        *lend = (Lend){
            .read_only = lend->read_only,
            .unplugged = lend->unplugged,
            .card_out = lend->card_out,
            .card_back = lend->card_back,
            .since = lend->since,
            .buffer = lend->buffer};
        check(lend, out);
    }
}

static void exited(Lend* lend, const LendEvent* event, LendActions* out) {
    (void)lend;
    (void)event;
    (void)out;
}

typedef void Step(Lend* lend, const LendEvent* event, LendActions* out);

static Step* const steps[] = {
    [LendStateAsk] = asking,
    [LendStateCheck] = checking,
    [LendStateReady] = getting_ready,
    [LendStateFiles] = making_files,
    [LendStateUnmount] = unmounting,
    [LendStateRetry] = retrying,
    [LendStateName] = naming,
    [LendStateSwitch] = switching,
    [LendStateLent] = lent,
    [LendStateBit] = reading_bit,
    [LendStateSettle] = settling,
    [LendStateMount] = mounting,
    [LendStateStopped] = stopped,
    [LendStateExit] = exited,
};

// The screen of each state that shows one text and nothing more.
static const TextId state_texts[] = {
    [LendStateCheck] = TextHanding,
    [LendStateReady] = TextHanding,
    [LendStateFiles] = TextHanding,
    [LendStateUnmount] = TextHanding,
    [LendStateRetry] = TextHanding,
    [LendStateName] = TextHanding,
    [LendStateSwitch] = TextHanding,
    [LendStateBit] = TextGivingBack,
    [LendStateSettle] = TextGivingBack,
    [LendStateMount] = TextGivingBack,
    [LendStateExit] = TextNone,
};

// handing says whether the card is on its way to the Mac, as the screen says.
static bool handing(const Lend* lend) {
    return state_texts[lend->state] == TextHanding;
}

LendActions lend_start(Lend* lend, LendHow how, uint8_t buffer[FAT32_BUFFER_SIZE]) {
    LendActions out = {0};
    *lend = (Lend){.read_only = how == LendHowReadOnly, .buffer = buffer};
    if(how == LendHowAsk) {
        lend->state = LendStateAsk;
    } else {
        check(lend, &out);
    }
    return out;
}

LendActions lend_step(Lend* lend, const LendEvent* event) {
    LendActions out = {0};
    lend->now = event->now;
    // The card's presence changed: it left, or came back.
    bool moved = event->type == LendEventCard && event->present == lend->card_out;
    if(moved) lend->moved = true;
    // A storage call's answer that the card's coming or going made stale: the
    // storage service was busy with that call until now, so its check comes a
    // quiet second from now at the earliest (D9, rule 1).
    bool storage = event->type == LendEventFilesMade || event->type == LendEventUnmount ||
                   event->type == LendEventMount;
    if(storage && lend->moved) lend->since = event->now;
    // Back's hold counts from its press, in every state (D4).
    if(pressed(event, LendButtonBack)) {
        lend->back_down = true;
        lend->back_at = event->now;
        // On its way to the Mac, the card goes back once the outstanding
        // answer is in (Back rule).
        if(handing(lend)) lend->ending = true;
    }
    if(event->type == LendEventRelease && event->button == LendButtonBack) lend->back_down = false;
    if(event->type == LendEventCable) {
        // Known in every state, so that nothing is offered while it is out.
        lend->unplugged = !event->plugged;
        lend->asleep = false;
    }
    steps[lend->state](lend, event, &out);
    // Known in every state, after the state's step, which sees what was known
    // before (the lent state keeps its own, as lent_next needs them at once):
    // the card's presence settles from now, whether it came back or left (D9,
    // rules 1 and 5).
    if(moved) {
        lend->since = event->now;
        lend->card_out = !event->present;
        lend->card_back = event->present;
    }
    return out;
}

// lent_screen: the most pressing news first.
static TextsScreen lent_screen(const Lend* lend) {
    TextsScreen screen = {TextNone, TextNone, 0};
    if(lend->ejected || lend->ending) {
        screen.text = TextGivingBack;
    } else if(lend->card_out) {
        screen.text = TextCardOut;
    } else if(lend->card_back) {
        screen.text = TextHanding;
    } else if(lend->other || lend->unplugged) {
        screen.text = TextUnplugged;
    } else if(lend->warned) {
        screen.text = TextWarn;
        // The Mac read or wrote in the last few seconds.
        bool recent = lend->accessed && (uint32_t)(lend->now - lend->accessed_at) < LEND_RECENT_MS;
        screen.note = recent ? TextUsingNow : TextNone;
    } else if(lend->asleep) {
        screen.text = TextAsleep;
    } else {
        screen.text = lend->read_only ? TextLentReadOnly : TextLent;
        screen.note = lend->note;
        screen.errors = lend->errors;
    }
    return screen;
}

TextsScreen lend_screen(const Lend* lend) {
    TextsScreen screen = {state_texts[lend->state], TextNone, 0};
    if(lend->state == LendStateAsk) {
        screen.text = lend->read_only ? TextAskReadOnly : TextAskReadWrite;
    } else if(lend->state == LendStateStopped) {
        screen.text = lend->stopped;
    } else if(lend->state == LendStateLent) {
        screen = lent_screen(lend);
    } else if(lend->ending && handing(lend)) {
        screen.text = TextGivingBack; // Back stopped the hand-over
    }
    return screen;
}
