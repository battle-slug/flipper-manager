// The glue's card (plan U5, card.c): raw blocks and presence with
// furi_hal_sd (notes C1, C2).

#include "glue.h"

#include <furi_hal_sd.h>

// One HAL call per action: the HAL itself moves one block per SD command.
// Right before it the pin is checked; with no card no call is made (reader.h).
BotCard glue_card_io(const ReaderAction* action) {
    if(!furi_hal_sd_is_present()) return BotCardRemoved;
    // The block buffer is 32-bit aligned, and each action's data starts at
    // a block in it.
    uint32_t* blocks = (uint32_t*)(void*)action->data;
    FuriStatus status = action->kind == ReaderActionRead ?
                            furi_hal_sd_read_blocks(blocks, action->block, action->count) :
                            furi_hal_sd_write_blocks(blocks, action->block, action->count);
    if(status == FuriStatusOk) return BotCardOk;
    // A call that fails with the card in failed; one whose card left found
    // no card.
    return furi_hal_sd_is_present() ? BotCardFailed : BotCardRemoved;
}

// The capacity in blocks of 512: the HAL counts every card so, high-capacity
// or not (notes C2; furi_hal_sd_info sets logical_block_size to 512). The
// CID's serial number stays here (D3).
uint32_t glue_card_blocks(void) {
    FuriHalSdInfo info;
    if(furi_hal_sd_info(&info) != FuriStatusOk) return 0;
    return info.logical_block_count;
}
