// The USB descriptors and strings, field by field from USB 2.0 9.6 and BOT 4.
// Expected bytes are written out as the specification lays them out, never
// computed. Multi-byte fields are little endian (USB 2.0 8.1).

#include <string.h>

#include "../core/descriptors.h"
#include "check.h"

// USB 2.0 9.6.1, table 9-8.
TEST(usb_9_6_1_device_descriptor) {
    static const uint8_t want[DESCRIPTORS_DEVICE_SIZE] = {
        0x12, // bLength: 18
        0x01, // bDescriptorType: DEVICE (table 9-5)
        0x00, 0x02, // bcdUSB: 2.00
        0x00, // bDeviceClass: the class is the interface's (BOT 4.1)
        0x00, // bDeviceSubClass
        0x00, // bDeviceProtocol
        0x08, // bMaxPacketSize0: the firmware's control endpoint has 8 bytes
        0x83, 0x04, // idVendor: 0483h
        0x20, 0x57, // idProduct: 5720h
        0x10, 0x00, // bcdDevice: release 0.1.0
        0x01, // iManufacturer
        0x02, // iProduct
        0x03, // iSerialNumber: never 0 (BOT 4.1.1)
        0x01, // bNumConfigurations
    };
    CHECK_BYTES(descriptors_device, want, DESCRIPTORS_DEVICE_SIZE);
}

// USB 2.0 9.6.3, 9.6.5 and 9.6.6 (tables 9-10, 9-12 and 9-13), in the order
// that 9.4.3 gives them: the configuration, its interface, then its endpoints.
TEST(usb_9_6_3_configuration_interface_and_bulk_endpoints) {
    static const uint8_t want[DESCRIPTORS_CONFIGURATION_SIZE] = {
        // the configuration
        0x09, // bLength
        0x02, // bDescriptorType: CONFIGURATION
        0x20, 0x00, // wTotalLength: 32, all four descriptors
        0x01, // bNumInterfaces
        0x01, // bConfigurationValue
        0x00, // iConfiguration: no string
        0x80, // bmAttributes: D7 set as 9.6.3 asks, bus powered, no remote wakeup
        0xfa, // bMaxPower: 500 mA, in units of 2 mA
        // the interface
        0x09, // bLength
        0x04, // bDescriptorType: INTERFACE
        0x00, // bInterfaceNumber
        0x00, // bAlternateSetting
        0x02, // bNumEndpoints: Bulk-In and Bulk-Out (BOT 4.3)
        0x08, // bInterfaceClass: mass storage
        0x06, // bInterfaceSubClass: SCSI transparent command set
        0x50, // bInterfaceProtocol: Bulk-Only Transport
        0x00, // iInterface: no string
        // Bulk-In (BOT 4.4)
        0x07, // bLength
        0x05, // bDescriptorType: ENDPOINT
        0x81, // bEndpointAddress: endpoint 1, IN
        0x02, // bmAttributes: bulk
        0x40, 0x00, // wMaxPacketSize: 64, the largest at full speed (USB 2.0 5.8.3)
        0x00, // bInterval: unused for full-speed bulk endpoints
        // Bulk-Out (BOT 4.5)
        0x07, // bLength
        0x05, // bDescriptorType: ENDPOINT
        0x02, // bEndpointAddress: endpoint 2, OUT
        0x02, // bmAttributes: bulk
        0x40, 0x00, // wMaxPacketSize: 64
        0x00, // bInterval
    };
    CHECK_BYTES(descriptors_configuration, want, DESCRIPTORS_CONFIGURATION_SIZE);
}

// The constants that the transport and the glue take from the descriptors.
TEST(usb_9_6_constants_match_the_descriptors) {
    CHECK_EQ(DESCRIPTORS_PACKET_SIZE, 64);
    CHECK_EQ(DESCRIPTORS_INTERFACE, 0);
    CHECK_EQ(DESCRIPTORS_ENDPOINT_IN, 0x81);
    CHECK_EQ(DESCRIPTORS_ENDPOINT_OUT, 0x02);
    CHECK_EQ(DESCRIPTORS_CONFIGURATION, 1);
}

// Decision D3: the strings are fixed texts, so none can hold a name or an ID.
TEST(usb_strings_are_fixed_texts) {
    CHECK(strcmp(DESCRIPTORS_MANUFACTURER, "Flipper Devices Inc.") == 0);
    CHECK(strcmp(DESCRIPTORS_PRODUCT, "SD Card Reader") == 0);
    CHECK(strcmp(DESCRIPTORS_SERIAL, "000000000001") == 0);
}

// BOT 4.1.1 and 4.1.2: the serial number has at least 12 characters, each
// one of 0-9 and A-F.
TEST(bot_4_1_serial_number_has_12_hex_digits) {
    const char* serial = DESCRIPTORS_SERIAL;
    CHECK(strlen(serial) >= 12);
    for(const char* c = serial; *c; c++) {
        CHECK((*c >= '0' && *c <= '9') || (*c >= 'A' && *c <= 'F'));
    }
}

// USB 2.0 9.6.7, table 9-16: bLength, bDescriptorType STRING, then the text
// in UTF-16LE, without a terminating zero.
TEST(usb_9_6_7_string_descriptor) {
    static const uint8_t want[26] = {
        0x1a, 0x03, // bLength 26, STRING
        '0', 0, '0', 0, '0', 0, '0', 0, '0', 0, '0', 0,
        '0', 0, '0', 0, '0', 0, '0', 0, '0', 0, '1', 0,
    };
    uint8_t descriptor[64];
    memset(descriptor, 0xaa, sizeof descriptor);
    CHECK_EQ(descriptors_string(descriptor, sizeof descriptor, DESCRIPTORS_SERIAL), 26);
    CHECK_BYTES(descriptor, want, sizeof want);
    CHECK_EQ(descriptor[26], 0xaa);
}

// Each of the three strings, character by character.
TEST(usb_9_6_7_every_string_in_utf16le) {
    static const char* const texts[] = {"Flipper Devices Inc.", "SD Card Reader", "000000000001"};
    const char* const strings[] = {DESCRIPTORS_MANUFACTURER, DESCRIPTORS_PRODUCT, DESCRIPTORS_SERIAL};
    for(size_t i = 0; i < 3; i++) {
        test_row(texts[i]);
        uint8_t descriptor[256];
        size_t length = strlen(texts[i]);
        CHECK_EQ(descriptors_string(descriptor, sizeof descriptor, strings[i]), 2 + 2 * length);
        CHECK_EQ(descriptor[0], 2 + 2 * length);
        CHECK_EQ(descriptor[1], 0x03);
        for(size_t c = 0; c < length; c++) {
            CHECK_EQ(descriptor[2 + 2 * c], (uint8_t)texts[i][c]);
            CHECK_EQ(descriptor[3 + 2 * c], 0);
        }
    }
}

// A descriptor that doesn't fit the caller's buffer, or the one byte of
// bLength, is not written at all.
TEST(usb_9_6_7_string_that_does_not_fit) {
    static char text[128];
    memset(text, 'A', 127);
    static const struct {
        const char* name;
        size_t chars, size, want;
    } rows[] = {
        {"exactly the buffer", 12, 26, 26},
        {"one byte short", 12, 25, 0},
        {"an empty buffer", 1, 0, 0},
        {"126 characters, bLength 254", 126, 300, 254},
        {"127 characters, past bLength", 127, 300, 0},
        {"no text", 0, 2, 2},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        uint8_t descriptor[300], untouched[300];
        memset(descriptor, 0xaa, sizeof descriptor);
        memset(untouched, 0xaa, sizeof untouched);
        text[rows[i].chars] = '\0';
        CHECK_EQ(descriptors_string(descriptor, rows[i].size, text), rows[i].want);
        if(rows[i].want == 0) CHECK_BYTES(descriptor, untouched, sizeof descriptor);
        text[rows[i].chars] = 'A';
    }
}
