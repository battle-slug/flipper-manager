#include "mem_card.h"

#include <string.h>

#define BLOCK BOT_BLOCK_SIZE

uint8_t mem_card_byte(uint32_t lba, uint32_t at) {
    return (uint8_t)(lba * 29 + at * 11 + 3);
}

void mem_card_init(MemCard* card, uint32_t blocks) {
    memset(card, 0, sizeof *card);
    card->blocks = blocks;
    for(uint32_t lba = 0; lba < blocks; lba++) {
        for(uint32_t at = 0; at < BLOCK; at++) card->data[lba * BLOCK + at] = mem_card_byte(lba, at);
    }
}

// allowed says whether a write may put this block on the card.
static bool allowed(const MemCard* card, uint32_t lba, const uint8_t* block) {
    if(!card->expect || lba < card->expect_lba || lba - card->expect_lba >= card->expect_count) return false;
    return memcmp(block, card->expect + (lba - card->expect_lba) * BLOCK, BLOCK) == 0;
}

BotCard mem_card_call(void* context, BotActionKind kind, uint32_t lba, uint32_t count, uint8_t* data) {
    MemCard* card = context;
    bool write = kind == BotActionWrite;
    if(write) {
        card->writes++;
    } else {
        card->reads++;
    }
    if(card->removed) return BotCardRemoved;
    for(uint32_t i = 0; i < count; i++) {
        uint32_t block = lba + i;
        if(block < lba || block >= card->blocks) {
            card->wrong++;
            return BotCardFailed;
        }
        if(write ? card->fail_write[block] : card->fail_read[block]) return BotCardFailed;
        uint8_t* stored = card->data + block * BLOCK;
        if(write) {
            if(!allowed(card, block, data + i * BLOCK)) card->wrong++;
            memcpy(stored, data + i * BLOCK, BLOCK);
        } else {
            memcpy(data + i * BLOCK, stored, BLOCK);
        }
    }
    return BotCardOk;
}
