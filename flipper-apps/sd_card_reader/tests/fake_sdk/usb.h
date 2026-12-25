// A fake of the USB core library's device API that the glue uses (decision
// D10), written by hand to the signatures of the pinned SDK's usbd_core.h and
// usb_std.h. In the SDK the endpoint and registration calls are inline; here
// they are functions of the fake, which models single-buffered endpoints as
// the firmware notes describe them (B3-B5).

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

// The core's events (usbd_core.h).
#define usbd_evt_reset   0
#define usbd_evt_sof     1
#define usbd_evt_susp    2
#define usbd_evt_wkup    3
#define usbd_evt_eptx    4
#define usbd_evt_eprx    5
#define usbd_evt_epsetup 6
#define usbd_evt_error   7
#define usbd_evt_count   8

// Endpoint types (usb_std.h), and the standard request the glue answers.
#define USB_EPTYPE_BULK       0x02
#define USB_STD_GET_INTERFACE 0x0A

typedef enum _usbd_respond {
    usbd_fail,
    usbd_ack,
    usbd_nak,
} usbd_respond;

typedef struct _usbd_device usbd_device;

typedef struct {
    uint8_t bmRequestType;
    uint8_t bRequest;
    uint16_t wValue;
    uint16_t wIndex;
    uint16_t wLength;
    uint8_t data[];
} usbd_ctlreq;

typedef struct {
    void* data_buf;
    void* data_ptr;
    uint16_t data_count;
    uint16_t data_maxsize;
    uint8_t ep0size;
    uint8_t device_cfg;
    volatile uint8_t device_state;
    uint8_t control_state;
} usbd_status;

typedef void (*usbd_evt_callback)(usbd_device* dev, uint8_t event, uint8_t ep);
typedef void (*usbd_rqc_callback)(usbd_device* dev, usbd_ctlreq* req);
typedef usbd_respond (*usbd_ctl_callback)(usbd_device* dev, usbd_ctlreq* req, usbd_rqc_callback* callback);
typedef usbd_respond (*usbd_cfg_callback)(usbd_device* dev, uint8_t cfg);

struct _usbd_device {
    const void* driver;
    usbd_ctl_callback control_callback;
    usbd_rqc_callback complete_callback;
    usbd_cfg_callback config_callback;
    void* descriptor_callback;
    usbd_evt_callback events[usbd_evt_count];
    usbd_evt_callback endpoint[8];
    usbd_status status;
};

// The standard device descriptor's type; the glue only points at its bytes.
struct usb_device_descriptor;

void usbd_reg_control(usbd_device* dev, usbd_ctl_callback callback);
void usbd_reg_config(usbd_device* dev, usbd_cfg_callback callback);
void usbd_reg_endpoint(usbd_device* dev, uint8_t ep, usbd_evt_callback callback);
void usbd_reg_event(usbd_device* dev, uint8_t evt, usbd_evt_callback callback);
bool usbd_ep_config(usbd_device* dev, uint8_t ep, uint8_t eptype, uint16_t epsize);
void usbd_ep_deconfig(usbd_device* dev, uint8_t ep);
int32_t usbd_ep_write(usbd_device* dev, uint8_t ep, const void* buf, uint16_t blen);
int32_t usbd_ep_read(usbd_device* dev, uint8_t ep, void* buf, uint16_t blen);
void usbd_ep_stall(usbd_device* dev, uint8_t ep);
void usbd_ep_unstall(usbd_device* dev, uint8_t ep);
uint8_t usbd_connect(usbd_device* dev, bool connect);
