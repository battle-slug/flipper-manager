// The wrappers of USB Mass Storage Class Bulk-Only Transport 1.0 (BOT): the
// command block wrapper (CBW) that the host sends, and the command status
// wrapper (CSW) that the device answers with. Their fields are little endian.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define BOT_CBW_SIZE 31
#define BOT_CSW_SIZE 13
#define BOT_CB_SIZE  16

// What a CBW is worth (BOT 6.2). The device may only run a meaningful one.
// Whether it came at the right time, after a CSW or a reset, is up to the
// transport.
typedef enum {
    // Not 31 bytes, or not the signature 43425355h (6.2.1).
    BotCbwInvalid,
    // A reserved bit set, a LUN other than 0, or a CB length outside 1-16 (6.2.2).
    BotCbwNotMeaningful,
    BotCbwMeaningful,
} BotCbwCheck;

// The data that the host expects (5.1).
typedef enum {
    BotDataNone, // dCBWDataTransferLength is 0: the direction bit doesn't count
    BotDataIn, // from the device to the host
    BotDataOut, // from the host to the device
} BotData;

typedef struct {
    uint32_t tag; // only to be copied into the CSW (6.2)
    uint32_t length; // dCBWDataTransferLength
    BotData data;
    uint8_t cb_length; // 1 to 16 in a meaningful CBW, otherwise 0
    uint8_t cb[BOT_CB_SIZE]; // the command block; bytes past cb_length are 0
} BotCbw;

// The status of a CSW (5.2). Values from 3 on are reserved.
typedef enum {
    BotStatusPassed = 0,
    BotStatusFailed = 1,
    BotStatusPhaseError = 2,
} BotStatus;

// bot_cbw_parse checks what the host sent. For a valid CBW it fills cbw: all of
// it if the CBW is meaningful, otherwise all but the command block. An invalid
// CBW leaves cbw as it was.
BotCbwCheck bot_cbw_parse(BotCbw* cbw, const uint8_t* bytes, size_t size);

// bot_csw_build writes a CSW. It refuses a reserved status and then writes
// nothing.
bool bot_csw_build(uint8_t csw[BOT_CSW_SIZE], uint32_t tag, uint32_t residue, BotStatus status);
