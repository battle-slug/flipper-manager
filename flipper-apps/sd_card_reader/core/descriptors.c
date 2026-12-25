#include "descriptors.h"

#include <string.h>

// The bytes of a 16-bit field, least significant first (USB 2.0 8.1).
#define LE16(value) (uint8_t)((value) & 0xff), (uint8_t)((value) >> 8)

const uint8_t descriptors_device[DESCRIPTORS_DEVICE_SIZE] = {
    DESCRIPTORS_DEVICE_SIZE,
    0x01, // DEVICE
    LE16(0x0200), // USB 2.0
    0x00, // the class, subclass and protocol are the interface's
    0x00,
    0x00,
    8, // the control endpoint's size: firmware 1.5.1 sets up 8 bytes
    LE16(DESCRIPTORS_VENDOR_ID),
    LE16(DESCRIPTORS_PRODUCT_ID),
    LE16(0x0010), // release 0.1.0, as the INQUIRY revision "0.1"
    1, // the manufacturer's string
    2, // the product's string
    3, // the serial number's string
    1, // one configuration
};

const uint8_t descriptors_configuration[DESCRIPTORS_CONFIGURATION_SIZE] = {
    9,
    0x02, // CONFIGURATION
    LE16(DESCRIPTORS_CONFIGURATION_SIZE),
    1, // one interface
    DESCRIPTORS_CONFIGURATION,
    0, // no string
    0x80, // bus powered, no remote wakeup; bit 7 is always set
    250, // 500 mA, in units of 2 mA
    9,
    0x04, // INTERFACE
    DESCRIPTORS_INTERFACE,
    0, // the only alternate setting
    2, // two endpoints
    0x08, // mass storage
    0x06, // SCSI transparent command set
    0x50, // Bulk-Only Transport
    0, // no string
    7,
    0x05, // ENDPOINT
    DESCRIPTORS_ENDPOINT_IN,
    0x02, // bulk
    LE16(DESCRIPTORS_PACKET_SIZE),
    0, // no interval for bulk
    7,
    0x05, // ENDPOINT
    DESCRIPTORS_ENDPOINT_OUT,
    0x02, // bulk
    LE16(DESCRIPTORS_PACKET_SIZE),
    0,
};

size_t descriptors_string(uint8_t* descriptor, size_t size, const char* text) {
    size_t length = 2 + 2 * strlen(text);
    if(length > size || length > 0xff) return 0;
    descriptor[0] = (uint8_t)length;
    descriptor[1] = 0x03; // STRING
    for(size_t i = 2; i < length; i += 2) {
        descriptor[i] = (uint8_t)text[i / 2 - 1];
        descriptor[i + 1] = 0;
    }
    return length;
}
