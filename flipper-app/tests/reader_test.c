// The reader (plan U5, decision D4): the one module that owns the transport
// with its command layer and the SCSI log, and the lending machine with the
// FAT32 module, and routes between them. Each test names the part of the plan
// or the brief it follows.

#include <stdio.h>
#include <string.h>

#include "../core/reader.h"
#include "check.h"
#include "fat_image.h"
#include "mem_card.h"
#include "usb_recorder.h"

// check_text is a check that shows both strings when they differ.
static bool check_text(const char* got, const char* want, const char* file, int line) {
    static char message[2048];
    snprintf(message, sizeof message, "\"%s\" (wanted \"%s\")", got, want);
    return check_true(strcmp(got, want) == 0, file, line, message);
}
#define CHECK_TEXT(got, want) check_text((got), (want), __FILE__, __LINE__)

static const char* const action_names[] = {
    [ReaderActionReceive] = "receive",
    [ReaderActionSend] = "send",
    [ReaderActionStallIn] = "stall-in",
    [ReaderActionStallOut] = "stall-out",
    [ReaderActionRead] = "read",
    [ReaderActionWrite] = "write",
    [ReaderActionCheckCard] = "check-card",
    [ReaderActionMakeFiles] = "make-files",
    [ReaderActionUnmount] = "unmount",
    [ReaderActionMount] = "mount",
    [ReaderActionUsbSave] = "usb-save",
    [ReaderActionUsbUnlock] = "usb-unlock",
    [ReaderActionUsbSwitch] = "usb-switch",
    [ReaderActionUsbLock] = "usb-lock",
    [ReaderActionUsbCheck] = "usb-check",
    [ReaderActionUsbRestore] = "usb-restore",
    [ReaderActionDraw] = "draw",
    [ReaderActionExit] = "exit",
};

// names lists the actions' names, a space between them. A card read or write
// adds its first block and count, as "read:0+1".
static const char* names(const ReaderActions* actions) {
    static char text[512];
    size_t at = 0;
    text[0] = 0;
    for(size_t i = 0; i < actions->count && i < READER_ACTIONS; i++) {
        const ReaderAction* action = &actions->action[i];
        int length = snprintf(text + at, sizeof text - at, "%s%s", i ? " " : "", action_names[action->kind]);
        if(length > 0 && (size_t)length < sizeof text - at) at += (size_t)length;
        if(action->kind != ReaderActionRead && action->kind != ReaderActionWrite) continue;
        length = snprintf(text + at, sizeof text - at, ":%u+%u", (unsigned)action->block, (unsigned)action->count);
        if(length > 0 && (size_t)length < sizeof text - at) at += (size_t)length;
    }
    return text;
}

// The glue's block buffer.
static uint8_t buffer[READER_BUFFER_SIZE];

// screen_text gives what the screen shows now.
static const char* screen_text(const Reader* reader) {
    static char text[512];
    reader_text(reader, text, sizeof text);
    return text;
}

TEST(reader_starts_as_its_argument_says) {
    static const struct {
        const char* argument;
        const char* actions;
        const char* screen;
    } rows[] = {
        // Without an argument, the start screen asks (plan, Start).
        {NULL, "draw", "Show this SD card on the computer?\n> Read and write\n  Read only"},
        {"", "draw", "Show this SD card on the computer?\n> Read and write\n  Read only"},
        {"lend-rw", "draw", "Show this SD card on the computer?\n> Read and write\n  Read only"},
        // "lend" lends at once, read-write, and "lend-ro" read-only.
        {"lend", "check-card draw", "Handing the card to the Mac..."},
        {"lend-ro", "check-card draw", "Handing the card to the Mac..."},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].argument ? rows[i].argument : "no argument");
        static Reader reader;
        ReaderActions actions = reader_start(&reader, rows[i].argument, buffer, NULL, 0, 1000);
        CHECK_TEXT(names(&actions), rows[i].actions);
        CHECK_TEXT(screen_text(&reader), rows[i].screen);
    }
}

// The clock of the unit tests, which feed() gives each event.
static uint32_t clock_now = 1000;

static ReaderActions feed(Reader* reader, ReaderEvent event) {
    event.now = clock_now;
    return reader_event(reader, &event);
}

// The lend's hand-over goes out as the glue's actions, each answer back in as
// an event: the card's check, the files, the unmount, the name step's reads,
// then USB (plan, the seven lending steps 1 to 4).
TEST(reader_hands_the_card_over_as_the_lend_asks) {
    static Reader reader;
    memset(buffer, 0, sizeof buffer);
    clock_now = 1000;
    ReaderActions actions = reader_start(&reader, "lend", buffer, NULL, 0, clock_now);
    CHECK_TEXT(names(&actions), "check-card draw");
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventChecked, .present = true});
    CHECK_TEXT(names(&actions), "make-files");
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventFilesMade});
    CHECK_TEXT(names(&actions), "unmount");
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = 2048});
    // The name step reads the card's first block into the glue's buffer.
    CHECK_TEXT(names(&actions), "read:0+1");
    CHECK(actions.action[0].data == buffer);
    // A first block of zeros holds no FAT32 volume: the name is left alone.
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventCard, .card = BotCardOk});
    CHECK_TEXT(names(&actions), "usb-save usb-unlock usb-switch");
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventSwitch, .ok = true});
    CHECK_TEXT(names(&actions), "usb-lock");
    CHECK_TEXT(screen_text(&reader),
               "The SD card is on the Mac. Eject it in Finder when you're done.\n"
               "Name unchanged: no FAT32 volume found.");
}

// hand_over runs a lend of a card of blocks blocks with no FAT32 volume up to
// the switch of USB, which is answered ok: the card is then lent.
static void hand_over(Reader* reader, const char* argument, uint32_t blocks) {
    memset(buffer, 0, sizeof buffer);
    reader_start(reader, argument, buffer, NULL, 0, clock_now);
    feed(reader, (ReaderEvent){.kind = ReaderEventChecked, .present = true});
    if(strcmp(argument, "lend") == 0) feed(reader, (ReaderEvent){.kind = ReaderEventFilesMade});
    ReaderActions actions = feed(reader, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = blocks});
    if(actions.count && actions.action[0].kind == ReaderActionRead) {
        feed(reader, (ReaderEvent){.kind = ReaderEventCard, .card = BotCardOk});
    }
    feed(reader, (ReaderEvent){.kind = ReaderEventSwitch, .ok = true});
}

// USB events reach the transport only while USB runs our device: from the
// switch on (plan, the glue; brief, part 1).
TEST(reader_gives_usb_events_to_the_transport_only_once_usb_is_ours) {
    static Reader reader;
    clock_now = 1000;
    memset(buffer, 0, sizeof buffer);
    reader_start(&reader, "lend", buffer, NULL, 0, clock_now);
    ReaderActions actions = feed(&reader, (ReaderEvent){.kind = ReaderEventConfigured});
    CHECK_TEXT(names(&actions), "");
    hand_over(&reader, "lend", 2048);
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventConfigured});
    // The transport asks for a CBW: one packet of 64 bytes.
    CHECK_TEXT(names(&actions), "receive");
    CHECK_EQ(actions.action[0].size, 64);
}

// The world of the integration tests: the reader with the glue around it, a
// Mac behind USB, and the Flipper's card and storage. The USB recorder plays
// the glue's endpoints and the Mac; the memory card is the SD card behind the
// card calls. Every other action the world carries out itself, and answers it
// at once unless a test holds the answers back.

typedef enum {
    UsbSerial, // the Flipper's own mode, which the app saves
    UsbOurs,
    UsbOther, // another interface took over
} UsbMode;

typedef struct {
    Reader reader;
    Recorder rec;
    uint32_t now;
    // The card and the Flipper's storage service. mounted is the service's
    // state, which a card taken out keeps until the service's check sees it
    // gone. The check runs once a second passes with no storage call (D9): one
    // that finds the card gone unmounts it and remembers that, and the next
    // one that finds it in mounts it, power-cycling it.
    bool card_in, mounted, missing_seen;
    uint32_t quiet_at; // the last storage call or check
    // The service's check runs after the glue's poll and tick of the same
    // moment, not before: on the Flipper a poll can come right before a check
    // or right after it (the property test tries both).
    bool service_last;
    int denials; // unmounts refused because a file is open
    unsigned files;
    unsigned mounts; // the mounts that the glue made, as against "already mounted"
    // USB power and USB's mode.
    bool plugged;
    UsbMode usb;
    bool locked, saved, switch_fails;
    bool enumerate; // the Mac is to enumerate our device
    // The answers that wait, first in first out, and whether a test holds
    // them back.
    ReaderEvent answers[4];
    size_t answer_count;
    bool hold;
    // What the world saw: every action but the packets and the draws, a
    // space after each; the screen at the last draw.
    char log[4096];
    size_t logged, read;
    char screen[512];
    unsigned draws;
    bool exited;
    bool log_checks; // the every-second USB checks go into the log too
    bool hold_switch; // hold the answers from a switch's on
    uint32_t blocks; // the card's size, as the unmount reports it
    uint32_t tag; // the Mac's last command tag
    // The SCSI log that the glue hands in, of log_size entries: none unless a
    // test sets the size, as in a release build.
    ScsiLogEntry scsi_log[8];
    uint32_t log_size;
} World;

static World world;
static MemCard card;

// The rules that the world checks wherever a lend may break them: the plan's,
// the review's findings' (F1 to F11) and D9's. Each broken rule is counted, for
// the property test's report (make property).
typedef enum {
    RuleMountedAtExit, // at the exit the card is mounted, or the service saw it gone (D9, rules 3, 5 and 7)
    RuleServiceMountsNoAppCard, // the service never mounts a card that the app mounted or offered (D9)
    RuleNoIoWhileMounted, // no card read or write while the Flipper has the card mounted (D9)
    RuleOneCardCall, // one card call at a time, and one card or storage call per list of actions
    RuleNoStorageDuringCardCall, // no storage call while a card call is under way
    RuleReadOnly, // no card write in a read-only lend (F5)
    RuleNoReadAfterEject, // no READ passes once the Mac ejected the card (F3)
    RuleUsbBackAtExit, // USB is back in the Flipper's own mode at the exit (step 6)
    RuleNoCorruptBlock, // each block holds its own bytes or a write of the Mac's for it (F1)
    RuleExits, // Back and OK held end every lend, and the app exits (D4)
    RulePacketsWhileOurs, // packets only while USB runs our device (F4, F8)
    RULES,
} Rule;

static const char* const rule_names[RULES] = {
    [RuleMountedAtExit] = "the card is mounted at the exit, or the service saw it gone",
    [RuleServiceMountsNoAppCard] = "the service never mounts a card the app mounted or offered",
    [RuleNoIoWhileMounted] = "no card I/O while the Flipper has the card mounted",
    [RuleOneCardCall] = "no two card calls",
    [RuleNoStorageDuringCardCall] = "no storage call during a card call",
    [RuleReadOnly] = "no write in a read-only lend",
    [RuleNoReadAfterEject] = "no read after the eject",
    [RuleUsbBackAtExit] = "USB given back at the exit",
    [RuleNoCorruptBlock] = "no corrupted block",
    [RuleExits] = "the app exits",
    [RulePacketsWhileOurs] = "packets only while USB is ours",
};

static unsigned broken[RULES];

// kept counts a rule as broken unless it was kept, and says which.
static bool kept(Rule rule, bool kept) {
    if(!kept) broken[rule]++;
    return kept;
}

static void world_log_action(World* w, const ReaderAction* action) {
    size_t room = sizeof w->log - w->logged;
    int length = snprintf(w->log + w->logged, room, "%s", action_names[action->kind]);
    if(length > 0 && (size_t)length < room) w->logged += (size_t)length;
    room = sizeof w->log - w->logged;
    if(action->kind == ReaderActionRead || action->kind == ReaderActionWrite) {
        length = snprintf(w->log + w->logged, room, ":%u+%u", (unsigned)action->block, (unsigned)action->count);
        if(length > 0 && (size_t)length < room) w->logged += (size_t)length;
        room = sizeof w->log - w->logged;
    }
    length = snprintf(w->log + w->logged, room, " ");
    if(length > 0 && (size_t)length < room) w->logged += (size_t)length;
}

// world_log gives the actions logged since the last call.
static const char* world_log(World* w) {
    const char* since = w->log + w->read;
    w->read = w->logged;
    return since;
}

static void world_feed(World* w, ReaderEvent event);

static void world_answer(World* w, ReaderEvent answer) {
    if(CHECK(w->answer_count < sizeof w->answers / sizeof w->answers[0])) w->answers[w->answer_count++] = answer;
}

// world_deliver gives the reader the answers that wait, unless held.
static void world_deliver(World* w) {
    while(!w->hold && w->answer_count > 0) {
        ReaderEvent answer = w->answers[0];
        memmove(w->answers, w->answers + 1, --w->answer_count * sizeof w->answers[0]);
        world_feed(w, answer);
    }
}

static void world_act(World* w, const ReaderAction* action) {
    CHECK(!w->exited);
    bool packet = action->kind <= ReaderActionStallOut;
    bool quiet = action->kind == ReaderActionDraw || (action->kind == ReaderActionUsbCheck && !w->log_checks);
    if(!packet && !quiet) world_log_action(w, action);
    if(packet || action->kind == ReaderActionRead || action->kind == ReaderActionWrite) {
        // The glue's endpoints and the card: the recorder carries them out.
        static const BotActionKind kinds[] = {
            [ReaderActionReceive] = BotActionReceive,
            [ReaderActionSend] = BotActionSend,
            [ReaderActionStallIn] = BotActionStallIn,
            [ReaderActionStallOut] = BotActionStallOut,
            [ReaderActionRead] = BotActionRead,
            [ReaderActionWrite] = BotActionWrite,
        };
        // Packets only while USB runs our device, and one card call at a
        // time. No card call reaches a card that the Flipper has mounted
        // (D9).
        if(packet) CHECK(kept(RulePacketsWhileOurs, w->usb == UsbOurs));
        if(!packet) {
            CHECK(kept(RuleOneCardCall, !w->rec.card_held));
            CHECK(kept(RuleNoIoWhileMounted, !(w->card_in && w->mounted)));
        }
        BotAction bot = {
            .kind = kinds[action->kind],
            .data = action->data,
            .size = action->size,
            .lba = action->block,
            .count = action->count};
        recorder_act(&w->rec, &bot);
        return;
    }
    switch(action->kind) {
    case ReaderActionCheckCard:
        world_answer(w, (ReaderEvent){.kind = ReaderEventChecked, .present = w->card_in});
        break;
    case ReaderActionMakeFiles:
        // No storage call while a card call is under way, and none with the
        // card out: the glue checks the pin first (reader.h).
        CHECK(kept(RuleNoStorageDuringCardCall, !w->rec.card_held));
        if(!w->card_in) {
            world_answer(w, (ReaderEvent){.kind = ReaderEventFilesMade, .no_card = true});
            break;
        }
        w->quiet_at = w->now;
        if(w->card_in && w->mounted) w->files++;
        world_answer(w, (ReaderEvent){.kind = ReaderEventFilesMade});
        break;
    case ReaderActionUnmount:
        // The service answers from its own state, which a card taken out
        // keeps until its check: "not ready" only once it has the card
        // unmounted (firmware notes C3; storage_processing.c, the unmount).
        CHECK(kept(RuleNoStorageDuringCardCall, !w->rec.card_held));
        if(!w->card_in) {
            world_answer(w, (ReaderEvent){.kind = ReaderEventUnmount, .no_card = true});
            break;
        }
        w->quiet_at = w->now;
        if(!w->mounted) {
            world_answer(w, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountNotReady});
        } else if(w->denials > 0) {
            w->denials--;
            world_answer(w, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDenied});
        } else {
            w->mounted = false;
            world_answer(w, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = w->blocks});
        }
        break;
    case ReaderActionMount:
        // The status, then the mount unless the card is mounted: the answer
        // says whether it ends up mounted (reader.h; D9, rule 4). The status
        // is the service's own, which a card taken out keeps until its check.
        CHECK(kept(RuleNoStorageDuringCardCall, !w->rec.card_held));
        if(!w->card_in) {
            world_answer(w, (ReaderEvent){.kind = ReaderEventMount, .no_card = true});
            break;
        }
        w->quiet_at = w->now;
        if(!w->mounted) {
            w->mounted = true;
            w->mounts++;
        }
        world_answer(w, (ReaderEvent){.kind = ReaderEventMount, .ok = true});
        break;
    case ReaderActionUsbSave:
        w->saved = true;
        break;
    case ReaderActionUsbUnlock:
        w->locked = false;
        break;
    case ReaderActionUsbSwitch: {
        bool ok = !w->locked && !w->switch_fails;
        if(ok) {
            w->usb = UsbOurs;
            w->enumerate = w->plugged;
        }
        world_answer(w, (ReaderEvent){.kind = ReaderEventSwitch, .ok = ok});
        // A test may have the Mac enumerate the device before the answer.
        if(w->hold_switch) w->hold = true;
        break;
    }
    case ReaderActionUsbLock:
        w->locked = true;
        break;
    case ReaderActionUsbCheck: {
        LendUsb usb = w->usb != UsbOurs ? LendUsbOther : w->locked ? LendUsbOurs : LendUsbUnlocked;
        world_answer(w, (ReaderEvent){.kind = ReaderEventUsbCheck, .usb = usb});
        break;
    }
    case ReaderActionUsbRestore:
        CHECK(w->saved && !w->locked);
        w->usb = UsbSerial;
        w->saved = false;
        break;
    case ReaderActionDraw:
        w->draws++;
        reader_text(&w->reader, w->screen, sizeof w->screen);
        break;
    default: // ReaderActionExit
        // The card is mounted, or the service, whose check saw it gone, mounts
        // it when it is in, now or later (D9, rules 3 and 5), and USB is back
        // in the Flipper's mode.
        CHECK(kept(RuleMountedAtExit, w->mounted || w->missing_seen));
        CHECK(kept(RuleUsbBackAtExit, w->usb == UsbSerial && !w->saved));
        w->exited = true;
        break;
    }
}

static void world_do(World* w, const ReaderActions* actions) {
    CHECK(actions->count <= READER_ACTIONS);
    // The lend's calls on the card, one at a time: each waits for its answer.
    unsigned calls = 0;
    for(size_t i = 0; i < actions->count; i++) {
        ReaderActionKind kind = actions->action[i].kind;
        calls += kind == ReaderActionRead || kind == ReaderActionWrite || kind == ReaderActionMakeFiles ||
                 kind == ReaderActionUnmount || kind == ReaderActionMount;
    }
    CHECK(kept(RuleOneCardCall, calls <= 1));
    for(size_t i = 0; i < actions->count; i++) world_act(w, &actions->action[i]);
    world_deliver(w);
}

static void world_feed(World* w, ReaderEvent event) {
    event.now = w->now;
    ReaderActions actions = reader_event(&w->reader, &event);
    world_do(w, &actions);
}

// world_transport takes the events of the recorder, the glue's endpoints and
// the card, for the reader.
static size_t world_transport(void* context, BotEvent event, BotAction actions[BOT_ACTIONS]) {
    (void)actions;
    static const ReaderEventKind kinds[] = {
        [BotEventConfigured] = ReaderEventConfigured,
        [BotEventBusReset] = ReaderEventBusReset,
        [BotEventReceived] = ReaderEventReceived,
        [BotEventSent] = ReaderEventSent,
        [BotEventReset] = ReaderEventReset,
        [BotEventClearHaltIn] = ReaderEventClearHaltIn,
        [BotEventClearHaltOut] = ReaderEventClearHaltOut,
        [BotEventCard] = ReaderEventCard,
        [BotEventInternalError] = ReaderEventLost,
    };
    ReaderEvent reader_event = {.kind = kinds[event.kind]};
    if(event.kind == BotEventReceived) reader_event.size = event.size;
    if(event.kind == BotEventCard) reader_event.card = event.card;
    world_feed(context, reader_event);
    return 0;
}

// world_settle runs what waits: the recorder's events, then the Mac's
// enumeration of our device once USB switched to it.
static void world_settle(World* w) {
    recorder_run(&w->rec);
    while(w->enumerate && w->usb == UsbOurs && w->plugged) {
        w->enumerate = false;
        recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
        recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    }
}

static void world_event(World* w, ReaderEvent event) {
    world_feed(w, event);
    world_settle(w);
}

// world_init makes a world with a card of blocks blocks in the Flipper,
// mounted, USB plugged into the Mac in the Flipper's own mode, locked by
// the manager's session (fact 3).
static void world_init(World* w, uint32_t blocks) {
    memset(w, 0, sizeof *w);
    w->now = 1000;
    w->card_in = w->mounted = w->plugged = true;
    w->usb = UsbSerial;
    w->locked = true;
    // A new card, copied from one made once: making it byte by byte would
    // take most of a random lend's time (the property test, below).
    static MemCard fresh;
    if(fresh.blocks != blocks) mem_card_init(&fresh, blocks);
    card = fresh;
    w->blocks = blocks;
    recorder_init(&w->rec, (BotCommands){0});
    w->rec.transport = world_transport;
    w->rec.transport_context = w;
    w->rec.card_call = mem_card_call;
    w->rec.card_context = &card;
}

static void world_start(World* w, const char* argument) {
    ReaderActions actions = reader_start(&w->reader, argument, w->rec.buffer, w->log_size ? w->scsi_log : NULL, w->log_size, w->now);
    world_do(w, &actions);
    world_settle(w);
}

// world_service runs the storage service's card check once a second has
// passed with no storage call (D9; firmware notes C3). A check that finds the
// card gone unmounts it; the next one that finds it in mounts it, power-cycling
// it whatever its state: never while the app has it mounted or offered.
static void world_service(World* w) {
    if((uint32_t)(w->now - w->quiet_at) < 1000) return;
    w->quiet_at = w->now;
    if(!w->card_in) {
        w->mounted = false;
        w->missing_seen = true;
    } else if(w->missing_seen) {
        w->missing_seen = false;
        CHECK(kept(RuleServiceMountsNoAppCard, !w->mounted && !w->reader.offered));
        w->mounted = true;
    }
}

// world_tick moves the clock on in steps of 100 ms, as the glue polls: the
// card's presence, USB power and a tick each. The storage service checks the
// card when its second comes.
static void world_tick(World* w, uint32_t ms) {
    for(uint32_t at = 0; at < ms; at += 100) {
        w->now += 100;
        if(!w->service_last) world_service(w);
        world_feed(w, (ReaderEvent){.kind = ReaderEventPresence, .present = w->card_in});
        world_feed(w, (ReaderEvent){.kind = ReaderEventCable, .plugged = w->plugged});
        world_event(w, (ReaderEvent){.kind = ReaderEventTick});
        if(w->service_last) world_service(w);
    }
}

#define IN  0x80
#define OUT 0x00
#define CDB(...) \
    (const uint8_t[]){__VA_ARGS__}, (uint8_t)sizeof((const uint8_t[]){__VA_ARGS__})

// world_command has the Mac send one command, and gives what it got back.
static RecorderReply world_command(World* w, const uint8_t* cb, uint8_t cb_length, uint8_t flags, uint32_t length, const uint8_t* out) {
    recorder_command(&w->rec, ++w->tag, cb, cb_length, flags, length, out);
    world_settle(w);
    return recorder_reply(&w->rec);
}

// passed checks a command's CSW: status 00h, all its data moved.
static bool passed(RecorderReply reply) {
    bool csw = CHECK(reply.csw);
    bool status = CHECK_EQ(reply.status, BotStatusPassed);
    bool residue = CHECK_EQ(reply.residue, 0);
    return csw && status && residue;
}

// A read-write lend goes through the reader to the Mac, which then finds a
// removable disk of the card's size (plan, Lending step by step; mac_session_test
// for the order).
TEST(reader_lends_the_card_to_a_mac_that_finds_it) {
    World* w = &world;
    world_init(w, 1536);
    world_start(w, "lend");
    CHECK_TEXT(world_log(w), "check-card make-files unmount read:0+1 usb-save usb-unlock usb-switch usb-lock ");
    CHECK(!w->mounted);
    RecorderReply inquiry = world_command(w, CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    if(passed(inquiry)) CHECK_EQ(inquiry.data[1], 0x80); // removable
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    RecorderReply capacity = world_command(w, CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL);
    static const uint8_t last_and_size[8] = {0x00, 0x00, 0x05, 0xff, 0x00, 0x00, 0x02, 0x00};
    if(passed(capacity)) CHECK_BYTES(capacity.data, last_and_size, 8);
    // A second later the lend checks USB, which is still ours.
    w->log_checks = true;
    world_tick(w, 1000);
    CHECK_TEXT(world_log(w), "usb-check ");
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
}

// world_lent starts a lend and has the Mac find the card, as macOS does: TEST
// UNIT READY, then READ CAPACITY. The world's log starts empty after it.
static void world_lent(World* w, const char* argument) {
    world_start(w, argument);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL));
    world_log(w);
}

// The Mac's eject (START STOP UNIT, LoEj 1, Start 0) ends the lend once its
// CSW has gone out: the screen says so at once, then USB goes back, the
// clean-shutdown bit is read, the card is mounted, and the app exits (plan,
// events table: "Eject from the Mac"; steps 6 and 7).
TEST(reader_gives_the_card_back_once_the_ejects_csw_is_sent) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x00, 0), OUT, 0, NULL)); // allow removal
    w->rec.hold_in = true;
    RecorderReply eject = world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL);
    CHECK(!eject.csw);
    CHECK_TEXT(world_log(w), "");
    CHECK_TEXT(screen_text(&w->reader), "Giving the card back to the Flipper...");
    w->rec.hold_in = false;
    recorder_release_in(&w->rec);
    world_settle(w);
    CHECK(recorder_reply(&w->rec).csw);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 mount exit ");
    CHECK(w->exited && w->mounted && w->usb == UsbSerial);
}

static void world_press(World* w, LendButton button) {
    world_event(w, (ReaderEvent){.kind = ReaderEventPress, .button = button});
}

static void world_click(World* w, LendButton button) {
    world_press(w, button);
    world_event(w, (ReaderEvent){.kind = ReaderEventRelease, .button = button});
}

// The Mac holds the card from its first read or write, or a PREVENT lock:
// Back then warns first. Before that, Back gives the card back at once (plan,
// Back; the command layer's notices become the lend's events).
TEST(reader_back_warns_while_the_mac_holds_the_card) {
    static const struct {
        const char* name;
        uint8_t cdb[10];
        uint8_t cdb_length, flags;
        uint32_t length;
        const char* screen;
        const char* log;
    } rows[] = {
        {"after a read",
         {0x28, 0, 0, 0, 0, 7, 0, 0, 1, 0},
         10,
         IN,
         512,
         "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what "
         "it is writing.\nThe Mac is using the card right now.",
         "read:7+1 "},
        {"after a lock",
         {0x1e, 0, 0, 0, 0x01, 0},
         6,
         OUT,
         0,
         "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what "
         "it is writing.",
         ""},
        {"after an allow alone",
         {0x1e, 0, 0, 0, 0x00, 0},
         6,
         OUT,
         0,
         "",
         "usb-unlock usb-restore read:0+1 mount exit "},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        World* w = &world;
        world_init(w, 1536);
        world_lent(w, "lend");
        passed(world_command(w, rows[i].cdb, rows[i].cdb_length, rows[i].flags, rows[i].length, NULL));
        world_click(w, LendButtonBack);
        CHECK_TEXT(world_log(w), rows[i].log);
        if(*rows[i].screen) CHECK_TEXT(screen_text(&w->reader), rows[i].screen);
    }
}

// world_remove takes the card out of the Flipper: its calls end with the
// card removed. The storage service notices at its next check.
static void world_remove(World* w) {
    w->card_in = false;
    card.removed = true;
}

// world_insert puts the card back. The service mounts it at its next check
// only if an earlier one saw it gone (D9).
static void world_insert(World* w) {
    w->card_in = true;
    card.removed = false;
}

// sense checks REQUEST SENSE's key, ASC and ASCQ.
static void sense(World* w, uint8_t key, uint8_t asc, uint8_t ascq) {
    RecorderReply reply = world_command(w, CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    if(passed(reply) && CHECK_EQ(reply.size, 18)) {
        CHECK_EQ(reply.data[2], key);
        CHECK_EQ(reply.data[12], asc);
        CHECK_EQ(reply.data[13], ascq);
    }
}

// A card taken out while the Mac reads: the read ends NOT READY, MEDIUM NOT
// PRESENT, and the lend stops all card access at once (plan, events table:
// "Card leaves the Flipper"; the command layer's gone notice).
TEST(reader_takes_the_medium_away_when_the_card_is_gone_mid_command) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_remove(w);
    RecorderReply read = world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK(read.csw);
    CHECK_EQ(read.status, BotStatusFailed);
    sense(w, 0x02, 0x3a, 0x00);
    CHECK_TEXT(screen_text(&w->reader), "Card removed. Put it back.");
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    CHECK_TEXT(world_log(w), "read:16+8 ");
}

// A card that comes back is unmounted again once it has settled, and offered
// to the Mac as a new medium, with a unit attention once, so that macOS checks
// it (plan, events table; fact 17; D9, rules 1 and 2). The glue reports the
// card's presence at each poll; the lend hears only of a change. Out for a
// second, the card is seen gone by the storage service, which mounts it when
// it is back.
TEST(reader_offers_a_card_that_comes_back_as_a_new_medium) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_remove(w);
    world_tick(w, 1000);
    CHECK_TEXT(screen_text(&w->reader), "Card removed. Put it back.");
    world_insert(w);
    world_tick(w, LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "");
    CHECK(w->mounted);
    world_tick(w, 100); // 1.5 s after the poll that saw it back
    CHECK_TEXT(world_log(w), "unmount ");
    CHECK(!w->mounted);
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
}

// world_plug pulls USB's cable out or puts it back. Back in, the Mac
// enumerates the device that USB runs.
static void world_plug(World* w, bool plugged) {
    w->plugged = plugged;
    w->enumerate = plugged;
}

// A cable pulled out while the Mac holds the card doesn't end the lend: the
// medium goes, and comes back as a new one when the cable does, so that
// macOS checks the card (plan, events table: "USB power gone"; fact 17).
TEST(reader_offers_the_card_again_when_the_cable_comes_back) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    passed(world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL));
    world_log(w);
    world_plug(w, false);
    world_tick(w, 300);
    CHECK_TEXT(screen_text(&w->reader),
               "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card "
               "there. Hold OK to give it to the Flipper now.");
    world_plug(w, true);
    world_tick(w, 100);
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    // The Mac checks the card and ejects it: the lend ends as usual.
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 mount exit ");
}

// D9, rule 3: the check right before a card call is a presence check too
// (reader.h). A call that finds no card tells the lend that the card left,
// and the next poll that finds a card tells it that the card came back, as
// with any swap. Here neither the polls nor the storage service ever saw the
// card gone: once it has settled its unmount is "not ready", the lend ends,
// and the lend mounts the card, which the service never would.
TEST(reader_takes_a_card_that_a_card_call_found_gone_back_at_the_next_poll) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    card.removed = true; // for this call only: the polls still find a card
    RecorderReply read = world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL);
    CHECK_EQ(read.status, BotStatusFailed);
    card.removed = false;
    CHECK_TEXT(screen_text(&w->reader), "Card removed. Put it back.");
    CHECK_TEXT(world_log(w), "read:16+1 ");
    world_tick(w, 100 + LEND_SETTLE_MS + 200);
    CHECK_TEXT(world_log(w), "unmount usb-unlock usb-restore mount ");
    CHECK(w->mounted);
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
    CHECK(w->exited);
}

// D9, rule 1: the card check asks the card-detect pin, as a poll does. A check
// that finds the card back before the next poll tells the lend of the return
// first, so the card settles before the hand-over's first storage call: by
// then the storage service, which saw it gone, has mounted it again.
TEST(reader_takes_a_card_check_that_finds_the_card_back_as_its_return) {
    World* w = &world;
    world_init(w, 1536);
    world_start(w, NULL);
    world_remove(w);
    world_tick(w, 1500); // the polls and the service see it gone
    CHECK(w->missing_seen);
    world_insert(w); // the next poll is yet to come
    world_click(w, LendButtonOk);
    CHECK_TEXT(world_log(w), "check-card ");
    CHECK_TEXT(screen_text(&w->reader), "Handing the card to the Mac...");
    world_tick(w, LEND_SETTLE_MS - 100);
    CHECK_TEXT(world_log(w), "");
    CHECK(w->mounted);
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "make-files unmount read:0+1 usb-save usb-unlock usb-switch usb-lock ");
    CHECK(w->reader.offered);
}

// The Mac asleep: USB suspended while its power stays. The screen says so,
// and the polls that keep finding USB power don't change it, because the
// lend hears of USB power only when it changes (plan, events table: "USB
// suspended while USB power stays").
TEST(reader_shows_the_mac_asleep_until_usb_resumes) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_event(w, (ReaderEvent){.kind = ReaderEventSuspend});
    world_tick(w, 1000);
    CHECK_TEXT(screen_text(&w->reader), "Computer asleep");
    world_event(w, (ReaderEvent){.kind = ReaderEventResume});
    CHECK_TEXT(screen_text(&w->reader),
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.");
}

// world_hold_back holds Back down for ms milliseconds, then lets it go.
static void world_hold_back(World* w, uint32_t ms) {
    world_press(w, LendButtonBack);
    world_tick(w, ms);
    world_event(w, (ReaderEvent){.kind = ReaderEventRelease, .button = LendButtonBack});
}

// Back held for 2 s gives the card back while the transport's card call is
// still under way. USB goes back at once; the clean-shutdown bit's read
// waits for that call to end, because one card call at a time is under way
// and both use the one block buffer; and the call's late result goes nowhere,
// because USB no longer runs our device (brief, part 1; plan, Back).
TEST(reader_lends_card_calls_wait_for_the_transports_call) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    RecorderReply read = world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK(!read.csw);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_hold_back(w, 2000);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    CHECK_TEXT(screen_text(&w->reader), "Giving the card back to the Flipper...");
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_EQ(recorder_reply(&w->rec).size, 0); // nothing more for the Mac
    CHECK_TEXT(world_log(w), "read:0+1 mount ");
    // Nothing checked the card, which has no FAT32 volume (plan, Unchecked card).
    CHECK_TEXT(screen_text(&w->reader),
               "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks it.");
}

// D9, rule 3: the same for the lend's own card call. The clean-shutdown bit's
// read finds no card, so the lend ends without the mount; the next poll finds
// the card in, and once it has settled the lend mounts it.
TEST(reader_mounts_a_card_that_the_bits_read_found_gone_once_a_poll_finds_it) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    card.removed = true; // for the bit's read only: the polls still find a card
    world_click(w, LendButtonBack); // the Mac holds nothing: the lend ends at once
    card.removed = false;
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 ");
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_tick(w, 100 + LEND_SETTLE_MS - 100); // the next poll finds it: it settles
    CHECK_TEXT(world_log(w), "");
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "mount ");
    CHECK(w->mounted);
}

// D9, rule 6: a transport's card call whose check found no card tells the
// lend that the card left, as a poll would (reader.h), and the lend's call
// that waited for it is never made: here the clean-shutdown bit's read at the
// end of the lend. The next poll finds the card in, and once it has settled
// the lend mounts it (rule 3).
TEST(reader_never_makes_the_lends_call_once_the_transports_call_found_no_card) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    card.removed = true; // for the Mac's read only: the polls still find a card
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    card.removed = false;
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_hold_back(w, 2000);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "");
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_tick(w, 100 + LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "mount ");
    CHECK(w->mounted);
}

// A card that leaves during the name step's read: the lend hears that the
// card left before it hears of the failed read, so the read is stale and the
// card is never offered (plan, step 1 and events table; lend.h).
TEST(reader_tells_the_lend_of_a_card_gone_before_its_failed_read) {
    static Reader reader;
    clock_now = 1000;
    memset(buffer, 0, sizeof buffer);
    reader_start(&reader, "lend", buffer, NULL, 0, clock_now);
    feed(&reader, (ReaderEvent){.kind = ReaderEventChecked, .present = true});
    feed(&reader, (ReaderEvent){.kind = ReaderEventFilesMade});
    ReaderActions actions = feed(&reader, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = 2048});
    CHECK_TEXT(names(&actions), "read:0+1");
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventCard, .card = BotCardRemoved});
    CHECK_TEXT(names(&actions), "");
    CHECK_TEXT(screen_text(&reader), "No SD card");
    // A read that merely failed goes on, with a note.
    reader_start(&reader, "lend", buffer, NULL, 0, clock_now);
    feed(&reader, (ReaderEvent){.kind = ReaderEventChecked, .present = true});
    feed(&reader, (ReaderEvent){.kind = ReaderEventFilesMade});
    feed(&reader, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = 2048});
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventCard, .card = BotCardFailed});
    CHECK_TEXT(names(&actions), "usb-save usb-unlock usb-switch");
}

// A block that fails: MEDIUM ERROR, UNRECOVERED READ ERROR to the Mac, with
// the call's first block, and the screen counts the error (plan, events
// table: "Card read or write error"; the command table).
TEST(reader_counts_a_failing_block_on_the_screen) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_tick(w, READER_DRAW_MS); // the lent text drawn, without a count
    card.fail_read[20] = true;
    RecorderReply read = world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_EQ(read.status, BotStatusFailed);
    RecorderReply reply = world_command(w, CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    if(passed(reply)) {
        CHECK_EQ(reply.data[2], 0x03);
        CHECK_EQ(reply.data[12], 0x11);
        CHECK_EQ(reply.data[6], 16);
    }
    CHECK_TEXT(screen_text(&w->reader),
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.\nCard errors: 1");
    // The other blocks still read.
    RecorderReply next = world_command(w, CDB(0x28, 0, 0, 0, 0, 24, 0, 0, 8, 0), IN, 8 * 512, NULL);
    if(passed(next)) CHECK_EQ(next.data[0], mem_card_byte(24, 0));
    // The count is drawn, too.
    world_tick(w, READER_DRAW_MS);
    CHECK_TEXT(w->screen,
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.\nCard errors: 1");
}

// The command layer's notices reach the lend only for the medium that the
// lend offered. An eject of a medium that is already gone, the card being
// out, is no eject of the card: the lend still waits for the card, and
// offers it again when it comes back (brief, part 1).
TEST(reader_hands_notices_to_the_lend_only_for_the_medium_it_offered) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_remove(w);
    world_tick(w, 200);
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    world_tick(w, 3000);
    CHECK_TEXT(screen_text(&w->reader), "Card removed. Put it back.");
    CHECK_TEXT(world_log(w), "");
    world_insert(w);
    world_tick(w, 100 + LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "unmount ");
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
}

// An answer that the reader didn't ask for changes nothing: a switch's
// answer while lent doesn't take USB from the transport, and an unmount's
// answer for an unmount that still waits for the transport's card call
// doesn't offer the card (lend.h: a result that wasn't asked for is dropped;
// the glue reports each result once).
TEST(reader_drops_answers_it_didnt_ask_for) {
    static Reader reader;
    clock_now = 1000;
    hand_over(&reader, "lend", 2048);
    feed(&reader, (ReaderEvent){.kind = ReaderEventSwitch, .ok = false});
    ReaderActions actions = feed(&reader, (ReaderEvent){.kind = ReaderEventConfigured});
    CHECK_TEXT(names(&actions), "receive");

    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 16, 0), IN, 16 * 512, NULL);
    world_remove(w);
    world_tick(w, 1000);
    world_insert(w);
    world_tick(w, 100 + LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    // The card came back and settled: its unmount waits for the transport's
    // call. An unmount's answer now isn't the answer to it.
    world_event(w, (ReaderEvent){.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = 1536});
    CHECK_TEXT(screen_text(&w->reader), "Handing the card to the Mac...");
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    RecorderReply read = recorder_reply(&w->rec);
    CHECK(read.csw);
    CHECK_EQ(read.status, BotStatusFailed);
    CHECK_TEXT(world_log(w), "unmount ");
    CHECK(!w->mounted);
    CHECK_TEXT(screen_text(&w->reader),
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.");
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
}

// The screen is drawn when it changes, at most twice a second, because the
// display shares the SD card's SPI bus (plan, the glue). A change that comes
// sooner is drawn at the first event 500 ms after the last draw.
TEST(reader_draws_a_changed_screen_at_most_twice_a_second) {
    World* w = &world;
    world_init(w, 1536);
    world_start(w, "lend");
    // Drawn at the start; the lent text came at once, too soon to draw.
    CHECK_EQ(w->draws, 1);
    CHECK_TEXT(w->screen, "Handing the card to the Mac...");
    world_tick(w, 400);
    CHECK_EQ(w->draws, 1);
    world_tick(w, 100);
    CHECK_EQ(w->draws, 2);
    CHECK_TEXT(w->screen,
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.");
    // Nothing changes: nothing is drawn.
    world_tick(w, 2000);
    CHECK_EQ(w->draws, 2);
    // A change long after the last draw is drawn at once.
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x01, 0), OUT, 0, NULL));
    world_click(w, LendButtonBack);
    CHECK_EQ(w->draws, 3);
    CHECK_TEXT(w->screen,
               "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what "
               "it is writing.");
    // The next change, right after, waits for its turn.
    w->now += 100;
    world_event(w, (ReaderEvent){.kind = ReaderEventSuspend});
    CHECK_EQ(w->draws, 3);
    world_tick(w, 300);
    CHECK_EQ(w->draws, 3);
    world_tick(w, 100);
    CHECK_EQ(w->draws, 4);
    CHECK_TEXT(w->screen, "Computer asleep");
}

// A debug build hands in a SCSI log. Once the card is back, its screen shows
// the log, one command per line, until Back; Up and Down page through it. A
// log without a command, and a release build's lack of one, exit at once
// (plan, the glue; U6 reads the log there).
TEST(reader_shows_the_scsi_log_after_the_lend_until_back) {
    World* w = &world;
    world_init(w, 1536);
    w->log_size = 8;
    world_lent(w, "lend"); // TEST UNIT READY, READ CAPACITY (10)
    passed(world_command(w, CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL));
    RecorderReply mode = world_command(w, CDB(0x1a, 0, 0x3f, 0, 0xc0, 0), IN, 0xc0, NULL);
    CHECK_EQ(mode.status, BotStatusPassed);
    passed(world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL));
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x00, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    CHECK_TEXT(world_log(w), "read:16+1 usb-unlock usb-restore read:0+1 mount ");
    CHECK(!w->exited);
    world_tick(w, 500);
    static const char* const first =
        "0000 00000000 0000 ok\n2500 00000000 0000 ok\n1200 00000000 0024 ok\n"
        "1A00 00003F00 00C0 ok\n2800 00000010 0001 ok\n1E00 00000000 0000 ok";
    static const char* const second = "0000 00000000 0000 ok\n1B00 00000000 0002 ok";
    CHECK_TEXT(w->screen, first);
    CHECK_TEXT(screen_text(&w->reader), first);
    world_click(w, LendButtonDown);
    CHECK_TEXT(screen_text(&w->reader), second);
    world_click(w, LendButtonDown); // the last page stays
    CHECK_TEXT(screen_text(&w->reader), second);
    world_click(w, LendButtonOk);
    world_click(w, LendButtonUp);
    CHECK_TEXT(screen_text(&w->reader), first);
    world_click(w, LendButtonUp); // so does the first
    CHECK_TEXT(screen_text(&w->reader), first);
    world_tick(w, 1000);
    CHECK(!w->exited);
    // A page that waits for its draw when Back exits is never drawn: nothing
    // after the exit, which the world checks.
    world_click(w, LendButtonDown);
    w->now += 100;
    world_click(w, LendButtonUp);
    w->now += READER_DRAW_MS;
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
    CHECK(w->exited);
    world_tick(w, 1000);
    world_click(w, LendButtonBack);

    // Back before the Mac sent anything: no command in the log, so the app
    // exits once the card is back.
    world_init(w, 1536);
    w->log_size = 8;
    world_start(w, "lend");
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w),
               "check-card make-files unmount read:0+1 usb-save usb-unlock usb-switch usb-lock usb-unlock "
               "usb-restore read:0+1 mount exit ");
}

// The warning's note goes once the Mac has left the card alone for a while,
// while the warning stays: the screen is drawn again (plan, Back).
TEST(reader_draws_the_warning_again_when_its_note_goes) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_tick(w, READER_DRAW_MS);
    passed(world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL));
    world_tick(w, READER_DRAW_MS);
    world_click(w, LendButtonBack);
    CHECK_TEXT(w->screen,
               "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what "
               "it is writing.\nThe Mac is using the card right now.");
    world_tick(w, LEND_RECENT_MS);
    CHECK_TEXT(w->screen,
               "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what "
               "it is writing.");
}

// The glue's control callback, in the USB interrupt, hands each setup packet
// to reader_setup, which keeps no state. The class requests of the
// interface are the transport's (BOT 3); CLEAR_FEATURE (ENDPOINT_HALT) of a
// bulk endpoint goes to the USB stack, which clears the halt, and the reader
// hears of it so that the transport halts the endpoint again during a reset
// recovery (BOT 6.6.1; USB 2.0 9.4.1). The rest is the USB stack's.
TEST(reader_sorts_the_setup_packets_for_the_control_callback) {
    static const struct {
        const char* name;
        uint8_t setup[BOT_SETUP_SIZE];
        ReaderSetup want;
    } rows[] = {
        {"Bulk-Only Mass Storage Reset", {0x21, 0xff, 0, 0, DESCRIPTORS_INTERFACE, 0, 0, 0}, ReaderSetupReset},
        {"Get Max LUN", {0xa1, 0xfe, 0, 0, DESCRIPTORS_INTERFACE, 0, 1, 0}, ReaderSetupMaxLun},
        {"a reset with wValue 1", {0x21, 0xff, 1, 0, DESCRIPTORS_INTERFACE, 0, 0, 0}, ReaderSetupStall},
        {"an unknown class request", {0x21, 0x01, 0, 0, DESCRIPTORS_INTERFACE, 0, 0, 0}, ReaderSetupStall},
        {"Get Max LUN of another interface", {0xa1, 0xfe, 0, 0, 1, 0, 1, 0}, ReaderSetupStall},
        {"CLEAR_FEATURE (ENDPOINT_HALT), Bulk-In", {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_IN, 0, 0, 0},
         ReaderSetupClearHaltIn},
        {"CLEAR_FEATURE (ENDPOINT_HALT), Bulk-Out", {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_OUT, 0, 0, 0},
         ReaderSetupClearHaltOut},
        {"CLEAR_FEATURE of endpoint 0", {0x02, 0x01, 0, 0, 0x00, 0, 0, 0}, ReaderSetupOther},
        {"CLEAR_FEATURE of endpoint 3 IN", {0x02, 0x01, 0, 0, 0x83, 0, 0, 0}, ReaderSetupOther},
        {"CLEAR_FEATURE of another feature", {0x02, 0x01, 1, 0, DESCRIPTORS_ENDPOINT_IN, 0, 0, 0}, ReaderSetupOther},
        {"CLEAR_FEATURE with a data stage", {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_IN, 0, 1, 0}, ReaderSetupOther},
        {"CLEAR_FEATURE with wLength 256", {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_OUT, 0, 0, 1}, ReaderSetupOther},
        {"CLEAR_FEATURE with wIndex's high byte set", {0x02, 0x01, 0, 0, DESCRIPTORS_ENDPOINT_IN, 1, 0, 0},
         ReaderSetupOther},
        {"CLEAR_FEATURE of another feature, Bulk-Out", {0x02, 0x01, 0, 1, DESCRIPTORS_ENDPOINT_OUT, 0, 0, 0},
         ReaderSetupOther},
        {"CLEAR_FEATURE of an interface", {0x01, 0x01, 0, 0, DESCRIPTORS_INTERFACE, 0, 0, 0}, ReaderSetupOther},
        {"SET_FEATURE (ENDPOINT_HALT), Bulk-In", {0x02, 0x03, 0, 0, DESCRIPTORS_ENDPOINT_IN, 0, 0, 0}, ReaderSetupOther},
        {"GET_STATUS of Bulk-In", {0x82, 0x00, 0, 0, DESCRIPTORS_ENDPOINT_IN, 0, 2, 0}, ReaderSetupOther},
        {"GET_DESCRIPTOR of the device", {0x80, 0x06, 0, 1, 0, 0, 18, 0}, ReaderSetupOther},
        {"SET_CONFIGURATION", {0x00, 0x09, DESCRIPTORS_CONFIGURATION, 0, 0, 0, 0, 0}, ReaderSetupOther},
        {"a class request to the device", {0x21 & ~0x1f, 0xff, 0, 0, 0, 0, 0, 0}, ReaderSetupOther},
        {"a class request to an endpoint", {0x22, 0xff, 0, 0, DESCRIPTORS_ENDPOINT_IN, 0, 0, 0}, ReaderSetupOther},
        {"a vendor request to the interface", {0x41, 0xff, 0, 0, DESCRIPTORS_INTERFACE, 0, 0, 0}, ReaderSetupOther},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        CHECK_EQ(reader_setup(rows[i].setup), rows[i].want);
    }
}

// A bus reset during a read: the Mac starts over while the card call is under
// way. None of the old read reaches the Mac, and its late result goes
// nowhere; the next read's card call waits for it, one card call at a time,
// and is then served normally (plan, command ids; the test strategy).
TEST(reader_serves_the_next_read_after_a_bus_reset_cut_one) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    RecorderReply cut = world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK(!cut.csw);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    w->rec.hold_card = false;
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    recorder_command(&w->rec, ++w->tag, CDB(0x28, 0, 0, 0, 0, 24, 0, 0, 8, 0), IN, 8 * 512, NULL);
    world_settle(w);
    CHECK(!recorder_reply(&w->rec).csw);
    CHECK_TEXT(world_log(w), "");
    recorder_release_card(&w->rec);
    world_settle(w);
    RecorderReply read = recorder_reply(&w->rec);
    if(passed(read)) CHECK_EQ(read.data[0], mem_card_byte(24, 0));
    CHECK_TEXT(world_log(w), "read:24+8 ");
    CHECK_EQ(read.size, 8 * 512);
}

// A write after a bus reset cut a read whose result hasn't come: the
// write's card call waits for it, and the card then gets the Mac's data. The
// glue moves a card call's data when it carries the call out; only its result
// may come later (plan, command ids; the test strategy).
TEST(reader_serves_a_write_after_a_bus_reset_cut_a_read) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    w->rec.hold_card = false;
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    static uint8_t data[8 * 512];
    for(size_t i = 0; i < sizeof data; i++) data[i] = (uint8_t)(i * 7 + 3);
    card.expect = data;
    card.expect_lba = 32;
    card.expect_count = 8;
    recorder_command(&w->rec, ++w->tag, CDB(0x2a, 0, 0, 0, 0, 32, 0, 0, 8, 0), OUT, sizeof data, data);
    world_settle(w);
    CHECK(!recorder_reply(&w->rec).csw);
    recorder_release_card(&w->rec);
    world_settle(w);
    passed(recorder_reply(&w->rec));
    CHECK_TEXT(world_log(w), "write:32+8 ");
    CHECK_EQ(card.wrong, 0);
    CHECK_BYTES(card.data + 32 * 512, data, sizeof data);
}

// A card that leaves while the next command's card call waits: that call is
// never made. Its command ends MEDIUM NOT PRESENT, and the card that comes
// back gets nothing that was meant for the one that left (plan, events
// table: "Card leaves the Flipper": stop all card access at once).
TEST(reader_never_makes_a_waiting_card_call_once_the_card_left) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    w->rec.hold_card = false;
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    static uint8_t data[8 * 512];
    memset(data, 0xa5, sizeof data);
    recorder_command(&w->rec, ++w->tag, CDB(0x2a, 0, 0, 0, 0, 32, 0, 0, 8, 0), OUT, sizeof data, data);
    world_settle(w);
    CHECK(!recorder_reply(&w->rec).csw);
    world_remove(w);
    world_tick(w, 100);
    RecorderReply write = recorder_reply(&w->rec);
    CHECK(write.csw);
    CHECK_EQ(write.status, BotStatusFailed);
    sense(w, 0x02, 0x3a, 0x00);
    world_tick(w, 900); // the service sees the card gone
    world_insert(w);
    world_tick(w, 100 + LEND_SETTLE_MS); // it mounts it; settled, its unmount waits
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "unmount ");
    CHECK_EQ(card.writes, 0);
    // The card that came back is a new medium.
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
}

// The app exits only once no card call is under way: the glue may free the
// block buffer then. A card out while the Mac reads, Back twice: the card is
// given back at once, and the exit, asked once the card has been out 1.5 s
// (D9, rule 5), waits for the call's result (brief, part 1: at most one card
// call outstanding; plan, events table).
TEST(reader_exits_only_once_the_card_call_ends) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_remove(w);
    world_tick(w, 100);
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    world_tick(w, LEND_SETTLE_MS);
    world_click(w, LendButtonBack);
    CHECK(!w->exited);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "exit ");
    CHECK(w->exited);
}

// world_transfer has the Mac read (28h) or write (2Ah) count blocks from lba,
// with READ (10) or WRITE (10).
static RecorderReply world_transfer(World* w, uint8_t op, uint32_t lba, uint16_t count, const uint8_t* data) {
    uint8_t cdb[10] = {op, 0, (uint8_t)(lba >> 24), (uint8_t)(lba >> 16), (uint8_t)(lba >> 8), (uint8_t)lba,
                       0, (uint8_t)(count >> 8), (uint8_t)count, 0};
    return world_command(w, cdb, 10, op == 0x28 ? 0x80 : 0x00, count * 512u, data);
}

// A whole lend through the reader onto the memory card: the Mac mounts the
// card in Apple's order, writes, reads back, allows removal and ejects. The
// card then holds what the Mac wrote, and every other block as it was, and
// the Flipper has it back (plan, Lending step by step; facts 15 and 16).
TEST(reader_lends_the_card_for_a_whole_session_on_the_mac) {
    World* w = &world;
    world_init(w, 1536);
    world_start(w, "lend");
    RecorderReply inquiry = world_command(w, CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    if(passed(inquiry)) CHECK_EQ(inquiry.data[1], 0x80);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x01, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0), IN, 8, NULL));
    RecorderReply mode = world_command(w, CDB(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8, 0), IN, 8, NULL);
    if(passed(mode)) CHECK_EQ(mode.data[3], 0x00); // writable
    RecorderReply first = world_transfer(w, 0x28, 0, 8, NULL);
    if(passed(first)) CHECK_EQ(first.data[511], mem_card_byte(0, 511));
    static uint8_t mine[19 * 512];
    for(uint32_t i = 0; i < sizeof mine; i++) mine[i] = (uint8_t)(i * 13 + 5);
    card.expect = mine;
    card.expect_lba = 1029;
    card.expect_count = 19;
    passed(world_transfer(w, 0x2a, 1029, 19, mine));
    CHECK_EQ(card.wrong, 0);
    RecorderReply back = world_transfer(w, 0x28, 1029, 19, NULL);
    if(passed(back)) CHECK_BYTES(back.data, mine, sizeof mine);
    passed(world_command(w, CDB(0x35, 0, 0, 0, 0, 0, 0, 0, 0, 0), OUT, 0, NULL)); // SYNCHRONIZE CACHE (10)
    CHECK_TEXT(world_log(w),
               "check-card make-files unmount read:0+1 usb-save usb-unlock usb-switch usb-lock read:0+8 "
               "write:1029+8 write:1037+8 write:1045+3 read:1029+8 read:1037+8 read:1045+3 ");
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x00, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 mount exit ");
    CHECK(w->mounted);
    CHECK_EQ(w->usb, UsbSerial);
    CHECK(w->exited);
    // Every block: the Mac's where it wrote, the card's own elsewhere.
    unsigned changed = 0;
    for(uint32_t lba = 0; lba < 1536; lba++) {
        for(uint32_t at = 0; at < 512; at++) {
            bool written = lba >= 1029 && lba < 1029 + 19;
            uint8_t want = written ? mine[(lba - 1029) * 512 + at] : mem_card_byte(lba, at);
            changed += card.data[lba * 512 + at] != want;
        }
    }
    CHECK_EQ(changed, 0);
}

// A read-only lend: the Mac sees a write-protected disk, its writes end DATA
// PROTECT, WRITE PROTECTED, and no block of the card changes, nor does the
// lend write one, from the start to the exit (plan, Start: read-only; D4:
// the clean-shutdown bit is only read).
TEST(reader_lends_the_card_read_only_and_leaves_every_block_as_it_was) {
    World* w = &world;
    world_init(w, 1536);
    world_start(w, "lend-ro");
    // No files, and no name: a read-only lend writes nothing.
    CHECK_TEXT(world_log(w), "check-card unmount usb-save usb-unlock usb-switch usb-lock ");
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    RecorderReply mode = world_command(w, CDB(0x5a, 0, 0x3f, 0, 0, 0, 0, 0, 8, 0), IN, 8, NULL);
    if(passed(mode)) CHECK_EQ(mode.data[3], 0x80); // WP
    RecorderReply mode6 = world_command(w, CDB(0x1a, 0, 0x3f, 0, 0xc0, 0), IN, 0xc0, NULL);
    if(CHECK_EQ(mode6.status, BotStatusPassed)) CHECK_EQ(mode6.data[2], 0x80);
    passed(world_transfer(w, 0x28, 100, 8, NULL));
    static uint8_t mine[8 * 512];
    memset(mine, 0x5a, sizeof mine);
    RecorderReply write = world_transfer(w, 0x2a, 100, 8, mine);
    CHECK(write.csw);
    CHECK_EQ(write.status, BotStatusFailed);
    sense(w, 0x07, 0x27, 0x00);
    CHECK_TEXT(screen_text(&w->reader), "The SD card is on the Mac, read only. Eject it in Finder when you're done.");
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    CHECK_TEXT(world_log(w), "read:100+8 usb-unlock usb-restore read:0+1 mount exit ");
    CHECK(w->exited);
    CHECK_EQ(card.writes, 0);
    unsigned changed = 0;
    for(uint32_t lba = 0; lba < 1536; lba++) {
        for(uint32_t at = 0; at < 512; at++) changed += card.data[lba * 512 + at] != mem_card_byte(lba, at);
    }
    CHECK_EQ(changed, 0);
}

// USB runs our device from the switch on: the Mac may enumerate it before
// the glue reports the switch's answer, and the transport hears of that
// (plan, the glue: each result comes as a later event).
TEST(reader_gives_the_transport_usb_events_from_the_switch_on) {
    World* w = &world;
    world_init(w, 1536);
    w->hold_switch = true;
    world_start(w, "lend");
    CHECK_TEXT(world_log(w), "check-card make-files unmount read:0+1 usb-save usb-unlock usb-switch ");
    w->hold = false;
    world_deliver(w);
    CHECK_TEXT(world_log(w), "usb-lock ");
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
}

// Another USB interface took over while the Mac read: the transport stops
// once the check finds it, so the read's late result sends nothing on an
// interface that is gone. Then USB switches back, and the Mac finds the card
// again as a new medium (plan, events table: "Another USB interface took
// over"; fact 17).
TEST(reader_stops_the_transport_when_another_interface_took_over) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    w->usb = UsbOther;
    w->switch_fails = true;
    w->log_checks = true;
    world_tick(w, 1000);
    // The switch back fails at first.
    CHECK_TEXT(world_log(w), "usb-check usb-unlock usb-switch ");
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_EQ(recorder_reply(&w->rec).size, 0);
    CHECK_TEXT(screen_text(&w->reader),
               "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card there. "
               "Hold OK to give it to the Flipper now.");
    // After the next check it works.
    w->switch_fails = false;
    world_tick(w, 1000);
    CHECK_TEXT(world_log(w), "usb-check usb-unlock usb-switch usb-lock ");
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
}

// A card with a FAT32 volume, for the name step: the image card of
// fat_image.h behind the card calls.
static Card image;

static BotCard image_call(void* context, BotActionKind kind, uint32_t lba, uint32_t count, uint8_t* data) {
    Card* c = context;
    for(uint32_t i = 0; i < count; i++) {
        if(kind == BotActionWrite) {
            card_write(c, lba + i, data + i * IMAGE_BLOCK_SIZE);
        } else {
            card_read(c, lba + i, data + i * IMAGE_BLOCK_SIZE);
        }
    }
    return BotCardOk;
}

// The name step goes through the reader's card calls: before USB switches,
// the lend names the volume Flipper_SD in its root directory, and the Mac
// then reads the label from the card (plan, step 3; D8).
TEST(reader_names_the_volume_before_the_mac_sees_it) {
    World* w = &world;
    world_init(w, 1536);
    card_init(&image, 1000000);
    Volume volume = image_volume(0, 1000000, 8);
    image_fat32(&image, &volume);
    w->blocks = image.blocks;
    w->rec.card_call = image_call;
    w->rec.card_context = &image;
    world_start(w, "lend");
    uint32_t root = image_entry_block(&volume, 0);
    char want[256];
    snprintf(want, sizeof want, "write:%u+1 read:%u+1 usb-save ", (unsigned)root, (unsigned)root);
    CHECK(strstr(world_log(w), want) != NULL);
    CHECK_BYTES(image_entry(&image, &volume, 0), (const uint8_t*)FAT32_NAME, FAT32_LABEL_SIZE);
    CHECK_TEXT(screen_text(&w->reader), "The SD card is on the Mac. Eject it in Finder when you're done.");
    RecorderReply label = world_transfer(w, 0x28, root, 1, NULL);
    if(passed(label)) CHECK_BYTES(label.data, (const uint8_t*)FAT32_NAME, FAT32_LABEL_SIZE);
}

// Each answer counts only as the answer to what the reader asked: at the
// start it asks for the card check, and every other answer goes nowhere; the
// check's answer then counts once. With nothing asked, as on the start
// screen, no answer counts (lend.h; the glue reports each result once).
TEST(reader_takes_only_the_answer_it_asked_for) {
    static Reader reader;
    static const ReaderEvent strays[] = {
        {.kind = ReaderEventCard, .card = BotCardRemoved},
        {.kind = ReaderEventChecked, .present = true},
        {.kind = ReaderEventFilesMade},
        {.kind = ReaderEventUnmount, .unmount = LendUnmountDone, .blocks = 2048},
        {.kind = ReaderEventMount, .ok = true},
        {.kind = ReaderEventSwitch, .ok = true},
        {.kind = ReaderEventUsbCheck, .usb = LendUsbOurs},
    };
    static const char* const names_of[] = {"card", "checked", "files made", "unmount", "mount", "switch", "usb check"};
    clock_now = 1000;
    for(size_t i = 0; i < sizeof strays / sizeof strays[0]; i++) {
        test_row(names_of[i]);
        ReaderActions actions = reader_start(&reader, "lend", buffer, NULL, 0, clock_now);
        CHECK_TEXT(names(&actions), "check-card draw");
        // Asked for the check, this is no answer, unless it is the check's.
        actions = feed(&reader, strays[i]);
        bool check = strays[i].kind == ReaderEventChecked;
        CHECK_TEXT(names(&actions), check ? "make-files" : "");
        // Asked for the files, the check's answer is none.
        actions = feed(&reader, (ReaderEvent){.kind = ReaderEventChecked, .present = true});
        CHECK_TEXT(names(&actions), check ? "" : "make-files");
        // Nothing asked on the start screen.
        reader_start(&reader, NULL, buffer, NULL, 0, clock_now);
        static char start[512];
        snprintf(start, sizeof start, "%s", screen_text(&reader));
        actions = feed(&reader, strays[i]);
        CHECK_TEXT(names(&actions), "");
        CHECK_TEXT(screen_text(&reader), start);
    }
    // A check that finds another interface, but wasn't asked for, doesn't stop
    // the transport in the middle of a read.
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    world_event(w, (ReaderEvent){.kind = ReaderEventUsbCheck, .usb = LendUsbOther});
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    passed(recorder_reply(&w->rec));
    CHECK_TEXT(world_log(w), "read:16+8 ");
}

// A signal that the glue couldn't post is an internal error: the transport
// halts both bulk endpoints until the Mac's reset recovery, a Bulk-Only Mass
// Storage Reset and CLEAR_FEATURE (ENDPOINT_HALT) of each, which the glue
// passes on as reader_setup says. The command layer reports the medium gone;
// the card never left, so the reader offers it again at once, as a new
// medium that macOS checks, and the lend goes on (BOT 5.3.4 and 6.6.2; plan,
// the transport's choices; fact 17).
TEST(reader_recovers_from_a_lost_signal_through_the_macs_reset_recovery) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x01, 0), OUT, 0, NULL));
    world_event(w, (ReaderEvent){.kind = ReaderEventLost});
    CHECK(w->rec.stalled_in);
    CHECK(w->rec.stalled_out);
    CHECK_TEXT(screen_text(&w->reader),
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.");
    recorder_event(&w->rec, (BotEvent){.kind = BotEventReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltIn});
    CHECK(!w->rec.stalled_in);
    CHECK(w->rec.stalled_out);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltOut});
    CHECK(!w->rec.stalled_out);
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    // The Mac still holds the card, as the lend knows: Back warns.
    world_click(w, LendButtonBack);
    CHECK_TEXT(screen_text(&w->reader),
               "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what "
               "it is writing.");
    CHECK_TEXT(world_log(w), "");
}

// An eject whose CSW a bus reset cut: the lend heard of the eject, but never
// that its CSW went out, not even when the next command's CSW does. Its own
// timer then gives the card back (plan, events table: "Eject from the Mac";
// lend.h, LEND_CSW_MS).
TEST(reader_gives_the_card_back_on_the_lends_timer_when_the_ejects_csw_is_cut) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_in = true;
    world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL);
    CHECK(!recorder_reply(&w->rec).csw);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    w->rec.hold_in = false;
    RecorderReply next = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK(next.csw);
    CHECK_TEXT(world_log(w), "");
    world_tick(w, LEND_CSW_MS - 100);
    CHECK_TEXT(world_log(w), "");
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 mount exit ");
}

// An event of no known kind changes nothing, as in the transport (bot_test).
TEST(reader_takes_an_event_of_no_known_kind_as_nothing) {
    static Reader reader;
    clock_now = 1000;
    ReaderActions actions = reader_start(&reader, "lend", buffer, NULL, 0, clock_now);
    CHECK_TEXT(names(&actions), "check-card draw");
    clock_now += READER_DRAW_MS;
    actions = feed(&reader, (ReaderEvent){.kind = (ReaderEventKind)99});
    CHECK_TEXT(names(&actions), "");
    actions = feed(&reader, (ReaderEvent){.kind = ReaderEventChecked, .present = true});
    CHECK_TEXT(names(&actions), "make-files");
}

// The glue's text buffer of READER_TEXT_SIZE bytes holds every screen whole:
// each text with each note and the largest error count, and a full page of
// the SCSI log, each line as long as a line gets (plan, buffers: the screen
// text).
TEST(reader_text_fits_the_glues_buffer) {
    size_t longest = 0;
    for(int text = 0; text < TextCount; text++) {
        for(int note = 0; note < TextCount; note++) {
            TextsScreen screen = {(TextId)text, (TextId)note, UINT32_MAX};
            size_t length = texts_screen(NULL, 0, &screen);
            if(length > longest) longest = length;
        }
    }
    CHECK(longest < READER_TEXT_SIZE);
    // A log page: SCSI_LOG_LINE_SIZE - 1 characters a line, the longest
    // (scsi.h), and the line breaks between.
    size_t page = READER_LOG_LINES * SCSI_LOG_LINE_SIZE - 1;
    CHECK(page < READER_TEXT_SIZE);
    // And through the reader: a log of the longest lines, failed commands
    // with sense data and a block number of eight digits.
    World* w = &world;
    world_init(w, 1536);
    w->log_size = 8;
    world_lent(w, "lend");
    for(int i = 0; i < 5; i++) {
        // Out of range, with a short Data-In: padded, then failed.
        RecorderReply out = world_command(w, CDB(0x28, 0, 0xff, 0xff, 0xff, 0xf0, 0, 0xff, 0xff, 0), IN, 512, NULL);
        CHECK_EQ(out.status, BotStatusFailed);
    }
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    world_tick(w, READER_DRAW_MS);
    char text[READER_TEXT_SIZE];
    size_t length = reader_text(&w->reader, text, sizeof text);
    CHECK(length < READER_TEXT_SIZE);
    CHECK_TEXT(text, "0000 00000000 0000 ok\n2500 00000000 0000 ok\n2800 FFFFFFF0 FFFF 5/21/00\n"
                     "2800 FFFFFFF0 FFFF 5/21/00\n2800 FFFFFFF0 FFFF 5/21/00\n2800 FFFFFFF0 FFFF 5/21/00");
}

// Back, short and held, while the Mac holds the card: a short press only
// warns, and USB stays the Mac's; held for 2 s it gives the card back
// anyway. This card has no FAT32 volume, so no clean-shutdown bit says the
// Mac finished: the screen asks for another lend, and Back then exits (plan,
// events table: Back; D4).
TEST(reader_takes_the_card_back_on_back_held_but_not_on_a_short_press) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    passed(world_transfer(w, 0x28, 0, 8, NULL));
    world_log(w);
    world_click(w, LendButtonBack);
    world_tick(w, 3000);
    CHECK_TEXT(world_log(w), "");
    CHECK_EQ(w->usb, UsbOurs);
    passed(world_transfer(w, 0x28, 8, 8, NULL));
    world_hold_back(w, 1900);
    CHECK_TEXT(world_log(w), "read:8+8 ");
    CHECK_EQ(w->usb, UsbOurs);
    world_hold_back(w, 2000);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 mount ");
    CHECK_EQ(w->usb, UsbSerial);
    CHECK(w->mounted);
    CHECK_TEXT(screen_text(&w->reader),
               "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks it.");
    CHECK(!w->exited);
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
    CHECK(w->exited);
}

// The card call of a command that a reset cut is never made, also when it
// waits for the call of a command that an earlier reset cut: a Bulk-Only
// reset, a bus reset, a new configuration and an internal error each end the
// command, and the next one may use the block buffer by the time the first
// call's result comes (plan, command ids: "No further card call is made for a
// command that a reset ended"; the test strategy: a card result held back
// while other events come first).
TEST(reader_makes_no_card_call_for_a_command_that_a_reset_cut) {
    static const struct {
        const char* row;
        BotEventKind cut;
    } rows[] = {
        {"a Bulk-Only Mass Storage Reset", BotEventReset},
        {"a bus reset", BotEventBusReset},
        {"a new configuration", BotEventConfigured},
        {"an internal error", BotEventInternalError},
    };
    static uint8_t data[512];
    memset(data, 0xaa, sizeof data);
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].row);
        World* w = &world;
        world_init(w, 1536);
        world_lent(w, "lend");
        w->rec.hold_card = true;
        world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL);
        recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
        recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
        // The next command's write waits for the held read; then the row's
        // event cuts that command too.
        CHECK(!world_command(w, CDB(0x2a, 0, 0, 0, 0, 100, 0, 0, 1, 0), OUT, 512, data).csw);
        CHECK_TEXT(world_log(w), "read:16+1 ");
        recorder_event(&w->rec, (BotEvent){.kind = rows[i].cut});
        w->rec.hold_card = false;
        recorder_release_card(&w->rec);
        world_settle(w);
        CHECK_TEXT(world_log(w), "");
        CHECK_EQ(card.writes, 0);
        CHECK(!recorder_reply(&w->rec).csw);
    }
}

// A card result that comes after the Mac's resets leaves the card as the Mac
// wrote it: the write of a command that a reset cut never puts the next
// command's bytes on the card, and the read of one never overwrites a later
// write's data in the block buffer, which would then reach the card with a
// good CSW (plan, durability and command ids; the test strategy: the memory
// card compared with a model of what it must hold).
TEST(reader_keeps_the_card_as_the_mac_wrote_it_while_a_card_result_is_held) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    card.expect = NULL; // no write yet
    // A read whose result is held; after a bus reset, a write of block 100
    // waits for it, and the Mac's reset recovery cuts that write too. An
    // INQUIRY then puts its reply in the block buffer.
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    static uint8_t lost[512];
    memset(lost, 0xaa, sizeof lost);
    world_command(w, CDB(0x2a, 0, 0, 0, 0, 100, 0, 0, 1, 0), OUT, 512, lost);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventReset});
    passed(world_command(w, CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL));
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_EQ(card.writes, 0);
    CHECK_EQ(card.data[100 * 512], mem_card_byte(100, 0));
    // Again with a read of block 200 that waits and is cut, and then a write
    // of blocks 300 and 301, half of whose data is in when the held result
    // comes.
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    world_command(w, CDB(0x28, 0, 0, 0, 0, 200, 0, 0, 1, 0), IN, 512, NULL);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    static uint8_t data[1024];
    memset(data, 0x5c, sizeof data);
    card.expect = data;
    card.expect_lba = 300;
    card.expect_count = 2;
    recorder_command(&w->rec, ++w->tag, CDB(0x2a, 0, 0, 0, 0x01, 0x2c, 0, 0, 2, 0), OUT, sizeof data, NULL);
    recorder_host_out(&w->rec, data, 512);
    world_settle(w);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    recorder_host_out(&w->rec, data + 512, 512);
    world_settle(w);
    passed(recorder_reply(&w->rec));
    CHECK_TEXT(world_log(w), "read:16+1 read:16+1 write:300+2 ");
    CHECK_EQ(card.writes, 1);
    CHECK_EQ(card.wrong, 0);
    CHECK_BYTES(card.data + 300 * 512, data, sizeof data);
}

// The lend's card call that waits for the transport's is meant for the card
// that is in. If that card leaves first, the call is never made: the card may
// be back, and mounted by the Flipper, by the time the transport's call ends.
// The lend takes the call as stale, as lend.h says (plan, events table: "Card
// leaves the Flipper": stop all card access at once; Unchecked card: the bit
// is read before the mount, "so only the app touches the card").
TEST(reader_never_makes_the_lends_card_call_for_a_card_that_left) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_hold_back(w, 2000);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    world_remove(w);
    world_tick(w, 1500);
    world_insert(w);
    world_tick(w, 300);
    unsigned reads = card.reads;
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "");
    CHECK_EQ(card.reads, reads);
    // The card is mounted without its bit once it has settled (D9, rule 3).
    CHECK_TEXT(screen_text(&w->reader), "Giving the card back to the Flipper...");
    world_tick(w, LEND_SETTLE_MS - 200);
    CHECK_TEXT(world_log(w), "mount ");
    CHECK(w->mounted);
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
}

// D9, rule 6, and the run of seed 2214 of the reviewer's random driver, step
// by step: the lend's storage call that waits for the transport's card call is
// never made once the card's presence changed. Here a returned card's unmount
// waits for the Mac's read; the card leaves and comes back, and the storage
// service, which saw it gone, mounts it again. Made once the read ended, the
// unmount would take that card from the service while the lend, which heard
// of the card first, dropped its answer as stale. Instead the lend asks again
// once the card has settled, and offers it as a new medium (fact 17).
TEST(reader_never_makes_the_lends_storage_call_once_the_card_left) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_remove(w);
    world_tick(w, 1000); // the service sees the card gone
    world_insert(w);
    // The next poll sees the card back. The service mounts it, and once the
    // card has settled, 1.5 s after that poll, its unmount waits for the read.
    world_tick(w, 100 + LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "");
    CHECK(w->mounted);
    world_remove(w);
    world_tick(w, 1000);
    world_insert(w);
    world_tick(w, 1000); // the service mounts it again
    CHECK(w->mounted);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "");
    CHECK(w->mounted);
    CHECK_TEXT(screen_text(&w->reader), "Handing the card to the Mac...");
    world_tick(w, 100 + LEND_SETTLE_MS - 1000 - 100);
    CHECK_TEXT(world_log(w), "");
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "unmount ");
    CHECK(!w->mounted && w->reader.offered);
    RecorderReply ready = world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    CHECK_EQ(ready.status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
}

// D9, rules 4 and 6: the mount of a card that came back, which waits for the
// transport's card call, is never made once the card left. The card comes
// back, and the storage service, which saw it gone, mounts it at its next
// check. Made once the read ended, the app's mount could come first, and the
// service's would then power-cycle a mounted card. Instead the lend mounts
// once the card has settled, and the mount action, which asks the status
// first, finds the card mounted: there is no second mount.
TEST(reader_never_makes_the_lends_mount_once_the_card_left) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_remove(w);
    world_tick(w, 1000);
    world_insert(w);
    world_tick(w, 100); // the poll sees it back
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    world_tick(w, LEND_SETTLE_MS); // settled: its mount waits for the read
    CHECK_TEXT(world_log(w), "");
    world_remove(w);
    world_tick(w, 1000); // the service sees it gone
    world_insert(w);
    world_tick(w, 100);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "");
    CHECK(!w->mounted);
    CHECK_TEXT(screen_text(&w->reader), "Giving the card back to the Flipper...");
    world_tick(w, LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "mount ");
    CHECK(w->mounted);
    CHECK_EQ(w->mounts, 0);
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
}

// D9, rule 6: the exit is no storage call. It waits for the transport's card
// call, as the block buffer is the transport's until that call ends, and it is
// made then, even though the card came back meanwhile. The exit was asked
// once the card had been out 1.5 s (rule 5): the storage service saw it gone,
// so it mounts the card that came back.
TEST(reader_exits_after_the_transports_card_call_though_the_card_came_back) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_remove(w);
    world_tick(w, 100 + LEND_SETTLE_MS); // the service sees the card gone
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_click(w, LendButtonBack);
    world_insert(w);
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "");
    CHECK(!w->exited);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "exit ");
    CHECK(w->exited);
    world_tick(w, 1000);
    CHECK(w->mounted);
}

// D9, rule 1: a card that came back while lent, and leaves again just as it
// settles, gets no unmount: the poll that sees it go comes before the tick of
// that moment, and a card that left is no longer one that came back. Back in
// again, it settles afresh before its unmount.
TEST(reader_asks_no_unmount_for_a_card_that_leaves_as_it_settles) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_remove(w);
    world_tick(w, 2000);
    world_insert(w);
    world_tick(w, 100); // the poll that sees it back: it settles from now
    world_tick(w, LEND_SETTLE_MS - 100);
    CHECK_TEXT(world_log(w), "");
    world_remove(w);
    world_tick(w, 100); // the poll that sees it go, then the tick
    CHECK_TEXT(world_log(w), "");
    CHECK_TEXT(screen_text(&w->reader), "Card removed. Put it back.");
    world_insert(w);
    world_tick(w, 100 + LEND_SETTLE_MS - 100);
    CHECK_TEXT(world_log(w), "");
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "unmount ");
    CHECK_TEXT(screen_text(&w->reader),
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.");
}

// D9, rule 6: right before each storage call, as before each card call, the
// glue checks the card-detect pin. With no card it makes none, and the check
// counts as a poll that found no card. A card out and back between two polls,
// while the bit's read waits: the mount that the read's answer asks for isn't
// made, the lend hears that the card left, and it mounts the card once it is
// back and has settled, as no one else would: the storage service saw nothing.
TEST(reader_makes_no_storage_call_with_the_card_out) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 ");
    world_remove(w); // no poll sees it go
    uint32_t quiet_at = w->quiet_at;
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "mount "); // asked, and not made
    CHECK(w->mounts == 0 && w->quiet_at == quiet_at);
    world_insert(w); // back before the next poll
    world_tick(w, 100);
    CHECK_TEXT(screen_text(&w->reader), "Giving the card back to the Flipper...");
    world_tick(w, LEND_SETTLE_MS - 100);
    CHECK_TEXT(world_log(w), "");
    world_tick(w, 100);
    CHECK_TEXT(world_log(w), "mount ");
    CHECK(w->mounted && !w->missing_seen);
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
}

// F1 of the second review: a pull so short that no check of the storage
// service saw it, during the Mac's read. Back ends the lend, and Back again,
// with the card out and the app's unmount in force, doesn't exit yet: the card
// comes back while the read is still under way, and the lend mounts it once it
// has settled, after the read, as no one else would (D9, rules 3, 5 and 6).
TEST(reader_mounts_a_card_that_comes_back_while_the_exit_waits) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_tick(w, 2000);
    while(w->now != w->quiet_at) world_tick(w, 100); // the service's check just ran
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    world_remove(w);
    world_tick(w, 100);
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore ");
    world_click(w, LendButtonBack);
    world_insert(w); // 200 ms after it left
    world_tick(w, 100);
    CHECK(!w->exited && !w->missing_seen);
    CHECK_TEXT(screen_text(&w->reader), "Giving the card back to the Flipper...");
    world_tick(w, LEND_SETTLE_MS); // settled: its mount waits for the read
    CHECK_TEXT(world_log(w), "");
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    CHECK_TEXT(world_log(w), "mount ");
    CHECK(w->mounted);
    CHECK_TEXT(screen_text(&w->reader), "Check the card on a Mac before you trust it.");
    world_click(w, LendButtonBack);
    CHECK_TEXT(world_log(w), "exit ");
}

// After the Mac's eject the medium stays gone until the lend ends, whatever
// the transport meets: an internal error, after which the card is otherwise
// offered again at once, here brings the Mac's reset recovery no unit
// attention, no good TEST UNIT READY and no read of the card. The eject's
// CSW never went out, so the lend's timer gives the card back (plan, events
// table: "Eject from the Mac": medium gone; lend.h, LEND_CSW_MS).
TEST(reader_keeps_the_medium_gone_after_an_eject_whatever_the_transport_meets) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    passed(world_command(w, CDB(0x1e, 0, 0, 0, 0x00, 0), OUT, 0, NULL));
    w->rec.hold_in = true;
    world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL);
    CHECK(!recorder_reply(&w->rec).csw);
    world_event(w, (ReaderEvent){.kind = ReaderEventLost});
    w->rec.hold_in = false;
    recorder_event(&w->rec, (BotEvent){.kind = BotEventReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltIn});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltOut});
    unsigned reads = card.reads;
    for(int i = 0; i < 2; i++) {
        CHECK_EQ(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
        sense(w, 0x02, 0x3a, 0x00);
    }
    CHECK_EQ(world_command(w, CDB(0x28, 0, 0, 0, 0, 7, 0, 0, 1, 0), IN, 512, NULL).status, BotStatusFailed);
    CHECK_EQ(card.reads, reads);
    CHECK_TEXT(world_log(w), "");
    world_tick(w, LEND_CSW_MS);
    CHECK_TEXT(world_log(w), "usb-unlock usb-restore read:0+1 mount exit ");
}

// The glue reports its interface's deinit, when another USB mode takes over
// or the HAL re-inits ours, as a bus reset (reader.h). From then on the
// transport arms nothing on the bulk endpoints, which may be another
// interface's now: no packet for a card result that comes late, and no stall
// for a signal that the glue lost. Once the lend's check finds the other
// interface, USB switches back, and the Mac, which configures our device
// again, finds the card as a new medium (firmware notes A6: our deinit and
// init can run at any time; plan, events table: "Another USB interface took
// over").
TEST(reader_arms_nothing_once_its_interface_went_until_the_mac_configures_it) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    CHECK_TEXT(world_log(w), "read:16+8 ");
    w->usb = UsbOther;
    unsigned actions = w->rec.actions;
    world_event(w, (ReaderEvent){.kind = ReaderEventBusReset});
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    world_event(w, (ReaderEvent){.kind = ReaderEventLost});
    CHECK_EQ(w->rec.actions, actions);
    w->log_checks = true;
    world_tick(w, 1000);
    CHECK_TEXT(world_log(w), "usb-check usb-unlock usb-switch usb-lock ");
    CHECK_EQ(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
}

// A read-only lend stays read-only when an internal error offers the card
// again: MODE SENSE still shows write-protect, the Mac's WRITE (10) still
// ends DATA PROTECT, and the card sees no write (plan, the transport's
// choices: an internal error reports the medium gone; SCSI table: read-only
// mode).
TEST(reader_keeps_a_read_only_lend_read_only_after_a_lost_signal) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend-ro");
    world_event(w, (ReaderEvent){.kind = ReaderEventLost});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltIn});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltOut});
    CHECK_EQ(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    RecorderReply mode = world_command(w, CDB(0x1a, 0, 0x3f, 0, 0xc0, 0), IN, 0xc0, NULL);
    if(CHECK_EQ(mode.status, BotStatusPassed)) CHECK_EQ(mode.data[2], 0x80);
    static uint8_t data[512];
    memset(data, 0xa5, sizeof data);
    CHECK_EQ(world_command(w, CDB(0x2a, 0, 0, 0, 0, 16, 0, 0, 1, 0), OUT, 512, data).status, BotStatusFailed);
    sense(w, 0x07, 0x27, 0x00);
    CHECK_EQ(card.writes, 0);
}

// The lend's card calls move the FAT32 module's whole count: the name step
// reads the root directory's first cluster, 8 blocks here, in one call, and
// writes back the one block it changed. With entries 0 to 20 in use, the
// label goes into entry 21, in the cluster's second block, and every entry
// before it stays (D8: a free slot of the root directory's first cluster;
// plan, buffers: multi-block reads and writes).
TEST(reader_moves_the_lends_whole_cluster_in_one_card_call) {
    World* w = &world;
    world_init(w, 1536);
    card_init(&image, 1000000);
    Volume volume = image_volume(0, 1000000, 8);
    image_fat32(&image, &volume);
    char name[11];
    for(uint32_t i = 0; i < 21; i++) {
        memcpy(name, "FILE    TXT", 11);
        name[4] = (char)('A' + i);
        entry_short(image_entry(&image, &volume, i), name, 0x20);
    }
    w->blocks = image.blocks;
    w->rec.card_call = image_call;
    w->rec.card_context = &image;
    world_start(w, "lend");
    uint32_t root = image_entry_block(&volume, 0);
    char want[256];
    snprintf(want, sizeof want, "read:%u+8 write:%u+1 read:%u+1 usb-save ", (unsigned)root, (unsigned)root + 1,
             (unsigned)root + 1);
    CHECK(strstr(world_log(w), want) != NULL);
    for(uint32_t i = 0; i < 21; i++) CHECK_EQ(image_entry(&image, &volume, i)[4], 'A' + i);
    CHECK_BYTES(image_entry(&image, &volume, 21), (const uint8_t*)FAT32_NAME, FAT32_LABEL_SIZE);
}

// A cable pulled while the next command's card call waits for the call of a
// command that a reset cut: the withdrawal ends that command as if the card
// were gone, but the card never left. The lend shows the unplugged text, and
// once the cable is back the Mac gets the card again, as a new medium (plan,
// events table: "USB power gone"; fact 17).
TEST(reader_takes_an_unplug_during_a_waiting_card_call_for_no_card_removal) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 1, 0), IN, 512, NULL);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    world_command(w, CDB(0x28, 0, 0, 0, 0, 32, 0, 0, 1, 0), IN, 512, NULL);
    world_plug(w, false);
    world_tick(w, 300);
    CHECK_TEXT(screen_text(&w->reader),
               "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card there. "
               "Hold OK to give it to the Flipper now.");
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_plug(w, true);
    world_tick(w, 300);
    CHECK_EQ(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL).status, BotStatusFailed);
    sense(w, 0x06, 0x28, 0x00);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    CHECK_TEXT(world_log(w), "read:16+1 ");
}

// USB's events reach the transport only while USB runs our device, from the
// switch until the card goes back: before the switch, and after the restore
// while the screen asks for the Mac's check, none arms or stalls anything
// (brief, part 1; plan, the glue).
TEST(reader_gives_the_transport_no_usb_event_outside_the_lend) {
    static const ReaderEventKind kinds[] = {
        ReaderEventConfigured,
        ReaderEventReset,
        ReaderEventClearHaltIn,
        ReaderEventClearHaltOut,
        ReaderEventReceived,
        ReaderEventSent,
        ReaderEventLost,
        ReaderEventBusReset,
    };
    World* w = &world;
    world_init(w, 1536);
    w->hold = true;
    world_start(w, "lend");
    test_row("before the switch");
    unsigned actions = w->rec.actions;
    for(size_t i = 0; i < sizeof kinds / sizeof kinds[0]; i++) world_event(w, (ReaderEvent){.kind = kinds[i]});
    CHECK_EQ(w->rec.actions, actions);
    w->hold = false;
    world_deliver(w);
    world_settle(w);
    passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(world_transfer(w, 0x28, 0, 8, NULL));
    world_hold_back(w, 2000);
    CHECK_EQ(w->usb, UsbSerial);
    CHECK_TEXT(screen_text(&w->reader),
               "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks it.");
    test_row("after the restore");
    actions = w->rec.actions;
    for(size_t i = 0; i < sizeof kinds / sizeof kinds[0]; i++) world_event(w, (ReaderEvent){.kind = kinds[i]});
    CHECK_EQ(w->rec.actions, actions);
}

// Each page of the log that Up and Down turn to is drawn, at most twice a
// second, and Down goes no further than the last page that holds a command:
// with 6 commands, one page exactly, it stays on the first (plan, the glue:
// the log on the screen, Up and Down page through it).
TEST(reader_draws_each_page_of_the_log_it_turns_to) {
    World* w = &world;
    world_init(w, 1536);
    w->log_size = 8;
    world_lent(w, "lend");
    for(int i = 0; i < 3; i++) passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    world_tick(w, 1000);
    static const char* const six =
        "0000 00000000 0000 ok\n2500 00000000 0000 ok\n0000 00000000 0000 ok\n"
        "0000 00000000 0000 ok\n0000 00000000 0000 ok\n1B00 00000000 0002 ok";
    CHECK_TEXT(w->screen, six);
    world_click(w, LendButtonDown);
    world_tick(w, 1000);
    CHECK_TEXT(screen_text(&w->reader), six);
    CHECK_TEXT(w->screen, six);

    world_init(w, 1536);
    w->log_size = 8;
    world_lent(w, "lend");
    for(int i = 0; i < 5; i++) passed(world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL));
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    world_tick(w, 1000);
    static const char* const first =
        "0000 00000000 0000 ok\n2500 00000000 0000 ok\n0000 00000000 0000 ok\n"
        "0000 00000000 0000 ok\n0000 00000000 0000 ok\n0000 00000000 0000 ok";
    static const char* const second = "0000 00000000 0000 ok\n1B00 00000000 0002 ok";
    CHECK_TEXT(w->screen, first);
    world_click(w, LendButtonDown);
    world_tick(w, READER_DRAW_MS);
    CHECK_TEXT(w->screen, second);
    world_click(w, LendButtonUp);
    world_tick(w, READER_DRAW_MS);
    CHECK_TEXT(w->screen, first);
}

// A card that leaves during the Mac's read is no card error: the Mac gets
// NOT READY, MEDIUM NOT PRESENT, and once the card is back and offered again
// the lent screen counts no error (plan, events table: "Card read or write
// error": MEDIUM ERROR to the Mac, counted on the screen).
TEST(reader_counts_no_card_error_for_a_card_that_left) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    world_remove(w);
    CHECK_EQ(world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL).status, BotStatusFailed);
    sense(w, 0x02, 0x3a, 0x00);
    world_tick(w, 1000);
    world_insert(w);
    world_tick(w, 100 + LEND_SETTLE_MS);
    CHECK_TEXT(world_log(w), "read:16+8 unmount ");
    CHECK_TEXT(w->screen,
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.");
}

// A card error that a reset beat is not counted either: the transport drops
// the result of a command that the reset cut, so the Mac never got MEDIUM
// ERROR for it. The next command's read, whose card call waited for that
// result, fails too, and that error the Mac gets, and the screen counts
// (plan, events table: "Card read or write error": MEDIUM ERROR to the Mac,
// counted on the screen; command ids).
TEST(reader_counts_no_card_error_that_the_mac_never_got) {
    World* w = &world;
    world_init(w, 1536);
    world_lent(w, "lend");
    card.fail_read[20] = true;
    card.fail_read[26] = true;
    w->rec.hold_card = true;
    world_command(w, CDB(0x28, 0, 0, 0, 0, 16, 0, 0, 8, 0), IN, 8 * 512, NULL);
    recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
    recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
    recorder_command(&w->rec, ++w->tag, CDB(0x28, 0, 0, 0, 0, 24, 0, 0, 8, 0), IN, 8 * 512, NULL);
    world_settle(w);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    world_settle(w);
    RecorderReply read = recorder_reply(&w->rec);
    CHECK_EQ(read.status, BotStatusFailed);
    RecorderReply reply = world_command(w, CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    if(passed(reply)) {
        CHECK_EQ(reply.data[2], 0x03);
        CHECK_EQ(reply.data[12], 0x11);
        CHECK_EQ(reply.data[6], 24);
    }
    CHECK_TEXT(world_log(w), "read:16+8 read:24+8 ");
    world_tick(w, 1000);
    CHECK_TEXT(w->screen,
               "The SD card is on the Mac. Eject it in Finder when you're done.\nName unchanged: no FAT32 "
               "volume found.\nCard errors: 1");
}

// Each page of the SCSI log fits the screen, as the lend's texts do
// (lend_test): a row per command, never wrapped, so at most TEXTS_LINES rows
// of at most TEXTS_LINE_CHARS printable characters, also with the longest
// rows, failed commands with sense data and a block number of eight digits
// (plan U4: every text fits the screen's limits; texts.h).
TEST(reader_fits_each_page_of_the_log_on_the_screen) {
    CHECK(READER_LOG_LINES <= TEXTS_LINES);
    CHECK(SCSI_LOG_LINE_SIZE - 1 <= TEXTS_LINE_CHARS);
    World* w = &world;
    world_init(w, 1536);
    w->log_size = 8;
    world_lent(w, "lend");
    for(int i = 0; i < 5; i++) {
        RecorderReply out = world_command(w, CDB(0x28, 0, 0xff, 0xff, 0xff, 0xf0, 0, 0xff, 0xff, 0), IN, 512, NULL);
        CHECK_EQ(out.status, BotStatusFailed);
    }
    passed(world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL));
    for(int page = 0; page < 2; page++) {
        char text[READER_TEXT_SIZE];
        reader_text(&w->reader, text, sizeof text);
        size_t rows = 1, row = 0, widest = 0;
        bool printable = true;
        for(const char* at = text; *at; at++) {
            if(*at == '\n') {
                rows++;
                row = 0;
                continue;
            }
            if(*at < 0x20 || *at > 0x7e) printable = false;
            if(++row > widest) widest = row;
        }
        if(!CHECK(rows <= TEXTS_LINES && widest <= TEXTS_LINE_CHARS && printable)) {
            printf("  page %d: %zu rows, the widest of %zu characters:\n%s\n", page, rows, widest, text);
        }
        world_click(w, LendButtonDown);
    }
}

// The property test (D9, rule 7): random lends, one from each seed, through the
// world above, which checks every rule wherever a lend may break it (Rule).
// The steps are those of the review's random driver: the Mac's commands and
// resets, the card out and in, the cable, the buttons, time, held card calls,
// packets and answers, another interface, refused unmounts, failed switches,
// suspends. The card's changes also come on the start screen, while the
// hand-over's answers wait, and faster than one poll, and the storage
// service's check comes before or after the glue's poll of the same moment
// (the second review's F6). Then every fault ends, the card goes back in, and
// Back and OK are held in turn until the app exits. make check runs
// PROPERTY_SEEDS lends; make property SEEDS=n runs n, and prints how often
// each rule broke.
#ifndef PROPERTY_SEEDS
#define PROPERTY_SEEDS 200
#endif
#define PROPERTY_STEPS 90
#define PROPERTY_BLOCKS 1536

// A lend of the property test: its random numbers, whether it is read-only,
// and the Mac's writes, at most one a step, so that every block can be
// checked.
typedef struct {
    uint32_t random;
    bool read_only;
    size_t writes;
    struct {
        uint32_t lba, count;
    } write[PROPERTY_STEPS];
} PropertyLend;

// property_random gives a number below n. A linear congruential generator
// gives the same lend for a seed everywhere.
static uint32_t property_random(PropertyLend* lend, uint32_t n) {
    lend->random = lend->random * 1664525u + 1013904223u;
    return (lend->random >> 8) % n;
}

// property_byte is byte at of block lba as the Mac's write number write has
// it, counted from 1.
static uint8_t property_byte(size_t write, uint32_t lba, uint32_t at) {
    return (uint8_t)(write * 31u + lba * 7u + at * 3u + 1u);
}

// property_command has the Mac send one command: TEST UNIT READY, READ (10)
// or WRITE (10) of up to 16 blocks, PREVENT or ALLOW MEDIUM REMOVAL, now and
// then the eject, REQUEST SENSE or INQUIRY.
static void property_command(World* w, PropertyLend* lend) {
    static uint8_t data[16 * 512];
    uint32_t pick = property_random(lend, 10);
    uint32_t lba = property_random(lend, PROPERTY_BLOCKS), count = 1 + property_random(lend, 16);
    if(lba + count > PROPERTY_BLOCKS) count = PROPERTY_BLOCKS - lba;
    // The Mac's packets wait while the Flipper doesn't take them, as USB has
    // it, where the recorder's queue, once full, would drop them: its next CBW
    // would then be the data of a write that lost its own (the second
    // review's F6 steps found one). A queue that the transport emptied starts
    // afresh.
    uint32_t out = pick == 4 || pick == 5 ? count * 512 : 0;
    size_t packets = 1 + (out + DESCRIPTORS_PACKET_SIZE - 1) / DESCRIPTORS_PACKET_SIZE;
    const Recorder* rec = &w->rec;
    bool fresh = rec->out_taken == rec->out_queued;
    size_t bytes = fresh ? 0 : rec->out_size, queued = fresh ? 0 : rec->out_queued;
    if(bytes + BOT_CBW_SIZE + out > RECORDER_BYTES || queued + packets > RECORDER_PACKETS) return;
    bool sent = true;
    uint8_t cdb[10] = {0, 0, (uint8_t)(lba >> 24), (uint8_t)(lba >> 16), (uint8_t)(lba >> 8), (uint8_t)lba, 0, 0, (uint8_t)count, 0};
    // Once the Mac ejected the card, the medium is gone for good (F3).
    bool ejected = w->reader.lend.ejected && w->reader.lend.state == LendStateLent;
    if(pick < 2) {
        world_command(w, CDB(0x00, 0, 0, 0, 0, 0), OUT, 0, NULL);
    } else if(pick < 4) {
        cdb[0] = 0x28;
        RecorderReply read = world_command(w, cdb, sizeof cdb, IN, count * 512, NULL);
        CHECK(kept(RuleNoReadAfterEject, !ejected || !read.csw || read.status != BotStatusPassed));
    } else if(pick < 6) {
        cdb[0] = 0x2a;
        lend->write[lend->writes].lba = lba;
        lend->write[lend->writes].count = count;
        lend->writes++;
        for(uint32_t b = 0; b < count; b++) {
            for(uint32_t at = 0; at < 512; at++) data[b * 512 + at] = property_byte(lend->writes, lba + b, at);
        }
        world_command(w, cdb, sizeof cdb, OUT, count * 512, data);
    } else if(pick == 6) {
        world_command(w, CDB(0x1e, 0, 0, 0, (uint8_t)property_random(lend, 2), 0), OUT, 0, NULL);
    } else if(pick == 7) {
        sent = property_random(lend, 3) == 0;
        if(sent) world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL);
    } else if(pick == 8) {
        world_command(w, CDB(0x03, 0, 0, 0, 18, 0), IN, 18, NULL);
    } else {
        world_command(w, CDB(0x12, 0, 0, 0, 36, 0), IN, 36, NULL);
    }
    // The recorder took the whole command.
    if(sent) CHECK_EQ(rec->out_queued, queued + packets);
}

// property_intact says whether every block holds its own bytes, or those of a
// write of the Mac's for it (F1).
static bool property_intact(const PropertyLend* lend) {
    static uint8_t fresh[PROPERTY_BLOCKS * 512];
    static bool made;
    for(uint32_t lba = 0; lba < PROPERTY_BLOCKS && !made; lba++) {
        for(uint32_t at = 0; at < 512; at++) fresh[lba * 512 + at] = mem_card_byte(lba, at);
    }
    made = true;
    for(uint32_t lba = 0; lba < PROPERTY_BLOCKS; lba++) {
        const uint8_t* got = card.data + lba * 512;
        bool ok = memcmp(got, fresh + lba * 512, 512) == 0;
        for(size_t i = 0; i < lend->writes && !ok; i++) {
            if(lba < lend->write[i].lba || lba - lend->write[i].lba >= lend->write[i].count) continue;
            ok = true;
            for(uint32_t at = 0; at < 512 && ok; at++) ok = got[at] == property_byte(i + 1, lba, at);
        }
        if(!ok) return false;
    }
    return true;
}

// property_hold holds a button down for ms milliseconds, then lets it go.
static void property_hold(World* w, LendButton button, uint32_t ms) {
    world_press(w, button);
    world_tick(w, ms);
    world_event(w, (ReaderEvent){.kind = ReaderEventRelease, .button = button});
}

// property_card takes the card out or puts it in. The glue polls every 100
// ms: the poll that sees the change may come at once, right after a check of
// the storage service, or at the next tick, or only after the next step,
// which may change the card again, faster than one poll.
static void property_card(World* w, PropertyLend* lend) {
    if(w->card_in) {
        world_remove(w);
    } else {
        world_insert(w);
    }
    uint32_t poll = property_random(lend, 4);
    if(poll == 0) {
        world_event(w, (ReaderEvent){.kind = ReaderEventPresence, .present = w->card_in});
    } else if(poll < 3) {
        world_tick(w, 100);
    }
}

// property_step takes one random step of a lend.
static void property_step(World* w, PropertyLend* lend) {
    uint32_t r = property_random(lend, 100);
    bool mac = w->usb == UsbOurs && w->plugged;
    if(r < 30) {
        if(mac) property_command(w, lend);
    } else if(r < 34) {
        if(mac) {
            recorder_event(&w->rec, (BotEvent){.kind = BotEventBusReset});
            recorder_event(&w->rec, (BotEvent){.kind = BotEventConfigured});
        }
    } else if(r < 37) {
        // The Mac's reset recovery.
        if(mac) {
            recorder_event(&w->rec, (BotEvent){.kind = BotEventReset});
            recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltIn});
            recorder_event(&w->rec, (BotEvent){.kind = BotEventClearHaltOut});
        }
    } else if(r < 38) {
        if(w->usb == UsbOurs) world_event(w, (ReaderEvent){.kind = ReaderEventLost});
    } else if(r < 41) {
        property_card(w, lend);
    } else if(r < 44) {
        world_plug(w, !w->plugged);
        w->rec.hold_in = w->rec.hold_in || !w->plugged;
        if(!w->plugged) w->rec.receiving = false;
    } else if(r < 54) {
        static const LendButton buttons[] = {LendButtonBack, LendButtonOk, LendButtonUp, LendButtonDown};
        LendButton button = buttons[property_random(lend, 4)];
        if(property_random(lend, 2)) {
            world_press(w, button);
        } else {
            world_event(w, (ReaderEvent){.kind = ReaderEventRelease, .button = button});
        }
    } else if(r < 74) {
        world_tick(w, 100 * (1 + property_random(lend, 25)));
    } else if(r < 79) {
        // A card call held, or let go.
        w->rec.hold_card = !w->rec.hold_card;
        if(!w->rec.hold_card) {
            recorder_release_card(&w->rec);
            world_settle(w);
        }
    } else if(r < 83) {
        // A Bulk-In packet held, or let go.
        w->rec.hold_in = !w->rec.hold_in || !w->plugged;
        if(!w->rec.hold_in && mac) {
            recorder_release_in(&w->rec);
            world_settle(w);
        }
    } else if(r < 85) {
        // Another interface takes USB: our endpoints go, and the glue reports
        // their deinit as a bus reset (F4).
        if(w->usb == UsbOurs) {
            w->usb = UsbOther;
            w->rec.armed = NULL;
            w->rec.receiving = false;
            world_event(w, (ReaderEvent){.kind = ReaderEventBusReset});
        }
    } else if(r < 87) {
        w->denials = (int)property_random(lend, 30);
    } else if(r < 89) {
        w->switch_fails = !w->switch_fails;
    } else if(r < 92) {
        world_event(w, (ReaderEvent){.kind = property_random(lend, 2) ? ReaderEventSuspend : ReaderEventResume});
    } else if(r < 95) {
        // The glue's answers held, or let go.
        w->hold = !w->hold;
        if(!w->hold) {
            world_deliver(w);
            world_settle(w);
        }
    } else {
        world_tick(w, 100);
    }
}

// property_lend runs the lend of a seed.
static void property_lend(uint32_t seed) {
    static PropertyLend lend;
    lend = (PropertyLend){.random = seed};
    World* w = &world;
    world_init(w, PROPERTY_BLOCKS);
    static const char* const arguments[] = {"lend", "lend-ro", NULL};
    const char* argument = arguments[property_random(&lend, 3)];
    lend.read_only = argument && strcmp(argument, "lend-ro") == 0;
    w->denials = property_random(&lend, 3) == 0 ? (int)property_random(&lend, 30) : 0;
    w->service_last = property_random(&lend, 2);
    // Now and then the hand-over's answers wait, so that the card may come and
    // go while they are outstanding.
    w->hold = property_random(&lend, 4) == 0;
    world_start(w, argument);
    if(!argument) {
        // The start screen: the card out or in and time going by, now and
        // then, read-only now and then, then OK.
        for(uint32_t step = property_random(&lend, 4); step > 0; step--) {
            if(property_random(&lend, 2)) {
                property_card(w, &lend);
            } else {
                world_tick(w, 100 * (1 + property_random(&lend, 25)));
            }
        }
        if(property_random(&lend, 2)) {
            world_click(w, LendButtonDown);
            lend.read_only = true;
        }
        world_click(w, LendButtonOk);
    }
    for(int step = 0; step < PROPERTY_STEPS && !w->exited; step++) property_step(w, &lend);
    w->switch_fails = false;
    w->denials = 0;
    w->hold = false;
    world_deliver(w);
    w->rec.hold_card = false;
    recorder_release_card(&w->rec);
    w->rec.hold_in = false;
    if(!w->plugged) world_plug(w, true);
    if(!w->card_in) world_insert(w);
    world_settle(w);
    for(int round = 0; round < 12 && !w->exited; round++) {
        world_tick(w, 2100);
        if(!w->exited && w->usb == UsbOurs && property_random(&lend, 2)) {
            world_command(w, CDB(0x1b, 0, 0, 0, 0x02, 0), OUT, 0, NULL);
        }
        if(!w->exited) property_hold(w, LendButtonBack, 2100);
        if(!w->exited) property_hold(w, LendButtonOk, 2100);
    }
    CHECK(kept(RuleExits, w->exited));
    CHECK(kept(RuleReadOnly, !lend.read_only || card.writes == 0));
    CHECK(kept(RuleNoCorruptBlock, property_intact(&lend)));
}

TEST(reader_keeps_its_rules_in_random_lends) {
    memset(broken, 0, sizeof broken);
    for(uint32_t seed = 1; seed <= PROPERTY_SEEDS; seed++) property_lend(seed);
    for(Rule rule = 0; rule < RULES; rule++) {
        test_row(rule_names[rule]);
        CHECK_EQ(broken[rule], 0);
#ifdef PROPERTY_REPORT
        printf("%6u times broken: %s\n", broken[rule], rule_names[rule]);
#endif
    }
}
