// The USB identity of the SD Card Reader: its descriptors (USB 2.0 9.6) and
// strings, as the bytes that the glue hands to the SDK. One interface of the
// mass storage class, SCSI transparent command set, Bulk-Only Transport, with
// one bulk endpoint each way (BOT 4).

#pragma once

#include <stddef.h>
#include <stdint.h>

#define DESCRIPTORS_VENDOR_ID  0x0483 // STMicroelectronics, in the public usb.ids
#define DESCRIPTORS_PRODUCT_ID 0x5720 // its "Mass Storage Device"

// The configuration, the interface and the endpoints that the descriptors
// describe.
#define DESCRIPTORS_CONFIGURATION 1 // bConfigurationValue
#define DESCRIPTORS_INTERFACE     0 // bInterfaceNumber
#define DESCRIPTORS_ENDPOINT_IN   0x81 // Bulk-In, endpoint 1
#define DESCRIPTORS_ENDPOINT_OUT  0x02 // Bulk-Out, endpoint 2
// wMaxPacketSize of both bulk endpoints: 64 bytes, the largest that USB 2.0
// 5.8.3 allows a full-speed bulk endpoint. Data moves in packets of this size.
#define DESCRIPTORS_PACKET_SIZE 64

// The strings (decision D3). Fixed texts, so none holds a name or an ID. The
// serial number has at least 12 characters from 0-9 and A-F (BOT 4.1.1, 4.1.2).
#define DESCRIPTORS_MANUFACTURER "Flipper Devices Inc."
#define DESCRIPTORS_PRODUCT      "SD Card Reader"
#define DESCRIPTORS_SERIAL       "000000000001"

#define DESCRIPTORS_DEVICE_SIZE        18
#define DESCRIPTORS_CONFIGURATION_SIZE 32

// The device descriptor, whose string indices 1, 2 and 3 are the
// manufacturer, the product and the serial number.
extern const uint8_t descriptors_device[DESCRIPTORS_DEVICE_SIZE];
// The configuration descriptor, followed by those of its interface and its two
// endpoints, as a Get Descriptor for the configuration returns them (9.4.3).
extern const uint8_t descriptors_configuration[DESCRIPTORS_CONFIGURATION_SIZE];

// descriptors_string writes text, which is ASCII, as a string descriptor
// (9.6.7). It returns the descriptor's length, or 0 if it doesn't fit in size
// bytes or in its one-byte bLength, and then writes nothing.
size_t descriptors_string(uint8_t* descriptor, size_t size, const char* text);
