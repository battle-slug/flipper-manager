// The lending state machine (plan U4, decision D4): it takes the SD card from
// the Flipper, offers it to the Mac over USB, and gives it back. Events come
// in and actions go out. Nothing here waits: the caller carries out each
// action and reports its result as a later event. The state lives in a plain
// struct that the caller owns.
//
// An action with a result is always the last of its step, and the machine
// asks for no other result until that one comes: at most one result is
// outstanding. Other events may come in the meantime. A result that wasn't
// asked for is dropped, and so is the result of a card action asked for
// before the card left: the lend then ends, unless lent, and a card that is in
// is mounted once it has settled (D9).

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "fat32.h"
#include "texts.h"

// A denied unmount is tried again at each tick for up to 2 s (D4, step 2).
#define LEND_UNMOUNT_MS 2000

// While lent, USB is checked every second (D4, step 4).
#define LEND_CHECK_MS 1000

// A card that comes back is left alone until it has been back this long with
// no storage call of the lend's: the storage service checks the card once a
// second passes with no storage call, so by then it has mounted the card if it
// saw it gone, and it won't later while the card stays in (D9, rule 1).
#define LEND_SETTLE_MS 1500

// A button held this long, from its press, gives the card back unchecked while
// lent: Back (D4, "Holding Back stops anyway"), except while the unplugged text
// shows, where only OK does, pressed while that text shows (Back rule, step 5,
// events table).
#define LEND_HOLD_MS 2000

// After an eject, the lend ends once the eject's CSW has gone out, or this
// long after the eject if it never does (step 6).
#define LEND_CSW_MS 2000

// A read or write this recent adds "The Mac is using the card right now." to
// the Back warning. Set here and checked on the Flipper in U6 (Back rule).
#define LEND_RECENT_MS 5000

// How the app was started (plan, Start).
typedef enum {
    LendHowAsk, // no argument: the start screen asks
    LendHowReadWrite, // "lend"
    LendHowReadOnly, // "lend-ro"
} LendHow;

typedef enum {
    LendActionCheckCard, // is a card in the Flipper? Answer: LendEventChecked
    // Make the empty files /.metadata_never_index and /.fseventsd/no_log if
    // they are missing. Answer: LendEventFilesMade
    LendActionMakeFiles,
    LendActionUnmount, // Answer: LendEventUnmount
    // The FAT32 module's block read or write, as .card says (D8, D4). Answer:
    // LendEventBlocks
    LendActionRead,
    LendActionWrite,
    LendActionUsbSave, // remember USB's mode
    LendActionUsbUnlock,
    LendActionUsbSwitch, // to our device. Answer: LendEventSwitch
    LendActionUsbLock,
    LendActionUsbCheck, // is USB still ours and locked? Answer: LendEventUsbCheck
    LendActionOffer, // the Mac may use the card: report a new medium
    LendActionWithdraw, // stop all card access at once and report the medium gone
    LendActionUsbRestore, // switch USB back to the saved mode
    LendActionMount, // Answer: LendEventMount
    LendActionExit,
} LendAction;

// The most actions one step gives: the give-back's withdraw, unlock, restore,
// and the first read for the clean-shutdown bit.
#define LEND_ACTIONS_MAX 4

typedef struct {
    size_t count;
    // With LendActionRead or LendActionWrite: which blocks, and where they go
    // or come from.
    Fat32Action card;
    // Last, so that a write past the end leaves the struct.
    LendAction action[LEND_ACTIONS_MAX];
} LendActions;

typedef enum {
    LendUnmountDone,
    LendUnmountDenied, // a file on the card is open
    LendUnmountNotReady, // the card isn't mounted
} LendUnmount;

typedef enum {
    LendUsbOurs, // our device, locked
    LendUsbUnlocked, // our device, but its lock was cleared
    LendUsbOther, // another interface took over
} LendUsb;

typedef enum {
    LendButtonOk,
    LendButtonBack,
    LendButtonUp,
    LendButtonDown,
} LendButton;

typedef enum {
    // The answers to actions.
    LendEventChecked, // .present
    LendEventFilesMade, // made, or not: either way the lend goes on
    LendEventUnmount, // .unmount, and .blocks
    LendEventBlocks, // .ok: the read or write went through
    LendEventSwitch, // .ok
    LendEventUsbCheck, // .usb
    LendEventMount, // .ok
    // What happens.
    LendEventCard, // .present: the card left the Flipper or came back
    LendEventTick, // the clock, at least every 100 ms
    LendEventCable, // .plugged: USB power came or went; at the start it is in
    LendEventSuspend, // USB suspended while its power stays: the Mac asleep
    LendEventResume,
    LendEventAccess, // the Mac read or wrote the card
    LendEventPrevent, // .prevent: the field of PREVENT ALLOW MEDIUM REMOVAL
    LendEventEject, // START STOP UNIT with LoEj 1 and Start 0
    LendEventEjectSent, // that command's CSW has been sent
    LendEventCardError, // a card read or write failed: MEDIUM ERROR to the Mac
    LendEventPress, // .button went down
    LendEventRelease, // .button came up
} LendEventType;

typedef struct {
    LendEventType type;
    uint32_t now; // the clock in milliseconds; it may wrap
    union {
        bool present;
        bool ok;
        bool plugged;
        bool prevent;
        struct {
            LendUnmount unmount;
            // With LendUnmountDone: the card's capacity, in blocks of 512
            // bytes.
            uint32_t blocks;
        };
        LendUsb usb;
        LendButton button;
    };
} LendEvent;

typedef enum {
    LendStateAsk, // the start screen
    LendStateCheck, // asked whether a card is in
    LendStateReady, // a card that came back settles before step 2's first storage call (D9)
    LendStateFiles, // asked for the empty files
    LendStateUnmount, // asked for the unmount
    LendStateRetry, // the unmount was denied: the next tick tries again
    LendStateName, // the name step: the module's reads and write (D8)
    LendStateSwitch, // saved, unlocked and asked for the switch
    LendStateLent, // the Mac may use the card
    LendStateBit, // USB is back; the module reads the clean-shutdown bit (D4)
    LendStateSettle, // USB is back; a card that came back settles before its mount (D9)
    LendStateMount, // USB is back; asked for the mount
    LendStateStopped, // shows .stopped until Back
    LendStateExit,
} LendState;

// The answer that the machine waits for while lent.
typedef enum {
    LendWaitNone,
    LendWaitCheck, // USB's check
    LendWaitSwitch, // the switch back to our device
    LendWaitUnmount, // the unmount of a card that came back
    LendWaitTick, // that unmount was refused: the next tick tries again
} LendWait;

typedef struct {
    LendState state;
    bool read_only;
    uint8_t* buffer; // the caller's block buffer, FAT32_BUFFER_SIZE bytes
    uint32_t blocks; // the card's capacity, from its last unmount
    Fat32 fat; // the name step (D8), and the clean-shutdown bit after the lend (D4)
    TextId stopped;
    TextId note; // why the name was left alone, under the lent text
    // When the unmount was first asked; else when the card last left or came
    // back, or a storage call asked before that answered (D9).
    uint32_t since;
    bool switch_failed; // the Mac never had the card
    bool ejected; // the Mac ejected the card...
    uint32_t ejected_at; // ...first at this time
    // The Mac holds the card from its first read or write, or a PREVENT
    // lock, while it is offered, until an eject or an unplug (Back rule).
    bool held;
    bool accessed; // the Mac read or wrote the card...
    uint32_t accessed_at; // ...last at this time
    bool warned; // the Back warning shows, until the hold ends or the Mac sleeps
    // Back held for 2 s ends the lend (D4), counted from its press, whatever
    // that press did, but not while unplugged. OK's hold counts only while
    // unplugged.
    bool back_down; // Back is down since a press...
    uint32_t back_at; // ...at this time
    bool held_end; // a held button ended the lend: nothing checked the card
    // The lend ends once no answer is outstanding. Back sets it while the card
    // is on its way to the Mac: each step of the hand-over then gives back
    // what it took, and the card is never offered (Back rule).
    bool ending;
    LendWait wait;
    uint32_t checked; // when USB was last checked
    bool offered; // the Mac may use the card
    bool other; // another interface took over: for the Mac, an unplug
    bool switch_due; // switch back to our device when nothing is outstanding
    bool unplugged; // the cable is out
    bool card_out; // the card is out of the Flipper, as last reported
    // It came back, and has been neither unmounted, offered again nor mounted
    // since: it settles before the app's next storage call (D9).
    bool card_back;
    // The card that came back is unmounted again, but the Mac hasn't had it
    // since: the lend ends as after a swap (D9, rule 3).
    bool unoffered;
    // The app's unmount may be in force: a card that comes back is mounted once
    // it has settled, even after the lend (D9, rule 3).
    bool owed;
    // Back on a stopped text while the app's unmount may be in force: the app
    // exits once the card has been out long enough for the storage service's
    // check to have seen it gone, as the service then mounts it when it comes
    // back (D9, rule 5).
    bool leaving;
    bool moved; // the card left or came back since the last card action was asked
    bool asleep; // USB suspended while its power stays
    uint32_t errors; // card read and write errors while lent
    bool ok_hold; // OK is down, and unplugged, since a press...
    uint32_t ok_at; // ...at this time
    uint32_t now; // the clock at the latest event
} Lend;

// lend_start starts the machine. Its first actions come back. buffer is the
// caller's block buffer, which the FAT32 module reads into and writes from.
LendActions lend_start(Lend* lend, LendHow how, uint8_t buffer[FAT32_BUFFER_SIZE]);

// lend_step takes one event and gives the actions it calls for, in order.
LendActions lend_step(Lend* lend, const LendEvent* event);

// lend_screen says what the screen shows now.
TextsScreen lend_screen(const Lend* lend);
