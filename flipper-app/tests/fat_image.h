// Card images for the tests of the FAT32 module, built here from the
// specifications and never copied from a real card: FAT32 and FAT16 volumes as
// Microsoft's FAT32 File System Specification 1.03 (fatgen103) lays them out,
// the legacy MBR of UEFI 2.10, section 5.2.1, and the main boot sector of
// section 3.1 of Microsoft's exFAT specification.
//
// A card keeps only the blocks that hold something. Every other block reads
// as zeros, so a test can model a card of gigabytes in a few kilobytes.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#define IMAGE_BLOCK_SIZE 512
#define IMAGE_ENTRY_SIZE 32
#define IMAGE_ENTRIES_PER_BLOCK (IMAGE_BLOCK_SIZE / IMAGE_ENTRY_SIZE)
// The most blocks that a card holds apart from zeros: enough for a first
// cluster of 128 blocks and the blocks in front of it.
#define IMAGE_BLOCKS_HELD 160

typedef struct {
    uint32_t blocks; // the card's capacity
    uint32_t held; // how many blocks of the card are kept
    uint32_t block[IMAGE_BLOCKS_HELD]; // their numbers
    uint8_t data[IMAGE_BLOCKS_HELD][IMAGE_BLOCK_SIZE];
} Card;

// card_init makes a card of the given capacity that reads as zeros.
void card_init(Card* card, uint32_t blocks);
// card_read copies one block into out.
void card_read(const Card* card, uint32_t block, uint8_t* out);
// card_write stores one block.
void card_write(Card* card, uint32_t block, const uint8_t* in);
// card_at gives one block to change in place, zeros if it was never written.
uint8_t* card_at(Card* card, uint32_t block);
// card_same tells whether two cards have the same capacity and every block
// reads the same.
bool card_same(const Card* a, const Card* b);

// The fields of a FAT32 volume that the tests vary, by their names in
// fatgen103's "Boot Sector and BPB".
typedef struct {
    uint32_t start; // the volume's first block on the card, also BPB_HiddSec
    uint32_t total; // BPB_TotSec32
    uint8_t cluster; // BPB_SecPerClus
    uint16_t reserved; // BPB_RsvdSecCnt
    uint8_t fats; // BPB_NumFATs
    uint32_t fat_size; // BPB_FATSz32
    uint32_t root; // BPB_RootClus
    uint16_t flags; // BPB_ExtFlags
    const char* type; // FilSysType, 8 characters
} Volume;

// image_volume chooses a volume as fatgen103 describes a formatter's choice:
// 32 reserved sectors, 2 FATs mirrored, the root directory in cluster 2, and
// the FAT size from fatgen103's computation.
Volume image_volume(uint32_t start, uint32_t total, uint8_t cluster);
// image_fat32 writes the volume: its boot sector and the backup in sector 6,
// the FSInfo sector, FAT[0] to FAT[2] in every FAT, and an empty root
// directory. FAT[1] has its clean-shutdown bit set.
void image_fat32(Card* card, const Volume* volume);
// image_fat16 writes a FAT16 volume with 1 reserved sector, 2 FATs and 512
// root entries. type is FilSysType.
void image_fat16(Card* card, uint32_t start, uint32_t total, uint8_t cluster, const char* type);
// image_exfat writes an exFAT main boot sector, with 32 KiB clusters.
void image_exfat(Card* card, uint32_t start, uint32_t length);

// A legacy MBR partition record (UEFI 2.10, table 5.2).
typedef struct {
    uint8_t type; // OSType
    uint32_t start; // StartingLBA
    uint32_t size; // SizeInLBA
} Partition;

// image_mbr writes a legacy MBR with these four records into block 0.
void image_mbr(Card* card, const Partition records[4]);

// image_entry_block gives the block that holds entry index of the root
// directory's first cluster.
uint32_t image_entry_block(const Volume* volume, uint32_t index);
// image_entry gives that entry's 32 bytes, to set.
uint8_t* image_entry(Card* card, const Volume* volume, uint32_t index);

// The 32-byte directory entries of fatgen103's "FAT Directory Structure":
// entry_short writes a short entry with that name and attribute, a first
// cluster of 0 and a size of 0; entry_long writes a long-name entry with that
// order number, "FAT Long Directory Entries".
void entry_short(uint8_t* entry, const char name[11], uint8_t attr);
void entry_long(uint8_t* entry, uint8_t order);
