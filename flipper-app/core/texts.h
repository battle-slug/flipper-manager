// What the Flipper's screen says while it lends its SD card (plan U4): plain
// English in the plan's own words, ASCII only.

#pragma once

#include <stddef.h>
#include <stdint.h>

// The screen is 128x64 pixels, in FontSecondary (firmware notes E): rows 9
// pixels apart fit 7, and its lowercase averages 4.7 pixels, so about 27
// characters fill a row. Every screen, wrapped at its spaces, fits in
// TEXTS_LINES lines of at most TEXTS_LINE_CHARS characters. The glue wraps by
// the font's real widths, and its own test checks each screen in those;
// U6 checks them on the Flipper.
#define TEXTS_LINE_CHARS 27
#define TEXTS_LINES      7

typedef enum {
    TextNone, // an empty screen
    TextAskReadWrite, // the start screen, with read-write chosen
    TextAskReadOnly, // the start screen, with read-only chosen
    TextNoCard,
    TextHanding, // while the card goes to the Mac
    TextBusy, // the unmount was refused for 2 s
    TextNotReady, // "not ready" with a card in the Flipper
    TextLent,
    TextLentReadOnly,
    TextWarn, // Back while the Mac holds the card
    TextUsingNow, // a note under TextWarn: the Mac read or wrote just now
    TextAsleep,
    TextUnplugged,
    TextCardOut,
    TextDistrust, // the card came back unchecked
    TextGivingBack, // while the card goes back to the Flipper
    TextUnchecked, // the clean-shutdown bit asks for the Mac's check
    TextMountFailed,
    TextSwitchFailed,
    // Notes under TextLent, the last texts: why the card's name was left
    // alone, or that naming it failed (D8).
    TextNameNoVolume, // not FAT32, or in a layout that the app doesn't use
    TextNameNoRoom,
    TextNameTwoLabels,
    TextNameFailed, // a read failed before the write
    TextNameWriteFailed, // the write failed, or its read-back: the card may have changed
    TextCount,
} TextId;

// texts_get gives the text of an id, and "" for TextNone or an id outside
// the list.
const char* texts_get(TextId id);

// A screen: a text, a note under it, and while the card is lent the count of
// card errors (events table: "counted on the screen").
typedef struct {
    TextId text;
    TextId note; // TextNone for none
    uint32_t errors; // shown when above 0
} TextsScreen;

// texts_screen writes a screen into out, a line between its parts, as
// snprintf does: at most size bytes, the closing zero included. It returns the
// length of the whole screen.
size_t texts_screen(char* out, size_t size, const TextsScreen* screen);
