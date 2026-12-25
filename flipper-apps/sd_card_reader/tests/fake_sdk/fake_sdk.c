// The fakes of the SDK calls that the glue uses (decision D10). Each follows
// the firmware notes (section in brackets) and is never more forgiving than
// the real call; where the glue has a duty that the real call can't check,
// such as the pin check before each storage call, the fake counts its breach
// as a violation too.

#include "fake.h"

#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include <furi_hal_power.h>
#include <furi_hal_sd.h>

Fake fake;

struct FuriThread {
    int unused;
};
struct FuriMutex {
    int unused;
};
struct Gui {
    int unused;
};
struct Storage {
    int unused;
};
struct File {
    bool allocated;
    bool open; // an open file, as its type says: from the open call to its close
    bool listed; // on the service's list of open files, which refuses an unmount
};
struct ViewPort {
    int unused;
};
struct Canvas {
    int unused;
};

static struct FuriThread thread;
static struct FuriMutex mutex;
static struct Gui gui;
static struct Storage storage;
static struct File file;
static struct ViewPort view_port;
static struct Canvas canvas;

#define CARD_BLOCKS_MAX 256
static uint8_t card_data[CARD_BLOCKS_MAX * FAKE_CARD_BLOCK];

static const char* const context_names[] = {"main thread", "worker", "USB interrupt", "UsbDriver thread", "GUI thread"};

static void append(char* text, size_t size, size_t* length, const char* format, va_list args) {
    if(*length >= size - 1) return;
    int n = vsnprintf(text + *length, size - *length, format, args);
    if(n > 0) *length += (size_t)n < size - *length ? (size_t)n : size - 1 - *length;
}

static void record(const char* format, ...) {
    va_list args;
    va_start(args, format);
    append(fake.log, sizeof fake.log, &fake.log_length, format, args);
    va_end(args);
    if(fake.log_length < sizeof fake.log - 1) fake.log[fake.log_length++] = ' ';
    fake.log[fake.log_length] = 0;
}

static void violate(const char* format, ...) {
    fake.violations++;
    size_t length = strlen(fake.violation);
    va_list args;
    va_start(args, format);
    append(fake.violation, sizeof fake.violation, &length, format, args);
    va_end(args);
    if(length < sizeof fake.violation - 2) {
        fake.violation[length++] = ';';
        fake.violation[length++] = ' ';
        fake.violation[length] = 0;
    }
}

const char* fake_log_since(size_t mark) {
    return fake.log + mark;
}

void fake_note(const char* word) {
    record("%s", word);
}

// A call that can block or take a lock: never from the USB interrupt, the
// UsbDriver thread or the GUI thread (notes A8, D, E), and never inside a
// critical section (B8).
static void blocking(const char* name) {
    if(fake.context != FakeMain && fake.context != FakeWorker) {
        violate("%s from the %s", name, context_names[fake.context]);
    }
    if(fake.critical > 0) violate("%s inside a critical section", name);
}

// An endpoint call: from a thread only inside a critical section (B8), and
// on our device.
static void endpoint_call(usbd_device* dev, const char* name) {
    if(dev != &fake.dev) violate("%s on another device", name);
    if(fake.context == FakeGui) violate("%s from the GUI thread", name);
    if(fake.context != FakeInterrupt && fake.critical <= 0) {
        violate("%s from the %s outside a critical section", name, context_names[fake.context]);
    }
}

static FakeEp* endpoint(uint8_t ep) {
    return ep & 0x80 ? &fake.in[ep & 7] : &fake.out[ep & 7];
}

static void endpoints_reset(void) {
    for(int i = 0; i < 8; i++) {
        fake.in[i].state = fake.out[i].state = FakeEpDisabled;
        fake.in[i].size = fake.out[i].size = 0;
    }
}

static void console_init(usbd_device* dev, FuriHalUsbInterface* intf, void* ctx) {
    (void)dev;
    (void)intf;
    (void)ctx;
    record("console_init");
    fake.pull_up = true;
}

static void console_deinit(usbd_device* dev) {
    (void)dev;
    record("console_deinit");
}

static void console_event(usbd_device* dev) {
    (void)dev;
}

void fake_reset(uint32_t blocks) {
    memset(&fake, 0, sizeof fake);
    fake.context = FakeMain;
    fake.waits_max = 100000;
    fake.console = (FuriHalUsbInterface){
        .init = console_init, .deinit = console_deinit, .wakeup = console_event, .suspend = console_event};
    fake.usb_if = &fake.console;
    fake.usb_connected = true;
    fake.pull_up = true;
    fake.dev.status.data_buf = fake.ctl;
    fake.dev.status.data_maxsize = 120;
    fake.dev.status.ep0size = 8;
    fake.card_in = true;
    fake.card = card_data;
    fake.card_blocks = blocks < CARD_BLOCKS_MAX ? blocks : CARD_BLOCKS_MAX;
    memset(card_data, 0, sizeof card_data);
    fake.mounted = true;
    fake.vbus = 5.0f;
    file = (struct File){0};
}

// The clock and the critical section.

uint32_t furi_get_tick(void) {
    return fake.now;
}

// interrupt runs a hook once, in the USB interrupt's context.
static void interrupt(void (**hook)(void)) {
    void (*run)(void) = *hook;
    if(run == NULL) return;
    *hook = NULL;
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    run();
    fake.context = was;
}

FakeCritical fake_critical_enter(void) {
    if(fake.context == FakeWorker) interrupt(&fake.on_critical);
    fake.critical++;
    fake.critical_entered++;
    return (FakeCritical){fake.critical};
}

void fake_critical_exit(FakeCritical critical) {
    if(critical.depth != fake.critical) violate("critical sections left out of order");
    fake.critical--;
}

// Threads (D): the worker runs inside furi_thread_join, in the worker's
// context, so that a test is one call of the entry point.

FuriThread* furi_thread_alloc_ex(const char* name, uint32_t stack_size, FuriThreadCallback callback, void* context) {
    blocking("furi_thread_alloc_ex");
    record("thread_alloc:%s:%u", name, (unsigned)stack_size);
    if(stack_size % 4) violate("a stack of %u bytes, not a multiple of 4", (unsigned)stack_size);
    fake.thread_allocated = true;
    fake.thread_stack = stack_size;
    fake.thread_callback = callback;
    fake.thread_context = context;
    return &thread;
}

void furi_thread_free(FuriThread* t) {
    blocking("furi_thread_free");
    record("thread_free");
    if(t != &thread || fake.thread_running) violate("a running thread freed");
    fake.thread_freed = true;
}

void furi_thread_start(FuriThread* t) {
    blocking("furi_thread_start");
    record("thread_start");
    if(t != &thread || !fake.thread_allocated) violate("a thread started that isn't there");
    fake.thread_started = true;
}

bool furi_thread_join(FuriThread* t) {
    blocking("furi_thread_join");
    record("thread_join");
    if(t != &thread || !fake.thread_started) violate("a thread joined that never started");
    FakeContext was = fake.context;
    fake.context = FakeWorker;
    fake.thread_running = true;
    fake.thread_callback(fake.thread_context);
    fake.thread_running = false;
    fake.context = was;
    if(fake.critical != 0) violate("the worker ended inside a critical section");
    fake.thread_joined = true;
    return true;
}

FuriThreadId furi_thread_get_id(FuriThread* t) {
    return t;
}

uint32_t furi_thread_flags_set(FuriThreadId thread_id, uint32_t flags) {
    // The id is the thread itself: a flag on a freed thread writes freed
    // memory, and one on a thread that isn't running notifies no task (D).
    if(thread_id != &thread || !fake.thread_allocated || fake.thread_freed || !fake.thread_running) {
        violate("a flag raised on a thread that isn't running");
        return FuriFlagErrorParameter;
    }
    if(flags & FuriFlagError) violate("flag bit 31 raised");
    fake.flags |= flags;
    return fake.flags;
}

uint32_t furi_thread_flags_wait(uint32_t flags, uint32_t options, uint32_t timeout) {
    blocking("furi_thread_flags_wait");
    if(fake.context != FakeWorker) violate("a wait on the flags of another thread");
    if(options != FuriFlagWaitAny) violate("a wait for all flags");
    if(timeout != 100) violate("a wait of %u ms, not the reader's Tick of 100", (unsigned)timeout);
    fake.waits++;
    if(fake.wait_error) {
        uint32_t error = fake.wait_error;
        fake.wait_error = 0;
        return error;
    }
    if(fake.waits > fake.waits_max) {
        violate("the worker never ended");
        // A worker that waits on after a failed wait would never end.
        if(fake.waits > fake.waits_max + 1) {
            fprintf(stderr, "fake: the worker waited on after its wait failed: %s\n", fake.violation);
            abort();
        }
        return FuriFlagErrorResource;
    }
    if(fake.on_wait) {
        fake.on_wait();
        fake.context = FakeWorker;
    }
    uint32_t got = fake.flags & flags;
    if(got) {
        fake.flags &= ~got;
        return got;
    }
    fake.now += timeout;
    return FuriFlagErrorTimeout;
}

// The mutex.

FuriMutex* furi_mutex_alloc(FuriMutexType type) {
    blocking("furi_mutex_alloc");
    if(type != FuriMutexTypeNormal) violate("a recursive mutex");
    fake.mutex_allocated = true;
    return &mutex;
}

void furi_mutex_free(FuriMutex* instance) {
    blocking("furi_mutex_free");
    if(instance != &mutex || fake.mutex_held) violate("a held mutex freed");
    fake.mutex_freed = true;
}

FuriStatus furi_mutex_acquire(FuriMutex* instance, uint32_t timeout) {
    if(fake.context == FakeInterrupt) {
        violate("a mutex taken in the USB interrupt");
        return FuriStatusErrorISR;
    }
    // The GUI thread draws holding the ViewPort's mutex: it must not wait for
    // a lock that the worker holds (E). A try finds a held mutex busy.
    if(fake.context == FakeGui && timeout != 0) violate("a wait for a mutex in the GUI thread");
    if(instance == &mutex && fake.mutex_held && timeout == 0) return FuriStatusErrorResource;
    if(instance != &mutex || fake.mutex_held) violate("a mutex taken twice: a deadlock");
    fake.mutex_held++;
    return FuriStatusOk;
}

FuriStatus furi_mutex_release(FuriMutex* instance) {
    if(instance != &mutex || fake.mutex_held <= 0) violate("a mutex released that isn't held");
    fake.mutex_held--;
    return FuriStatusOk;
}

// Records.

void* furi_record_open(const char* name) {
    blocking("furi_record_open");
    record("open:%s", name);
    fake.records_open++;
    if(strcmp(name, RECORD_GUI) == 0) return &gui;
    if(strcmp(name, RECORD_STORAGE) == 0) return &storage;
    violate("an unknown record %s", name);
    return &gui;
}

void furi_record_close(const char* name) {
    blocking("furi_record_close");
    record("close:%s", name);
    fake.records_open--;
}

// USB's mode (A3-A6): a switch blocks for 0.5 s, fails while locked, runs the
// old mode's suspend handler if connected, its deinit, and the new init, in
// the UsbDriver thread. The mode change detaches the device, and the host
// enumerates it again, with every endpoint gone.

static const char* mode_name(const FuriHalUsbInterface* mode) {
    if(mode == NULL) return "none";
    return mode == &fake.console ? "console" : "app";
}

// hal_suspend is the HAL's handler of a suspend, from the interrupt, a
// switch or a re-init: the mode's own suspend only if the HAL counts USB as
// connected, and the state callback always (A6).
static void hal_suspend(void) {
    if(fake.usb_connected) {
        fake.usb_connected = false;
        fake.usb_if->suspend(&fake.dev);
    }
    if(fake.state_callback) fake.state_callback(FuriHalUsbStateEventSuspend, fake.state_context);
}

bool furi_hal_usb_set_config(FuriHalUsbInterface* new_if, void* ctx) {
    blocking("furi_hal_usb_set_config");
    record("usb_set_config:%s", mode_name(new_if));
    if(fake.usb_locked || fake.set_config_refused) {
        fake.set_config_refused = false;
        return false;
    }
    // The HAL changes nothing for the mode and context that run; any other
    // switch takes its 0.5 s (A3).
    if(new_if == fake.usb_if && ctx == fake.usb_ctx) return true;
    fake.now += 500;
    FakeContext was = fake.context;
    fake.context = FakeUsbDriver;
    fake.pull_up = false;
    hal_suspend();
    fake.usb_if->deinit(&fake.dev);
    endpoints_reset();
    fake.cfg = 0;
    fake.usb_if = new_if;
    fake.usb_ctx = ctx;
    new_if->init(&fake.dev, new_if, ctx);
    fake.context = was;
    return true;
}

FuriHalUsbInterface* furi_hal_usb_get_config(void) {
    blocking("furi_hal_usb_get_config");
    return fake.usb_if;
}

void furi_hal_usb_lock(void) {
    blocking("furi_hal_usb_lock");
    record("usb_lock");
    fake.usb_locked = true;
}

void furi_hal_usb_unlock(void) {
    blocking("furi_hal_usb_unlock");
    record("usb_unlock");
    fake.usb_locked = false;
}

bool furi_hal_usb_is_locked(void) {
    blocking("furi_hal_usb_is_locked");
    return fake.usb_locked;
}

void furi_hal_usb_set_state_callback(FuriHalUsbStateCallback cb, void* ctx) {
    blocking("furi_hal_usb_set_state_callback");
    record(cb ? "usb_state_callback" : "usb_state_callback:none");
    fake.state_callback = cb;
    fake.state_context = ctx;
}

// The core library's registrations and endpoints (B1-B5).

void usbd_reg_control(usbd_device* dev, usbd_ctl_callback callback) {
    if(dev != &fake.dev) violate("a control callback on another device");
    dev->control_callback = callback;
}

void usbd_reg_config(usbd_device* dev, usbd_cfg_callback callback) {
    if(dev != &fake.dev) violate("a config callback on another device");
    dev->config_callback = callback;
}

void usbd_reg_endpoint(usbd_device* dev, uint8_t ep, usbd_evt_callback callback) {
    if(dev != &fake.dev) violate("an endpoint callback on another device");
    dev->endpoint[ep & 7] = callback;
}

void usbd_reg_event(usbd_device* dev, uint8_t evt, usbd_evt_callback callback) {
    if(dev != &fake.dev || evt >= usbd_evt_count) violate("an event callback out of range");
    // The HAL owns reset, suspend and wakeup (A9).
    if(evt == usbd_evt_reset || evt == usbd_evt_susp || evt == usbd_evt_wkup) {
        violate("the HAL's event %u registered", (unsigned)evt);
    }
    dev->events[evt & 7] = callback;
}

bool usbd_ep_config(usbd_device* dev, uint8_t ep, uint8_t eptype, uint16_t epsize) {
    endpoint_call(dev, "usbd_ep_config");
    record("ep_config:%02X", (unsigned)ep);
    FakeEp* e = endpoint(ep);
    if(e->state != FakeEpDisabled) violate("endpoint %02X configured on top: its buffer memory leaks", (unsigned)ep);
    if(eptype != USB_EPTYPE_BULK) violate("endpoint %02X not single-buffered bulk", (unsigned)ep);
    if(epsize != 64) violate("endpoint %02X of %u bytes", (unsigned)ep, (unsigned)epsize);
    if(fake.ep_config_fails == 0xFF || fake.ep_config_fails == ep) return false;
    // Single-buffered: OUT starts ready for a packet, IN with nothing to send.
    e->state = ep & 0x80 ? FakeEpNak : FakeEpValid;
    e->size = 0;
    return true;
}

void usbd_ep_deconfig(usbd_device* dev, uint8_t ep) {
    endpoint_call(dev, "usbd_ep_deconfig");
    record("ep_deconfig:%02X", (unsigned)ep);
    // Both directions of the number share one register and table entry.
    fake.in[ep & 7].state = fake.out[ep & 7].state = FakeEpDisabled;
    fake.in[ep & 7].size = fake.out[ep & 7].size = 0;
}

int32_t usbd_ep_write(usbd_device* dev, uint8_t ep, const void* buf, uint16_t blen) {
    endpoint_call(dev, "usbd_ep_write");
    record("ep_write:%02X:%u", (unsigned)ep, (unsigned)blen);
    if(!(ep & 0x80)) violate("a write on OUT endpoint %02X", (unsigned)ep);
    if(blen > 64) {
        // No length check: the packet overruns the next buffer (B4).
        violate("a packet of %u bytes overruns the endpoint's buffer", (unsigned)blen);
        return -1;
    }
    FakeEp* e = endpoint(ep);
    if(e->state != FakeEpNak) return -1;
    memcpy(e->packet, buf, blen);
    e->size = blen;
    e->state = FakeEpValid;
    return blen;
}

int32_t usbd_ep_read(usbd_device* dev, uint8_t ep, void* buf, uint16_t blen) {
    endpoint_call(dev, "usbd_ep_read");
    record("ep_read:%02X", (unsigned)ep);
    if(ep & 0x80) violate("a read on IN endpoint %02X", (unsigned)ep);
    FakeEp* e = endpoint(ep);
    // Single-buffered: only a waiting packet is read, at most blen bytes of
    // it, and the endpoint is ready again.
    if(e->state != FakeEpNak) return -1;
    uint32_t size = e->size < blen ? e->size : blen;
    memcpy(buf, e->packet, size);
    e->size = 0;
    e->state = FakeEpValid;
    return (int32_t)size;
}

void usbd_ep_stall(usbd_device* dev, uint8_t ep) {
    endpoint_call(dev, "usbd_ep_stall");
    record("ep_stall:%02X", (unsigned)ep);
    FakeEp* e = endpoint(ep);
    if(e->state != FakeEpDisabled) e->state = FakeEpStall;
}

void usbd_ep_unstall(usbd_device* dev, uint8_t ep) {
    endpoint_call(dev, "usbd_ep_unstall");
    record("ep_unstall:%02X", (unsigned)ep);
    FakeEp* e = endpoint(ep);
    if(e->state == FakeEpDisabled) return;
    // The toggle goes back to DATA0; a queued IN packet or an unread OUT
    // packet is lost (B5).
    e->toggle_resets++;
    e->state = ep & 0x80 ? FakeEpNak : FakeEpValid;
    e->size = 0;
}

uint8_t usbd_connect(usbd_device* dev, bool connect) {
    if(dev != &fake.dev) violate("another device connected");
    record(connect ? "connect" : "disconnect");
    fake.pull_up = connect;
    return 0;
}

// The host, from the USB interrupt.

void host_bus_reset(void) {
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    endpoints_reset();
    fake.cfg = 0;
    if(fake.state_callback) fake.state_callback(FuriHalUsbStateEventReset, fake.state_context);
    fake.context = was;
}

usbd_respond host_configure(uint8_t cfg) {
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    usbd_respond answer = usbd_fail;
    if(fake.dev.config_callback) answer = fake.dev.config_callback(&fake.dev, cfg);
    if(answer == usbd_ack) fake.cfg = cfg;
    fake.context = was;
    return answer;
}

// The library's own handling of a request that the control callback failed
// (B6), as far as the tests need it.
static usbd_respond standard(const usbd_ctlreq* req) {
    uint8_t type = req->bmRequestType & 0x60, recipient = req->bmRequestType & 0x1f;
    if(type != 0) return usbd_fail;
    if(recipient == 2 && req->bRequest == 1) {
        usbd_ep_unstall(&fake.dev, (uint8_t)req->wIndex);
        return usbd_ack;
    }
    if(recipient == 2 && req->bRequest == 3) {
        usbd_ep_stall(&fake.dev, (uint8_t)req->wIndex);
        return usbd_ack;
    }
    if(recipient == 0 && req->bRequest == 6) {
        // Served by the HAL's descriptor callback, which tells the state
        // callback and the watchdog (A6).
        record("descriptor");
        if(fake.state_callback) fake.state_callback(FuriHalUsbStateEventDescriptorRequest, fake.state_context);
        fake.dev.status.data_count = 0;
        return usbd_ack;
    }
    if(recipient == 0 && req->bRequest == 9) {
        usbd_respond answer = usbd_fail;
        if(fake.dev.config_callback) answer = fake.dev.config_callback(&fake.dev, (uint8_t)req->wValue);
        if(answer == usbd_ack) fake.cfg = (uint8_t)req->wValue;
        return answer;
    }
    if(req->bRequest == 0) {
        fake.dev.status.data_count = 2;
        memset(fake.dev.status.data_ptr, 0, 2);
        return usbd_ack;
    }
    // GET_INTERFACE and SET_INTERFACE among them: stalled.
    return usbd_fail;
}

usbd_respond host_control(const uint8_t setup[8], uint8_t* data, uint16_t* size) {
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    usbd_ctlreq* req = (usbd_ctlreq*)fake.ctl;
    memset(fake.ctl, 0xA5, sizeof fake.ctl);
    req->bmRequestType = setup[0];
    req->bRequest = setup[1];
    req->wValue = (uint16_t)(setup[2] | setup[3] << 8);
    req->wIndex = (uint16_t)(setup[4] | setup[5] << 8);
    req->wLength = (uint16_t)(setup[6] | setup[7] << 8);
    // The trap of B6: the whole buffer counts until the callback says less.
    fake.dev.status.data_ptr = req->data;
    fake.dev.status.data_count = 120;
    usbd_rqc_callback complete = NULL;
    usbd_respond answer = usbd_fail;
    if(fake.dev.control_callback) answer = fake.dev.control_callback(&fake.dev, req, &complete);
    // The callback's own answer of a Data-In request must say its length:
    // left at the library's 120, the whole buffer goes out, cut only by
    // wLength (B6; brief, part 2: "with data_count set").
    if(answer == usbd_ack && (setup[0] & 0x80) && fake.dev.status.data_count == 120) {
        violate("a Data-In answer with data_count left at the library's 120");
    }
    if(answer == usbd_fail) answer = standard(req);
    if(complete) violate("a completion callback");
    *size = 0;
    if(answer == usbd_ack && (setup[0] & 0x80)) {
        uint16_t count = fake.dev.status.data_count < req->wLength ? fake.dev.status.data_count : req->wLength;
        memcpy(data, fake.dev.status.data_ptr, count);
        *size = count;
    }
    fake.context = was;
    return answer;
}

bool host_send(uint8_t ep, const uint8_t* data, uint32_t size) {
    FakeEp* e = &fake.out[ep & 7];
    if(e->state != FakeEpValid || size > 64) return false;
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    memcpy(e->packet, data, size);
    e->size = size;
    e->state = FakeEpNak;
    if(fake.dev.endpoint[ep & 7]) fake.dev.endpoint[ep & 7](&fake.dev, usbd_evt_eprx, ep & 0x7f);
    fake.context = was;
    return true;
}

int32_t host_take(uint8_t ep, uint8_t* data) {
    FakeEp* e = &fake.in[ep & 7];
    if(e->state != FakeEpValid) return -1;
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    memcpy(data, e->packet, e->size);
    int32_t size = (int32_t)e->size;
    e->size = 0;
    e->state = FakeEpNak;
    if(fake.dev.endpoint[ep & 7]) fake.dev.endpoint[ep & 7](&fake.dev, usbd_evt_eptx, ep | 0x80);
    fake.context = was;
    return size;
}

void host_suspend(void) {
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    hal_suspend();
    fake.context = was;
}

void host_wakeup(void) {
    FakeContext was = fake.context;
    fake.context = FakeInterrupt;
    if(!fake.usb_connected) {
        fake.usb_connected = true;
        fake.usb_if->wakeup(&fake.dev);
    }
    if(fake.state_callback) fake.state_callback(FuriHalUsbStateEventWakeup, fake.state_context);
    fake.context = was;
}

// The Flipper's other threads.

void flipper_reinit(void) {
    FakeContext was = fake.context;
    fake.context = FakeUsbDriver;
    hal_suspend();
    fake.pull_up = false;
    endpoints_reset();
    fake.usb_if->deinit(&fake.dev);
    fake.usb_if->init(&fake.dev, fake.usb_if, fake.usb_ctx);
    fake.context = was;
}

void flipper_input(InputKey key, InputType type) {
    if(!fake.view_port_added || !fake.view_port_enabled || !fake.input_callback) return;
    FakeContext was = fake.context;
    fake.context = FakeGui;
    InputEvent event = {.sequence = 1, .key = key, .type = type};
    fake.input_callback(&event, fake.input_context);
    fake.context = was;
}

void flipper_draw(void) {
    if(!fake.view_port_added || !fake.view_port_enabled || !fake.draw_callback) return;
    FakeContext was = fake.context;
    fake.context = FakeGui;
    // The GUI clears its canvas before each frame.
    canvas_clear(&canvas);
    fake.draw_callback(&canvas, fake.draw_context);
    fake.context = was;
}

// The card (C1, C2): raw access only while the storage service has the card
// unmounted (C3).

bool furi_hal_sd_is_present(void) {
    if(fake.context == FakeInterrupt || fake.context == FakeGui) {
        violate("the card's pin read from the %s", context_names[fake.context]);
    }
    if(++fake.pin_reads == fake.card_leaves_at) fake.card_in = false;
    return fake.card_in;
}

static FuriStatus card_call(const char* name, uint32_t* buff, uint32_t sector, uint32_t count, bool write) {
    blocking(name);
    record("%s:%u+%u", name, (unsigned)sector, (unsigned)count);
    if(buff == NULL) violate("%s with no buffer crashes", name);
    if((uintptr_t)buff % 4) violate("%s with a buffer that isn't 32-bit aligned", name);
    if(fake.mounted) violate("%s while the storage service has the card mounted", name);
    fake.now += count;
    interrupt(&fake.on_card);
    if(fake.card_pull_in_call) {
        fake.card_pull_in_call = false;
        fake.card_in = false;
        return FuriStatusErrorTimeout;
    }
    if(!fake.card_in || fake.card_fails || sector + count > fake.card_blocks) return FuriStatusError;
    uint8_t* at = fake.card + (size_t)sector * FAKE_CARD_BLOCK;
    if(write) {
        memcpy(at, buff, (size_t)count * FAKE_CARD_BLOCK);
    } else {
        memcpy(buff, at, (size_t)count * FAKE_CARD_BLOCK);
    }
    return FuriStatusOk;
}

FuriStatus furi_hal_sd_read_blocks(uint32_t* buff, uint32_t sector, uint32_t count) {
    fake.card_reads++;
    return card_call("sd_read", buff, sector, count, false);
}

FuriStatus furi_hal_sd_write_blocks(const uint32_t* buff, uint32_t sector, uint32_t count) {
    fake.card_writes++;
    return card_call("sd_write", (uint32_t*)(uintptr_t)buff, sector, count, true);
}

FuriStatus furi_hal_sd_info(FuriHalSdInfo* info) {
    blocking("furi_hal_sd_info");
    record("sd_info");
    if(!fake.card_in || fake.info_fails) return FuriStatusError;
    // The HAL counts every card, high-capacity or not, in logical blocks of
    // 512 (C2), and its serial number must stay out of every answer (D3).
    *info = (FuriHalSdInfo){
        .capacity = (uint64_t)fake.card_blocks * FAKE_CARD_BLOCK,
        .block_size = FAKE_CARD_BLOCK,
        .logical_block_count = fake.card_blocks,
        .logical_block_size = FAKE_CARD_BLOCK,
        .product_serial_number = 0x5EC2E7u,
    };
    return FuriStatusOk;
}

// The storage service (C3). Every call is a message that keeps the service
// from its card check, so the glue makes none with no card in (D9 rule 6).

static void storage_call(Storage* s, const char* name) {
    blocking(name);
    record("%s", name);
    fake.storage_calls++;
    if(s != &storage) violate("%s on another storage", name);
    if(!fake.card_in) violate("%s with no card in", name);
}

FS_Error storage_sd_unmount(Storage* s) {
    storage_call(s, "sd_unmount");
    if(!fake.card_in) return FSE_NOT_READY;
    if(fake.unmount_answer != FSE_OK) return fake.unmount_answer;
    if(fake.open_files > 0) return FSE_DENIED;
    if(!fake.mounted) return FSE_NOT_READY;
    fake.mounted = false;
    return FSE_OK;
}

FS_Error storage_sd_mount(Storage* s) {
    storage_call(s, "sd_mount");
    if(fake.mount_race) {
        fake.mount_race = false;
        fake.mounted = true;
    }
    if(!fake.card_in) return FSE_INTERNAL;
    if(fake.mounted) return FSE_NOT_READY;
    fake.now += 300;
    if(fake.mount_fails) return FSE_INTERNAL;
    fake.mounted = true;
    return FSE_OK;
}

FS_Error storage_sd_status(Storage* s) {
    storage_call(s, "sd_status");
    if(fake.status_internal) return FSE_INTERNAL;
    return fake.card_in && fake.mounted ? FSE_OK : FSE_NOT_READY;
}

static bool* file_flag(const char* path) {
    if(strcmp(path, "/ext/.metadata_never_index") == 0) return &fake.has_never_index;
    if(strcmp(path, "/ext/.fseventsd") == 0) return &fake.has_fseventsd;
    if(strcmp(path, "/ext/.fseventsd/no_log") == 0) return &fake.has_no_log;
    return NULL;
}

bool storage_common_exists(Storage* s, const char* path) {
    storage_call(s, "exists");
    bool* flag = file_flag(path);
    if(flag == NULL) violate("exists of an unknown path %s", path);
    return fake.mounted && flag && *flag;
}

FS_Error storage_common_mkdir(Storage* s, const char* path) {
    storage_call(s, "mkdir");
    if(!fake.mounted) return FSE_NOT_READY;
    if(file_flag(path) != &fake.has_fseventsd) {
        violate("mkdir of %s", path);
        return FSE_INVALID_NAME;
    }
    if(fake.has_fseventsd) return FSE_EXIST;
    fake.has_fseventsd = true;
    return FSE_OK;
}

File* storage_file_alloc(Storage* s) {
    blocking("storage_file_alloc");
    if(s != &storage) violate("a file of another storage");
    if(file.allocated) violate("a second file, or one never freed");
    file = (struct File){.allocated = true};
    return &file;
}

// unlist: the service takes a closed file off its list.
static void unlist(File* f) {
    f->open = false;
    if(f->listed) fake.open_files--;
    f->listed = false;
}

bool storage_file_open(File* f, const char* path, FS_AccessMode access_mode, FS_OpenMode open_mode) {
    storage_call(&storage, "open");
    if(f != &file || !f->allocated || f->open) violate("open of a file that is open or unknown");
    if(access_mode != FSAM_WRITE || open_mode != FSOM_OPEN_ALWAYS) violate("open of %s in another mode", path);
    bool* flag = file_flag(path);
    if(flag == NULL || flag == &fake.has_fseventsd) violate("open of %s", path);
    // The file is an open file from the call on, whatever the answer, and
    // with the card mounted the service lists it before FatFs opens it: a
    // failed open stays on the list, refusing every unmount, until a close,
    // or the free, which closes it (C3).
    f->open = true;
    if(!fake.mounted) return false;
    f->listed = true;
    fake.open_files++;
    if(fake.open_fails || flag == NULL) return false;
    if(flag == &fake.has_no_log && !fake.has_fseventsd) return false;
    *flag = true;
    return true;
}

bool storage_file_close(File* f) {
    // A close always goes out, even with the card gone: an open file would
    // refuse every later unmount.
    blocking("storage_file_close");
    record("close");
    if(f != &file || !f->open) violate("close of a file that isn't open");
    unlist(f);
    return true;
}

void storage_file_free(File* f) {
    blocking("storage_file_free");
    if(f != &file || !f->allocated) violate("free of an unknown file");
    if(f->open) {
        // The real free closes it with a message.
        record("close");
        unlist(f);
    }
    f->allocated = false;
}

// USB power: an I2C bus lock (A8), from a thread only.

float furi_hal_power_get_usb_voltage(void) {
    blocking("furi_hal_power_get_usb_voltage");
    return fake.vbus;
}

// The GUI (E).

ViewPort* view_port_alloc(void) {
    blocking("view_port_alloc");
    record("view_port_alloc");
    fake.view_port_allocated = true;
    fake.view_port_enabled = true;
    return &view_port;
}

void view_port_free(ViewPort* vp) {
    blocking("view_port_free");
    record("view_port_free");
    // A ViewPort freed while attached crashes a check (E).
    if(vp != &view_port || fake.view_port_added) violate("a ViewPort freed while attached");
    fake.view_port_freed = true;
}

void view_port_enabled_set(ViewPort* vp, bool enabled) {
    blocking("view_port_enabled_set");
    record(enabled ? "view_port_on" : "view_port_off");
    if(vp != &view_port) violate("another ViewPort");
    fake.view_port_enabled = enabled;
}

void view_port_draw_callback_set(ViewPort* vp, ViewPortDrawCallback callback, void* context) {
    if(vp != &view_port) violate("another ViewPort");
    fake.draw_callback = callback;
    fake.draw_context = context;
}

void view_port_input_callback_set(ViewPort* vp, ViewPortInputCallback callback, void* context) {
    if(vp != &view_port) violate("another ViewPort");
    fake.input_callback = callback;
    fake.input_context = context;
}

void view_port_update(ViewPort* vp) {
    blocking("view_port_update");
    record("update");
    if(vp != &view_port) violate("another ViewPort");
    fake.updates++;
}

void gui_add_view_port(Gui* g, ViewPort* vp, GuiLayer layer) {
    blocking("gui_add_view_port");
    record("gui_add");
    if(g != &gui || vp != &view_port || layer != GuiLayerFullscreen) violate("a ViewPort added elsewhere");
    fake.view_port_added = true;
}

void gui_remove_view_port(Gui* g, ViewPort* vp) {
    blocking("gui_remove_view_port");
    record("gui_remove");
    if(g != &gui || vp != &view_port || !fake.view_port_added) violate("a ViewPort removed that isn't there");
    fake.view_port_added = false;
}

// The canvas: what the last draw put on the screen.

void canvas_clear(Canvas* c) {
    if(c != &canvas) violate("another canvas");
    fake.row_count = 0;
    fake.dots = 0;
    fake.dot_x_max = fake.dot_y_max = -1;
}

void canvas_set_font(Canvas* c, Font font) {
    if(c != &canvas) violate("another canvas");
    fake.font = font;
}

size_t fake_text_width(const char* text);

void canvas_draw_str(Canvas* c, int32_t x, int32_t y, const char* str) {
    if(c != &canvas) violate("another canvas");
    if(fake.font != FontSecondary) violate("a row in another font");
    // FontSecondary's glyphs stand 8 pixels above the baseline at most.
    if(x < 0 || x + (int32_t)fake_text_width(str) > 128 || y < 7 || y > 63) {
        violate("a row off the screen at %d,%d: %s", (int)x, (int)y, str);
    }
    if(fake.row_count < 16) {
        snprintf(fake.rows[fake.row_count], sizeof fake.rows[0], "%s", str);
        fake.row_x[fake.row_count] = x;
        fake.row_y[fake.row_count] = y;
    }
    fake.row_count++;
}

// FontSecondary's advance widths, ASCII 32-126 (notes E).
static const uint8_t secondary[95] = {
    2, 2, 4, 6, 6, 8, 7, 2, 4, 4, 6, 6, 3, 6, 2, 8, // space to /
    6, 3, 6, 6, 6, 6, 6, 6, 6, 6, // 0-9
    2, 3, 4, 6, 4, 6, 9, // : to @
    6, 6, 6, 6, 6, 6, 6, 6, 2, 6, 6, 6, 8, 6, 6, 6, 6, 6, 6, 6, 6, 6, 8, 6, 6, 6, // A-Z
    4, 8, 4, 6, 6, 4, // [ to `
    5, 5, 5, 5, 5, 3, 5, 5, 2, 3, 5, 2, 8, 5, 5, 5, 5, 4, 4, 4, 5, 5, 8, 5, 5, 5, // a-z
    4, 2, 4, 7, // { to ~
};

size_t fake_text_width(const char* text) {
    size_t width = 0;
    for(; *text; text++) {
        if(*text >= 32 && *text <= 126) width += secondary[*text - 32];
    }
    return width;
}

size_t canvas_glyph_width(Canvas* c, uint16_t symbol) {
    if(c != &canvas) violate("another canvas");
    if(fake.font != FontSecondary) violate("a width in another font");
    if(symbol < 32 || symbol > 126) return 0;
    return secondary[symbol - 32];
}

void canvas_draw_dot(Canvas* c, int32_t x, int32_t y) {
    if(c != &canvas) violate("another canvas");
    if(x < 0 || x >= 128 || y < 0 || y >= 64) violate("a dot off the screen at %d,%d", (int)x, (int)y);
    fake.dots++;
    if(x > fake.dot_x_max) fake.dot_x_max = x;
    if(y > fake.dot_y_max) fake.dot_y_max = y;
}
