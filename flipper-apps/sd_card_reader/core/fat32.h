// The card's FAT32 volume (plan U4b, decision D8): the module finds it, writes
// the card's name into its root directory's volume label entry, and reads its
// clean-shutdown bit. Like the rest of the core it never waits: it asks for
// block reads and writes as actions, and takes their results as events.
// Sources: Microsoft's FAT32 File System Specification 1.03 (fatgen103), and
// section 5.2.1 of UEFI 2.10 for the legacy MBR.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#define FAT32_BLOCK_SIZE 512
// The caller's block buffer, which the module reads into, and writes the
// label's block from: it holds no block of its own.
#define FAT32_BUFFER_BLOCKS 8
#define FAT32_BUFFER_SIZE   (FAT32_BUFFER_BLOCKS * FAT32_BLOCK_SIZE)
// A volume label is 11 bytes, padded with spaces.
#define FAT32_LABEL_SIZE 11
// The name that Finder shows (D8), the one that the module writes. Another
// choice must keep FAT's rules for a label, which a test checks.
#define FAT32_NAME "Flipper_SD "

// What the module asks the caller to do next.
typedef enum {
    Fat32Done, // nothing: the results are in the Fat32
    Fat32Read, // read count blocks from block into data
    Fat32Write, // write count blocks from data to block
} Fat32Op;

typedef struct {
    Fat32Op op;
    uint32_t block; // the first block on the card
    uint32_t count; // how many blocks
    uint8_t* data; // count blocks: where a read goes, or what a write sends
} Fat32Action;

// What became of the name.
typedef enum {
    Fat32Named, // the label entry holds the name now, written and read back
    Fat32AlreadyNamed, // it held the name already: nothing written
    Fat32LeftAlone, // nothing written, for the reason given
    Fat32Failed, // a read or a write failed, for the reason given
} Fat32Naming;

// Why the name was left alone or failed.
typedef enum {
    Fat32ReasonNone, // named, or already named
    Fat32ReasonReadOnly, // the lend is read-only
    Fat32ReasonNoVolume, // no FAT32 volume found
    Fat32ReasonNoEnd, // the root directory's first cluster doesn't hold its end
    Fat32ReasonNoRoom, // no free slot in the root directory's first cluster
    Fat32ReasonTwoLabels, // the root directory's first cluster holds two labels
    Fat32ReasonReadError, // a read before the write failed: nothing was written
    // From here on the label's block was written, so it may have changed.
    Fat32ReasonWriteError, // the write failed
    Fat32ReasonReadBackError, // the read-back of the written block failed
    Fat32ReasonMismatch, // the block read back differs from what was written
} Fat32Reason;

// The volume's clean-shutdown bit: bit 27 of FAT entry 1, fatgen103's
// ClnShutBitMask.
typedef enum {
    Fat32Clean, // 1: the volume was dismounted properly
    Fat32Clear, // 0, or it couldn't be read: the Mac may not have finished
    Fat32NoVolume, // no FAT32 volume, so no bit
} Fat32Shutdown;

typedef struct {
    // The results, valid once an action is Fat32Done: naming and reason of
    // fat32_name, shutdown of fat32_clean. Each job sets only its own.
    Fat32Naming naming;
    Fat32Reason reason;
    Fat32Shutdown shutdown;
    // The rest is the module's own.
    uint8_t job; // naming, or reading the clean-shutdown bit
    uint8_t step; // what the last action was for
    uint8_t* buffer; // the caller's
    uint32_t card_blocks; // the card's capacity
    uint32_t start; // the partition's first block, from the legacy MBR
    uint32_t size; // its blocks
    uint32_t fat; // the first block of the active FAT
    uint32_t root; // the first block of the root directory's first cluster
    uint32_t cluster; // blocks per cluster
    uint32_t scanned; // blocks of that cluster looked at so far
    uint32_t part; // blocks of it in the buffer
    // What the scan of that cluster found so far.
    bool after_long; // the last entry is a long name in use
    bool end; // the directory's end
    bool broken; // an entry after the end that doesn't start with 0
    bool after_end; // an entry after the end, in the cluster
    bool free_slot; // a free slot that a label may take
    uint32_t labels;
    uint32_t slot; // the block that holds the label, or else the free slot
    uint32_t offset; // the entry's offset in that block
    // The buffer's block that holds that block: where the scan read it, or a
    // copy in the buffer's last block when the first cluster is larger than
    // the buffer, read in parts of the other blocks. The entry is written
    // there, and the block read back into the next one.
    uint32_t kept;
} Fat32;

// fat32_name starts the name step and gives the first action: it writes
// FAT32_NAME. card_blocks is the card's capacity, and buffer the caller's
// block buffer. Only a read-write lend asks for it (D8); when read_only is
// true all the same, it neither reads nor writes, a second guard of that rule.
Fat32Action fat32_name(Fat32* fat, uint32_t card_blocks, uint8_t buffer[FAT32_BUFFER_SIZE], bool read_only);

// fat32_step takes whether the last read or write succeeded, and gives the
// next action. Once a job has ended, it gives Fat32Done and changes nothing.
// The caller zeroes a Fat32 before its first job, as a static one is: on a
// Fat32 that no job has used, fat32_step then gives Fat32Done too, while on
// one that isn't zeroed it would act on whatever the struct holds.
Fat32Action fat32_step(Fat32* fat, bool ok);

// fat32_clean starts reading the clean-shutdown bit and gives the first
// action. It never writes.
Fat32Action fat32_clean(Fat32* fat, uint32_t card_blocks, uint8_t buffer[FAT32_BUFFER_SIZE]);
