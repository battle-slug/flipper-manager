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

// name_note says why the name was left alone (D8), or nothing.
static TextId name_note(LendName name) {
    switch(name) {
    case LendNameNotFat32:
        return TextNameNotFat32;
    case LendNameLayout:
        return TextNameLayout;
    case LendNameNoRoom:
        return TextNameNoRoom;
    case LendNameTwoLabels:
        return TextNameTwoLabels;
    case LendNameFailed:
        return TextNameFailed;
    case LendNameNamed:
    case LendNameAlready:
        break;
    }
    return TextNone;
}

// take_usb is step 3: save USB's mode, unlock it and switch to our device.
static void take_usb(Lend* lend, LendActions* out) {
    lend->state = LendStateSwitch;
    act(out, LendActionUsbSave);
    act(out, LendActionUsbUnlock);
    act(out, LendActionUsbSwitch);
}

// offer gives the card to the Mac, unless the lend is ending, the Mac ejected
// it, the cable is out, USB isn't ours, or the card isn't the app's to give.
static void offer(Lend* lend, LendActions* out) {
    if(lend->offered || lend->ending || lend->ejected || lend->unplugged || lend->other ||
       lend->card_out || lend->card_back) {
        return;
    }
    lend->offered = true;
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

// give_back ends a lend (step 6): the medium goes, USB goes back, then the
// clean-shutdown bit is read before the mount (D4).
// A card that left while lent isn't the app's to mount: the Flipper mounts
// it by itself when it comes back, unchecked.
static void give_back(Lend* lend, LendActions* out) {
    withdraw(lend, out);
    act(out, LendActionUsbUnlock);
    act(out, LendActionUsbRestore);
    if(lend->card_out || lend->card_back) {
        stop(lend, TextDistrust);
    } else {
        lend->state = LendStateBit;
        ask_card(lend, out, LendActionReadBit);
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

static void checking(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventChecked) return;
    if(!event->present || lend->moved) {
        stop(lend, TextNoCard);
    } else if(lend->read_only) {
        unmount_first(lend, event->now, out);
    } else {
        // Step 2: the files go first, while the Flipper has the card.
        lend->state = LendStateFiles;
        ask_card(lend, out, LendActionMakeFiles);
    }
}

static void making_files(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventFilesMade) return;
    if(lend->moved) {
        stop(lend, TextNoCard);
    } else {
        unmount_first(lend, event->now, out);
    }
}

static void unmounting(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventUnmount) return;
    if(lend->moved) {
        stop(lend, TextNoCard);
    } else if(event->unmount == LendUnmountDenied) {
        // A file is open on the card, perhaps only for a moment.
        if((uint32_t)(event->now - lend->since) < LEND_UNMOUNT_MS) {
            lend->state = LendStateRetry;
        } else {
            stop(lend, TextBusy);
        }
    } else if(event->unmount == LendUnmountNotReady) {
        stop(lend, TextNotReady);
    } else if(lend->read_only) {
        take_usb(lend, out);
    } else {
        // D8: the name, now that neither the Flipper nor the Mac has the card.
        lend->state = LendStateName;
        ask_card(lend, out, LendActionName);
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
    if(event->type != LendEventName) return;
    if(lend->moved) {
        stop(lend, TextNoCard);
    } else {
        lend->note = name_note(event->name);
        take_usb(lend, out);
    }
}

static void switching(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventSwitch) return;
    if(lend->moved) {
        // The card left before the Mac had it: USB goes back, nothing more.
        act(out, LendActionUsbUnlock);
        act(out, LendActionUsbRestore);
        stop(lend, TextNoCard);
    } else if(event->ok) {
        // Step 4.
        lend->state = LendStateLent;
        lend->checked = event->now;
        lock_and_offer(lend, out);
    } else {
        // The Mac never had the card: USB goes back, then the mount.
        lend->switch_failed = true;
        lend->state = LendStateMount;
        act(out, LendActionUsbUnlock);
        act(out, LendActionUsbRestore);
        ask_card(lend, out, LendActionMount);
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
// check every second, then the unmount of a returned card.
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
    } else if(lend->card_back) {
        lend->wait = LendWaitUnmount;
        ask_card(lend, out, LendActionUnmount);
    }
}

// lent takes the events of steps 4 and 5, while the Mac may use the card.
static void lent(Lend* lend, const LendEvent* event, LendActions* out) {
    switch(event->type) {
    case LendEventTick:
        // Back held since a press that warned, or OK held after an unplug,
        // gives the card back unchecked.
        if(held_for(lend->back_hold, lend->back_at, event->now) ||
           held_for(lend->ok_hold, lend->ok_at, event->now)) {
            lend->held_end = lend->ending = true;
        }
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
            // With the cable out, the Flipper keeps the card (events table).
            if(lend->unplugged) lend->ending = true;
        }
        break;
    case LendEventUnmount:
        if(lend->wait != LendWaitUnmount) break; // not asked for
        lend->wait = LendWaitNone;
        // A card that left again since makes the answer stale.
        if(lend->moved) break;
        // "Not ready": the Flipper hasn't mounted the card yet (fact 5). The
        // 2 s of step 2 start once it has, after the last of these.
        if(event->unmount == LendUnmountNotReady) lend->since = event->now;
        if(event->unmount == LendUnmountDone) {
            lend->card_back = false;
            offer(lend, out);
        } else if((uint32_t)(event->now - lend->since) < LEND_UNMOUNT_MS) {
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
            // After an unplug, only a held OK gives the card back (Back rule).
        } else if(lend->held) {
            // The warning asks for a held Back: it counts from now.
            lend->warned = lend->back_hold = true;
            lend->back_at = event->now;
        } else {
            lend->ending = true;
        }
        break;
    case LendEventRelease:
        if(event->button == LendButtonBack) lend->back_hold = false;
        if(event->button == LendButtonOk) lend->ok_hold = false;
        break;
    default:
        break;
    }
    // A hold lasts only while the reason for its warning does: the Mac's
    // hold for Back, the unplug for OK. A press without it starts none.
    if(!lend->held) lend->back_hold = false;
    if(!lend->unplugged && !lend->other) lend->ok_hold = false;
    lent_next(lend, event->now, out);
}

static void reading_bit(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventBit) return;
    if(lend->moved) {
        stop(lend, TextDistrust);
    } else {
        lend->bit = event->bit;
        lend->state = LendStateMount;
        ask_card(lend, out, LendActionMount);
    }
}

// mounting is step 7: the mount's result, then the clean-shutdown bit says
// whether the Mac must check the card (Unchecked card).
static void mounting(Lend* lend, const LendEvent* event, LendActions* out) {
    if(event->type != LendEventMount) return;
    if(lend->moved) {
        stop(lend, TextDistrust);
    } else if(!event->ok) {
        stop(lend, TextMountFailed);
    } else if(lend->switch_failed) {
        stop(lend, TextSwitchFailed);
    } else if(lend->bit == LendBitClear || (lend->bit == LendBitNoFat32 && lend->held_end)) {
        stop(lend, TextUnchecked);
    } else {
        stop_app(lend, out);
    }
}

static void stopped(Lend* lend, const LendEvent* event, LendActions* out) {
    if(pressed(event, LendButtonBack)) {
        stop_app(lend, out);
    } else if(pressed(event, LendButtonOk) && lend->stopped == TextMountFailed) {
        // Lend again, as before, so the Mac can check the card.
        *lend = (Lend){.read_only = lend->read_only, .unplugged = lend->unplugged};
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
    [LendStateFiles] = making_files,
    [LendStateUnmount] = unmounting,
    [LendStateRetry] = retrying,
    [LendStateName] = naming,
    [LendStateSwitch] = switching,
    [LendStateLent] = lent,
    [LendStateBit] = reading_bit,
    [LendStateMount] = mounting,
    [LendStateStopped] = stopped,
    [LendStateExit] = exited,
};

LendActions lend_start(Lend* lend, LendHow how) {
    LendActions out = {0};
    *lend = (Lend){.read_only = how == LendHowReadOnly};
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
    if(event->type == LendEventCard && !event->present) lend->moved = true;
    if(event->type == LendEventCable) {
        // Known in every state, so that nothing is offered while it is out.
        lend->unplugged = !event->plugged;
        lend->asleep = false;
    }
    steps[lend->state](lend, event, &out);
    return out;
}

// The screen of each state that shows one text and nothing more.
static const TextId state_texts[] = {
    [LendStateCheck] = TextHanding,
    [LendStateFiles] = TextHanding,
    [LendStateUnmount] = TextHanding,
    [LendStateRetry] = TextHanding,
    [LendStateName] = TextHanding,
    [LendStateSwitch] = TextHanding,
    [LendStateBit] = TextGivingBack,
    [LendStateMount] = TextGivingBack,
    [LendStateExit] = TextNone,
};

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
    }
    return screen;
}
