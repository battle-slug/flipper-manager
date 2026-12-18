// The glue's USB part (plan U5, usb.c): the app's USB mode, whose callbacks
// only raise the worker's flags (notes A8), and the worker's endpoint and
// mode calls.

#include "glue.h"

#include <string.h>

// The App of the running mode. The core library's callbacks get no context,
// so init keeps it; only USB callbacks read it.
static App* usb_app;

static void usb_flag(uint32_t flag) {
    furi_thread_flags_set(usb_app->worker_id, flag);
}

// usb_gone: the endpoints are gone, through a bus reset, the configuration
// set to 0, or deinit (reader.h: each is ReaderEventBusReset).
static void usb_gone(void) {
    usb_app->session = ((usb_app->session >> 1) + 1) << 1;
    usb_flag(GlueFlagBusReset);
}

// The configuration callback, on SET_CONFIGURATION in the interrupt (notes
// B2). The endpoints are freed first, so that a configuration on top of
// another leaks no buffer memory; then both are configured single-buffered
// (B3, B8). Any value but 0 and 1 is a request error, which the library
// stalls.
static usbd_respond usb_config(usbd_device* dev, uint8_t cfg) {
    if(cfg > DESCRIPTORS_CONFIGURATION) return usbd_fail;
    usbd_ep_deconfig(dev, DESCRIPTORS_ENDPOINT_IN);
    usbd_ep_deconfig(dev, DESCRIPTORS_ENDPOINT_OUT);
    if(cfg == 0) {
        usb_gone();
        return usbd_ack;
    }
    if(!usbd_ep_config(dev, DESCRIPTORS_ENDPOINT_IN, USB_EPTYPE_BULK, DESCRIPTORS_PACKET_SIZE) ||
       !usbd_ep_config(dev, DESCRIPTORS_ENDPOINT_OUT, USB_EPTYPE_BULK, DESCRIPTORS_PACKET_SIZE)) {
        usbd_ep_deconfig(dev, DESCRIPTORS_ENDPOINT_IN);
        usbd_ep_deconfig(dev, DESCRIPTORS_ENDPOINT_OUT);
        return usbd_fail;
    }
    usb_app->session = (((usb_app->session >> 1) + 1) << 1) | 1;
    usb_flag(GlueFlagConfigured);
    return usbd_ack;
}

// The endpoint callback, in the interrupt: a Bulk-Out packet waits, or a
// Bulk-In packet went out (notes B3, B4).
static void usb_endpoint(usbd_device* dev, uint8_t event, uint8_t ep) {
    (void)dev;
    (void)ep;
    if(event == usbd_evt_eprx) {
        usb_app->rx_session = usb_app->session;
        usb_flag(GlueFlagReceived);
    } else {
        usb_app->tx_count++;
        usb_flag(GlueFlagSent);
    }
}

// A Clear Feature HALT of a bulk endpoint, carried out in its own request
// (notes Q1), before the host's next packet: the halt of a reset recovery
// stays until the recovery's Bulk-Only reset (BOT 5.3.4, 6.6.1), and any other
// clear takes the halt off and the data toggle back to DATA0 (USB 2.0 9.4.5),
// an unread Bulk-Out packet going with it (B5). Either way the worker hears of
// it, so that the transport can halt the endpoint again.
static usbd_respond usb_clear_halt(usbd_device* dev, uint8_t ep, uint32_t flag) {
    if(!GLUE_LIVE(usb_app->session) || usb_app->recovery != usb_app->session) {
        usbd_ep_unstall(dev, ep);
        if(ep == DESCRIPTORS_ENDPOINT_OUT) usb_app->rx_session = 0;
    }
    usb_flag(flag);
    return usbd_ack;
}

// The control callback sees every setup packet before the library (notes
// B6). It answers the reader's own requests, and fails the rest, so that the
// library and the HAL handle them: GET_DESCRIPTOR among them, which the HAL's
// watchdog waits for (A6).
static usbd_respond usb_control(usbd_device* dev, usbd_ctlreq* req, usbd_rqc_callback* callback) {
    (void)callback;
    const uint8_t setup[BOT_SETUP_SIZE] = {
        req->bmRequestType,
        req->bRequest,
        (uint8_t)req->wValue,
        (uint8_t)(req->wValue >> 8),
        (uint8_t)req->wIndex,
        (uint8_t)(req->wIndex >> 8),
        (uint8_t)req->wLength,
        (uint8_t)(req->wLength >> 8),
    };
    switch(reader_setup(setup)) {
    case ReaderSetupMaxLun:
        // The library offers its whole buffer until told less (B6).
        req->data[0] = BOT_MAX_LUN;
        dev->status.data_count = 1;
        return usbd_ack;
    case ReaderSetupReset:
        usb_app->recovery = 0;
        usb_app->resets++;
        usb_flag(GlueFlagReset);
        return usbd_ack;
    case ReaderSetupClearHaltIn:
        return usb_clear_halt(dev, DESCRIPTORS_ENDPOINT_IN, GlueFlagClearIn);
    case ReaderSetupClearHaltOut:
        return usb_clear_halt(dev, DESCRIPTORS_ENDPOINT_OUT, GlueFlagClearOut);
    default:
        break;
    }
    // GET_INTERFACE, which the library stalls: once configured, the one
    // interface's only setting (notes B6; USB 2.0 9.4.4).
    if(GLUE_LIVE(usb_app->session) && memcmp(setup, (uint8_t[]){0x81, USB_STD_GET_INTERFACE, 0, 0, 0, 0, 1, 0}, 8) == 0) {
        req->data[0] = 0;
        dev->status.data_count = 1;
        return usbd_ack;
    }
    return usbd_fail;
}

// init runs in the UsbDriver thread at the switch, and again at each re-init
// of the HAL's watchdog (notes A2, A6). Callback slots outlive modes, so it
// clears those it doesn't use (B7), and it attaches the device itself (A2).
static void usb_init(usbd_device* dev, FuriHalUsbInterface* intf, void* ctx) {
    (void)intf;
    usb_app = ctx;
    usb_app->dev = dev;
    usb_app->session &= ~1u;
    usbd_reg_control(dev, usb_control);
    usbd_reg_config(dev, usb_config);
    for(uint8_t ep = 1; ep < 8; ep++) usbd_reg_endpoint(dev, ep, NULL);
    usbd_reg_endpoint(dev, DESCRIPTORS_ENDPOINT_IN, usb_endpoint);
    usbd_reg_endpoint(dev, DESCRIPTORS_ENDPOINT_OUT, usb_endpoint);
    usbd_reg_event(dev, usbd_evt_sof, NULL);
    usbd_reg_event(dev, usbd_evt_error, NULL);
    usbd_connect(dev, true);
}

// deinit, in the UsbDriver thread, when another mode takes over or the HAL
// re-inits ours: it clears every callback it registered (notes B3), and the
// worker hears of it as a bus reset.
static void usb_deinit(usbd_device* dev) {
    FURI_CRITICAL_ENTER();
    usbd_ep_deconfig(dev, DESCRIPTORS_ENDPOINT_IN);
    usbd_ep_deconfig(dev, DESCRIPTORS_ENDPOINT_OUT);
    FURI_CRITICAL_EXIT();
    usbd_reg_control(dev, NULL);
    usbd_reg_config(dev, NULL);
    usbd_reg_endpoint(dev, DESCRIPTORS_ENDPOINT_IN, NULL);
    usbd_reg_endpoint(dev, DESCRIPTORS_ENDPOINT_OUT, NULL);
    usb_gone();
}

static void usb_event(usbd_device* dev) {
    (void)dev;
}

// The state callback: in the interrupt, or for a suspend also in the
// UsbDriver thread (notes A6, A8). A bus reset ends the session; suspend
// and wakeup say whether USB sleeps; a descriptor request is the HAL's.
void glue_usb_state(FuriHalUsbStateEvent state, void* context) {
    (void)context;
    if(state == FuriHalUsbStateEventReset) {
        usb_gone();
    } else if(state != FuriHalUsbStateEventDescriptorRequest) {
        usb_app->asleep = state == FuriHalUsbStateEventSuspend;
        usb_flag(GlueFlagSleep);
    }
}

// The strings, as string descriptors (USB 2.0 9.6.7): 2 bytes, then 2 a
// character. The HAL serves the descriptors from these pointers, with no
// copy, so they are static (notes A2).
static uint8_t usb_manufacturer[2 + 2 * (sizeof DESCRIPTORS_MANUFACTURER - 1)];
static uint8_t usb_product[2 + 2 * (sizeof DESCRIPTORS_PRODUCT - 1)];
static uint8_t usb_serial[2 + 2 * (sizeof DESCRIPTORS_SERIAL - 1)];

FuriHalUsbInterface glue_usb = {
    .init = usb_init,
    .deinit = usb_deinit,
    .wakeup = usb_event,
    .suspend = usb_event,
    // The HAL only reads them.
    .dev_descr = (struct usb_device_descriptor*)(uintptr_t)descriptors_device,
    .str_manuf_descr = usb_manufacturer,
    .str_prod_descr = usb_product,
    .str_serial_descr = usb_serial,
    .cfg_descr = (void*)(uintptr_t)descriptors_configuration,
};

// The worker's side. Each endpoint call, with the check of the session that
// allows it, runs in a critical section: no USB interrupt can reset or
// reconfigure the endpoint in the middle (notes B8).

// usable: the endpoints exist, in the session that the reader knows, with no
// Bulk-Only reset since that it hasn't had. A halt, a packet or a read that
// the transport asked for before belongs to a command that is over: it would
// halt, answer or eat the host's next one (reader.h).
static bool usable(const App* app) {
    return GLUE_LIVE(app->session) && app->session == app->session_seen && app->resets == app->resets_seen;
}

void glue_usb_session(App* app) {
    app->session_seen = app->session;
    app->rx_armed = app->tx_armed = false;
}

void glue_usb_reset(App* app) {
    app->resets_seen = app->resets;
    if(app->tx_armed) glue_usb_unstall(app, DESCRIPTORS_ENDPOINT_IN);
}

void glue_usb_receive(App* app, uint8_t* data, uint32_t size) {
    app->rx_armed = true;
    app->rx_data = data;
    app->rx_size = size;
}

bool glue_usb_read(App* app, uint32_t* size) {
    if(!app->rx_armed) return false;
    int32_t got = -1;
    FURI_CRITICAL_ENTER();
    // Only a packet that its callback marked in this session (B8).
    if(usable(app) && app->rx_session == app->session) {
        app->rx_session = 0;
        got = usbd_ep_read(app->dev, DESCRIPTORS_ENDPOINT_OUT, app->packet, sizeof app->packet);
    }
    FURI_CRITICAL_EXIT();
    if(got < 0) return false;
    app->rx_armed = false;
    *size = (uint32_t)got;
    memcpy(app->rx_data, app->packet, *size < app->rx_size ? *size : app->rx_size);
    return true;
}

bool glue_usb_send(App* app, const uint8_t* data, uint32_t size) {
    // The driver doesn't check the length (B4).
    if(size > DESCRIPTORS_PACKET_SIZE) return false;
    int32_t sent = 0;
    bool live;
    FURI_CRITICAL_ENTER();
    live = usable(app);
    if(live) {
        sent = usbd_ep_write(app->dev, DESCRIPTORS_ENDPOINT_IN, data, (uint16_t)size);
        app->tx_mark = app->tx_count;
    }
    FURI_CRITICAL_EXIT();
    if(sent < 0) return false;
    app->tx_armed = live;
    return true;
}

bool glue_usb_sent(App* app) {
    if(!app->tx_armed || app->tx_count == app->tx_mark) return false;
    app->tx_armed = false;
    return true;
}

void glue_usb_stall(App* app, uint8_t ep) {
    FURI_CRITICAL_ENTER();
    if(usable(app)) {
        usbd_ep_stall(app->dev, ep);
        app->recovery = app->session;
        if(ep == DESCRIPTORS_ENDPOINT_OUT) app->rx_session = 0;
        // The queued packet never goes, and the next reset keeps the halt.
        if(ep == DESCRIPTORS_ENDPOINT_IN) app->tx_armed = false;
    }
    FURI_CRITICAL_EXIT();
}

void glue_usb_unstall(App* app, uint8_t ep) {
    FURI_CRITICAL_ENTER();
    if(usable(app)) {
        usbd_ep_unstall(app->dev, ep);
        if(ep == DESCRIPTORS_ENDPOINT_OUT) app->rx_session = 0;
        if(ep == DESCRIPTORS_ENDPOINT_IN) app->tx_armed = false;
    }
    FURI_CRITICAL_EXIT();
}

// USB's mode. Every furi_hal_usb_* call blocks, and a switch takes at least
// 0.5 s, so all of them are the worker's (notes A3).

void glue_usb_save(App* app) {
    FuriHalUsbInterface* mode = furi_hal_usb_get_config();
    if(mode != &glue_usb) app->saved = mode;
}

bool glue_usb_switch(App* app) {
    descriptors_string(usb_manufacturer, sizeof usb_manufacturer, DESCRIPTORS_MANUFACTURER);
    descriptors_string(usb_product, sizeof usb_product, DESCRIPTORS_PRODUCT);
    descriptors_string(usb_serial, sizeof usb_serial, DESCRIPTORS_SERIAL);
    if(!furi_hal_usb_set_config(&glue_usb, app)) return false;
    // Only now: the old mode's suspend during the switch is not the host's
    // (reader.h; notes A6).
    furi_hal_usb_set_state_callback(glue_usb_state, app);
    app->state_set = true;
    return true;
}

LendUsb glue_usb_check(App* app) {
    (void)app;
    if(furi_hal_usb_get_config() != &glue_usb) return LendUsbOther;
    return furi_hal_usb_is_locked() ? LendUsbOurs : LendUsbUnlocked;
}

// usb_quiet clears the state callback, a single global slot that would
// call into the app after it ends (notes A6, F2).
static void usb_quiet(App* app) {
    if(!app->state_set) return;
    furi_hal_usb_set_state_callback(NULL, NULL);
    app->state_set = false;
}

// usb_back switches to the saved mode; a lock refuses it, so a refusal is
// followed by an unlock and one more try (notes A3).
static void usb_back(App* app) {
    if(furi_hal_usb_set_config(app->saved, NULL)) return;
    furi_hal_usb_unlock();
    furi_hal_usb_set_config(app->saved, NULL);
}

void glue_usb_restore(App* app) {
    usb_quiet(app);
    usb_back(app);
}

void glue_usb_finish(App* app) {
    usb_quiet(app);
    if(furi_hal_usb_get_config() != &glue_usb) return;
    furi_hal_usb_unlock();
    usb_back(app);
}
