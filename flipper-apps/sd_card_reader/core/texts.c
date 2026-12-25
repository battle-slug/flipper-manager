#include "texts.h"

#include <inttypes.h>
#include <stdio.h>

static const char* const texts[TextCount] = {
    [TextNone] = "",
    [TextAskReadWrite] = "Show this SD card on the computer?\n> Read and write\n  Read only",
    [TextAskReadOnly] = "Show this SD card on the computer?\n  Read and write\n> Read only",
    [TextNoCard] = "No SD card",
    [TextHanding] = "Handing the card to the Mac...",
    [TextBusy] =
        "The Flipper is using a file on the card. Try again in a moment, or restart the Flipper.",
    [TextNotReady] = "The card isn't ready. Take it out, put it back, then try again.",
    [TextLent] = "The SD card is on the Mac. Eject it in Finder when you're done.",
    [TextLentReadOnly] =
        "The SD card is on the Mac, read only. Eject it in Finder when you're done.",
    [TextWarn] = "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac "
                 "may lose what it is writing.",
    [TextUsingNow] = "The Mac is using the card right now.",
    [TextAsleep] = "Computer asleep",
    [TextUnplugged] = "Unplugged without ejecting. Plug the Flipper into the Mac again and eject "
                      "the card there. Hold OK to give it to the Flipper now.",
    [TextCardOut] = "Card removed. Put it back.",
    [TextDistrust] = "Check the card on a Mac before you trust it.",
    [TextGivingBack] = "Giving the card back to the Flipper...",
    [TextUnchecked] = "The Mac didn't finish with this card. Lend it to the Mac again, so that "
                      "macOS checks it.",
    [TextMountFailed] =
        "The Flipper couldn't read the card. Press OK to lend it to the Mac, which checks it.",
    [TextSwitchFailed] = "USB didn't switch to the card reader. The card is back on the Flipper.",
    [TextNameNoVolume] = "Name unchanged: no FAT32 volume found.",
    [TextNameNoRoom] = "Name unchanged: no room in the card's top folder.",
    [TextNameTwoLabels] = "Name unchanged: the card has two names.",
    [TextNameFailed] = "Name unchanged: reading the card failed.",
    [TextNameWriteFailed] = "Writing the name failed. Check the card on a Mac before you trust it.",
};

const char* texts_get(TextId id) {
    // An enum may be signed: as unsigned, a negative id is past the end too.
    if((unsigned)id >= (unsigned)TextCount) return "";
    return texts[id];
}

size_t texts_screen(char* out, size_t size, const TextsScreen* screen) {
    const char* note = texts_get(screen->note);
    char errors[32] = "";
    // snprintf is called as a function, not through the C library's checking
    // macro: the sizes are given, and the macro's folded branches would count
    // as untested.
    if(screen->errors > 0) {
        (snprintf)(errors, sizeof errors, "\nCard errors: %" PRIu32, screen->errors);
    }
    int length = (snprintf)(
        out, size, "%s%s%s%s", texts_get(screen->text), *note ? "\n" : "", note, errors);
    return (size_t)length;
}
