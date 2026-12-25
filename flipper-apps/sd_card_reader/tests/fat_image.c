#include "fat_image.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// stop ends the tests: an image that can't be built is a bug in a test.
static void stop(const char* why, uint32_t block) {
    fprintf(stderr, "fat_image: %s, block %u\n", why, block);
    abort();
}

static void put16(uint8_t* bytes, uint16_t value) {
    bytes[0] = (uint8_t)value;
    bytes[1] = (uint8_t)(value >> 8);
}

static void put32(uint8_t* bytes, uint32_t value) {
    put16(bytes, (uint16_t)value);
    put16(bytes + 2, (uint16_t)(value >> 16));
}

void card_init(Card* card, uint32_t blocks) {
    card->blocks = blocks;
    card->held = 0;
}

// held gives where a block is kept, or -1.
static int held(const Card* card, uint32_t block) {
    for(uint32_t i = 0; i < card->held; i++) {
        if(card->block[i] == block) return (int)i;
    }
    return -1;
}

void card_read(const Card* card, uint32_t block, uint8_t* out) {
    if(block >= card->blocks) stop("read past the card", block);
    int i = held(card, block);
    if(i < 0) {
        memset(out, 0, IMAGE_BLOCK_SIZE);
    } else {
        memcpy(out, card->data[i], IMAGE_BLOCK_SIZE);
    }
}

uint8_t* card_at(Card* card, uint32_t block) {
    if(block >= card->blocks) stop("past the card", block);
    int i = held(card, block);
    if(i >= 0) return card->data[i];
    if(card->held == IMAGE_BLOCKS_HELD) stop("too many blocks to keep", block);
    card->block[card->held] = block;
    memset(card->data[card->held], 0, IMAGE_BLOCK_SIZE);
    return card->data[card->held++];
}

void card_write(Card* card, uint32_t block, const uint8_t* in) {
    memcpy(card_at(card, block), in, IMAGE_BLOCK_SIZE);
}

// reads_the_same tells whether every block that a keeps reads the same on b.
static bool reads_the_same(const Card* a, const Card* b) {
    uint8_t other[IMAGE_BLOCK_SIZE];
    for(uint32_t i = 0; i < a->held; i++) {
        card_read(b, a->block[i], other);
        if(memcmp(a->data[i], other, IMAGE_BLOCK_SIZE) != 0) return false;
    }
    return true;
}

bool card_same(const Card* a, const Card* b) {
    return a->blocks == b->blocks && reads_the_same(a, b) && reads_the_same(b, a);
}

// fat_size is fatgen103's computation of BPB_FATSz16 or BPB_FATSz32 ("FAT
// Volume Initialization"). It is never too small, and up to a few sectors
// too large.
static uint32_t
    fat_size(uint32_t total, uint16_t reserved, uint32_t root_sectors, uint8_t cluster, uint8_t fats, bool fat32) {
    uint32_t used = total - (reserved + root_sectors);
    uint32_t per = 256u * cluster + fats;
    if(fat32) per /= 2;
    return (used + per - 1) / per;
}

Volume image_volume(uint32_t start, uint32_t total, uint8_t cluster) {
    return (Volume){
        .start = start,
        .total = total,
        .cluster = cluster,
        .reserved = 32,
        .fats = 2,
        .fat_size = fat_size(total, 32, 0, cluster, 2, true),
        .root = 2,
        .flags = 0,
        .type = "FAT32   ",
    };
}

// boot_start writes the fields that FAT12, FAT16 and FAT32 boot sectors share,
// up to BPB_TotSec32, and the signature.
static void boot_start(uint8_t* boot, uint8_t jump, uint32_t start, uint32_t total, uint8_t cluster) {
    memset(boot, 0, IMAGE_BLOCK_SIZE);
    boot[0] = 0xeb; // jmpBoot
    boot[1] = jump;
    boot[2] = 0x90;
    memcpy(boot + 3, "MSWIN4.1", 8); // OEMName, as fatgen103 recommends
    put16(boot + 11, IMAGE_BLOCK_SIZE); // BPB_BytsPerSec
    boot[13] = cluster; // BPB_SecPerClus
    boot[16] = 2; // BPB_NumFATs
    boot[21] = 0xf8; // BPB_Media
    put16(boot + 24, 63); // BPB_SecPerTrk
    put16(boot + 26, 255); // BPB_NumHeads
    put32(boot + 28, start); // BPB_HiddSec
    if(total < 0x10000) {
        put16(boot + 19, (uint16_t)total); // BPB_TotSec16
    } else {
        put32(boot + 32, total); // BPB_TotSec32
    }
    boot[510] = 0x55;
    boot[511] = 0xaa;
}

// boot_end writes DrvNum to FilSysType, at offset 36 on FAT12 and FAT16
// and at 64 on FAT32.
static void boot_end(uint8_t* fields, const char* type) {
    fields[0] = 0x80; // DrvNum
    fields[2] = 0x29; // BootSig
    put32(fields + 3, 0x12345678); // VolID, made up
    memcpy(fields + 7, "NO NAME    ", 11); // VolLab
    memcpy(fields + 18, type, 8); // FilSysType
}

void image_fat32(Card* card, const Volume* volume) {
    uint8_t* boot = card_at(card, volume->start);
    boot_start(boot, 0x58, volume->start, volume->total, volume->cluster);
    put32(boot + 32, volume->total); // FAT32 always uses BPB_TotSec32
    put16(boot + 19, 0);
    put16(boot + 14, volume->reserved);
    boot[16] = volume->fats;
    put32(boot + 36, volume->fat_size); // BPB_FATSz32
    put16(boot + 40, volume->flags); // BPB_ExtFlags
    put32(boot + 44, volume->root); // BPB_RootClus
    boot_end(boot + 64, volume->type);
    // BPB_FSInfo 1 and BPB_BkBootSec 6, where the reserved sectors have room.
    if(volume->reserved > 6) {
        put16(boot + 48, 1);
        put16(boot + 50, 6);
        card_write(card, volume->start + 6, boot);
        uint8_t* info = card_at(card, volume->start + 1);
        put32(info, 0x41615252); // FSI_LeadSig
        put32(info + 484, 0x61417272); // FSI_StrucSig
        put32(info + 488, 0xffffffff); // FSI_Free_Count: unknown
        put32(info + 492, 0xffffffff); // FSI_Nxt_Free: unknown
        put32(info + 508, 0xaa550000); // FSI_TrailSig
    }
    for(uint32_t i = 0; i < volume->fats; i++) {
        uint32_t fat = volume->start + volume->reserved + i * volume->fat_size;
        uint8_t* first = card_at(card, fat);
        put32(first, 0x0ffffff8); // FAT[0]: BPB_Media in the low byte
        put32(first + 4, 0x0fffffff); // FAT[1]: end of chain, clean, no errors
        uint32_t root = volume->root * 4;
        put32(card_at(card, fat + root / IMAGE_BLOCK_SIZE) + root % IMAGE_BLOCK_SIZE, 0x0fffffff);
    }
}

void image_fat16(Card* card, uint32_t start, uint32_t total, uint8_t cluster, const char* type) {
    uint8_t* boot = card_at(card, start);
    boot_start(boot, 0x3c, start, total, cluster);
    put16(boot + 14, 1); // BPB_RsvdSecCnt
    put16(boot + 17, 512); // BPB_RootEntCnt: 32 sectors
    uint32_t size = fat_size(total, 1, 32, cluster, 2, false);
    put16(boot + 22, (uint16_t)size); // BPB_FATSz16
    boot_end(boot + 36, type);
    for(uint32_t i = 0; i < 2; i++) {
        uint8_t* fat = card_at(card, start + 1 + i * size);
        put16(fat, 0xfff8);
        put16(fat + 2, 0xffff);
    }
}

void image_exfat(Card* card, uint32_t start, uint32_t length) {
    uint8_t* boot = card_at(card, start);
    memset(boot, 0, IMAGE_BLOCK_SIZE);
    boot[0] = 0xeb; // JumpBoot
    boot[1] = 0x76;
    boot[2] = 0x90;
    memcpy(boot + 3, "EXFAT   ", 8); // FileSystemName; MustBeZero stays 0
    put32(boot + 64, start); // PartitionOffset, 8 bytes
    put32(boot + 72, length); // VolumeLength, 8 bytes
    uint32_t clusters = (length - 4096) / 64;
    put32(boot + 80, 2048); // FatOffset
    put32(boot + 84, ((clusters + 2) * 4 + IMAGE_BLOCK_SIZE - 1) / IMAGE_BLOCK_SIZE); // FatLength
    put32(boot + 88, 4096); // ClusterHeapOffset
    put32(boot + 92, clusters); // ClusterCount
    put32(boot + 96, 4); // FirstClusterOfRootDirectory
    put32(boot + 100, 0x12345678); // VolumeSerialNumber, made up
    put16(boot + 104, 0x0100); // FileSystemRevision 1.00
    boot[108] = 9; // BytesPerSectorShift: 512
    boot[109] = 6; // SectorsPerClusterShift: 64 sectors
    boot[110] = 1; // NumberOfFats
    boot[111] = 0x80; // DriveSelect
    boot[510] = 0x55; // BootSignature
    boot[511] = 0xaa;
}

void image_mbr(Card* card, const Partition records[4]) {
    uint8_t* mbr = card_at(card, 0);
    memset(mbr, 0, IMAGE_BLOCK_SIZE); // BootCode: none
    put32(mbr + 440, 0x9abcdef0); // UniqueMBRDiskSignature, made up
    for(int i = 0; i < 4; i++) {
        const Partition* p = &records[i];
        if(p->type == 0 && p->start == 0 && p->size == 0) continue;
        uint8_t* record = mbr + 446 + 16 * i;
        // StartingCHS and EndingCHS, which UEFI firmware doesn't use: past
        // what CHS can address.
        memcpy(record + 1, "\xfe\xff\xff", 3);
        record[4] = p->type; // OSType
        memcpy(record + 5, "\xfe\xff\xff", 3);
        put32(record + 8, p->start); // StartingLBA
        put32(record + 12, p->size); // SizeInLBA
    }
    mbr[510] = 0x55;
    mbr[511] = 0xaa;
}

uint32_t image_entry_block(const Volume* volume, uint32_t index) {
    uint32_t data = volume->start + volume->reserved + volume->fats * volume->fat_size;
    return data + (volume->root - 2) * volume->cluster + index / IMAGE_ENTRIES_PER_BLOCK;
}

uint8_t* image_entry(Card* card, const Volume* volume, uint32_t index) {
    uint8_t* bytes = card_at(card, image_entry_block(volume, index));
    return bytes + index % IMAGE_ENTRIES_PER_BLOCK * IMAGE_ENTRY_SIZE;
}

// The times and dates are made up, and not 0, so that a test sees any change
// to them.
void entry_short(uint8_t* entry, const char name[11], uint8_t attr) {
    memset(entry, 0, IMAGE_ENTRY_SIZE);
    memcpy(entry, name, 11); // DIR_Name
    entry[11] = attr; // DIR_Attr
    entry[13] = 100; // DIR_CrtTimeTenth
    put16(entry + 14, 0x7a2c); // DIR_CrtTime
    put16(entry + 16, 0x5b91); // DIR_CrtDate
    put16(entry + 18, 0x5b91); // DIR_LstAccDate
    put16(entry + 22, 0x7a2c); // DIR_WrtTime
    put16(entry + 24, 0x5b91); // DIR_WrtDate
}

// The name's characters and its checksum are made up: the module reads only
// the order and the attribute.
void entry_long(uint8_t* entry, uint8_t order) {
    memset(entry, 0, IMAGE_ENTRY_SIZE);
    entry[0] = order; // LDIR_Ord
    for(int i = 1; i < 11; i += 2) entry[i] = 'a'; // LDIR_Name1
    entry[11] = 0x0f; // LDIR_Attr: ATTR_LONG_NAME
    entry[13] = 0x5a; // LDIR_Chksum
    for(int i = 14; i < 26; i += 2) entry[i] = 'b'; // LDIR_Name2
    for(int i = 28; i < 32; i += 2) entry[i] = 'c'; // LDIR_Name3
}
