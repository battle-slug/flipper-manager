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
// before the card left.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "texts.h"

// A denied unmount is tried again at each tick for up to 2 s (D4, step 2).
#define LEND_UNMOUNT_MS 2000

// While lent, USB is checked every second (D4, step 4).
#define LEND_CHECK_MS 1000

// A button held this long gives the card back unchecked, but only after the
// warning that asks for it: Back pressed while the Mac holds the card, or OK
// pressed after a pull, and held while that lasts (Back rule, events table).
#define LEND_HOLD_MS 2000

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
    LendActionName, // check the card's name and write it (D8). Answer: LendEventName
    LendActionUsbSave, // remember USB's mode
    LendActionUsbUnlock,
    LendActionUsbSwitch, // to our device. Answer: LendEventSwitch
    LendActionUsbLock,
    LendActionUsbCheck, // is USB still ours and locked? Answer: LendEventUsbCheck
    LendActionOffer, // the Mac may use the card: report a new medium
    LendActionWithdraw, // stop all card access at once and report the medium gone
    LendActionUsbRestore, // switch USB back to the saved mode
    LendActionReadBit, // the clean-shutdown bit (D4). Answer: LendEventBit
    LendActionMount, // Answer: LendEventMount
    LendActionExit,
} LendAction;

// The most actions one step gives: the give-back's withdraw, unlock, restore
// and bit.
#define LEND_ACTIONS_MAX 4

typedef struct {
    size_t count;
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

// What the name step found (D8). The card is lent whatever it says.
typedef enum {
    LendNameNamed,
    LendNameAlready, // nothing written
    // Left alone, with the reason the screen shows:
    LendNameNotFat32, // the volume is FAT12, FAT16 or exFAT, or there is none
    // A layout the app doesn't use: a partition table other than one FAT32
    // partition, or a boot sector that fails U4b's checks.
    LendNameLayout,
    LendNameNoRoom, // no slot for the label in the root directory's first cluster
    LendNameTwoLabels,
    LendNameFailed, // a read or a write failed, or the read-back differed
} LendName;

// The clean-shutdown bit (D4). A read error counts as clear.
typedef enum {
    LendBitClean,
    LendBitClear,
    LendBitNoFat32, // no bit to read
} LendBit;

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
    LendEventUnmount, // .unmount
    LendEventName, // .name
    LendEventSwitch, // .ok
    LendEventUsbCheck, // .usb
    LendEventBit, // .bit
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
        LendUnmount unmount;
        LendUsb usb;
        LendName name;
        LendBit bit;
        LendButton button;
    };
} LendEvent;

typedef enum {
    LendStateAsk, // the start screen
    LendStateCheck, // asked whether a card is in
    LendStateFiles, // asked for the empty files
    LendStateUnmount, // asked for the unmount
    LendStateRetry, // the unmount was denied: the next tick tries again
    LendStateName, // asked for the name (D8)
    LendStateSwitch, // saved, unlocked and asked for the switch
    LendStateLent, // the Mac may use the card
    LendStateBit, // USB is back; asked for the clean-shutdown bit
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
    TextId stopped;
    TextId note; // why the name was left alone, under the lent text
    uint32_t since; // when the unmount was first asked, or the card came back
    bool switch_failed; // the Mac never had the card
    bool ejected; // the Mac ejected the card
    LendBit bit; // the clean-shutdown bit after the lend
    // The Mac holds the card from its first read or write, or a PREVENT
    // lock, while it is offered, until an eject or an unplug (Back rule).
    bool held;
    bool accessed; // the Mac read or wrote the card...
    uint32_t accessed_at; // ...last at this time
    bool warned; // the Back warning shows, until the hold ends or the Mac sleeps
    // A held button counts only from a press that its warning asked for, and
    // only while the reason for that warning lasts.
    bool back_hold; // Back is down since a press that warned...
    uint32_t back_at; // ...at this time
    bool held_end; // a held button ended the lend: nothing checked the card
    bool ending; // the lend ends once no answer is outstanding
    LendWait wait;
    uint32_t checked; // when USB was last checked
    bool offered; // the Mac may use the card
    bool other; // another interface took over: for the Mac, an unplug
    bool switch_due; // switch back to our device when nothing is outstanding
    bool unplugged; // the cable is out
    bool card_out; // the card left the Flipper while lent
    bool card_back; // it came back, and the Flipper may have mounted it
    bool moved; // the card left since the last card action was asked
    bool asleep; // USB suspended while its power stays
    uint32_t errors; // card read and write errors while lent
    bool ok_hold; // OK is down, and unplugged, since a press...
    uint32_t ok_at; // ...at this time
    uint32_t now; // the clock at the latest event
} Lend;

// lend_start starts the machine. Its first actions come back.
LendActions lend_start(Lend* lend, LendHow how);

// lend_step takes one event and gives the actions it calls for, in order.
LendActions lend_step(Lend* lend, const LendEvent* event);

// lend_screen says what the screen shows now.
TextsScreen lend_screen(const Lend* lend);
