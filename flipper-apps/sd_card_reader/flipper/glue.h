// The SD Card Reader's device glue (plan U5): it connects the core
// (core/reader.h) to firmware 1.5.1. One worker thread runs the reader and
// carries out its actions; the USB callbacks only raise the worker's flags.
// The decisions sit in plain functions, which the tests drive against fakes
// of the SDK (decision D10).

#pragma once

#include <furi.h>
#include <furi_hal_usb.h>
#include <gui/gui.h>
#include <storage/storage.h>

#include "../core/reader.h"

// The worker's thread flags. A callback raises them, with at most a word of
// data, and does nothing else (brief, part 2; notes A8).
enum {
    GlueFlagReset = 1 << 0, // a Bulk-Only Mass Storage Reset
    GlueFlagClearIn = 1 << 1, // Clear Feature HALT of Bulk-In
    GlueFlagClearOut = 1 << 2, // and of Bulk-Out
    // A bus reset, the configuration set to 0, or the mode's deinit: the
    // endpoints are gone (reader.h).
    GlueFlagBusReset = 1 << 3,
    GlueFlagConfigured = 1 << 4, // the host set the configuration
    GlueFlagReceived = 1 << 5, // a Bulk-Out packet waits
    GlueFlagSent = 1 << 6, // a Bulk-In packet went out
    GlueFlagSleep = 1 << 7, // USB suspended or woke up
    // A button went down or came up: this flag shifted by its LendButton.
    GlueFlagPress = 1 << 8,
    GlueFlagRelease = 1 << 12,
};
#define GLUE_FLAGS ((1u << 16) - 1) // every flag above

// The worker waits on its flags for at most this long: the reader's Tick
// (brief, part 2; no FuriTimer, whose daemon runs at low priority).
#define GLUE_TICK_MS 100
// The worker's stack, in bytes (the plan's memory budget).
#define GLUE_WORKER_STACK 3072
// The answers that wait for the reader. One event's actions ask for few:
// the transport's card call and Receive, and the lend's one action.
#define GLUE_QUEUE 8
// USB power is there when VBUS reads above this many volts; the charger
// reports 0 without good VBUS (notes, answer 6).
#define GLUE_VBUS_VOLTS 1.0f

// The SCSI log: debug builds only (plan, the glue), 256 entries of 12 bytes.
#ifdef GLUE_SCSI_LOG
#define GLUE_LOG_SIZE 256
#define GLUE_LOG(app) ((app)->log)
#else
#define GLUE_LOG_SIZE 0
#define GLUE_LOG(app) NULL
#endif

typedef struct {
    // Set by the entry point before the worker starts.
    const char* argument;
    FuriMutex* mutex; // guards text and log_screen
    Gui* gui;
    Storage* storage;
    ViewPort* view_port;
    FuriThread* worker;
    FuriThreadId worker_id;
    // Written by the USB callbacks, one word each, and read by the worker in
    // a critical section. session: bit 0 whether the host configured the
    // device, so that its endpoints exist, and above it the count of bus
    // resets, configurations and deinits (GLUE_LIVE).
    volatile uint32_t session;
    // The session in which a Bulk-Out packet arrived that waits to be read,
    // or 0: a packet of an earlier session is gone with its endpoint.
    volatile uint32_t rx_session;
    volatile uint32_t tx_count; // Bulk-In packets sent
    volatile bool asleep; // the last of suspend and wakeup
    // The session in which the transport halted the endpoints for a reset
    // recovery that waits for its Bulk-Only reset, or 0: the worker sets it
    // with each halt, as the transport halts only for a reset recovery
    // (reader.h), and the control callback clears it at the reset.
    volatile uint32_t recovery;
    // Bulk-Only resets, counted by the control callback.
    volatile uint32_t resets;
    // The keys that are down, a bit for each LendButton: the input callback's
    // one word, written before its flag.
    volatile uint32_t keys_down;
    usbd_device* dev; // the HAL's device, from init
    // USB's mode before the switch, and whether the state callback is set.
    FuriHalUsbInterface* saved;
    bool state_set;
    // The worker's own: the session that it last gave to the reader, the
    // Bulk-Only resets that it gave, the Receive that waits for a packet,
    // and the Bulk-In packet armed, with tx_count when it was written.
    uint32_t session_seen;
    uint32_t resets_seen;
    bool rx_armed;
    uint8_t* rx_data;
    uint32_t rx_size;
    bool tx_armed;
    uint32_t tx_mark;
    // A Bulk-Out packet lands here first: the transport gets its length.
    uint8_t packet[DESCRIPTORS_PACKET_SIZE];
    // The reader, its block buffer, and the worker's clock of polls.
    Reader reader;
    uint32_t buffer[READER_BUFFER_SIZE / sizeof(uint32_t)]; // 32-bit aligned for the card calls
    bool exit;
    uint32_t polled;
    // The answers that wait for the reader, in order, and whether one was
    // lost to a full queue.
    ReaderEvent queue[GLUE_QUEUE];
    uint32_t queue_first, queue_count;
    bool queue_lost;
#if GLUE_LOG_SIZE > 0
    ScsiLogEntry log[GLUE_LOG_SIZE];
#endif
    // What the screen shows, under the mutex: the draw callback reads it in
    // the GUI thread.
    char text[READER_TEXT_SIZE];
    bool log_screen; // the text is the SCSI log's page
} App;

// Whether a session word says that the endpoints exist.
#define GLUE_LIVE(session) (((session) & 1) != 0)

// The app's USB mode, which the worker switches to.
extern FuriHalUsbInterface glue_usb;

// The state callback, set once the switch to the app's mode has returned
// (reader.h).
void glue_usb_state(FuriHalUsbStateEvent state, void* context);

// The worker's endpoint calls (usb.c). Each touches an endpoint only in the
// session that the worker gave to the reader, with no Bulk-Only reset since
// that the reader hasn't had, and only in a critical section (notes B8).
// glue_usb_session takes the current session as given; glue_usb_reset takes
// the Bulk-Only resets so far as given, and drops the armed Bulk-In packet by
// clearing the endpoint, so that it never reaches the host.
void glue_usb_session(App* app);
void glue_usb_reset(App* app);
// glue_usb_receive arms a Receive of size bytes at most into data, and
// glue_usb_read reads the packet that waits for it, if any: true, with the
// packet's whole length in size.
void glue_usb_receive(App* app, uint8_t* data, uint32_t size);
bool glue_usb_read(App* app, uint32_t* size);
// glue_usb_send arms a Bulk-In packet. It is false if the packet is longer
// than an endpoint's or the endpoint refused it: ReaderEventLost. A packet
// for a session that ended is dropped. glue_usb_sent says whether the armed
// packet went out, once.
bool glue_usb_send(App* app, const uint8_t* data, uint32_t size);
bool glue_usb_sent(App* app);
// glue_usb_stall halts an endpoint, and glue_usb_unstall clears its halt
// and its data toggle; either drops the packet queued on it.
void glue_usb_stall(App* app, uint8_t ep);
void glue_usb_unstall(App* app, uint8_t ep);

// The worker (worker.c): the thread's function, and its parts. glue_start
// shows the screen and starts the reader; glue_signals is one wake's work for
// the flags it woke with; glue_stop is the way out (notes F2, steps 2-4 and
// the screen). glue_act carries out one action, and an answer goes through
// the queue: glue_queue_pop gives ReaderEventLost once for any answers lost
// to a full queue.
int32_t glue_worker(void* context);
void glue_start(App* app);
void glue_signals(App* app, uint32_t flags);
void glue_stop(App* app);
void glue_act(App* app, const ReaderAction* action);
void glue_queue_push(App* app, ReaderEvent event);
bool glue_queue_pop(App* app, ReaderEvent* event);

// The entry point's halves (sd_card_reader.c): glue_open sets the app up for
// its argument, with the mutex, the records and the screen wired to its
// callbacks; glue_close mounts the card back and frees them (notes F2).
void glue_open(App* app, const char* argument);
void glue_close(App* app);

// USB's mode, from the worker (usb.c; notes A3-A6). glue_usb_save keeps the
// mode unless it is the app's own; glue_usb_switch switches to the app's
// mode and sets the state callback once that returned; glue_usb_check says
// whose mode runs and whether it is locked; glue_usb_restore clears the state
// callback and switches back, once more after an unlock if refused.
void glue_usb_save(App* app);
bool glue_usb_switch(App* app);
LendUsb glue_usb_check(App* app);
void glue_usb_restore(App* app);
// The way out, in the worker: the state callback cleared, and USB unlocked
// and back to the saved mode if it is still the app's (notes F2, steps 2-4).
void glue_usb_finish(App* app);

// The card (card.c): a read or write action, with the card-detect pin
// checked first (reader.h; notes C1, C2), and the card's capacity in blocks
// of 512, or 0 if it can't be read.
BotCard glue_card_io(const ReaderAction* action);
uint32_t glue_card_blocks(void);

// The storage service's calls (sd_card_reader.c), each answer as reader.h
// asks: with no card in right before a call, no call, and .no_card.
ReaderEvent glue_make_files(App* app);
ReaderEvent glue_unmount(App* app);
ReaderEvent glue_mount(App* app);

// The screen and the card (sd_card_reader.c). glue_draw takes the reader's
// text for the next draw; glue_mount_back mounts the card on the way out
// unless the storage service has it mounted (notes F2, step 6).
void glue_draw(App* app);
void glue_mount_back(App* app);

// glue_wrap wraps text at its spaces into rows of at most GLUE_SCREEN_WIDTH
// pixels, each glyph as wide as width says, and a row per line at least,
// keeping a line's leading spaces. It fills at most max rows and returns how
// many the text needs.
#define GLUE_SCREEN_WIDTH 128
typedef struct {
    const char* start;
    size_t length;
} GlueRow;
typedef size_t (*GlueWidth)(void* context, char glyph);
size_t glue_wrap(const char* text, GlueWidth width, void* context, GlueRow* rows, size_t max);
