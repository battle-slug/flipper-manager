// A fake of furi_hal_usb (decision D10), written by hand to the signatures of
// the pinned SDK's targets/furi_hal_include/furi_hal_usb.h.

#pragma once

#include "usb.h"

typedef struct FuriHalUsbInterface FuriHalUsbInterface;

struct FuriHalUsbInterface {
    void (*init)(usbd_device* dev, FuriHalUsbInterface* intf, void* ctx);
    void (*deinit)(usbd_device* dev);
    void (*wakeup)(usbd_device* dev);
    void (*suspend)(usbd_device* dev);
    struct usb_device_descriptor* dev_descr;
    void* str_manuf_descr;
    void* str_prod_descr;
    void* str_serial_descr;
    void* cfg_descr;
};

typedef enum {
    FuriHalUsbStateEventReset,
    FuriHalUsbStateEventWakeup,
    FuriHalUsbStateEventSuspend,
    FuriHalUsbStateEventDescriptorRequest,
} FuriHalUsbStateEvent;

typedef void (*FuriHalUsbStateCallback)(FuriHalUsbStateEvent state, void* context);

bool furi_hal_usb_set_config(FuriHalUsbInterface* new_if, void* ctx);
FuriHalUsbInterface* furi_hal_usb_get_config(void);
void furi_hal_usb_lock(void);
void furi_hal_usb_unlock(void);
bool furi_hal_usb_is_locked(void);
void furi_hal_usb_set_state_callback(FuriHalUsbStateCallback cb, void* ctx);
