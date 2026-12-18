// The memory card: a test double of the SD card behind the transport's card
// calls. Its blocks live in memory. A test can make chosen blocks fail and
// take the card out, and it can say what a write may put where: the card
// counts every write outside the command's range, or of other bytes than the
// host's for that block, and every call past its end.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#include "../core/bot.h"

#define MEM_CARD_BLOCKS 2048 // 1 MiB at most

typedef struct {
    uint32_t blocks; // the card's size, at most MEM_CARD_BLOCKS
    uint8_t data[MEM_CARD_BLOCKS * BOT_BLOCK_SIZE];
    // Blocks that fail. Like the SD driver, a call moves one block after
    // another: a write puts the blocks before the failing one on the card,
    // and a read fills the buffer with them, and then the call fails.
    bool fail_read[MEM_CARD_BLOCKS], fail_write[MEM_CARD_BLOCKS];
    bool removed; // no card: each call ends BotCardRemoved and changes nothing
    unsigned reads, writes; // calls
    // The host's data that a write may put on blocks expect_lba to
    // expect_lba + expect_count - 1, or NULL for none.
    const uint8_t* expect;
    uint32_t expect_lba, expect_count;
    // Blocks written outside that range or with other bytes, and calls that
    // reach past the card's end.
    unsigned wrong;
} MemCard;

// mem_card_init makes a card of blocks blocks, each byte as mem_card_byte
// says, with no failing block.
void mem_card_init(MemCard* card, uint32_t blocks);
// mem_card_byte is byte at of block lba on a new card.
uint8_t mem_card_byte(uint32_t lba, uint32_t at);
// mem_card_call carries out a read or a write of count blocks from lba on
// card, a MemCard, with the transport's buffer data, and says how it ended.
BotCard mem_card_call(void* card, BotActionKind kind, uint32_t lba, uint32_t count, uint8_t* data);
