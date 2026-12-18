#include "bot.h"

#include <string.h>

#define CBW_SIGNATURE 0x43425355u
#define CSW_SIGNATURE 0x53425355u

// put_le32 writes a number least significant byte first, whatever the byte
// order of the processor.
static void put_le32(uint8_t* bytes, uint32_t value) {
    bytes[0] = (uint8_t)value;
    bytes[1] = (uint8_t)(value >> 8);
    bytes[2] = (uint8_t)(value >> 16);
    bytes[3] = (uint8_t)(value >> 24);
}

// get_le32 reads a number least significant byte first, whatever the byte
// order of the processor.
static uint32_t get_le32(const uint8_t* bytes) {
    return (uint32_t)bytes[0] | (uint32_t)bytes[1] << 8 | (uint32_t)bytes[2] << 16 |
           (uint32_t)bytes[3] << 24;
}

BotCbwCheck bot_cbw_parse(BotCbw* cbw, const uint8_t* bytes, size_t size) {
    if(size != BOT_CBW_SIZE || get_le32(bytes) != CBW_SIGNATURE) return BotCbwInvalid;
    *cbw = (BotCbw){.tag = get_le32(bytes + 4), .length = get_le32(bytes + 8)};
    uint8_t flags = bytes[12], lun = bytes[13], cb_length = bytes[14];
    if(cbw->length > 0) cbw->data = (flags & 0x80) ? BotDataIn : BotDataOut;
    // Bits 5 to 0 of the flags and the high bits of the LUN and the CB length
    // are reserved. Bit 6 of the flags is obsolete, which isn't reserved.
    if((flags & 0x3f) != 0 || lun != 0 || cb_length < 1 || cb_length > BOT_CB_SIZE) {
        return BotCbwNotMeaningful;
    }
    cbw->cb_length = cb_length;
    memcpy(cbw->cb, bytes + 15, cb_length);
    return BotCbwMeaningful;
}

bool bot_csw_build(uint8_t csw[BOT_CSW_SIZE], uint32_t tag, uint32_t residue, BotStatus status) {
    if(status > BotStatusPhaseError) return false;
    put_le32(csw, CSW_SIGNATURE);
    put_le32(csw + 4, tag);
    put_le32(csw + 8, residue);
    csw[12] = (uint8_t)status;
    return true;
}
