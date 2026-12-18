// The fakes of the SDK calls that the glue uses (decision D10), as the tests
// see them. Each fake follows the firmware notes and is never more forgiving
// than the real call: it records the calls in order, answers as the test
// scripted, and knows the context it is called from, so that a blocking call
// from a callback, an endpoint call from the worker outside a critical
// section, or a flag on a freed thread counts as a violation. The tests'
// "host" and "Flipper" helpers play the USB interrupt, the UsbDriver thread,
// the GUI thread, the card and the storage service.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#include <furi.h>
#include <furi_hal_usb.h>
#include <gui/gui.h>
#include <storage/storage.h>

// Who calls: the app's main thread, its worker, the USB interrupt, the HAL's
// UsbDriver thread (a mode's init and deinit), or the GUI thread (draw and
// input callbacks).
typedef enum {
    FakeMain,
    FakeWorker,
    FakeInterrupt,
    FakeUsbDriver,
    FakeGui,
} FakeContext;

// An endpoint of the device, single-buffered (notes B3-B5).
typedef enum {
    FakeEpDisabled,
    FakeEpValid, // OUT: ready for a packet; IN: a packet queued
    FakeEpNak, // OUT: a packet waits; IN: nothing queued
    FakeEpStall,
} FakeEpState;

typedef struct {
    FakeEpState state;
    uint8_t packet[64];
    uint32_t size;
    uint32_t toggle_resets; // unstalls, which reset the data toggle
} FakeEp;

#define FAKE_LOG_SIZE   16384
#define FAKE_CARD_BLOCK 512

typedef struct {
    FakeContext context;
    uint32_t now; // furi_get_tick
    // The calls in order, each a name and a space, and the violations.
    char log[FAKE_LOG_SIZE];
    size_t log_length;
    char violation[512];
    uint32_t violations;
    int critical; // critical sections entered and not left
    uint32_t critical_entered;
    // The USB interrupt's turn in the middle of the worker's work, each once:
    // right before the worker's next critical section, as the interrupt can
    // come at any point outside one, and during the next card call, which
    // blocks the worker for a while (C2).
    void (*on_critical)(void);
    void (*on_card)(void);

    // The worker thread.
    FuriThreadCallback thread_callback;
    void* thread_context;
    uint32_t thread_stack;
    bool thread_allocated, thread_started, thread_joined, thread_freed;
    bool thread_running; // its callback runs: only then may a flag be raised on it
    uint32_t flags; // the worker's thread flags
    uint32_t waits; // furi_thread_flags_wait calls
    uint32_t waits_max; // a wait past this many returns an error: the run ends
    uint32_t wait_error; // if not 0: the next wait returns it
    void (*on_wait)(void); // the world's turn, at each wait

    // The mutex.
    bool mutex_allocated, mutex_freed;
    int mutex_held;

    // Records.
    int records_open;

    // USB's mode (notes A3-A6).
    FuriHalUsbInterface* usb_if;
    void* usb_ctx;
    bool usb_locked;
    bool usb_connected; // the HAL's connected flag: wakeup to suspend
    bool set_config_refused; // the next set_config fails, as when locked
    FuriHalUsbStateCallback state_callback;
    void* state_context;
    FuriHalUsbInterface console; // the mode before the app's
    // The device (notes B1-B5).
    usbd_device dev;
    uint8_t ctl[128]; // the control buffer: 8 bytes of request, 120 of data
    bool pull_up;
    uint8_t cfg; // the configuration the host set, as the library keeps it
    FakeEp in[8], out[8];
    uint8_t ep_config_fails; // the endpoint whose config fails, 0xFF each, or 0

    // The card (notes C1, C2).
    bool card_in;
    uint32_t pin_reads; // furi_hal_sd_is_present calls
    uint32_t card_leaves_at; // if not 0: the card is out from that pin read on
    uint8_t* card; // card_blocks blocks
    uint32_t card_blocks;
    bool card_fails; // read and write calls fail
    bool card_pull_in_call; // the card leaves during the next call, which fails
    bool info_fails;
    uint32_t card_reads, card_writes;

    // The storage service (notes C3).
    bool mounted;
    int open_files;
    bool mount_fails;
    bool status_internal; // status answers FSE_INTERNAL
    bool mount_race; // the service mounts the card right before the app's mount
    FS_Error unmount_answer; // if not FSE_OK: the unmount answers this and changes nothing
    bool has_never_index, has_fseventsd, has_no_log;
    bool open_fails;
    uint32_t storage_calls;

    // USB power.
    float vbus;

    // The GUI.
    bool view_port_allocated, view_port_added, view_port_enabled, view_port_freed;
    ViewPortDrawCallback draw_callback;
    void* draw_context;
    ViewPortInputCallback input_callback;
    void* input_context;
    uint32_t updates;
    // The last draw: its rows, as drawn, and the dots.
    char rows[16][64];
    int32_t row_x[16], row_y[16];
    uint32_t row_count;
    Font font;
    uint32_t dots;
    int32_t dot_x_max, dot_y_max;
} Fake;

extern Fake fake;

// fake_reset starts every test: a Flipper in the console's mode with a card
// of blocks blocks, mounted, USB power on, and no app.
void fake_reset(uint32_t blocks);

// fake_log_since gives the calls since the mark, a length of the log.
const char* fake_log_since(size_t mark);
// fake_note adds a test's own word to the log.
void fake_note(const char* word);

// The host, from the USB interrupt.
void host_bus_reset(void);
// host_configure sends SET_CONFIGURATION through the library: the glue's
// config callback, and the library's state if it acks.
usbd_respond host_configure(uint8_t cfg);
// host_control sends a setup packet through the library, as usbd_core does:
// the glue's control callback first, then the library's own handling of a
// request that it fails. It returns how the library ended the request, and
// the bytes of a Data-In stage in data, size at most.
usbd_respond host_control(const uint8_t setup[8], uint8_t* data, uint16_t* size);
// host_send puts a Bulk-Out packet on endpoint ep, if it is ready for one:
// the glue's endpoint callback hears of it. It says whether the device took it.
bool host_send(uint8_t ep, const uint8_t* data, uint32_t size);
// host_take takes the packet queued on Bulk-In endpoint ep, if any: the
// glue's endpoint callback hears that it went. It returns the packet's size,
// or -1 for none.
int32_t host_take(uint8_t ep, uint8_t* data);
// host_suspend and host_wakeup: the HAL's handlers, as in the interrupt: the
// mode's own suspend or wakeup only if it changes the HAL's connected flag,
// and the state callback each time (furi_hal_usb.c; notes A6).
void host_suspend(void);
void host_wakeup(void);

// The Flipper's other threads: the HAL re-inits USB, as its watchdog does;
// a button, through the GUI thread; and a draw of the screen.
void flipper_reinit(void);
void flipper_input(InputKey key, InputType type);
void flipper_draw(void);
// fake_text_width is a text's width in FontSecondary, in pixels.
size_t fake_text_width(const char* text);
