// The lending state machine and the screen texts (plan U4). Each test names
// the part of the plan it follows: the seven lending steps, the Back rule, the
// unchecked-card rule, the events table and giving the card back, with
// decisions D4 and D8. Expected texts are written out in the plan's words,
// never taken from the code.

#include <stdio.h>
#include <string.h>

#include "../core/fat32.h"
#include "../core/lend.h"
#include "../core/texts.h"
#include "check.h"
#include "fat_image.h"

// check_text is a check that shows both strings when they differ, within the
// runner's limit on reports.
static bool check_text(const char* got, const char* want, const char* file, int line) {
    static char message[1024];
    snprintf(message, sizeof message, "\"%s\" (wanted \"%s\")", got, want);
    return check_true(strcmp(got, want) == 0, file, line, message);
}
#define CHECK_TEXT(got, want) check_text((got), (want), __FILE__, __LINE__)

// The plan's texts: the start screen and steps 1 and 2, the Back rule, the
// unchecked-card rule and the events table. The rest say the same plainly.
static const struct {
    TextId id;
    const char* want;
} texts[] = {
    {TextNone, ""},
    {TextAskReadWrite, "Show this SD card on the computer?\n> Read and write\n  Read only"},
    {TextAskReadOnly, "Show this SD card on the computer?\n  Read and write\n> Read only"},
    {TextNoCard, "No SD card"},
    {TextHanding, "Handing the card to the Mac..."},
    {TextBusy,
     "The Flipper is using a file on the card. Try again in a moment, or restart the Flipper."},
    {TextNotReady, "The card isn't ready. Take it out, put it back, then try again."},
    {TextLent, "The SD card is on the Mac. Eject it in Finder when you're done."},
    {TextLentReadOnly,
     "The SD card is on the Mac, read only. Eject it in Finder when you're done."},
    {TextWarn,
     "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose "
     "what it is writing."},
    {TextUsingNow, "The Mac is using the card right now."},
    {TextAsleep, "Computer asleep"},
    {TextUnplugged,
     "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card "
     "there. Hold OK to give it to the Flipper now."},
    {TextCardOut, "Card removed. Put it back."},
    {TextDistrust, "Check the card on a Mac before you trust it."},
    {TextGivingBack, "Giving the card back to the Flipper..."},
    {TextUnchecked,
     "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks "
     "it."},
    {TextMountFailed,
     "The Flipper couldn't read the card. Press OK to lend it to the Mac, which checks it."},
    {TextSwitchFailed, "USB didn't switch to the card reader. The card is back on the Flipper."},
    {TextNameNoVolume, "Name unchanged: no FAT32 volume found."},
    {TextNameNoRoom, "Name unchanged: no room in the card's top folder."},
    {TextNameTwoLabels, "Name unchanged: the card has two names."},
    {TextNameFailed, "Name unchanged: reading the card failed."},
    {TextNameWriteFailed, "Writing the name failed. Check the card on a Mac before you trust it."},
};
#define TEXTS (sizeof texts / sizeof texts[0])

TEST(texts_say_what_the_plan_says) {
    CHECK_EQ(TEXTS, TextCount);
    for(size_t i = 0; i < TEXTS; i++) {
        CHECK_TEXT(texts_get(texts[i].id), texts[i].want);
    }
}

TEST(texts_outside_the_list_are_empty) {
    CHECK_TEXT(texts_get(TextCount), "");
    CHECK_TEXT(texts_get((TextId)200), "");
    CHECK_TEXT(texts_get((TextId)-1), "");
}

TEST(texts_screen_puts_the_note_and_the_errors_under_the_text) {
    static const struct {
        const char* name;
        TextsScreen screen;
        const char* want;
    } rows[] = {
        {"a text alone", {TextNoCard, TextNone, 0}, "No SD card"},
        {"a note",
         {TextWarn, TextUsingNow, 0},
         "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose "
         "what it is writing.\nThe Mac is using the card right now."},
        {"errors",
         {TextLent, TextNone, 3},
         "The SD card is on the Mac. Eject it in Finder when you're done.\nCard errors: 3"},
        {"a note and the most errors",
         {TextLent, TextNameNoRoom, 4294967295u},
         "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no "
         "room in the card's top folder.\nCard errors: 4294967295"},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        char out[512];
        CHECK_EQ(texts_screen(out, sizeof out, &rows[i].screen), strlen(rows[i].want));
        CHECK_TEXT(out, rows[i].want);
    }
}

TEST(texts_screen_cuts_to_the_buffer_and_counts_the_whole_screen) {
    TextsScreen screen = {TextNoCard, TextNone, 12};
    char out[8];
    memset(out, 'x', sizeof out);
    CHECK_EQ(texts_screen(out, 5, &screen), strlen("No SD card\nCard errors: 12"));
    CHECK_TEXT(out, "No S");
    CHECK_EQ(out[5], 'x');
    // With no room at all, nothing is written.
    CHECK_EQ(texts_screen(out, 0, &screen), strlen("No SD card\nCard errors: 12"));
    CHECK_EQ(out[0], 'N');
}

// lines_of counts the lines of a text wrapped at its spaces into lines of
// width characters, a line between its parts, as a text box on the screen
// does. A word longer than a line sets too_long.
static size_t lines_of(const char* text, size_t width, bool* too_long) {
    size_t lines = 0;
    const char* at = text;
    for(;;) {
        size_t used = strcspn(at, " \n");
        if(used > width) *too_long = true;
        lines++;
        at += used;
        while(*at == ' ') {
            size_t word = strcspn(++at, " \n");
            if(word > width) *too_long = true;
            if(used + 1 + word <= width) {
                used += 1 + word;
            } else {
                lines++;
                used = word;
            }
            at += word;
        }
        if(*at == 0) return lines;
        at++;
    }
}

// check_fits checks that a screen fits the screen's limits, in printable
// ASCII.
static void check_fits(TextsScreen screen, const char* file, int line) {
    char out[512];
    check_true(texts_screen(out, sizeof out, &screen) < sizeof out, file, line, "room");
    bool ascii = true, too_long = false;
    for(const char* at = out; *at; at++) {
        if(*at != '\n' && (*at < 0x20 || *at > 0x7e)) ascii = false;
    }
    check_true(ascii, file, line, out);
    size_t lines = lines_of(out, TEXTS_LINE_CHARS, &too_long);
    if(!check_true(!too_long && lines <= TEXTS_LINES, file, line, out)) {
        printf("  %zu lines; a word longer than a line: %s\n", lines, too_long ? "yes" : "no");
    }
}
#define CHECK_FITS(text, note, errors) \
    check_fits((TextsScreen){(text), (note), (errors)}, __FILE__, __LINE__)

// Plan U4: "every text fits the 128x64 screen: a limit of lines and of
// characters per line". Each text alone, and the parts that go together: the
// lent texts with the name's notes and the most errors, the warning with its
// note.
TEST(texts_fit_the_screen) {
    for(TextId id = TextNone; id < TextCount; id++) {
        test_row(texts_get(id));
        CHECK_FITS(id, TextNone, 0);
    }
    test_row("the lent texts with notes and errors");
    for(TextId note = TextNameNoVolume; note < TextCount; note++) {
        CHECK_FITS(TextLent, note, 4294967295u);
    }
    CHECK_FITS(TextLent, TextNone, 4294967295u);
    CHECK_FITS(TextLentReadOnly, TextNone, 4294967295u);
    test_row("the warning and its note");
    CHECK_FITS(TextWarn, TextUsingNow, 0);
}

// The line counter itself, on texts whose lines are known, 21 characters wide.
TEST(lines_of_wraps_at_spaces_like_a_text_box) {
    static const struct {
        const char* text;
        size_t lines;
        bool too_long;
    } rows[] = {
        {"", 1, false},
        {"abc", 1, false},
        {"a\nb", 2, false},
        {"twenty-one characters", 1, false},
        {"twenty-one characters a", 2, false},
        {"twenty-two characters!", 2, false},
        {"twenty-two-characters!", 1, true},
        {"a twenty-two-characters! b", 3, true},
        {"  two spaces first", 1, false},
        {"aaaaaaaaaa bbbbbbbbbb\ncccccccccc dddddddddd eeeeeeeeee", 3, false},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].text);
        bool too_long = false;
        CHECK_EQ(lines_of(rows[i].text, 21, &too_long), rows[i].lines);
        CHECK_EQ(too_long, rows[i].too_long);
    }
}

// The world: the doubles that carry out the machine's actions, as the glue
// does against the firmware (plan, Test and Coverage Strategy). A clock;
// storage that refuses to unmount N times or fails to mount; a card that can
// leave and come back, which the Flipper then mounts by itself (fact 5), and
// whose blocks are an image that the tests build (fat_image.h), with reads
// that fail, writes that fail and a read-back that differs; USB; and the SCSI
// layer's medium. The machine runs the real FAT32 module (U4b), for the name
// and for the clean-shutdown bit: its block reads and writes are the
// machine's actions, carried out on the image. After every action the world checks the
// plan's invariants: the card is never mounted while the Mac may use it, no
// card call follows a card removal, at most one result is outstanding, the
// card is read and written only while the app alone has it, and what the app
// takes it gives back before it exits.

#define NONE UINT32_MAX

typedef enum {
    UsbSerial, // the Flipper's own mode, which the app saves
    UsbOurs,
    UsbOther, // another interface took over
} UsbMode;

typedef struct {
    Lend lend;
    uint32_t now;
    bool read_only; // how the test started the lend
    // The card and the Flipper's storage service. mounted is the service's
    // state, which a card taken out keeps until the service's check sees it
    // gone.
    bool card_in, mounted;
    bool mount_failed; // the Flipper tried to mount it and failed
    bool mount_fails; // every mount of this card fails
    int denials; // unmounts refused because a file is open; -1: all
    // The service's check runs once a second passes with no storage call
    // (D9). A check that finds the card gone unmounts it and remembers that;
    // the next check that finds it in mounts it, power-cycling it.
    bool missing_seen;
    uint32_t quiet_at; // the last storage call or check
    // The service's check runs after the tick of the same moment, not before:
    // on the Flipper either may come first (the chaos test tries both).
    bool service_last;
    // USB.
    UsbMode usb;
    bool locked, saved, switch_fails;
    // USB was saved in this lend: from then on no write, until the next
    // lend's card check (D8: the name only before the USB switch).
    bool usb_taken;
    // The app knows USB only from the answers to its checks and switches: it
    // has seen the changes behind its back that came before the last of them.
    unsigned usb_changes, usb_seen, answer_changes;
    // The SCSI layer's medium.
    bool offered;
    // What is on the card, and how it fails: a read that covers fail_read
    // fails; a write fails and changes nothing; a block read back after its
    // write reads byte flip flipped, unless flip is -1, or its read fails.
    Card card;
    uint32_t fail_read;
    bool fail_writes;
    int flip;
    bool read_back_fails;
    uint32_t written; // the block last written, or NONE
    unsigned reads, writes;
    Fat32Action io; // the read or write that the last actions asked for
    // What the world saw. The every-second USB checks stay out of the log
    // unless a test asks for them.
    bool log_checks;
    char log[4096];
    size_t logged, read; // the log's length, and how much a test has read
    unsigned files;
    bool exited;
    // What the app took and owes back until it exits: USB, and the mount
    // that the app's unmount took, until a mount gives it back (D9).
    bool usb_owed, mount_owed;
    // The Mac had the card since the last bit read; the Mac ejected it in
    // this lend; the app's mount failed, and the screen hasn't said so yet.
    bool bit_owed, ejected, mount_failure_unshown;
    // The answer to the last action: delivered at once unless held. Answers
    // that ask again at once nest; the world stops them before they get deep.
    bool hold, answering;
    LendEvent answer;
    unsigned depth;
    uint32_t back_pressed; // when Back last went down
} World;

static const char* const action_names[] = {
    [LendActionCheckCard] = "check-card",
    [LendActionMakeFiles] = "make-files",
    [LendActionUnmount] = "unmount",
    [LendActionRead] = "read",
    [LendActionWrite] = "write",
    [LendActionUsbSave] = "usb-save",
    [LendActionUsbUnlock] = "usb-unlock",
    [LendActionUsbSwitch] = "usb-switch",
    [LendActionUsbLock] = "usb-lock",
    [LendActionUsbCheck] = "usb-check",
    [LendActionOffer] = "offer",
    [LendActionWithdraw] = "withdraw",
    [LendActionUsbRestore] = "usb-restore",
    [LendActionMount] = "mount",
    [LendActionExit] = "exit",
};

// usual_card builds the usual card: a FAT32 volume of 1,000,000 blocks from
// block 0, with 4 KiB clusters, an empty root directory, and its clean-shutdown
// bit set, as fat_image.h builds it.
static Volume usual_card(Card* card) {
    card_init(card, 1000000);
    Volume volume = image_volume(0, 1000000, 8);
    image_fat32(card, &volume);
    return volume;
}

static void world_init(World* w) {
    *w = (World){
        .now = 1000,
        .card_in = true,
        .mounted = true,
        .usb = UsbSerial,
        .locked = true, // the manager's session locked USB (fact 3)
        .fail_read = NONE,
        .flip = -1,
        .written = NONE,
    };
    usual_card(&w->card);
}

// The caller's block buffer, exactly as large as the module may use.
static uint8_t buffer[FAT32_BUFFER_SIZE];

// inside tells whether size bytes at data lie within the caller's buffer.
static bool inside(const uint8_t* data, size_t size) {
    uintptr_t at = (uintptr_t)data, from = (uintptr_t)buffer;
    return at >= from && at - from <= sizeof buffer && size <= sizeof buffer - (at - from);
}

static void world_send(World* w, LendEvent event);

static void world_answer(World* w, LendEvent answer) {
    CHECK(!w->answering); // at most one result outstanding
    w->answering = true;
    w->answer = answer;
    w->answer_changes = w->usb_changes;
}

// knows_usb says whether the app has seen how USB is now.
static bool knows_usb(const World* w) {
    return w->usb_seen == w->usb_changes;
}

// world_release delivers the answer that the world holds.
static void world_release(World* w) {
    if(!w->answering) return;
    w->answering = false;
    if(w->answer.type == LendEventUsbCheck || w->answer.type == LendEventSwitch) {
        w->usb_seen = w->answer_changes;
    }
    if(w->depth >= 64) {
        CHECK(!"an answer that brings its question back for ever");
        return;
    }
    w->depth++;
    world_send(w, w->answer);
    w->depth--;
}

static bool card_call(LendAction action) {
    return action == LendActionMakeFiles || action == LendActionUnmount ||
           action == LendActionRead || action == LendActionWrite || action == LendActionMount ||
           action == LendActionOffer;
}

// world_io carries out the read or the write that the module asked for, as the
// glue does with the SD card's block calls. The app reads and writes the card
// only while it alone has it: unmounted by the Flipper, and with USB not
// switched to our device, so that the Mac can't reach it. It writes only the
// name: one block, in a read-write lend, before the USB switch (D8), and so
// never once USB was saved, also after USB went back.
static void world_io(World* w, bool write) {
    Fat32Action io = w->io;
    CHECK(w->mount_owed && !w->mounted && !w->usb_owed && !w->offered);
    bool ok = CHECK(io.count >= 1 && (uint64_t)io.block + io.count <= w->card.blocks);
    if(write) {
        CHECK(!w->read_only && !w->usb_taken);
        CHECK_EQ(io.count, 1);
        ok = ok && CHECK(inside(io.data, IMAGE_BLOCK_SIZE)); // from the caller's buffer
        w->writes++;
        ok = ok && !w->fail_writes;
        if(ok) {
            card_write(&w->card, io.block, io.data);
            w->written = io.block;
        }
    } else {
        // Once the Mac had the card, the next read is the clean-shutdown bit's.
        w->bit_owed = false;
        w->reads++;
        bool valid = ok && CHECK(inside(io.data, (size_t)io.count * IMAGE_BLOCK_SIZE));
        for(uint32_t i = 0; valid && i < io.count; i++) {
            uint8_t* data = io.data + (size_t)i * IMAGE_BLOCK_SIZE;
            card_read(&w->card, io.block + i, data);
            if(io.block + i == w->fail_read) ok = false;
            if(io.block + i == w->written && w->flip >= 0) data[w->flip] ^= 0xff;
            if(io.block + i == w->written && w->read_back_fails) ok = false;
        }
        ok = ok && valid;
    }
    world_answer(w, (LendEvent){.type = LendEventBlocks, .ok = ok});
}

static void world_act(World* w, LendAction action, bool last) {
    bool answering = w->answering;
    if(action != LendActionUsbCheck || w->log_checks) {
        // A full log stops growing, and the tests that read it then fail.
        size_t room = sizeof w->log - w->logged;
        int length = snprintf(w->log + w->logged, room, "%s ", action_names[action]);
        if(length > 0 && (size_t)length < room) w->logged += (size_t)length;
    }
    CHECK(!w->exited);
    if(card_call(action)) CHECK(w->card_in);
    switch(action) {
    case LendActionCheckCard:
        w->ejected = w->usb_taken = false; // a new lend
        world_answer(w, (LendEvent){.type = LendEventChecked, .present = w->card_in});
        break;
    case LendActionMakeFiles:
        // Before the unmount, never after, and only in a read-write lend.
        CHECK(!w->read_only);
        CHECK(!w->mount_owed && !w->usb_owed);
        w->quiet_at = w->now;
        if(w->mounted) w->files++;
        world_answer(w, (LendEvent){.type = LendEventFilesMade});
        break;
    case LendActionUnmount:
        // The service answers from its own state: "not ready" only once it
        // has the card unmounted, not after a failed mount (firmware notes C3).
        w->quiet_at = w->now;
        if(!w->mounted && !w->mount_failed) {
            world_answer(w, (LendEvent){.type = LendEventUnmount, .unmount = LendUnmountNotReady});
        } else if(w->denials != 0) {
            if(w->denials > 0) w->denials--;
            world_answer(w, (LendEvent){.type = LendEventUnmount, .unmount = LendUnmountDenied});
        } else {
            w->mounted = w->mount_failed = false;
            w->mount_owed = true;
            world_answer(
                w,
                (LendEvent){.type = LendEventUnmount, .unmount = LendUnmountDone, .blocks = w->card.blocks});
        }
        break;
    case LendActionRead:
    case LendActionWrite:
        world_io(w, action == LendActionWrite);
        break;
    case LendActionUsbSave:
        w->saved = w->usb_owed = w->usb_taken = true;
        break;
    case LendActionUsbUnlock:
        w->locked = false;
        break;
    case LendActionUsbSwitch: {
        // A locked USB doesn't switch: whoever switches unlocks it first,
        // as Remote (USB) does (fact 3).
        CHECK(w->saved);
        bool ok = !w->locked && !w->switch_fails;
        if(ok) w->usb = UsbOurs;
        world_answer(w, (LendEvent){.type = LendEventSwitch, .ok = ok});
        break;
    }
    case LendActionUsbLock:
        if(knows_usb(w)) CHECK(w->usb == UsbOurs);
        w->locked = true;
        break;
    case LendActionUsbCheck: {
        LendUsb usb = w->usb != UsbOurs ? LendUsbOther : w->locked ? LendUsbOurs : LendUsbUnlocked;
        world_answer(w, (LendEvent){.type = LendEventUsbCheck, .usb = usb});
        break;
    }
    case LendActionOffer:
        CHECK(!w->offered && !w->mounted);
        if(knows_usb(w)) CHECK(w->usb == UsbOurs && w->locked);
        CHECK(!w->ejected); // the Mac is done with this lend
        w->offered = w->bit_owed = true;
        break;
    case LendActionWithdraw:
        CHECK(w->offered);
        w->offered = false;
        break;
    case LendActionUsbRestore:
        // Unlocked first, and never while the Mac may use the card.
        CHECK(w->saved && !w->locked && !w->offered);
        w->usb = UsbSerial;
        w->saved = w->usb_owed = false;
        break;
    case LendActionMount:
        // USB goes back before the mount (Giving the card back).
        CHECK(!w->usb_owed && !w->offered);
        CHECK(!w->bit_owed); // the clean-shutdown bit first, after every lend (D4)
        // The glue asks the status first, and mounts only a card that the
        // service has unmounted; one whose mount failed it refuses (D9, rule
        // 4; firmware notes C3).
        w->quiet_at = w->now;
        if(!w->mounted && !w->mount_failed) {
            w->mounted = !w->mount_fails;
            w->mount_failed = w->mount_fails;
        }
        w->mount_failure_unshown = !w->mounted;
        w->mount_owed = false;
        world_answer(w, (LendEvent){.type = LendEventMount, .ok = w->mounted});
        break;
    case LendActionExit:
        // Every path out gives USB back,
        CHECK(!w->usb_owed && !w->offered && !w->bit_owed);
        // leaves the card mounted, or to the service, whose check saw it gone
        // and mounts it when it is in, whether it is in now or comes back
        // later (D9, rules 3 and 5),
        CHECK(!w->mount_owed || w->missing_seen);
        // and reports a mount that failed.
        CHECK(!w->mount_failure_unshown);
        w->exited = true;
        break;
    }
    // An action with an answer is the last of its step.
    if(w->answering && !answering) CHECK(last);
    // The card is never mounted while the Mac may use it.
    CHECK(!(w->mounted && w->offered));
}

static void world_do(World* w, LendActions actions) {
    CHECK(actions.count <= LEND_ACTIONS_MAX);
    w->io = actions.card;
    for(size_t i = 0; i < actions.count; i++) {
        world_act(w, actions.action[i], i + 1 == actions.count);
    }
    TextsScreen screen = lend_screen(&w->lend);
    CHECK_FITS(screen.text, screen.note, screen.errors);
    if(screen.text == TextMountFailed) w->mount_failure_unshown = false;
    if(!w->hold) world_release(w);
}

static void world_send(World* w, LendEvent event) {
    event.now = w->now;
    world_do(w, lend_step(&w->lend, &event));
}

static void world_start(World* w, LendHow how) {
    w->read_only = how == LendHowReadOnly;
    world_do(w, lend_start(&w->lend, how, buffer));
}

// check_log checks the actions since the last check, a space after each.
static void check_log(World* w, const char* want, const char* file, int line) {
    char got[sizeof w->log];
    snprintf(got, sizeof got, "%s", w->log + w->read);
    size_t length = strlen(got);
    if(length > 0) got[length - 1] = 0;
    check_text(got, want, file, line);
    w->read = w->logged;
}
#define CHECK_LOG(w, want) check_log((w), (want), __FILE__, __LINE__)

static const char* world_screen(const World* w) {
    static char out[512];
    TextsScreen screen = lend_screen(&w->lend);
    texts_screen(out, sizeof out, &screen);
    return out;
}
#define CHECK_SCREEN(w, want) CHECK_TEXT(world_screen(w), (want))

// The usual card's name step, as the FAT32 module asks for it (U4b): block 0,
// the root directory's first cluster, the label's block written, and read
// back.
#define NAME_IO "read read write read"
// The name step on a card that holds the name already: block 0 and the first
// cluster, and no write.
#define NAMED_IO "read read"

// The plan's texts, as the tests expect them.
#define ASK_RW      "Show this SD card on the computer?\n> Read and write\n  Read only"
#define ASK_RO      "Show this SD card on the computer?\n  Read and write\n> Read only"
#define HANDING     "Handing the card to the Mac..."

// Plan, Buffers and memory: the signals, the core's state and the screen's
// text get 1 KB together, and the transport's and the SCSI commands' state
// take part of it. The lend's state, the FAT32 module's included, keeps to a
// quarter: the module reads into the caller's block buffer and writes from
// it, and holds no block of its own.
TEST(lend_state_fits_its_share_of_the_memory_budget) {
    CHECK(sizeof(Lend) <= 256);
}

// Plan, Start: "lend" lends at once, read-write; "lend-ro" read-only; without
// an argument the start screen asks, read-write first. Step 1 checks the card.
TEST(lend_starts_as_its_argument_says) {
    static const struct {
        const char* name;
        LendHow how;
        const char* actions;
        const char* screen;
    } rows[] = {
        {"no argument", LendHowAsk, "", ASK_RW},
        {"lend", LendHowReadWrite, "check-card", HANDING},
        {"lend-ro", LendHowReadOnly, "check-card", HANDING},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        w.hold = true;
        world_start(&w, rows[i].how);
        CHECK_LOG(&w, rows[i].actions);
        CHECK_SCREEN(&w, rows[i].screen);
    }
}

static void world_press(World* w, LendButton button) {
    if(button == LendButtonBack) w->back_pressed = w->now;
    world_send(w, (LendEvent){.type = LendEventPress, .button = button});
}

static void world_release_button(World* w, LendButton button) {
    world_send(w, (LendEvent){.type = LendEventRelease, .button = button});
}

// world_click presses a button and lets it go.
static void world_click(World* w, LendButton button) {
    world_press(w, button);
    world_release_button(w, button);
}

// Plan, Start: the start screen offers read-write, the default, or read-only.
// OK lends, Back exits.
TEST(lend_start_screen_chooses_then_lends_or_exits) {
    static const struct {
        const char* name;
        LendButton buttons[4];
        size_t count;
        const char* actions;
        const char* screen;
    } rows[] = {
        {"down chooses read-only", {LendButtonDown}, 1, "", ASK_RO},
        {"up chooses read-write again", {LendButtonDown, LendButtonUp}, 2, "", ASK_RW},
        {"down twice stays read-only", {LendButtonDown, LendButtonDown}, 2, "", ASK_RO},
        {"OK lends", {LendButtonOk}, 1, "check-card", HANDING},
        {"OK after down lends", {LendButtonDown, LendButtonOk}, 2, "check-card", HANDING},
        {"back exits", {LendButtonBack}, 1, "exit", ""},
        {"back after down exits", {LendButtonDown, LendButtonBack}, 2, "exit", ""},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        w.hold = true;
        world_start(&w, LendHowAsk);
        for(size_t b = 0; b < rows[i].count; b++) world_click(&w, rows[i].buttons[b]);
        CHECK_LOG(&w, rows[i].actions);
        CHECK_SCREEN(&w, rows[i].screen);
    }
}

#define NO_CARD "No SD card"

// world_steps checks the actions after each answer, one answer at a time:
// steps[0] is what came before, steps[1] what the first answer brought, and so
// on until a NULL.
static void world_steps(World* w, const char* const* steps, const char* file, int line) {
    check_log(w, steps[0], file, line);
    for(size_t i = 1; steps[i]; i++) {
        world_release(w);
        check_log(w, steps[i], file, line);
    }
}
#define CHECK_STEPS(w, ...) world_steps((w), (const char* const[]){__VA_ARGS__, NULL}, __FILE__, __LINE__)

// Plan, steps 1 and 2: no card shows "No SD card". With a card, a read-write
// lend first makes the two empty files, then unmounts; a read-only lend asks
// storage for no write at all.
TEST(lend_checks_the_card_then_makes_the_files_and_unmounts) {
    World w;
    test_row("lend");
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowReadWrite);
    CHECK_STEPS(&w, "check-card", "make-files", "unmount");
    CHECK_SCREEN(&w, HANDING);
    CHECK_EQ(w.files, 1);

    test_row("lend-ro");
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowReadOnly);
    CHECK_STEPS(&w, "check-card", "unmount");
    CHECK_SCREEN(&w, HANDING);
    CHECK_EQ(w.files, 0);

    test_row("read-only from the start screen");
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowAsk);
    w.read_only = true;
    world_click(&w, LendButtonDown);
    world_click(&w, LendButtonOk);
    CHECK_STEPS(&w, "check-card", "unmount");
    CHECK_EQ(w.files, 0);

    static const LendHow hows[] = {LendHowReadWrite, LendHowReadOnly};
    for(size_t i = 0; i < 2; i++) {
        test_row(i == 0 ? "no card, lend" : "no card, lend-ro");
        world_init(&w);
        w.card_in = w.mounted = false;
        world_start(&w, hows[i]);
        CHECK_LOG(&w, "check-card");
        CHECK_SCREEN(&w, NO_CARD);
        world_click(&w, LendButtonOk);
        CHECK_LOG(&w, "");
        CHECK_SCREEN(&w, NO_CARD);
        world_click(&w, LendButtonBack);
        CHECK_LOG(&w, "exit");
    }
}

// Plan, steps 2 and 3, and D8: on a read-write lend the name step comes after
// the unmount and before the USB switch; a read-only lend never asks for it.
// Then USB is saved, unlocked and switched, in that order.
TEST(lend_names_the_card_after_the_unmount_then_switches_usb) {
    World w;
    test_row("lend");
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowReadWrite);
    CHECK_STEPS(
        &w, "check-card", "make-files", "unmount", "read", "read", "write", "read", "usb-save usb-unlock usb-switch");
    CHECK_SCREEN(&w, HANDING);
    CHECK_EQ(w.writes, 1);

    test_row("lend-ro");
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowReadOnly);
    CHECK_STEPS(&w, "check-card", "unmount", "usb-save usb-unlock usb-switch");
    CHECK_SCREEN(&w, HANDING);
    CHECK_EQ(w.reads + w.writes, 0);
}

#define LENT    "The SD card is on the Mac. Eject it in Finder when you're done."
#define LENT_RO "The SD card is on the Mac, read only. Eject it in Finder when you're done."

// Plan, steps 3 and 4: once switched, USB is locked and the card is the Mac's.
TEST(lend_locks_usb_and_offers_the_card) {
    World w;
    test_row("lend");
    world_init(&w);
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_SCREEN(&w, LENT);
    CHECK(w.offered && w.locked && w.usb == UsbOurs);

    test_row("lend-ro");
    world_init(&w);
    world_start(&w, LendHowReadOnly);
    CHECK_LOG(&w, "check-card unmount usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_SCREEN(&w, LENT_RO);
    CHECK(w.offered && w.locked && w.usb == UsbOurs);
}

// pristine is the card as a test built it, want the card as the test wants it
// once the lend has written.
static Card pristine, want;

// world_begin takes the world's card as built as the model of a card that
// nothing changed, and as the card that the test wants until it says more.
static void world_begin(const World* w) {
    pristine = w->card;
    want = w->card;
}

// fatgen103, "FAT Directory Structure": a volume label entry as the module
// adds it. DIR_Name holds the name, padded with a space to 11 bytes, DIR_Attr
// is ATTR_VOLUME_ID, and the rest, first cluster and size included, is 0.
static const uint8_t new_label[IMAGE_ENTRY_SIZE] = {
    'F', 'l', 'i', 'p', 'p', 'e', 'r', '_', 'S', 'D', ' ', 0x08,
};

// A legacy MBR with one partition, a FAT32 volume from block 8192 to the
// card's end (UEFI 2.10, 5.2.1), on a card of the usual size.
static Volume partitioned_card(Card* card) {
    card_init(card, 1000000);
    Partition records[4] = {{0x0c, 8192, 1000000 - 8192}};
    image_mbr(card, records);
    Volume volume = image_volume(8192, 1000000 - 8192, 8);
    image_fat32(card, &volume);
    return volume;
}

// D8 and plan U4b: on a read-write lend the FAT32 module names the card after
// the unmount and before the USB switch. Its reads and its write go out as the
// lend's actions, and their results come back as its events. The card then
// holds the name in its root directory's first cluster, and every other block
// is as it was: block 0 and the boot sector unchanged, also behind a
// partition table. A name that is already right is not written again. A
// read-only lend asks for no read or write at all: every block stays as it
// was.
TEST(lend_names_the_card_through_the_fat32_module) {
    Volume usual = image_volume(0, 1000000, 8);
    static const uint8_t old_label[IMAGE_ENTRY_SIZE] = {'N', 'O', ' ', 'N', 'A', 'M', 'E', ' ', ' ', ' ', ' ', 0x28};
    static const uint8_t named[IMAGE_ENTRY_SIZE] = {
        'F', 'l', 'i', 'p', 'p', 'e', 'r', '_', 'S', 'D', ' ', 0x28};
    World w;

    test_row("no label yet: a new one in the first free slot");
    world_init(&w);
    world_begin(&w);
    memcpy(image_entry(&want, &usual, 0), new_label, IMAGE_ENTRY_SIZE);
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK(w.offered);
    CHECK_EQ(w.writes, 1);
    CHECK_EQ(w.written, image_entry_block(&usual, 0));
    CHECK(card_same(&w.card, &want));

    test_row("a label to update, attribute 0x28: only its name changes");
    world_init(&w);
    memcpy(image_entry(&w.card, &usual, 0), old_label, IMAGE_ENTRY_SIZE);
    world_begin(&w);
    memcpy(image_entry(&want, &usual, 0), named, IMAGE_ENTRY_SIZE);
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK(card_same(&w.card, &want));

    test_row("the name already right: no write");
    world_init(&w);
    memcpy(image_entry(&w.card, &usual, 0), named, IMAGE_ENTRY_SIZE);
    world_begin(&w);
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount " NAMED_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_EQ(w.writes, 0);
    CHECK(card_same(&w.card, &pristine));

    test_row("one partition from block 8192: named in its volume");
    world_init(&w);
    Volume volume = partitioned_card(&w.card);
    world_begin(&w);
    memcpy(image_entry(&want, &volume, 0), new_label, IMAGE_ENTRY_SIZE);
    world_start(&w, LendHowReadWrite);
    // Block 0, the partition's boot sector, its root directory's first
    // cluster, then the label's block written and read back.
    CHECK_LOG(&w, "check-card make-files unmount read " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_EQ(w.written, image_entry_block(&volume, 0));
    CHECK(card_same(&w.card, &want));

    test_row("read-only: no read, no write");
    world_init(&w);
    world_begin(&w);
    world_start(&w, LendHowReadOnly);
    CHECK_LOG(&w, "check-card unmount usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_EQ(w.reads + w.writes, 0);
    CHECK(card_same(&w.card, &pristine));
    // To the end of the lend: the clean-shutdown bit is only read, from block 0
    // and the FAT's first sector, and the app exits.
    world_send(&w, (LendEvent){.type = LendEventAccess});
    world_send(&w, (LendEvent){.type = LendEventEject});
    world_send(&w, (LendEvent){.type = LendEventEjectSent});
    CHECK_LOG(&w, "withdraw usb-unlock usb-restore read read mount exit");
    CHECK_EQ(w.writes, 0);
    CHECK(card_same(&w.card, &pristine));
}

// files puts files in the entries of the usual card's root directory from
// first up to before last.
static void files(Card* card, uint32_t first, uint32_t last) {
    Volume usual = image_volume(0, 1000000, 8);
    for(uint32_t i = first; i < last; i++) entry_short(image_entry(card, &usual, i), "FILE    TXT", 0x20);
}

// The cards of the name step's results (D8, U4b), built on the world's card.
static void card_blank(World* w) {
    card_init(&w->card, 1000000);
}
static void card_fat16(World* w) {
    card_init(&w->card, 200000);
    image_fat16(&w->card, 0, 200000, 4, "FAT16   ");
}
static void card_exfat(World* w) {
    card_init(&w->card, 1000000);
    image_exfat(&w->card, 0, 1000000);
}
static void card_two_partitions(World* w) {
    card_init(&w->card, 1000000);
    Partition records[4] = {{0x0c, 8192, 500000}, {0x0c, 508192, 491808}};
    image_mbr(&w->card, records);
    Volume volume = image_volume(8192, 500000, 8);
    image_fat32(&w->card, &volume);
}
static void card_gpt(World* w) {
    card_init(&w->card, 1000000);
    Partition records[4] = {{0xee, 1, 999999}};
    image_mbr(&w->card, records);
}
// The first cluster's 128 entries in use, and its end in the last of them.
static void card_no_room(World* w) {
    files(&w->card, 0, 127);
}
// The first cluster's 128 entries in use: the directory goes on.
static void card_no_end(World* w) {
    files(&w->card, 0, 128);
}
static void card_two_labels(World* w) {
    Volume usual = image_volume(0, 1000000, 8);
    entry_short(image_entry(&w->card, &usual, 0), "OLD NAME 1 ", 0x08);
    entry_short(image_entry(&w->card, &usual, 1), "OLD NAME 2 ", 0x28);
}
static void card_named(World* w) {
    Volume usual = image_volume(0, 1000000, 8);
    entry_short(image_entry(&w->card, &usual, 0), "Flipper_SD ", 0x08);
}
static void card_read_fails(World* w) {
    w->fail_read = 0;
}
static void card_root_read_fails(World* w) {
    Volume usual = image_volume(0, 1000000, 8);
    w->fail_read = image_entry_block(&usual, 0);
}
static void card_write_fails(World* w) {
    w->fail_writes = true;
}
static void card_read_back_fails(World* w) {
    w->read_back_fails = true;
}
static void card_reads_back_wrong(World* w) {
    w->flip = 5;
}
// A volume of 2,000,000 blocks on the usual card of 1,000,000: it runs past
// the card's capacity, which the unmount gives, so the module leaves it alone
// (U4b) and reads no bit from it.
static void card_too_small(World* w) {
    card_init(&w->card, 1000000);
    Volume volume = image_volume(0, 2000000, 8);
    image_fat32(&w->card, &volume);
}

#define NOTE_NO_VOLUME "\nName unchanged: no FAT32 volume found."
#define NOTE_NO_ROOM   "\nName unchanged: no room in the card's top folder."
#define NOTE_FAILED    "\nName unchanged: reading the card failed."
// From the write on, the label's block may have changed.
#define NOTE_WRITE_FAILED "\nWriting the name failed. Check the card on a Mac before you trust it."

// D8 and plan U4: the card is lent whatever the name step says, and the screen
// says why the name was left alone, or that it failed, never with the card's
// old label. Each card is built by the test and named, or not, by the real
// module: the module's results map onto the lend's, named, already named,
// left alone with its reason, or failed.
TEST(lend_lends_whatever_the_name_step_says_and_shows_why) {
    static const struct {
        const char* name;
        void (*card)(World* w);
        const char* io; // the name step's reads and writes
        const char* note;
        bool written; // the card holds the name now
    } rows[] = {
        {"named", NULL, NAME_IO, "", true},
        {"already named", card_named, NAMED_IO, "", false},
        {"left alone: a blank card", card_blank, "read", NOTE_NO_VOLUME, false},
        {"left alone: FAT16", card_fat16, "read", NOTE_NO_VOLUME, false},
        {"left alone: exFAT", card_exfat, "read", NOTE_NO_VOLUME, false},
        {"left alone: two partitions", card_two_partitions, "read", NOTE_NO_VOLUME, false},
        {"left alone: a protective MBR for GPT", card_gpt, "read read", NOTE_NO_VOLUME, false},
        {"left alone: a volume larger than its card", card_too_small, "read", NOTE_NO_VOLUME, false},
        {"left alone: no room in the first cluster", card_no_room, "read read", NOTE_NO_ROOM, false},
        {"left alone: the first cluster holds no end", card_no_end, "read read", NOTE_NO_ROOM, false},
        {"left alone: two labels",
         card_two_labels,
         "read read",
         "\nName unchanged: the card has two names.",
         false},
        {"failed: a read", card_read_fails, "read", NOTE_FAILED, false},
        {"failed: a read of the first cluster", card_root_read_fails, "read read", NOTE_FAILED, false},
        {"failed: the write", card_write_fails, "read read write", NOTE_WRITE_FAILED, false},
        {"failed: the read-back's read", card_read_back_fails, NAME_IO, NOTE_WRITE_FAILED, true},
        {"failed: the read-back differs", card_reads_back_wrong, NAME_IO, NOTE_WRITE_FAILED, true},
    };
    Volume usual = image_volume(0, 1000000, 8);
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(rows[i].card) rows[i].card(&w);
        world_begin(&w);
        if(rows[i].written) memcpy(image_entry(&want, &usual, 0), new_label, IMAGE_ENTRY_SIZE);
        world_start(&w, LendHowReadWrite);
        char log[256];
        snprintf(
            log, sizeof log, "check-card make-files unmount %s usb-save usb-unlock usb-switch usb-lock offer", rows[i].io);
        CHECK_LOG(&w, log);
        CHECK(w.offered);
        char screen[256];
        snprintf(screen, sizeof screen, "%s%s", LENT, rows[i].note);
        CHECK_SCREEN(&w, screen);
        CHECK(card_same(&w.card, &want));
    }
}

// world_service runs the storage service's card check once a second has
// passed with no storage call (D9; firmware notes C3). A check that finds the
// card gone unmounts it; the next one that finds it in mounts it, power-cycling
// it whatever its state: never while the app has it mounted or offered.
static void world_service(World* w) {
    if((uint32_t)(w->now - w->quiet_at) < 1000) return;
    w->quiet_at = w->now;
    if(!w->card_in) {
        if(!w->missing_seen) w->mounted = w->mount_failed = false;
        w->missing_seen = true;
    } else if(w->missing_seen) {
        w->missing_seen = false;
        CHECK(!w->mounted && !w->offered);
        w->mounted = !w->mount_fails;
        w->mount_failed = w->mount_fails;
        w->mount_owed = false;
    }
}

// world_tick moves the clock on in steps of 100 ms, with a tick each, as the
// glue does, and the storage service checks the card when its second comes.
static void world_tick(World* w, uint32_t ms) {
    for(uint32_t t = 0; t < ms; t += 100) {
        w->now += 100;
        if(!w->service_last) world_service(w);
        world_send(w, (LendEvent){.type = LendEventTick});
        if(w->service_last) world_service(w);
    }
}

// world_remove takes the card out. The storage service notices at its next
// check. The clean-shutdown bit of a card that left is no longer read (D9).
static void world_remove(World* w) {
    w->card_in = false;
    w->bit_owed = w->mount_failure_unshown = false;
    world_send(w, (LendEvent){.type = LendEventCard, .present = false});
}

// world_insert puts the card back. The service mounts it at its next check
// only if an earlier one saw it gone (D9).
static void world_insert(World* w) {
    w->card_in = true;
    world_send(w, (LendEvent){.type = LendEventCard, .present = true});
}

static unsigned count_of(const char* log, const char* action) {
    unsigned count = 0;
    size_t length = strlen(action);
    for(const char* at = log; (at = strstr(at, action)); at += length) {
        if((at == log || at[-1] == ' ') && (at[length] == ' ' || at[length] == 0)) count++;
    }
    return count;
}

#define BUSY \
    "The Flipper is using a file on the card. Try again in a moment, or restart the Flipper."
#define NOT_READY "The card isn't ready. Take it out, put it back, then try again."

// Plan, step 2 and D4: a denied unmount is tried again at each tick for up to
// 2 s, then "The Flipper is using a file...", and Back exits.
TEST(lend_unmount_is_retried_for_up_to_2_s) {
    World w;
    test_row("refused 3 times, then done");
    world_init(&w);
    w.denials = 3;
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount");
    world_tick(&w, 200);
    CHECK_LOG(&w, "unmount unmount");
    world_tick(&w, 100);
    CHECK_LOG(&w, "unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_SCREEN(&w, LENT);

    test_row("refused for 2 s");
    world_init(&w);
    w.denials = -1;
    world_start(&w, LendHowReadOnly);
    world_tick(&w, 1900);
    CHECK_SCREEN(&w, HANDING);
    CHECK_EQ(count_of(w.log, "unmount"), 20); // at 0, 100, ... 1900 ms
    world_tick(&w, 100);
    CHECK_EQ(count_of(w.log, "unmount"), 21); // and at 2 s, the last
    CHECK_SCREEN(&w, BUSY);
    world_tick(&w, 1000);
    CHECK_EQ(count_of(w.log, "unmount"), 21);
    w.read = w.logged;
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
    CHECK(w.mounted);

    test_row("back while the unmount is retried");
    world_init(&w);
    w.denials = -1;
    world_start(&w, LendHowReadWrite);
    world_tick(&w, 300);
    w.read = w.logged;
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");

    test_row("the card leaves while the unmount is retried");
    world_init(&w);
    w.denials = -1;
    world_start(&w, LendHowReadWrite);
    world_tick(&w, 300);
    w.read = w.logged;
    world_remove(&w);
    world_tick(&w, 300);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, NO_CARD);
}

// Plan, step 2: "not ready" while a card is in is refused. A card that the
// Flipper couldn't mount isn't "not ready": its unmount succeeds and it is lent.
TEST(lend_refuses_a_card_that_isnt_ready_but_lends_one_that_failed_to_mount) {
    World w;
    test_row("not ready");
    world_init(&w);
    w.mounted = false;
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount");
    CHECK_SCREEN(&w, NOT_READY);
    world_tick(&w, 3000);
    CHECK_LOG(&w, "");
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");

    test_row("failed to mount");
    world_init(&w);
    w.mounted = false;
    w.mount_failed = true;
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(&w, "check-card make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");
    CHECK_EQ(w.files, 0);
    CHECK_SCREEN(&w, LENT);
}

#define GIVING_BACK "Giving the card back to the Flipper..."
#define DISTRUST    "Check the card on a Mac before you trust it."
#define SWITCH_FAILED "USB didn't switch to the card reader. The card is back on the Flipper."
#define MOUNT_FAILED \
    "The Flipper couldn't read the card. Press OK to lend it to the Mac, which checks it."

// Plan U4: the switch to our device fails: the saved mode restored, the card
// mounted again, and the screen says so. The Mac never had the card, so there
// is no clean-shutdown bit to read.
TEST(lend_gives_usb_back_and_mounts_when_the_switch_fails) {
    World w;
    test_row("lend");
    world_init(&w);
    w.switch_fails = true;
    world_start(&w, LendHowReadWrite);
    CHECK_LOG(
        &w,
        "check-card make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-unlock "
        "usb-restore mount");
    CHECK(w.mounted && w.usb == UsbSerial);
    CHECK_SCREEN(&w, SWITCH_FAILED);
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");

    test_row("lend-ro, and the mount fails too");
    world_init(&w);
    w.switch_fails = w.mount_fails = true;
    world_start(&w, LendHowReadOnly);
    CHECK_LOG(&w, "check-card unmount usb-save usb-unlock usb-switch usb-unlock usb-restore mount");
    CHECK_SCREEN(&w, MOUNT_FAILED);

    // A swap while that mount's answer is outstanding: the card is mounted
    // once it has settled, and the screen says to check it, as after every
    // swap (D9, rule 3), not that USB didn't switch.
    test_row("a swap during the mount");
    world_init(&w);
    w.switch_fails = true;
    w.hold = true;
    world_start(&w, LendHowReadWrite);
    for(unsigned a = 0; a < 8; a++) world_release(&w); // up to the switch's answer
    CHECK_EQ(w.lend.state, LendStateMount);
    world_remove(&w);
    world_insert(&w);
    w.hold = false;
    world_release(&w);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS);
    CHECK_LOG(&w, "mount");
    CHECK(w.mounted);
    CHECK_SCREEN(&w, DISTRUST);
}

static void world_event(World* w, LendEventType type) {
    world_send(w, (LendEvent){.type = type});
}

// world_access is the Mac reading or writing the card, which it can only do
// while the card is offered.
static void world_access(World* w) {
    CHECK(w->offered);
    world_event(w, LendEventAccess);
}

// world_lent starts a lend that goes through to the Mac and reads the log.
static void world_lent(World* w, LendHow how) {
    world_start(w, how);
    CHECK(w->offered);
    w->read = w->logged;
}

// Plan, steps 5-7 and Giving the card back: an eject ends the lend once its
// CSW has been sent. Then the medium goes, USB goes back, the clean-shutdown
// bit is read, and only then the card is mounted again; the app exits.
TEST(lend_ends_after_an_eject_once_its_csw_is_sent) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_event(&w, LendEventEject);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, GIVING_BACK);
    world_tick(&w, 500);
    CHECK_LOG(&w, "");
    CHECK(w.offered && w.usb == UsbOurs);
    w.hold = true;
    world_event(&w, LendEventEjectSent);
    // Block 0, then the FAT's first sector.
    CHECK_STEPS(&w, "withdraw usb-unlock usb-restore read", "read", "mount", "exit");
    CHECK(w.exited && w.mounted && w.usb == UsbSerial);
}

#define UNCHECKED \
    "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks it."

// The usual card's clean-shutdown bit, as the FAT32 module reads it (U4b):
// block 0, then the first sector of the FAT.
#define BIT_IO "read read"
// The usual card's FATs start at block 32, after its 32 reserved sectors
// (fat_image.h). FAT[1] is the second of the first sector's 4-byte entries,
// and the clean-shutdown bit is its bit 27: bit 3 of byte 7 (fatgen103, "FAT
// Data Structure").
#define USUAL_FAT 32

// The Mac clears the bit while it has the volume (D4), in both FATs.
static void card_bit_clear(World* w) {
    Volume usual = image_volume(0, 1000000, 8);
    for(uint32_t f = 0; f < usual.fats; f++) card_at(&w->card, USUAL_FAT + f * usual.fat_size)[7] &= 0xf7;
}
// A read of the FAT that fails, which counts as a clear bit.
static void card_bit_unread(World* w) {
    w->fail_read = USUAL_FAT;
}
// The bit of a partition's volume, cleared: its FAT starts 32 blocks into it.
static void card_partition_bit_clear(World* w) {
    Volume volume = partitioned_card(&w->card);
    card_at(&w->card, volume.start + volume.reserved)[7] &= 0xf7;
}

// Plan, Unchecked card: after every lend the clean-shutdown bit decides. A
// clear bit, or a read error, which the module reports as clear, gives the
// unchecked-card text until Back; a set bit gives none. After an eject, a card
// that isn't FAT32 gives none either.
TEST(lend_after_an_eject_the_clean_shutdown_bit_decides_the_text) {
    static const struct {
        const char* name;
        void (*card)(World* w);
        const char* end;
        const char* screen;
    } rows[] = {
        {"clean", NULL, "withdraw usb-unlock usb-restore " BIT_IO " mount exit", ""},
        {"clear", card_bit_clear, "withdraw usb-unlock usb-restore " BIT_IO " mount", UNCHECKED},
        {"a read error, as clear", card_bit_unread, "withdraw usb-unlock usb-restore " BIT_IO " mount", UNCHECKED},
        {"no FAT32 volume", card_blank, "withdraw usb-unlock usb-restore read mount exit", ""},
        {"a volume larger than its card", card_too_small, "withdraw usb-unlock usb-restore read mount exit", ""},
        {"one partition, its bit clear",
         card_partition_bit_clear,
         "withdraw usb-unlock usb-restore read " BIT_IO " mount",
         UNCHECKED},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(rows[i].card) rows[i].card(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        world_event(&w, LendEventEject);
        world_event(&w, LendEventEjectSent);
        CHECK_LOG(&w, rows[i].end);
        CHECK_SCREEN(&w, rows[i].screen);
        CHECK(w.mounted);
        world_press(&w, LendButtonBack);
        CHECK(w.exited);
    }
}

#define GIVE_BACK "withdraw usb-unlock usb-restore " BIT_IO " mount exit"

// Plan, step 6, and the last review: after an eject the app waits for its CSW
// to go out, so that the Mac sees the eject complete, but for 2 s at most
// (LEND_CSW_MS). Then the lend ends as if the CSW had gone out: the Mac
// ejected the card, so a card without a FAT32 volume gets no unchecked-card
// text. A second eject doesn't make the wait longer, and a CSW that goes out
// late adds nothing.
TEST(lend_ends_2_s_after_an_eject_whose_csw_never_goes_out) {
    static const struct {
        const char* name;
        void (*card)(World* w);
        const char* end;
    } rows[] = {
        {"the usual card", NULL, GIVE_BACK},
        {"no FAT32 volume", card_blank, "withdraw usb-unlock usb-restore read mount exit"},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(rows[i].card) rows[i].card(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        w.ejected = true;
        world_event(&w, LendEventEject);
        world_tick(&w, 1900);
        CHECK_LOG(&w, "");
        CHECK_SCREEN(&w, GIVING_BACK);
        CHECK(w.offered && w.usb == UsbOurs);
        world_tick(&w, 100);
        CHECK_LOG(&w, rows[i].end);
        CHECK_SCREEN(&w, "");
        CHECK(w.exited);
        world_event(&w, LendEventEjectSent);
        CHECK_LOG(&w, "");
    }

    test_row("a second eject");
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.ejected = true;
    world_event(&w, LendEventEject);
    world_tick(&w, 1500);
    world_event(&w, LendEventEject);
    world_tick(&w, 400);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, GIVE_BACK);

    // The card leaves after the eject, and the CSW never goes out: at 2 s USB
    // goes back, and the card, which isn't the app's to mount, is to be
    // checked on a Mac (events table).
    test_row("the card out after the eject");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.ejected = true;
    world_event(&w, LendEventEject);
    world_remove(&w);
    CHECK_LOG(&w, "withdraw");
    world_tick(&w, 1900);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, GIVING_BACK);
    world_tick(&w, 100);
    CHECK_LOG(&w, "usb-unlock usb-restore");
    CHECK_SCREEN(&w, DISTRUST);
}

// Plan, Back rule: Back before the Mac's first read, write or PREVENT lock, or
// after an eject, gives the card back with no warning: at once, or after an
// eject once the eject's CSW has been sent (step 6).
TEST(lend_back_before_the_mac_holds_the_card_gives_it_back_at_once) {
    World w;
    test_row("before any access");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_tick(&w, 300);
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, GIVE_BACK);
    CHECK(w.exited);

    test_row("after an eject, before its CSW");
    world_init(&w);
    world_lent(&w, LendHowReadOnly);
    world_access(&w);
    world_event(&w, LendEventEject);
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "");
    CHECK(w.usb == UsbOurs);
    CHECK_SCREEN(&w, GIVING_BACK);
    world_event(&w, LendEventEjectSent);
    CHECK_LOG(&w, GIVE_BACK);
    CHECK(w.exited);
}

// How a hand-over goes on after a Back press, other than the usual way.
static void unmount_denied(World* w) {
    w->denials = 1;
}
static void unmount_not_ready(World* w) {
    w->mounted = false;
}
static void switch_fails(World* w) {
    w->switch_fails = true;
}
static void mount_fails(World* w) {
    w->mount_fails = true;
}

// Plan, Back rule and events table: Back before the Mac's first read, write or
// PREVENT lock gives the card back at once, also while the card is still on
// its way to the Mac. A press there, short or held, waits only for the answer
// that is outstanding. Then nothing more is asked of the card, not even the
// name step's next read or write; USB goes back if it was taken, the card is
// mounted again if it was unmounted, and the app exits. The card is never
// offered. A failed switch or mount still shows on the screen.
TEST(lend_back_while_handing_gives_the_card_back_at_once) {
    static const struct {
        const char* name;
        LendHow how;
        void (*setup)(World* w);
        unsigned answers; // the answers let through before Back
        const char* end; // the actions once the outstanding answer is in
        const char* screen;
        bool named; // the name was written before Back
    } rows[] = {
        {"the card check", LendHowReadWrite, NULL, 0, "exit", "", false},
        {"the empty files", LendHowReadWrite, NULL, 1, "exit", "", false},
        {"the unmount", LendHowReadWrite, NULL, 2, "mount exit", "", false},
        {"the unmount, denied", LendHowReadWrite, unmount_denied, 2, "exit", "", false},
        {"the unmount, not ready", LendHowReadWrite, unmount_not_ready, 2, "exit", "", false},
        {"the unmount, then the mount fails", LendHowReadWrite, mount_fails, 2, "mount", MOUNT_FAILED, false},
        {"the name step's read of block 0", LendHowReadWrite, NULL, 3, "mount exit", "", false},
        {"the name step's read of the first cluster", LendHowReadWrite, NULL, 4, "mount exit", "", false},
        {"the name step's write", LendHowReadWrite, NULL, 5, "mount exit", "", true},
        {"the name step's read-back", LendHowReadWrite, NULL, 6, "mount exit", "", true},
        {"the switch", LendHowReadWrite, NULL, 7, "usb-unlock usb-restore mount exit", "", true},
        {"the switch, which fails", LendHowReadWrite, switch_fails, 7, "usb-unlock usb-restore mount", SWITCH_FAILED, true},
        {"read-only: the card check", LendHowReadOnly, NULL, 0, "exit", "", false},
        {"read-only: the unmount", LendHowReadOnly, NULL, 1, "mount exit", "", false},
        {"read-only: the switch", LendHowReadOnly, NULL, 2, "usb-unlock usb-restore mount exit", "", false},
    };
    Volume usual = image_volume(0, 1000000, 8);
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(rows[i].setup) rows[i].setup(&w);
        world_begin(&w);
        if(rows[i].named) memcpy(image_entry(&want, &usual, 0), new_label, IMAGE_ENTRY_SIZE);
        w.hold = true;
        world_start(&w, rows[i].how);
        for(unsigned answer = 0; answer < rows[i].answers; answer++) world_release(&w);
        world_click(&w, LendButtonBack);
        CHECK_SCREEN(&w, GIVING_BACK);
        w.read = w.logged;
        w.hold = false;
        world_release(&w);
        CHECK_LOG(&w, rows[i].end);
        CHECK_SCREEN(&w, rows[i].screen);
        CHECK(w.exited == (rows[i].screen[0] == 0));
        CHECK(!strstr(w.log, "offer"));
        CHECK(card_same(&w.card, &want));
    }

    test_row("held through the switch");
    World w;
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowReadOnly);
    world_release(&w);
    world_release(&w); // the switch is outstanding
    world_press(&w, LendButtonBack);
    w.read = w.logged;
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, "usb-unlock usb-restore mount exit");
    world_tick(&w, 2100);
    CHECK_LOG(&w, "");
}

static void world_prevent(World* w, bool prevent) {
    CHECK(w->offered);
    world_send(w, (LendEvent){.type = LendEventPrevent, .prevent = prevent});
}

#define WARN \
    "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose " \
    "what it is writing."
#define NOW "\nThe Mac is using the card right now."

// Plan, Back rule: from the Mac's first read or write, or a PREVENT lock,
// until an eject or an unplug, Back warns first and gives nothing back. A
// read or write in the last few seconds (LEND_RECENT_MS) adds a line. A Mac
// gone quiet still holds the card.
TEST(lend_back_while_the_mac_holds_the_card_warns_first) {
    static const struct {
        const char* name;
        bool read, lock, allow;
        uint32_t wait;
        const char* actions;
        const char* screen;
    } rows[] = {
        {"right after a read", true, false, false, 0, "", WARN NOW},
        {"4.9 s after a read", true, false, false, 4900, "", WARN NOW},
        {"5 s after a read", true, false, false, 5000, "", WARN},
        {"10 s after a read", true, false, false, 10000, "", WARN},
        {"a PREVENT lock alone", false, true, false, 0, "", WARN},
        {"a PREVENT lock, then allow", false, true, true, 0, "", WARN},
        {"a read, then allow", true, false, true, 6000, "", WARN},
        {"allow alone", false, false, true, 0, GIVE_BACK, ""},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        world_lent(&w, LendHowReadWrite);
        if(rows[i].read) world_access(&w);
        if(rows[i].lock) world_prevent(&w, true);
        if(rows[i].allow) world_prevent(&w, false);
        world_tick(&w, rows[i].wait);
        world_click(&w, LendButtonBack);
        CHECK_LOG(&w, rows[i].actions);
        CHECK_SCREEN(&w, rows[i].screen);
    }
}

// Plan, Back rule and events table: Back held for 2 s gives the card back
// anyway. Then the clean-shutdown bit decides the text, and a card that isn't
// FAT32 gets the unchecked-card text too, since nothing checked it. Let go
// before 2 s, nothing is given back.
TEST(lend_back_held_for_2_s_gives_the_card_back_anyway) {
    static const struct {
        const char* name;
        void (*card)(World* w);
        uint32_t hold;
        const char* actions;
        const char* screen;
    } rows[] = {
        {"clean", NULL, 2000, GIVE_BACK, ""},
        {"clear", card_bit_clear, 2000, "withdraw usb-unlock usb-restore " BIT_IO " mount", UNCHECKED},
        {"no FAT32 volume", card_blank, 2000, "withdraw usb-unlock usb-restore read mount", UNCHECKED},
        {"let go at 1.9 s", NULL, 1900, "", WARN NOW},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(rows[i].card) rows[i].card(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        world_press(&w, LendButtonBack);
        CHECK_SCREEN(&w, WARN NOW);
        world_tick(&w, rows[i].hold);
        world_release_button(&w, LendButtonBack);
        world_tick(&w, 3000);
        CHECK_LOG(&w, rows[i].actions);
        CHECK_SCREEN(&w, rows[i].screen);
    }

    test_row("two short holds");
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_press(&w, LendButtonBack);
    world_tick(&w, 1500);
    world_release_button(&w, LendButtonBack);
    world_press(&w, LendButtonBack);
    world_tick(&w, 1500);
    CHECK_LOG(&w, "");
    world_tick(&w, 500);
    CHECK_LOG(&w, GIVE_BACK);
}

// Plan, step 4 and D4: every second the machine asks whether USB is still ours
// and locked, and locks it again if the old session's unlock cleared the lock
// (fact 3).
TEST(lend_checks_usb_every_second_and_locks_it_again) {
    World w;
    test_row("all well");
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    world_tick(&w, 900);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, "usb-check");
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check");

    test_row("the lock lost");
    w.locked = false;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check usb-lock");
    CHECK(w.locked && w.offered);
    CHECK_SCREEN(&w, LENT);

    test_row("Back while a check is outstanding waits for its answer");
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    w.hold = true;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check");
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "");
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, GIVE_BACK);
}

#define UNPLUGGED                                                                          \
    "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card " \
    "there. Hold OK to give it to the Flipper now."

// Plan, step 4 and events table: another interface took over. For the Mac
// that is an unplug: the medium goes and its hold ends. The machine switches
// back to our device and locks USB, so the Mac sees the card again and checks
// it (fact 17). If that switch fails it waits as after an unplug, and tries
// again at the next check. The card never goes back to the Flipper this way.
TEST(lend_switches_back_when_another_interface_takes_over) {
    World w;
    test_row("switched back");
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.usb = UsbOther;
    w.locked = false;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check withdraw usb-unlock usb-switch usb-lock offer");
    CHECK_SCREEN(&w, LENT);
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, GIVE_BACK);

    test_row("the other interface left USB locked");
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    w.usb = UsbOther;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check withdraw usb-unlock usb-switch usb-lock offer");
    CHECK_SCREEN(&w, LENT);

    test_row("the switch fails, then works");
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.usb = UsbOther;
    w.locked = false;
    w.switch_fails = true;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check withdraw usb-unlock usb-switch");
    CHECK_SCREEN(&w, UNPLUGGED);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, UNPLUGGED);
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check usb-unlock usb-switch");
    w.switch_fails = false;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check usb-unlock usb-switch usb-lock offer");
    CHECK_SCREEN(&w, LENT);
    CHECK(w.mount_owed && !w.mounted);
}

static void world_cable(World* w, bool plugged) {
    world_send(w, (LendEvent){.type = LendEventCable, .plugged = plugged});
}

// Plan, step 5 and events table: a pulled cable doesn't end the lend. The
// medium goes, and the Mac's hold with it. The machine waits; when the cable
// returns it offers the card again, so that macOS checks it (fact 17). A short
// Back gives nothing back; a held OK does, and the bit then decides the text.
// So does a held Back, as in every state (lend_back_held_ends_the_lend_in_every_state).
TEST(lend_waits_after_a_pulled_cable_and_offers_the_card_again) {
    World w;
    test_row("the cable returns");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_cable(&w, false);
    CHECK_LOG(&w, "withdraw");
    CHECK_SCREEN(&w, UNPLUGGED);
    world_click(&w, LendButtonBack);
    world_tick(&w, 3000);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, UNPLUGGED);
    world_cable(&w, true);
    CHECK_LOG(&w, "offer");
    CHECK_SCREEN(&w, LENT);
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, GIVE_BACK);

    static const struct {
        const char* name;
        void (*card)(World* w);
        uint32_t hold;
        const char* actions;
        const char* screen;
    } rows[] = {
        {"OK held, clean", NULL, 2000, "usb-unlock usb-restore " BIT_IO " mount exit", ""},
        {"OK held, clear", card_bit_clear, 2000, "usb-unlock usb-restore " BIT_IO " mount", UNCHECKED},
        {"OK held, no FAT32 volume", card_blank, 2000, "usb-unlock usb-restore read mount", UNCHECKED},
        {"OK let go at 1.9 s", NULL, 1900, "", UNPLUGGED},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        world_init(&w);
        if(rows[i].card) rows[i].card(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        world_cable(&w, false);
        CHECK_LOG(&w, "withdraw");
        world_press(&w, LendButtonOk);
        world_tick(&w, rows[i].hold);
        world_release_button(&w, LendButtonOk);
        world_tick(&w, 3000);
        CHECK_LOG(&w, rows[i].actions);
        CHECK_SCREEN(&w, rows[i].screen);
    }

    test_row("OK held while lent does nothing");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_press(&w, LendButtonOk);
    world_tick(&w, 3000);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, LENT);

    test_row("pulled after an eject, before its CSW");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_event(&w, LendEventEject);
    world_cable(&w, false);
    CHECK_LOG(&w, GIVE_BACK);
}

#define CARD_OUT "Card removed. Put it back."

// Plan, events table: the card leaves the Flipper while lent. All card access
// stops at once and the medium goes. The app stays open. D9, rule 1: the
// returned card is left alone until it has been back for 1.5 s with no storage
// call of the app's; by then the storage service has checked it, and mounted
// it, as it saw it gone. Rule 2: the app unmounts it then, and offers it to the
// Mac as a new medium, so that macOS checks it (fact 17).
TEST(lend_card_removed_and_put_back_is_offered_to_the_mac_again) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_remove(&w);
    CHECK_LOG(&w, "withdraw");
    CHECK_SCREEN(&w, CARD_OUT);
    world_tick(&w, 3000);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, CARD_OUT);
    world_insert(&w);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, HANDING);
    world_tick(&w, LEND_SETTLE_MS - 100); // the service mounts it at 1 s
    CHECK_LOG(&w, "");
    CHECK(w.mounted);
    CHECK_SCREEN(&w, HANDING);
    world_tick(&w, 100);
    CHECK_LOG(&w, "unmount offer");
    CHECK_SCREEN(&w, LENT);
    CHECK(w.offered && !w.mounted);
    // A new medium: the Mac's hold starts again with its first read.
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, GIVE_BACK);
}

// D9, rule 2: a settled card whose unmount is "not ready" is one that the
// storage service won't mount: a swap that it didn't see, here 300 ms out
// between two of its checks, or a mount of its own that failed. The lend ends,
// as with a held Back: USB goes back, the card is mounted without its bit, and
// the screen says to check it (rule 3).
TEST(lend_ends_when_a_settled_card_is_not_ready) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_remove(&w);
    world_tick(&w, 300);
    world_insert(&w);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS - 100);
    CHECK_LOG(&w, "");
    CHECK(!w.mounted);
    world_tick(&w, 100);
    CHECK_LOG(&w, "unmount usb-unlock usb-restore mount");
    CHECK(w.mounted && w.usb == UsbSerial);
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
}

// D8 and U4b: the module checks the volume against the card's own capacity.
// A card that comes back while lent may be another card: its unmount gives its
// capacity, and its bit is read against that. A card of 2,000,000 blocks,
// whose volume fills it and whose bit is clear, replaces the usual card of
// 1,000,000: against the old capacity its volume would run past the card, and
// would count as none. A card of 500,000 blocks with the usual volume of
// 1,000,000 replaces it: against the old capacity that volume would pass, and
// its bit would be read from a FAT that the card may not hold.
TEST(lend_reads_the_bit_of_a_returned_card_against_its_own_capacity) {
    static const struct {
        const char* name;
        uint32_t card, volume; // blocks
        const char* end;
        const char* screen;
    } rows[] = {
        {"a larger card", 2000000, 2000000, "withdraw usb-unlock usb-restore " BIT_IO " mount", UNCHECKED},
        {"a smaller card whose volume runs past it",
         500000,
         1000000,
         "withdraw usb-unlock usb-restore read mount exit",
         ""},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        world_remove(&w);
        card_init(&w.card, rows[i].card);
        Volume volume = image_volume(0, rows[i].volume, 8);
        image_fat32(&w.card, &volume);
        card_at(&w.card, volume.reserved)[7] &= 0xf7;
        world_tick(&w, 1000); // the swap takes a second: the service sees the card gone
        world_insert(&w);
        // The service mounts the new card; once it settled, the app unmounts
        // it and offers it with the capacity that the unmount gave (D9, rule
        // 2).
        world_tick(&w, LEND_SETTLE_MS);
        CHECK(w.offered);
        world_access(&w);
        world_event(&w, LendEventEject);
        w.read = w.logged;
        world_event(&w, LendEventEjectSent);
        CHECK_LOG(&w, rows[i].end);
        CHECK_SCREEN(&w, rows[i].screen);
    }
}

// D9, rule 3: at the end of every lend with a card in, the card is mounted. A
// card that came back and isn't offered again waits until it has settled; then
// the app mounts it without reading its clean-shutdown bit, and the screen says
// "Check the card on a Mac before you trust it." Back exits. Whether the
// storage service saw the swap or not, the card ends up mounted once (rule 4:
// the mount action leaves a mounted card as it is).
TEST(lend_mounts_a_returned_card_once_it_settled_when_the_lend_ends) {
    static const struct {
        const char* name;
        uint32_t out; // how long the card is out
        bool unplugged; // the cable is out when the card comes back
    } rows[] = {
        {"Back before it settled, a swap that the service didn't see", 300, false},
        {"Back before it settled, a swap that the service saw and mounts meanwhile", 1000, false},
        {"put back with the cable out", 300, true},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        if(rows[i].unplugged) world_cable(&w, false);
        world_remove(&w);
        world_tick(&w, rows[i].out);
        w.read = w.logged;
        world_insert(&w);
        if(!rows[i].unplugged) world_press(&w, LendButtonBack);
        CHECK_LOG(&w, "usb-unlock usb-restore");
        CHECK_SCREEN(&w, GIVING_BACK);
        world_tick(&w, LEND_SETTLE_MS - 100);
        CHECK_LOG(&w, "");
        world_tick(&w, 100);
        CHECK_LOG(&w, "mount");
        CHECK(w.mounted && w.usb == UsbSerial);
        CHECK_SCREEN(&w, DISTRUST);
        world_click(&w, LendButtonBack);
        CHECK_LOG(&w, "exit");
    }
}

// D9, rules 1, 3 and 5: a card that leaves while an answer is outstanding,
// after the app's unmount, ends the lend once that answer is in. A card that
// is back by then, or comes back later, while the screen says so, is a swap
// that the storage service may not have seen: it settles from its return and
// is mounted, with the distrust text. Here the swap is unseen, but for one
// that the service sees.
TEST(lend_mounts_a_card_swapped_while_an_answer_is_outstanding) {
    static const struct {
        const char* name;
        LendHow how;
        size_t answers; // answered before the card leaves, from the start
        bool lend_first; // lend, then press Back before the card leaves
        const char* outstanding;
        const char* after;
        const char* out; // the screen once the answer is in, if the card is still out then
        uint32_t away; // how long the card is out, if it is back before the answer
        // How long after the card is back the answer comes. A storage call's
        // answer restarts the settle: the storage service was busy with it.
        uint32_t late;
    } rows[] = {
        {"the unmount", LendHowReadOnly, 1, false, "unmount", "", NULL, 0, 0},
        {"the name's first read, the card out for 2 s", LendHowReadWrite, 3, false, "read", "", NULL, 2000, 0},
        {"the name's first read", LendHowReadWrite, 3, false, "read", "", NULL, 0, 0},
        {"the name's write", LendHowReadWrite, 5, false, "write", "", NULL, 0, 0},
        {"the switch", LendHowReadOnly, 2, false, "usb-save usb-unlock usb-switch", "usb-unlock usb-restore", NULL, 0, 0},
        {"the bit", LendHowReadWrite, 0, true, "withdraw usb-unlock usb-restore read", "", NULL, 0, 0},
        {"the mount", LendHowReadWrite, 2, true, "mount", "", NULL, 0, 0},
        {"the mount, its answer 2 s after the card is back", LendHowReadWrite, 2, true, "mount", "", NULL, 0, 2000},
        {"the unmount, back after its answer", LendHowReadOnly, 1, false, "unmount", "", NO_CARD, 0, 0},
        {"the name's write, back after its answer", LendHowReadWrite, 5, false, "write", "", NO_CARD, 0, 0},
        {"the switch, back after its answer",
         LendHowReadOnly,
         2,
         false,
         "usb-save usb-unlock usb-switch",
         "usb-unlock usb-restore",
         NO_CARD,
         0,
         0},
        {"the mount, back after its answer", LendHowReadWrite, 2, true, "mount", "", DISTRUST, 0, 0},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(rows[i].lend_first) world_lent(&w, rows[i].how);
        w.hold = true;
        if(rows[i].lend_first) {
            world_press(&w, LendButtonBack);
        } else {
            world_start(&w, rows[i].how);
        }
        for(size_t a = 0; a < rows[i].answers; a++) world_release(&w);
        w.read = w.logged - strlen(rows[i].outstanding) - 1;
        CHECK_LOG(&w, rows[i].outstanding);
        world_remove(&w);
        world_tick(&w, rows[i].away);
        if(!rows[i].out) world_insert(&w);
        world_tick(&w, rows[i].late);
        w.hold = false;
        world_release(&w);
        CHECK_LOG(&w, rows[i].after);
        if(rows[i].out) {
            CHECK_SCREEN(&w, rows[i].out);
            world_tick(&w, 3000);
            CHECK_LOG(&w, "");
            world_insert(&w);
        }
        CHECK_SCREEN(&w, GIVING_BACK);
        world_tick(&w, LEND_SETTLE_MS - 100);
        CHECK_LOG(&w, "");
        world_tick(&w, 100);
        CHECK_LOG(&w, "mount");
        CHECK(w.mounted && w.usb == UsbSerial);
        CHECK_SCREEN(&w, DISTRUST);
        world_click(&w, LendButtonBack);
        CHECK_LOG(&w, "exit");
    }
}

// D9, rule 3: if the mount of a card that came back fails with the card in,
// the lend ends with the mount-failed text, not the distrust text: OK lends the
// card again, so the Mac can check it.
TEST(lend_shows_a_returned_cards_failed_mount) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_remove(&w);
    world_insert(&w);
    w.mount_fails = true;
    world_press(&w, LendButtonBack);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS);
    CHECK_LOG(&w, "mount");
    CHECK(!w.mounted);
    CHECK_SCREEN(&w, MOUNT_FAILED);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
}

// D9, rule 5: with no card in at the end, nothing is mounted: the lend gives
// USB back and says to check the card, whether the card left before the end,
// while a returned card settled, or during its mount. Back exits. A card that
// then comes back before Back is mounted once it has settled, as the app's
// unmount is still in force (rule 3).
TEST(lend_mounts_no_card_that_is_out_at_the_end) {
    static const struct {
        const char* name;
        bool back_first; // Back ends the lend before the card leaves
        uint32_t back_after; // the card is back this long before Back
        bool in_mount; // the card leaves during the mount, whose answer is held
        bool comes_back;
    } rows[] = {
        {"out, then Back", false, 0, false, false},
        {"Back while a returned card settles, then out", true, 1000, false, false},
        {"out during a returned card's mount", true, LEND_SETTLE_MS, true, false},
        {"out, then Back, then back in", false, 0, false, true},
        {"out during a returned card's mount, then back in", true, LEND_SETTLE_MS, true, true},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        world_remove(&w);
        if(rows[i].back_first) {
            world_insert(&w); // between two of the service's checks: not seen
            world_tick(&w, rows[i].back_after - (rows[i].in_mount ? 100 : 0));
            w.hold = rows[i].in_mount;
            world_press(&w, LendButtonBack);
            if(rows[i].in_mount) world_tick(&w, 100);
            world_remove(&w);
            w.hold = false;
            world_release(&w);
        } else {
            world_press(&w, LendButtonBack);
        }
        w.read = w.logged;
        world_tick(&w, 3000);
        CHECK_LOG(&w, "");
        CHECK(!w.mounted);
        CHECK_SCREEN(&w, DISTRUST);
        if(rows[i].comes_back) {
            world_insert(&w);
            CHECK_SCREEN(&w, GIVING_BACK);
            world_tick(&w, LEND_SETTLE_MS - 100);
            CHECK_LOG(&w, "");
            world_tick(&w, 100);
            CHECK_LOG(&w, "mount");
            CHECK(w.mounted);
            CHECK_SCREEN(&w, DISTRUST);
        }
        world_click(&w, LendButtonBack);
        CHECK_LOG(&w, "exit");
    }
}

// world_after_check ticks until the storage service's check has just run: its
// next comes a second later.
static void world_after_check(World* w) {
    while(w->now != w->quiet_at) world_tick(w, 100);
}

// D9, rule 5: with no card in at the end, the storage service mounts the card
// when it comes back, but only if one of its checks saw it gone. So while the
// app's unmount may be in force, Back exits only once the card has been out
// 1.5 s with no storage call of the lend's: by then the service's check has
// seen it gone. Meanwhile the lend keeps watching: a card that comes back is
// mounted once it has settled, and its text stays until Back. The time counts
// from the card's leaving, or from a late answer to a storage call, as the
// service is busy with a call until it answers.
TEST(lend_exits_with_the_card_out_once_the_service_saw_it_gone) {
    World w;
    test_row("out while lent, Back twice");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_after_check(&w);
    world_remove(&w); // the service's next check is a second away
    world_tick(&w, 200);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "withdraw usb-unlock usb-restore");
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    world_tick(&w, LEND_SETTLE_MS - 300);
    CHECK_LOG(&w, "");
    CHECK(w.missing_seen && !w.exited);
    CHECK_SCREEN(&w, DISTRUST);
    world_tick(&w, 100);
    CHECK_LOG(&w, "exit");
    world_insert(&w); // straight after the exit
    world_tick(&w, 1000);
    CHECK(w.mounted);

    test_row("back in while the exit waits");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_after_check(&w);
    world_remove(&w);
    world_tick(&w, 200);
    world_click(&w, LendButtonBack);
    world_click(&w, LendButtonBack);
    world_tick(&w, 500);
    w.read = w.logged;
    world_insert(&w); // the service never saw it gone
    CHECK_SCREEN(&w, GIVING_BACK);
    world_tick(&w, LEND_SETTLE_MS - 100);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, "mount");
    CHECK(w.mounted);
    world_tick(&w, 3000);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");

    test_row("out while a returned card settles");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_remove(&w);
    world_insert(&w); // not seen by the service
    world_click(&w, LendButtonBack);
    world_after_check(&w);
    w.read = w.logged;
    world_remove(&w);
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    world_tick(&w, LEND_SETTLE_MS - 100);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, "exit");

    test_row("out during the mount, whose answer comes a second later");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    w.hold = true;
    world_click(&w, LendButtonBack);
    world_release(&w); // block 0
    world_release(&w); // the FAT's first sector: the mount is asked
    CHECK(w.answering && w.answer.type == LendEventMount);
    world_remove(&w);
    world_tick(&w, 1000);
    w.read = w.logged;
    w.hold = false;
    world_release(&w);
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    world_tick(&w, LEND_SETTLE_MS - 100);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, "exit");

    test_row("out during the unmount, whose answer comes a second later");
    world_init(&w);
    w.hold = true;
    world_start(&w, LendHowReadOnly);
    world_release(&w); // a card is in: the unmount is asked
    CHECK(w.answering && w.answer.type == LendEventUnmount);
    world_remove(&w);
    world_tick(&w, 1000);
    w.read = w.logged;
    w.hold = false;
    world_release(&w);
    CHECK_SCREEN(&w, NO_CARD);
    world_click(&w, LendButtonBack);
    world_tick(&w, LEND_SETTLE_MS - 100);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, "exit");
}

// D9, rule 5: a card that leaves and comes back once the lend mounted it, or
// that the app never unmounted, is the storage service's: the app asks nothing
// of it, and the screen keeps its text.
TEST(lend_leaves_a_card_it_owes_no_mount_to_the_service) {
    static const struct {
        const char* name;
        const char* screen;
    } rows[] = {
        {"mounted by the lend after a swap", DISTRUST},
        {"out while the files were made", NO_CARD},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        if(i == 0) {
            world_lent(&w, LendHowReadWrite);
            world_remove(&w);
            world_insert(&w);
            world_press(&w, LendButtonBack);
            world_tick(&w, LEND_SETTLE_MS);
            CHECK(w.mounted);
            world_remove(&w);
        } else {
            w.hold = true;
            world_start(&w, LendHowReadWrite);
            world_release(&w); // the check's answer: the files are asked
            world_remove(&w);
            w.hold = false;
            world_release(&w);
        }
        CHECK_SCREEN(&w, rows[i].screen);
        world_tick(&w, 3000);
        w.read = w.logged;
        world_insert(&w);
        world_tick(&w, 3000);
        CHECK_LOG(&w, "");
        CHECK_SCREEN(&w, rows[i].screen);
        world_click(&w, LendButtonBack);
        CHECK_LOG(&w, "exit");
    }
}

// Plan U4, after every step: no card call follows a card removal. An answer
// that was outstanding when the card left is stale. Before the Mac had the
// card, the lend stops with "No SD card", and USB goes back if it was taken;
// while giving the card back, the Flipper is left to mount it.
TEST(lend_card_removed_while_an_answer_is_outstanding_stops_card_calls) {
    static const struct {
        const char* name;
        LendHow how;
        bool switch_fails;
        size_t answers; // answered before the card leaves, from the start
        bool lend_first, back; // lend, then press Back before the card leaves
        const char* outstanding;
        const char* after;
        const char* screen;
    } rows[] = {
        {"the card check", LendHowReadOnly, false, 0, false, false, "check-card", "", NO_CARD},
        {"the files", LendHowReadWrite, false, 1, false, false, "make-files", "", NO_CARD},
        {"the unmount", LendHowReadOnly, false, 1, false, false, "unmount", "", NO_CARD},
        {"the name's first read", LendHowReadWrite, false, 3, false, false, "read", "", NO_CARD},
        {"the name's write", LendHowReadWrite, false, 5, false, false, "write", "", NO_CARD},
        {"the switch",
         LendHowReadOnly,
         false,
         2,
         false,
         false,
         "usb-save usb-unlock usb-switch",
         "usb-unlock usb-restore",
         NO_CARD},
        {"a switch that fails",
         LendHowReadOnly,
         true,
         2,
         false,
         false,
         "usb-save usb-unlock usb-switch",
         "usb-unlock usb-restore",
         NO_CARD},
        {"the bit",
         LendHowReadWrite,
         false,
         0,
         true,
         true,
         "withdraw usb-unlock usb-restore read",
         "",
         DISTRUST},
        {"the mount", LendHowReadWrite, false, 2, true, true, "mount", "", DISTRUST},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        w.switch_fails = rows[i].switch_fails;
        if(rows[i].lend_first) world_lent(&w, rows[i].how);
        w.hold = true;
        if(rows[i].back) {
            world_press(&w, LendButtonBack);
        } else {
            world_start(&w, rows[i].how);
        }
        for(size_t a = 0; a < rows[i].answers; a++) world_release(&w);
        w.read = w.logged - strlen(rows[i].outstanding) - 1;
        CHECK_LOG(&w, rows[i].outstanding);
        world_remove(&w);
        w.hold = false;
        world_release(&w);
        CHECK_LOG(&w, rows[i].after);
        CHECK_SCREEN(&w, rows[i].screen);
        world_tick(&w, 3000);
        CHECK_LOG(&w, "");
        world_press(&w, LendButtonBack);
        CHECK_LOG(&w, "exit");
    }

    test_row("a returned card's unmount");
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_remove(&w);
    world_tick(&w, 1000); // the service sees the card gone
    world_insert(&w);
    world_tick(&w, LEND_SETTLE_MS - 100); // the service mounts it
    w.hold = true;
    world_tick(&w, 100);
    CHECK_LOG(&w, "withdraw unmount");
    world_remove(&w);
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, CARD_OUT);
    world_tick(&w, 1000); // seen gone again
    world_insert(&w);
    world_tick(&w, LEND_SETTLE_MS);
    CHECK(w.offered && !w.mounted);

    // The harmful case: a "done" from before the card left again, here for
    // less than a second, so that the service never saw it gone. That answer
    // mustn't offer the card: once the card has settled again, its unmount is
    // "not ready", as the app's unmount is still in force, and the lend ends
    // with the card mounted (D9, rules 2 and 3).
    test_row("a returned card's unmount that worked, then the card out and in");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_remove(&w);
    world_tick(&w, 1000);
    world_insert(&w);
    world_tick(&w, LEND_SETTLE_MS - 100); // the service mounts it
    w.hold = true;
    world_tick(&w, 100); // settled: the app's unmount works
    CHECK(w.answering && w.answer.type == LendEventUnmount);
    world_remove(&w);
    world_insert(&w);
    w.hold = false;
    world_release(&w);
    CHECK(!w.offered);
    CHECK_SCREEN(&w, HANDING);
    world_tick(&w, LEND_SETTLE_MS);
    CHECK(!w.offered && w.mounted);
    CHECK_SCREEN(&w, DISTRUST);
}

#define ASLEEP "Computer asleep"

// Plan, events table: USB suspended while its power stays is the Mac asleep.
// The lend goes on, and the screen says so.
TEST(lend_mac_asleep_keeps_lending) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_event(&w, LendEventSuspend);
    CHECK_SCREEN(&w, ASLEEP);
    world_tick(&w, 3000);
    CHECK_LOG(&w, "");
    CHECK(w.offered);
    world_event(&w, LendEventResume);
    CHECK_SCREEN(&w, LENT);

    test_row("Back while asleep still warns");
    world_event(&w, LendEventSuspend);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, WARN NOW); // the read was 3 s ago

    test_row("asleep, then the cable out and in: a new connection");
    world_event(&w, LendEventResume);
    world_event(&w, LendEventSuspend);
    world_cable(&w, false);
    world_cable(&w, true);
    CHECK_SCREEN(&w, LENT);

    test_row("asleep before any access, Back gives the card back");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_event(&w, LendEventSuspend);
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, GIVE_BACK);
}

// Plan, events table: a card read or write error is MEDIUM ERROR to the Mac,
// and counted on the screen.
TEST(lend_counts_card_errors_on_the_screen) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_event(&w, LendEventCardError);
    CHECK_SCREEN(&w, LENT "\nCard errors: 1");
    world_event(&w, LendEventCardError);
    world_event(&w, LendEventCardError);
    CHECK_SCREEN(&w, LENT "\nCard errors: 3");
    CHECK_LOG(&w, "");
    CHECK(w.offered);
}

// Plan, step 7 and events table: a mount that fails offers to lend the card
// again, so the Mac can check it. OK lends again, as it was lent: the unmount
// of a card that failed to mount succeeds (step 2). Back exits.
TEST(lend_mount_that_fails_offers_to_lend_again) {
    static const struct {
        const char* name;
        LendHow how;
        const char* again;
        const char* screen;
    } rows[] = {
        {"lend",
         LendHowReadWrite,
         "check-card make-files unmount " NAMED_IO " usb-save usb-unlock usb-switch usb-lock offer",
         LENT},
        {"lend-ro",
         LendHowReadOnly,
         "check-card unmount usb-save usb-unlock usb-switch usb-lock offer",
         LENT_RO},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        world_lent(&w, rows[i].how);
        world_access(&w);
        w.mount_fails = true;
        world_event(&w, LendEventEject);
        world_event(&w, LendEventEjectSent);
        CHECK_LOG(&w, "withdraw usb-unlock usb-restore " BIT_IO " mount");
        CHECK_SCREEN(&w, MOUNT_FAILED);
        world_tick(&w, 2000);
        CHECK_LOG(&w, "");
        unsigned files = w.files;
        world_click(&w, LendButtonOk);
        CHECK_LOG(&w, rows[i].again);
        CHECK_SCREEN(&w, rows[i].screen);
        CHECK_EQ(w.files, files); // the card isn't mounted: no file is made
    }

    test_row("Back exits");
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    w.mount_fails = true;
    world_press(&w, LendButtonBack);
    CHECK_SCREEN(&w, MOUNT_FAILED);
    w.read = w.logged;
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
    CHECK(!w.mounted);
}

// world_swap takes the card out for 1.5 s, which the storage service sees,
// and puts it back: the service mounts it at its next check (D9).
static void world_swap(World* w) {
    world_remove(w);
    world_tick(w, 1500);
    CHECK(w->missing_seen);
    world_insert(w);
}

// The hand-overs that a card swap comes before, each 100 ms after the card
// came back: OK on the start screen, OK on the mount-failed text, which lends
// again, and the answer to the card check or to the files, which the swap
// made stale.
static void swap_then_ok(World* w) {
    world_start(w, LendHowAsk);
    world_swap(w);
    world_tick(w, 100);
    world_click(w, LendButtonOk);
}
static void swap_then_ok_read_only(World* w) {
    world_start(w, LendHowAsk);
    w->read_only = true;
    world_click(w, LendButtonDown);
    world_swap(w);
    world_tick(w, 100);
    world_click(w, LendButtonOk);
}
static void swap_then_lend_again(World* w) {
    world_lent(w, LendHowReadWrite);
    w->mount_fails = true;
    world_click(w, LendButtonBack);
    CHECK_SCREEN(w, MOUNT_FAILED);
    world_swap(w);
    w->mount_fails = false; // the service's mount of it works
    world_tick(w, 100);
    world_click(w, LendButtonOk);
}
static void swap_during_the_check(World* w) {
    w->hold = true;
    world_start(w, LendHowReadWrite);
    world_swap(w);
    world_tick(w, 100);
    w->hold = false;
    world_release(w);
}
static void swap_during_the_files(World* w) {
    w->hold = true;
    world_start(w, LendHowReadWrite);
    world_release(w); // a card is in: the files are asked for
    world_swap(w);
    world_tick(w, 100);
    w->hold = false;
    world_release(w);
}

// D9, rule 1: a card that came back gets the hand-over's first storage call
// only once it has been back for 1.5 s with none of the lend's. By then the
// storage service, which saw it gone, has mounted it again, so the files go on
// it and its unmount works. A card check that came first doesn't count: it
// asks the card-detect pin, not the service. The screen says that the card is
// on its way to the Mac meanwhile, also after a swap that made the answer to
// the check or to the files stale (F8): the card is in, so it isn't "No SD
// card".
TEST(lend_hand_over_waits_for_a_returned_card_to_settle) {
    static const struct {
        const char* name;
        void (*swap)(World* w);
        uint32_t settling; // how long the card has been settling when the swap ends
        const char* hand_over;
        const char* screen;
    } rows[] = {
        {"OK on the start screen",
         swap_then_ok,
         100,
         "make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer",
         LENT},
        {"OK on the start screen, read only",
         swap_then_ok_read_only,
         100,
         "unmount usb-save usb-unlock usb-switch usb-lock offer",
         LENT_RO},
        {"OK on the mount-failed text",
         swap_then_lend_again,
         100,
         "make-files unmount " NAMED_IO " usb-save usb-unlock usb-switch usb-lock offer",
         LENT},
        {"a swap during the card check",
         swap_during_the_check,
         100,
         "make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer",
         LENT},
        // The files' answer came after the return: the service was busy with
        // that call until then, so the card settles from its answer.
        {"a swap during the files",
         swap_during_the_files,
         0,
         "make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer",
         LENT},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        rows[i].swap(&w);
        w.read = w.logged;
        CHECK_SCREEN(&w, HANDING);
        world_tick(&w, LEND_SETTLE_MS - rows[i].settling - 100);
        CHECK_LOG(&w, "");
        CHECK(w.mounted);
        CHECK_SCREEN(&w, HANDING);
        world_tick(&w, 100);
        CHECK_LOG(&w, rows[i].hand_over);
        CHECK(w.offered);
        CHECK_SCREEN(&w, rows[i].screen);
    }

    // A check asked while the card was out, which the card beat back: its "no
    // card" is stale, and the card settles as above.
    test_row("the card back during a check that found none");
    World w;
    world_init(&w);
    world_start(&w, LendHowAsk);
    world_remove(&w);
    world_tick(&w, 1500);
    w.hold = true;
    world_click(&w, LendButtonOk);
    world_insert(&w);
    world_tick(&w, 100);
    w.hold = false;
    world_release(&w);
    w.read = w.logged;
    CHECK_SCREEN(&w, HANDING);
    world_tick(&w, LEND_SETTLE_MS - 200);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, "make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");

    // OK once the card has settled: the hand-over goes on at once.
    test_row("OK once settled");
    world_init(&w);
    world_start(&w, LendHowAsk);
    world_swap(&w);
    world_tick(&w, LEND_SETTLE_MS);
    w.read = w.logged;
    world_click(&w, LendButtonOk);
    CHECK_LOG(&w, "check-card make-files unmount " NAME_IO " usb-save usb-unlock usb-switch usb-lock offer");

    // While the card settles, Back exits, as nothing was taken yet, and a card
    // that leaves again leaves no card to lend.
    test_row("Back while it settles");
    world_init(&w);
    swap_then_ok(&w);
    w.read = w.logged;
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");

    test_row("the card out while it settles");
    world_init(&w);
    swap_then_ok(&w);
    w.read = w.logged;
    world_remove(&w);
    world_tick(&w, LEND_SETTLE_MS);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, NO_CARD);
}

// The states that the transition table starts from.
static void reach_ask(World* w) {
    world_start(w, LendHowAsk);
}
// The answer to the card check is held.
static void reach_check(World* w) {
    w->hold = true;
    world_start(w, LendHowReadWrite);
}
static void reach_retry(World* w) {
    w->denials = -1;
    world_start(w, LendHowReadWrite);
}
static void reach_stopped(World* w) {
    w->card_in = w->mounted = false;
    world_start(w, LendHowReadWrite);
}
static void reach_lent(World* w) {
    world_lent(w, LendHowReadWrite);
}
static void reach_held(World* w) {
    world_lent(w, LendHowReadWrite);
    world_access(w);
}
static void reach_card_out(World* w) {
    reach_held(w);
    world_remove(w);
}
static void reach_card_out_unplugged(World* w) {
    reach_card_out(w);
    world_cable(w, false);
}
static void reach_card_back(World* w) {
    reach_card_out(w);
    world_insert(w); // it settles before its unmount (D9)
}
// Another interface took over, and the switch back fails.
static void reach_other(World* w) {
    reach_held(w);
    w->usb = UsbOther;
    w->locked = false;
    w->switch_fails = true;
    world_tick(w, 1000);
}
// A returned card waits for its unmount, and the answer to USB's check is held.
static void reach_card_back_checking(World* w) {
    reach_card_back(w);
    world_tick(w, 900);
    w->hold = true;
    world_tick(w, 100); // the check is due
}
static void reach_exit(World* w) {
    world_start(w, LendHowAsk);
    world_press(w, LendButtonBack);
}

#define PRESS(b)    {.type = LendEventPress, .button = (b)}
#define CARD(p)     {.type = LendEventCard, .present = (p)}
#define CABLE(p)    {.type = LendEventCable, .plugged = (p)}
#define EVENT(t)    {.type = (t)}
#define CHECKED(u)  {.type = LendEventUsbCheck, .usb = (u)}
#define SWITCHED(o) {.type = LendEventSwitch, .ok = (o)}
#define UNMOUNTED   {.type = LendEventUnmount, .unmount = LendUnmountDone}

// The plan's states and events, one transition per row: the events a state
// ignores or mustn't act on, and answers that weren't asked for, which a state
// drops so that at most one answer is ever outstanding.
TEST(lend_transitions) {
    static const struct {
        const char* name;
        void (*reach)(World* w);
        LendEvent event;
        const char* actions;
        const char* screen;
    } rows[] = {
        {"start screen: a button outside the list", reach_ask, PRESS((LendButton)99), "", ASK_RW},
        {"start screen: a tick", reach_ask, EVENT(LendEventTick), "", ASK_RW},
        {"checking the card: it comes back", reach_check, CARD(true), "", HANDING},
        {"retrying the unmount: OK", reach_retry, PRESS(LendButtonOk), "", HANDING},
        {"retrying the unmount: a read", reach_retry, EVENT(LendEventAccess), "", HANDING},
        {"retrying the unmount: the card is in", reach_retry, CARD(true), "", HANDING},
        {"stopped: OK", reach_stopped, PRESS(LendButtonOk), "", NO_CARD},
        {"lent: a CSW sent without an eject", reach_lent, EVENT(LendEventEjectSent), "", LENT},
        {"lent: the card is in", reach_lent, CARD(true), "", LENT},
        {"lent: the cable is in", reach_lent, CABLE(true), "", LENT},
        {"lent: an unasked USB check", reach_held, CHECKED(LendUsbOther), "", LENT},
        {"lent: an unasked switch", reach_held, SWITCHED(true), "", LENT},
        {"lent: an unasked unmount", reach_held, UNMOUNTED, "", LENT},
        {"lent: a mount's answer, asked for by no state",
         reach_held,
         {.type = LendEventMount, .ok = true},
         "",
         LENT},
        {"card out: out again", reach_card_out, CARD(false), "", CARD_OUT},
        {"card out: the cable out", reach_card_out, CABLE(false), "", CARD_OUT},
        {"card out: OK", reach_card_out, PRESS(LendButtonOk), "", CARD_OUT},
        {"card out, unplugged: the cable in", reach_card_out_unplugged, CABLE(true), "", CARD_OUT},
        {"card out, unplugged: Back", // events table: Back exits
         reach_card_out_unplugged,
         PRESS(LendButtonBack),
         "usb-unlock usb-restore",
         DISTRUST},
        {"card back: the cable in", reach_card_back, CABLE(true), "", HANDING},
        {"card back, the check outstanding: an unasked unmount", reach_card_back_checking, UNMOUNTED, "", HANDING},
        {"another interface: the cable in", reach_other, CABLE(true), "", UNPLUGGED},
        {"another interface: Back", reach_other, PRESS(LendButtonBack), "", UNPLUGGED},
        {"exit: Back", reach_exit, PRESS(LendButtonBack), "", ""},
        {"exit: a tick", reach_exit, EVENT(LendEventTick), "", ""},
        {"exit: the card out", reach_exit, CARD(false), "", ""},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        rows[i].reach(&w);
        w.read = w.logged;
        world_send(&w, rows[i].event);
        CHECK_LOG(&w, rows[i].actions);
        CHECK_SCREEN(&w, rows[i].screen);
    }
}

// Plan, step 4: if the switch back fails, the machine waits as after an
// unplug, where a held OK gives the card to the Flipper.
TEST(lend_ok_held_while_another_interface_holds_usb_gives_the_card_back) {
    World w;
    world_init(&w);
    card_blank(&w);
    reach_other(&w);
    world_press(&w, LendButtonOk);
    world_tick(&w, 2000);
    CHECK(w.exited == false);
    CHECK_SCREEN(&w, UNCHECKED);
    CHECK(w.mounted && w.usb == UsbSerial);
}

// The card is offered only while the cable is in: a switch back or a returned
// card's unmount that ends while the cable is out offers nothing until the
// cable returns.
TEST(lend_offers_nothing_while_the_cable_is_out) {
    World w;
    test_row("the switch back ends while unplugged");
    world_init(&w);
    reach_held(&w);
    w.usb = UsbOther;
    w.locked = false;
    w.hold = true;
    world_tick(&w, 1000); // the check's answer is held
    world_release(&w); // "other": withdraw, and the switch back is held
    CHECK_LOG(&w, "withdraw usb-unlock usb-switch");
    world_cable(&w, false);
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, "usb-lock");
    CHECK_SCREEN(&w, UNPLUGGED);
    world_cable(&w, true);
    CHECK_LOG(&w, "offer");
    CHECK_SCREEN(&w, LENT);

    test_row("the cable out before the card is lent");
    world_init(&w);
    w.denials = 2;
    world_start(&w, LendHowReadWrite);
    world_cable(&w, false);
    world_tick(&w, 200);
    CHECK_LOG(&w, "check-card make-files unmount unmount unmount " NAME_IO " usb-save usb-unlock "
                  "usb-switch usb-lock");
    CHECK(!w.offered);
    CHECK_SCREEN(&w, UNPLUGGED);
    world_cable(&w, true);
    CHECK_LOG(&w, "offer");
    CHECK_SCREEN(&w, LENT);

    test_row("a returned card's unmount ends while unplugged");
    world_init(&w);
    reach_card_out(&w);
    world_tick(&w, 1000); // the service sees the card gone
    world_insert(&w);
    world_tick(&w, LEND_SETTLE_MS - 100); // the service mounts it
    w.hold = true;
    world_tick(&w, 100); // settled: the unmount's answer is held
    CHECK(w.answering && w.answer.type == LendEventUnmount);
    world_cable(&w, false);
    w.hold = false;
    world_release(&w);
    w.read = w.logged;
    CHECK_SCREEN(&w, UNPLUGGED);
    CHECK(!w.offered && !w.mounted);
    world_cable(&w, true);
    CHECK_LOG(&w, "offer");
}

// The clock is a uint32_t of milliseconds that wraps after about 49 days. Every
// span is counted across the wrap: the unmount's 2 s, the check every second,
// a held Back and the recent access.
TEST(lend_counts_time_across_the_clock_wrap) {
    World w;
    world_init(&w);
    w.log_checks = true;
    w.now = 0xffffffffu - 450;
    w.denials = 3;
    world_start(&w, LendHowReadWrite);
    world_tick(&w, 300); // tries at -450, -350, -250, and done at -150
    CHECK_LOG(&w, "check-card make-files unmount unmount unmount unmount " NAME_IO " usb-save "
                  "usb-unlock usb-switch usb-lock offer");
    world_tick(&w, 900);
    CHECK_LOG(&w, "");
    world_tick(&w, 100); // 1 s after the lend, past the wrap
    CHECK_LOG(&w, "usb-check");

    test_row("an eject's 2 s across the wrap");
    world_init(&w);
    w.now = 0xffffffffu - 1050;
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.ejected = true;
    world_event(&w, LendEventEject);
    world_tick(&w, 1900);
    CHECK_EQ(w.exited, false);
    world_tick(&w, 100);
    CHECK(w.exited);

    test_row("a held Back and recent access across the wrap");
    world_init(&w);
    w.now = 0xffffffffu - 1050;
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_tick(&w, 900);
    world_press(&w, LendButtonBack);
    CHECK_SCREEN(&w, WARN NOW);
    world_tick(&w, 1900);
    CHECK_EQ(w.exited, false);
    world_tick(&w, 100);
    CHECK(w.exited);
}

// Plan, Giving the card back: once the lend ends, nothing more goes to the
// Mac. An answer that was outstanding when the lend began to end neither
// locks USB again nor offers the card; USB goes back next.
TEST(lend_answers_that_come_once_the_lend_ends_add_nothing) {
    World w;
    test_row("Back, then the check finds the lock cleared");
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    w.locked = false; // the old session's unlock (fact 3)
    w.hold = true;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check");
    world_press(&w, LendButtonBack);
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, GIVING_BACK);
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, GIVE_BACK);

    test_row("OK held, then the switch back works");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.usb = UsbOther;
    w.locked = false;
    w.hold = true;
    world_tick(&w, 1000);
    world_release(&w); // "other"; the switch back's answer is held
    CHECK_LOG(&w, "withdraw usb-unlock usb-switch");
    world_press(&w, LendButtonOk);
    world_tick(&w, 2000);
    CHECK_LOG(&w, "");
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, "usb-unlock usb-restore " BIT_IO " mount exit");

    test_row("after an eject, the cable out and in again");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_event(&w, LendEventEject);
    w.hold = true;
    world_tick(&w, 1000); // the check's answer is held
    world_cable(&w, false);
    world_cable(&w, true);
    CHECK_LOG(&w, "withdraw");
    CHECK_SCREEN(&w, GIVING_BACK);
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, "usb-unlock usb-restore " BIT_IO " mount exit");

    // The Mac never had the card that came back: no bit, and the distrust
    // text (D9, rule 3).
    test_row("Back, then a returned card's unmount works");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    world_remove(&w);
    world_tick(&w, 1000); // the service sees the card gone
    world_insert(&w);
    world_tick(&w, LEND_SETTLE_MS - 100); // the service mounts it
    w.hold = true;
    world_tick(&w, 100); // settled: the unmount's answer is held
    CHECK(w.answering && w.answer.type == LendEventUnmount);
    w.read = w.logged;
    world_press(&w, LendButtonBack);
    CHECK_SCREEN(&w, GIVING_BACK);
    w.hold = false;
    world_release(&w);
    CHECK_LOG(&w, "usb-unlock usb-restore mount");
    CHECK(w.mounted);
    CHECK_SCREEN(&w, DISTRUST);
}

// A generator of pseudo-random numbers (xorshift32): every run is the same.
static uint32_t chaos_next(uint32_t* seed) {
    uint32_t x = *seed;
    x ^= x << 13;
    x ^= x >> 17;
    x ^= x << 5;
    return *seed = x;
}

static bool chaos_chance(uint32_t* seed, uint32_t percent) {
    return chaos_next(seed) % 100 < percent;
}

// world_finish does what a person can do to leave the app: hold Back (D4:
// "Holding Back stops anyway"), or hold OK where the unplugged text asks for
// it, and nothing else. That has to end every lend, also one that waits for
// an eject's CSW that the Mac never reads. A round holds the button, which
// ends the lend; the next round's Back leaves the screen that it shows.
static void world_finish(World* w) {
    w->hold = false;
    world_release(w);
    for(int round = 0; round < 3 && !w->exited; round++) {
        LendButton button = lend_screen(&w->lend).text == TextUnplugged ? LendButtonOk : LendButtonBack;
        world_press(w, button);
        world_tick(w, 2100);
        world_release_button(w, button);
        world_tick(w, 1000);
    }
}

#define CHAOS_RUNS  1500
#define CHAOS_STEPS 120

// The cards that the chaos test lends, built by the tests: the usual one, and
// the cards of the name step's and the bit's results.
static void (*const chaos_cards[])(World* w) = {
    NULL,
    card_named,
    card_blank,
    card_fat16,
    card_two_partitions,
    card_no_room,
    card_two_labels,
    card_bit_clear,
    card_partition_bit_clear,
};

// chaos_faults chooses how the card fails, if at all: a read of block 0, of the
// root directory's first cluster or of the FAT, the write, or the read-back,
// which differs or fails.
static void chaos_faults(World* w, uint32_t* seed) {
    Volume usual = image_volume(0, 1000000, 8);
    const uint32_t blocks[] = {0, USUAL_FAT, image_entry_block(&usual, 0), NONE, NONE, NONE};
    w->fail_read = blocks[chaos_next(seed) % 6];
    w->fail_writes = chaos_chance(seed, 10);
    w->flip = chaos_chance(seed, 10) ? 5 : -1;
    w->read_back_fails = chaos_chance(seed, 10);
}

// Plan U4: answers held back and events in any order, many times over. After
// every step the world checks its invariants; then a person can always leave,
// and what the app took it has given back.
TEST(lend_keeps_its_rules_whatever_the_order_of_events) {
    uint32_t seed = 2026;
    for(unsigned run = 0; run < CHAOS_RUNS; run++) {
        World w;
        world_init(&w);
        w.service_last = chaos_chance(&seed, 50);
        w.card_in = w.mounted = chaos_chance(&seed, 90);
        w.denials = (int)(chaos_next(&seed) % 5) - 1;
        w.switch_fails = chaos_chance(&seed, 10);
        w.mount_fails = chaos_chance(&seed, 10);
        void (*card)(World* w) = chaos_cards[chaos_next(&seed) % (sizeof chaos_cards / sizeof chaos_cards[0])];
        if(card) card(&w);
        chaos_faults(&w, &seed);
        bool plugged = true, eject_due = false;
        world_start(&w, (LendHow)(chaos_next(&seed) % 3));
        // A run stops after a random number of steps, often while lent.
        unsigned steps = 1 + chaos_next(&seed) % CHAOS_STEPS;
        for(unsigned step = 0; step < steps && !w.exited; step++) {
            // The Mac reaches the card only through our interface.
            bool mac = w.offered && plugged && w.usb == UsbOurs;
            switch(chaos_next(&seed) % 20) {
            case 0:
            case 1:
                world_release(&w);
                break;
            case 2:
                w.hold = !w.hold;
                break;
            case 3:
                world_tick(&w, 100 * (1 + chaos_next(&seed) % 25));
                break;
            case 4:
                world_press(&w, LendButtonBack);
                break;
            case 5:
                world_release_button(&w, LendButtonBack);
                break;
            case 6:
                world_press(&w, LendButtonOk);
                break;
            case 7:
                world_release_button(&w, LendButtonOk);
                break;
            case 8:
                world_click(&w, chaos_chance(&seed, 50) ? LendButtonUp : LendButtonDown);
                break;
            case 9:
                if(mac) world_event(&w, LendEventAccess);
                break;
            case 10:
                if(mac) world_prevent(&w, chaos_chance(&seed, 70));
                break;
            case 11:
                if(mac) {
                    w.ejected = eject_due = true;
                    world_event(&w, LendEventEject);
                }
                break;
            case 12:
                // The eject's CSW goes out through our interface, whatever
                // the medium.
                if(eject_due && plugged && w.usb == UsbOurs) {
                    eject_due = false;
                    world_event(&w, LendEventEjectSent);
                }
                break;
            case 13:
                if(w.card_in) {
                    world_remove(&w);
                } else {
                    world_insert(&w);
                }
                break;
            case 14:
                plugged = !plugged;
                world_cable(&w, plugged);
                break;
            case 15:
                if(w.usb == UsbOurs) {
                    w.usb = UsbOther;
                    w.locked = chaos_chance(&seed, 50);
                    w.usb_changes++;
                }
                break;
            case 16:
                if(w.usb == UsbOurs && w.locked) {
                    w.locked = false; // the old session's unlock
                    w.usb_changes++;
                }
                break;
            case 17:
                if(plugged) {
                    world_event(&w, chaos_chance(&seed, 50) ? LendEventSuspend : LendEventResume);
                }
                break;
            case 18:
                if(mac) world_event(&w, LendEventCardError);
                break;
            default:
                w.denials = (int)(chaos_next(&seed) % 5) - 1;
                w.switch_fails = chaos_chance(&seed, 20);
                w.mount_fails = chaos_chance(&seed, 10);
                chaos_faults(&w, &seed);
                break;
            }
            // The card is offered only while the cable is in and the card in
            // place, and whenever nothing stops the offer: the end of the
            // lend, an eject, another interface, the card's comings and goings.
            CHECK(!w.offered || (plugged && w.card_in && w.lend.state == LendStateLent));
            const Lend* lend = &w.lend;
            if(lend->state == LendStateLent && !lend->ending && !lend->ejected && plugged &&
               !lend->other && !lend->card_out && !lend->card_back) {
                CHECK(w.offered);
            }
        }
        // The last event may leave a held Back as the only way out: the cable
        // pulled, or an eject whose CSW the Mac never reads.
        bool mac = w.offered && plugged && w.usb == UsbOurs;
        uint32_t last = chaos_next(&seed) % 3;
        if(last == 0 && plugged) world_cable(&w, false);
        if(last == 1 && mac) {
            w.ejected = true;
            world_event(&w, LendEventEject);
        }
        world_finish(&w);
        CHECK(w.exited);
    }
}

// Plan, events table: another interface taking over is an unplug for the Mac.
// After an eject, the Mac is done with the card even if the eject's CSW never
// went out, so the card goes back to the Flipper instead of to the Mac again.
TEST(lend_ends_when_another_interface_takes_over_after_an_eject) {
    World w;
    world_init(&w);
    w.log_checks = true;
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.ejected = true;
    world_event(&w, LendEventEject);
    w.usb = UsbOther;
    world_tick(&w, 1000);
    CHECK_LOG(&w, "usb-check " GIVE_BACK);
}

// The same after an eject: a card that leaves and comes back before the
// eject's CSW has gone out isn't offered again. The CSW ends the lend, and the
// card is mounted once it has settled.
TEST(lend_offers_no_returned_card_after_an_eject) {
    World w;
    test_row("the card out and in after the eject");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.ejected = true;
    world_event(&w, LendEventEject);
    world_remove(&w);
    CHECK_LOG(&w, "withdraw");
    world_insert(&w);
    world_tick(&w, 1000);
    CHECK(!w.offered && !w.mounted);
    w.read = w.logged;
    CHECK_SCREEN(&w, GIVING_BACK);
    world_event(&w, LendEventEjectSent);
    CHECK_LOG(&w, "usb-unlock usb-restore");
    world_tick(&w, 500); // settled: mounted without its bit (D9, rule 3)
    CHECK_LOG(&w, "mount");
    CHECK(w.mounted);
    CHECK_SCREEN(&w, DISTRUST);

    // An eject that comes while a returned card settles: its unmount, once
    // settled, works, and still the card isn't offered. The Mac never had the
    // card that came back, so the CSW gives it back as after a swap: without
    // its bit, mounted, with the distrust text (D9, rule 3).
    test_row("the eject while the card settles");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_remove(&w);
    world_tick(&w, 1000); // the service sees it gone
    world_insert(&w);
    world_tick(&w, 1000);
    w.ejected = true;
    world_event(&w, LendEventEject);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS - 1000);
    CHECK_LOG(&w, "unmount");
    CHECK(!w.offered && !w.mounted);
    world_event(&w, LendEventEjectSent);
    CHECK_LOG(&w, "usb-unlock usb-restore mount");
    CHECK(w.mounted);
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
}

// D9, rule 3, and the events table: a returned card that wasn't offered again
// ends as after a swap. Here the cable goes out while the card settles: its
// unmount, once settled, works, but nothing is offered while the cable is out.
// A held OK then ends the lend: the Mac never had the card that came back, so
// its bit isn't read, and the screen says to check it.
TEST(lend_gives_back_a_returned_card_the_mac_never_had_as_after_a_swap) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_remove(&w);
    world_tick(&w, 1000); // the service sees it gone
    world_insert(&w);
    world_cable(&w, false);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS);
    CHECK_LOG(&w, "unmount");
    CHECK(!w.offered && !w.mounted);
    CHECK_SCREEN(&w, UNPLUGGED);
    world_press(&w, LendButtonOk);
    world_tick(&w, LEND_HOLD_MS);
    CHECK_LOG(&w, "usb-unlock usb-restore mount");
    CHECK(w.mounted && w.usb == UsbSerial);
    CHECK_SCREEN(&w, DISTRUST);
    world_release_button(&w, LendButtonOk);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
}

// Plan, Back rule: the Mac holds the card until an eject or an unplug. With
// the hold, the warning goes: once the card is offered again, Back gives it
// back at once.
TEST(lend_warning_ends_with_the_macs_hold) {
    static const char* const rows[] = {"the cable out and in", "another interface", "the card out and in"};
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i]);
        World w;
        world_init(&w);
        world_lent(&w, LendHowReadWrite);
        world_access(&w);
        world_click(&w, LendButtonBack);
        CHECK_SCREEN(&w, WARN NOW);
        if(i == 0) {
            world_cable(&w, false);
            world_cable(&w, true);
        } else if(i == 1) {
            w.usb = UsbOther;
            w.locked = false;
            world_tick(&w, 1000);
        } else {
            world_remove(&w);
            world_tick(&w, 1000); // the service sees the card gone
            world_insert(&w);
            world_tick(&w, LEND_SETTLE_MS); // and mounts it; once settled, it is offered again
        }
        CHECK(w.offered);
        CHECK_SCREEN(&w, LENT);
        w.read = w.logged;
        world_press(&w, LendButtonBack);
        CHECK_LOG(&w, GIVE_BACK);
    }
}

// The states of the lend, each reached with Back down since its press, which
// may have warned of something that has passed, or of nothing. Back while the
// card is on its way to the Mac gives it back at once instead
// (lend_back_while_handing_gives_the_card_back_at_once).
static void back_held_while_the_mac_holds_the_card(World* w) {
    reach_held(w);
    world_press(w, LendButtonBack); // the warning
}
static void back_held_while_the_mac_sleeps(World* w) {
    reach_held(w);
    world_event(w, LendEventSuspend);
    world_press(w, LendButtonBack);
}
static void back_held_while_unplugged(World* w) {
    reach_held(w);
    world_cable(w, false);
    world_press(w, LendButtonBack); // a press does nothing after an unplug
}
static void back_held_while_unplugged_then_the_cable_back(World* w) {
    reach_held(w);
    world_cable(w, false);
    world_press(w, LendButtonBack);
    world_tick(w, 500);
    world_cable(w, true);
    world_access(w);
}
static void back_warned_then_the_cable_out_and_in(World* w) {
    reach_held(w);
    world_press(w, LendButtonBack);
    world_tick(w, 500);
    world_cable(w, false);
    world_cable(w, true);
    world_access(w);
}
static void back_held_while_another_interface_holds_usb(World* w) {
    reach_other(w); // the switch back fails, and is tried again every second
    world_press(w, LendButtonBack);
}
static void back_warned_then_another_interface(World* w) {
    reach_held(w);
    world_press(w, LendButtonBack);
    w->usb = UsbOther;
    w->locked = false;
    world_tick(w, 1000); // the check finds it, and the switch back works
    world_access(w);
}
static void back_warned_then_an_eject(World* w) {
    reach_held(w);
    world_press(w, LendButtonBack);
    world_tick(w, 1000);
    w->ejected = true;
    world_event(w, LendEventEject); // its CSW doesn't go out
}
static void back_warned_then_the_card_out(World* w) {
    reach_held(w);
    world_press(w, LendButtonBack);
    world_remove(w);
}
static void back_warned_then_the_card_back_not_settled(World* w) {
    reach_held(w);
    world_press(w, LendButtonBack);
    world_remove(w);
    world_tick(w, 1000);
    world_insert(w); // it settles 1.5 s later, after the hold
}

#define GIVE_BACK_UNPLUGGED "usb-unlock usb-restore " BIT_IO " mount exit"

// D4 ("Holding Back stops anyway"): Back held for 2 s ends the lend at once,
// from its press, whatever that press did or warned of: while the Mac holds
// the card or sleeps, once the cable or our interface is back, while the app
// waits for an eject's CSW, and with the card out or back. Only while the
// unplugged text shows does it give nothing back
// (lend_back_held_after_an_unplug_gives_nothing_back). A card that left is
// mounted once it is back and has settled, as everywhere (D9, rule 3).
TEST(lend_back_held_ends_the_lend_unless_unplugged) {
    static const struct {
        const char* name;
        void (*reach)(World* w);
        const char* end;
        const char* screen;
    } rows[] = {
        {"the Mac holds the card: the warning", back_held_while_the_mac_holds_the_card, GIVE_BACK, ""},
        {"the Mac asleep", back_held_while_the_mac_sleeps, GIVE_BACK, ""},
        {"pressed while unplugged, then the cable back",
         back_held_while_unplugged_then_the_cable_back,
         GIVE_BACK,
         ""},
        {"warned, then the cable out and in", back_warned_then_the_cable_out_and_in, GIVE_BACK, ""},
        {"warned, then another interface", back_warned_then_another_interface, GIVE_BACK, ""},
        {"warned, then an eject whose CSW doesn't go out", back_warned_then_an_eject, GIVE_BACK, ""},
        {"warned, then the card out", back_warned_then_the_card_out, "usb-unlock usb-restore", DISTRUST},
        {"warned, then the card out and in, not settled yet",
         back_warned_then_the_card_back_not_settled,
         "usb-unlock usb-restore",
         GIVING_BACK},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        rows[i].reach(&w);
        uint32_t down = w.now - w.back_pressed;
        CHECK(down < 2000);
        world_tick(&w, 1900 - down);
        CHECK(w.lend.state == LendStateLent && !w.lend.ending);
        w.read = w.logged;
        world_tick(&w, 100);
        CHECK_LOG(&w, rows[i].end);
        CHECK_SCREEN(&w, rows[i].screen);
    }
}

// Plan, Back rule, step 5 and U4: after an unplug the unplug's own rule
// applies, and only a held OK gives the card to the Flipper, as the unplugged
// text says. Another interface holding USB is an unplug for the Mac (events
// table). So Back held there for 3 s gives nothing back; OK held for 2 s then
// does, and the clean-shutdown bit decides the text.
TEST(lend_back_held_after_an_unplug_gives_nothing_back) {
    static const struct {
        const char* name;
        void (*reach)(World* w);
    } rows[] = {
        {"unplugged", back_held_while_unplugged},
        {"another interface holds USB", back_held_while_another_interface_holds_usb},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        rows[i].reach(&w);
        world_tick(&w, 3000);
        CHECK(w.lend.state == LendStateLent && !w.lend.ending);
        CHECK(w.usb_owed && w.mount_owed && !w.exited);
        CHECK_SCREEN(&w, UNPLUGGED);
        world_release_button(&w, LendButtonBack);
        world_press(&w, LendButtonOk);
        world_tick(&w, 1900);
        w.read = w.logged;
        world_tick(&w, 100);
        CHECK_LOG(&w, GIVE_BACK_UNPLUGGED);
        CHECK_SCREEN(&w, "");
    }
}

// D4 and the Back rule: a held button gives the card back however the other
// buttons go down and up meanwhile; only its own release ends its hold.
TEST(lend_a_hold_outlasts_the_other_buttons) {
    World w;
    test_row("Back held, OK pressed and let go");
    world_init(&w);
    reach_held(&w);
    world_press(&w, LendButtonBack); // the warning
    world_tick(&w, 1000);
    world_click(&w, LendButtonOk);
    world_tick(&w, 900);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, GIVE_BACK);

    test_row("OK held after an unplug, Back pressed and let go");
    world_init(&w);
    reach_held(&w);
    world_cable(&w, false);
    CHECK_LOG(&w, "withdraw");
    world_press(&w, LendButtonOk);
    world_tick(&w, 1000);
    world_click(&w, LendButtonBack);
    world_tick(&w, 900);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, GIVE_BACK_UNPLUGGED);
}

// Plan, step 6 and events table: after an eject the Mac is done with the
// card, so a held Back only ends the wait for the eject's CSW, as the CSW
// would. A card without a FAT32 volume then gets no unchecked-card text, as
// after any eject.
TEST(lend_back_held_through_an_eject_ends_it_as_its_csw_would) {
    World w;
    world_init(&w);
    card_blank(&w);
    reach_held(&w);
    world_press(&w, LendButtonBack);
    CHECK_SCREEN(&w, WARN NOW);
    world_tick(&w, 1000);
    w.ejected = true;
    world_event(&w, LendEventEject);
    world_tick(&w, 900); // Back down 1.9 s, the CSW not sent yet
    CHECK_LOG(&w, "");
    CHECK_SCREEN(&w, GIVING_BACK);
    world_tick(&w, 100); // the hold's 2 s, 1 s before the eject's own
    // No FAT32 volume: block 0 alone.
    CHECK_LOG(&w, "withdraw usb-unlock usb-restore read mount exit");
    CHECK_SCREEN(&w, "");
}

// Ways for OK to be down while the unplugged text shows, from a press made
// before that text, or before the cable came back and went again.
static void ok_pressed_before_the_pull(World* w) {
    reach_held(w);
    world_press(w, LendButtonOk); // OK does nothing while lent
    world_tick(w, 2500);
    world_cable(w, false);
}
static void ok_pressed_before_another_interface(World* w) {
    reach_held(w);
    world_press(w, LendButtonOk);
    world_tick(w, 2500);
    w->usb = UsbOther;
    w->locked = false;
    w->switch_fails = true;
    world_tick(w, 1000); // the check finds it, and the switch back fails
}
static void ok_pressed_on_the_start_screen(World* w) {
    world_start(w, LendHowAsk);
    world_cable(w, false);
    world_press(w, LendButtonOk); // lends, to no Mac
}
static void ok_pressed_then_the_cable_in_and_out(World* w) {
    reach_held(w);
    world_cable(w, false);
    world_press(w, LendButtonOk);
    world_tick(w, 1000);
    world_cable(w, true);
    CHECK_SCREEN(w, LENT);
    world_cable(w, false);
}

// Plan, step 5 and events table: after a pull the screen says "Hold OK to
// give it to the Flipper now." A held OK gives the card back unchecked only
// after that warning: it counts from a press made while the text shows, and
// ends when the cable comes back. Then a new press counts.
TEST(lend_ok_held_counts_only_from_a_press_made_while_unplugged) {
    static const struct {
        const char* name;
        void (*before)(World* w);
    } rows[] = {
        {"pressed while lent, then the pull", ok_pressed_before_the_pull},
        {"pressed while lent, then another interface", ok_pressed_before_another_interface},
        {"pressed on the start screen, the cable out", ok_pressed_on_the_start_screen},
        {"pressed while unplugged, then the cable in and out", ok_pressed_then_the_cable_in_and_out},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        rows[i].before(&w);
        CHECK_SCREEN(&w, UNPLUGGED);
        w.read = w.logged;
        world_tick(&w, 3000);
        CHECK_EQ(count_of(w.log + w.read, "usb-restore"), 0);
        CHECK(w.lend.state == LendStateLent && !w.mounted);
        CHECK_SCREEN(&w, UNPLUGGED);
        world_release_button(&w, LendButtonOk);
        world_press(&w, LendButtonOk);
        world_tick(&w, 1900);
        CHECK(w.lend.state == LendStateLent && !w.mounted);
        world_tick(&w, 100);
        CHECK(w.exited && w.mounted && w.usb == UsbSerial);
    }
}

// Plan, step 6: after an eject, USB goes back only once the eject's CSW has
// been sent, so that the Mac sees the eject complete; Back changes nothing,
// even with the card out.
TEST(lend_back_after_an_eject_waits_for_its_csw) {
    World w;
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_access(&w);
    w.ejected = true;
    world_event(&w, LendEventEject);
    world_remove(&w);
    CHECK_LOG(&w, "withdraw");
    world_click(&w, LendButtonBack);
    world_tick(&w, 500);
    CHECK_LOG(&w, "");
    CHECK(w.usb == UsbOurs);
    world_event(&w, LendEventEjectSent);
    CHECK_LOG(&w, "usb-unlock usb-restore");
    CHECK_SCREEN(&w, DISTRUST);
}

// Plan, Back rule: the warning adds "The Mac is using the card right now."
// while the Mac read or wrote in the last few seconds (LEND_RECENT_MS), and
// only then. Events table: the Mac asleep shows "Computer asleep", news newer
// than a warning, and Back then warns again. A hold that the warning asked for
// goes on while the Mac sleeps, since the Mac still holds the card.
TEST(lend_warning_says_what_the_mac_does_now) {
    World w;
    test_row("the Mac goes quiet, then reads again");
    world_init(&w);
    reach_held(&w);
    world_click(&w, LendButtonBack);
    CHECK_SCREEN(&w, WARN NOW);
    world_tick(&w, 4900);
    CHECK_SCREEN(&w, WARN NOW);
    world_tick(&w, 100);
    CHECK_SCREEN(&w, WARN);
    world_access(&w);
    CHECK_SCREEN(&w, WARN NOW);

    test_row("the Mac asleep after the warning");
    world_event(&w, LendEventSuspend);
    CHECK_SCREEN(&w, ASLEEP);
    world_click(&w, LendButtonBack);
    CHECK_SCREEN(&w, WARN NOW);
    world_event(&w, LendEventResume);
    CHECK_SCREEN(&w, WARN NOW);
    CHECK_LOG(&w, "");
    CHECK(w.offered);

    test_row("Back held while the Mac falls asleep");
    world_init(&w);
    reach_held(&w);
    world_press(&w, LendButtonBack);
    world_tick(&w, 1000);
    world_event(&w, LendEventSuspend);
    CHECK_SCREEN(&w, ASLEEP);
    world_tick(&w, 900);
    CHECK_LOG(&w, "");
    world_tick(&w, 100);
    CHECK_LOG(&w, GIVE_BACK);
}

// Plan U4: every state has its screen text. While the card goes to the Mac,
// each step says so, and so does each step of its way back to the Flipper:
// the screen is read while each step's answer is held.
TEST(lend_screen_in_each_state) {
    static const struct {
        const char* name;
        LendHow how;
        int denials;
        unsigned answers; // answers let through before the screen is read
        LendState state;
    } rows[] = {
        {"the card check", LendHowReadWrite, 0, 0, LendStateCheck},
        {"the files", LendHowReadWrite, 0, 1, LendStateFiles},
        {"the unmount", LendHowReadWrite, 0, 2, LendStateUnmount},
        {"the unmount refused, before the next try", LendHowReadWrite, 1, 3, LendStateRetry},
        {"the name's first read", LendHowReadWrite, 0, 3, LendStateName},
        {"the name's write", LendHowReadWrite, 0, 5, LendStateName},
        {"the switch", LendHowReadWrite, 0, 7, LendStateSwitch},
        {"the unmount, read only", LendHowReadOnly, 0, 1, LendStateUnmount},
        {"the switch, read only", LendHowReadOnly, 0, 2, LendStateSwitch},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        w.denials = rows[i].denials;
        w.hold = true;
        world_start(&w, rows[i].how);
        for(unsigned a = 0; a < rows[i].answers; a++) world_release(&w);
        CHECK_EQ(w.lend.state, rows[i].state);
        CHECK_SCREEN(&w, HANDING);
    }

    test_row("the bit, then the mount");
    World w;
    world_init(&w);
    reach_held(&w);
    world_event(&w, LendEventEject);
    w.hold = true;
    world_event(&w, LendEventEjectSent);
    CHECK_EQ(w.lend.state, LendStateBit);
    CHECK_SCREEN(&w, GIVING_BACK);
    world_release(&w); // block 0
    CHECK_EQ(w.lend.state, LendStateBit);
    CHECK_SCREEN(&w, GIVING_BACK);
    world_release(&w); // the FAT's first sector
    CHECK_EQ(w.lend.state, LendStateMount);
    CHECK_SCREEN(&w, GIVING_BACK);
    world_release(&w);
    CHECK(w.exited);

    // A failed switch mounts the card again, without Back or an eject: the
    // card comes back to the Flipper, and nothing goes to the Mac any more.
    test_row("the mount after a failed switch");
    world_init(&w);
    w.switch_fails = true;
    w.hold = true;
    world_start(&w, LendHowReadWrite);
    for(unsigned a = 0; a < 8; a++) world_release(&w); // up to the switch's answer
    CHECK_EQ(w.lend.state, LendStateMount);
    CHECK_SCREEN(&w, GIVING_BACK);
    world_release(&w);
    CHECK_SCREEN(&w, SWITCH_FAILED);
}

// D4 and step 4: USB is checked every second while lent, also while a returned
// card settles (D9, rule 1): a lock that the old session cleared meanwhile is
// taken again before the card is offered.
TEST(lend_checks_usb_every_second_while_a_returned_card_waits) {
    World w;
    test_row("while it settles");
    world_init(&w);
    w.log_checks = true;
    reach_card_out(&w);
    world_tick(&w, 1000); // the service sees the card gone
    world_insert(&w);
    w.locked = false; // the old session's unlock
    w.usb_changes++;
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS - 100);
    CHECK(count_of(w.log + w.read, "usb-check") >= 1);
    CHECK_EQ(count_of(w.log + w.read, "usb-lock"), 1);
    CHECK(w.locked && !w.offered);
    world_tick(&w, 100);
    CHECK(w.offered && w.locked);

    // Its unmount refused for 2 s, as a file is open on it: the checks go on.
    test_row("while its unmount is refused");
    world_init(&w);
    w.log_checks = true;
    reach_card_out(&w);
    world_tick(&w, 1000);
    w.denials = -1;
    world_insert(&w);
    world_tick(&w, LEND_SETTLE_MS);
    w.read = w.logged;
    world_tick(&w, LEND_UNMOUNT_MS - 100);
    CHECK_EQ(count_of(w.log + w.read, "unmount"), 19);
    CHECK(count_of(w.log + w.read, "usb-check") >= 1);
}

// Plan, Back rule: the Mac holds the card from its first read or write after
// the card is offered, or from a PREVENT lock. A lock or a read reported while
// nothing is offered, as the card is out or before a returned card is offered
// again, holds nothing. So Back exits there, as the events table says, instead
// of a warning hidden under another screen that a hold would then end.
TEST(lend_mac_holds_only_an_offered_card) {
    static const struct {
        const char* name;
        bool back; // the event comes once the card is back, before it is offered again
        LendEvent event;
    } rows[] = {
        {"a lock while the card is out", false, {.type = LendEventPrevent, .prevent = true}},
        {"a read while the card is out", false, EVENT(LendEventAccess)},
        {"a lock before a returned card is offered", true, {.type = LendEventPrevent, .prevent = true}},
        {"a read before a returned card is offered", true, EVENT(LendEventAccess)},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World w;
        world_init(&w);
        reach_card_out(&w);
        if(!rows[i].back) world_send(&w, rows[i].event);
        world_tick(&w, 1000); // the service sees the card gone, and mounts it when it is back
        world_insert(&w);
        if(rows[i].back) world_send(&w, rows[i].event);
        w.read = w.logged;
        world_press(&w, LendButtonBack);
        world_tick(&w, LEND_SETTLE_MS); // the returned card settles, and is mounted (D9)
        CHECK_EQ(count_of(w.log + w.read, "usb-restore"), 1);
        CHECK_SCREEN(&w, DISTRUST);
        CHECK(!w.offered);
    }
}

// D9, rule 2, and D4: a settled card whose unmount is refused, as a file is
// open on it, is tried again at each tick for up to 2 s from the first try, as
// in step 2. Then the lend ends: USB goes back, and the card, which the
// storage service mounted, stays mounted; the screen says to check it (rule
// 3).
TEST(lend_retries_a_settled_cards_refused_unmount_for_2_s) {
    World w;
    test_row("refused twice, then done");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_remove(&w);
    world_tick(&w, 3000);
    w.denials = 2;
    world_insert(&w);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS);
    CHECK_LOG(&w, "unmount");
    world_tick(&w, 100);
    CHECK_LOG(&w, "unmount");
    world_tick(&w, 100);
    CHECK_LOG(&w, "unmount offer");
    CHECK(w.offered && !w.mounted);

    test_row("refused for 2 s");
    world_init(&w);
    world_lent(&w, LendHowReadWrite);
    world_remove(&w);
    world_tick(&w, 3000);
    w.denials = -1;
    world_insert(&w);
    w.read = w.logged;
    world_tick(&w, LEND_SETTLE_MS + 1900);
    CHECK_EQ(count_of(w.log + w.read, "unmount"), 20); // at 0, 100, ... 1900 ms
    CHECK_SCREEN(&w, HANDING);
    w.read = w.logged;
    world_tick(&w, 100);
    CHECK_LOG(&w, "unmount usb-unlock usb-restore mount"); // the last, at 2 s
    CHECK(w.mounted && w.usb == UsbSerial);
    CHECK_SCREEN(&w, DISTRUST);
    world_click(&w, LendButtonBack);
    CHECK_LOG(&w, "exit");
}
