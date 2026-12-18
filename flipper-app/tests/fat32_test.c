// The FAT32 module (U4b), on card images that the tests build themselves
// (fat_image.h). Sources: Microsoft's FAT32 File System Specification 1.03
// (fatgen103), and section 5.2.1 of UEFI 2.10 for the legacy MBR. Expected
// bytes are written out as the specifications lay them out, never computed.

#include <stdio.h>
#include <string.h>

#include "../core/fat32.h"
#include "check.h"
#include "fat_image.h"

static Card card;
static uint8_t block[IMAGE_BLOCK_SIZE];
// The caller's block buffer, exactly as large as the module may use, so that
// AddressSanitizer sees any read past it.
static uint8_t buffer[FAT32_BUFFER_SIZE];

// fatgen103, "Boot Sector and BPB" and "FAT32 Structure Starting at Offset
// 36": a volume of 1,000,000 sectors with 8 sectors per cluster, 32 reserved
// sectors and 2 FATs. The FAT size comes from fatgen103's own computation:
// (1,000,000 - 32 + 1,024) / ((256 * 8 + 2) / 2) = 976 sectors, and so
// (1,000,000 - 32 - 2 * 976) / 8 = 124,752 clusters, a FAT32 volume.
TEST(image_fat32_follows_fatgen103) {
    card_init(&card, 1000000);
    Volume volume = image_volume(0, 1000000, 8);
    image_fat32(&card, &volume);
    CHECK_EQ(volume.fat_size, 976);

    static const uint8_t boot[90] = {
        0xeb, 0x58, 0x90, 'M', 'S', 'W', 'I', 'N', '4', '.', '1', // jmpBoot, OEMName
        0x00, 0x02, // BPB_BytsPerSec 512
        0x08, // BPB_SecPerClus
        0x20, 0x00, // BPB_RsvdSecCnt 32
        0x02, // BPB_NumFATs
        0x00, 0x00, // BPB_RootEntCnt
        0x00, 0x00, // BPB_TotSec16
        0xf8, // BPB_Media
        0x00, 0x00, // BPB_FATSz16
        0x3f, 0x00, 0xff, 0x00, // BPB_SecPerTrk 63, BPB_NumHeads 255
        0x00, 0x00, 0x00, 0x00, // BPB_HiddSec
        0x40, 0x42, 0x0f, 0x00, // BPB_TotSec32 1,000,000
        0xd0, 0x03, 0x00, 0x00, // BPB_FATSz32 976
        0x00, 0x00, // BPB_ExtFlags: mirrored
        0x00, 0x00, // BPB_FSVer 0:0
        0x02, 0x00, 0x00, 0x00, // BPB_RootClus 2
        0x01, 0x00, 0x06, 0x00, // BPB_FSInfo 1, BPB_BkBootSec 6
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, // BPB_Reserved
        0x80, 0x00, 0x29, // DrvNum, Reserved1, BootSig
        0x78, 0x56, 0x34, 0x12, // VolID, made up
        'N', 'O', ' ', 'N', 'A', 'M', 'E', ' ', ' ', ' ', ' ', // VolLab
        'F', 'A', 'T', '3', '2', ' ', ' ', ' ', // FilSysType
    };
    card_read(&card, 0, block);
    CHECK_BYTES(block, boot, sizeof boot);
    CHECK_EQ(block[510], 0x55);
    CHECK_EQ(block[511], 0xaa);
    uint8_t backup[IMAGE_BLOCK_SIZE];
    card_read(&card, 6, backup);
    CHECK_BYTES(backup, block, IMAGE_BLOCK_SIZE);

    // "FAT32 FSInfo Sector Structure": FSI_LeadSig, FSI_StrucSig, an unknown
    // free count and next free cluster, FSI_TrailSig.
    card_read(&card, 1, block);
    CHECK_BYTES(block, ((const uint8_t[]){0x52, 0x52, 0x61, 0x41}), 4);
    CHECK_BYTES(block + 484, ((const uint8_t[]){0x72, 0x72, 0x41, 0x61, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}), 12);
    CHECK_BYTES(block + 508, ((const uint8_t[]){0x00, 0x00, 0x55, 0xaa}), 4);

    // "FAT Data Structure": FAT[0] holds BPB_Media, FAT[1] the end-of-chain
    // mark with the clean-shutdown and no-error bits set, and the root
    // directory's one cluster ends its chain. Both FATs are the same.
    static const uint8_t fat[12] = {0xf8, 0xff, 0xff, 0x0f, 0xff, 0xff, 0xff, 0x0f, 0xff, 0xff, 0xff, 0x0f};
    card_read(&card, 32, block);
    CHECK_BYTES(block, fat, sizeof fat);
    card_read(&card, 32 + 976, block);
    CHECK_BYTES(block, fat, sizeof fat);

    // The root directory, cluster 2, starts the data region: 32 + 2 * 976.
    CHECK_EQ(image_entry_block(&volume, 0), 1984);
    CHECK_EQ(image_entry_block(&volume, 15), 1984);
    CHECK_EQ(image_entry_block(&volume, 16), 1985);
    static const uint8_t zeros[IMAGE_BLOCK_SIZE] = {0};
    card_read(&card, 1984, block);
    CHECK_BYTES(block, zeros, IMAGE_BLOCK_SIZE);
}

// A volume behind a partition counts its sectors from the partition's start,
// and BPB_HiddSec holds that start (fatgen103).
TEST(image_fat32_in_a_partition) {
    card_init(&card, 1000000);
    Volume volume = image_volume(8192, 991808, 8);
    image_fat32(&card, &volume);
    card_read(&card, 8192, block);
    CHECK_BYTES(block + 11, ((const uint8_t[]){0x00, 0x02, 0x08}), 3);
    CHECK_BYTES(block + 28, ((const uint8_t[]){0x00, 0x20, 0x00, 0x00, 0x40, 0x22, 0x0f, 0x00}), 8);
    card_read(&card, 0, block);
    static const uint8_t zeros[IMAGE_BLOCK_SIZE] = {0};
    CHECK_BYTES(block, zeros, IMAGE_BLOCK_SIZE);
    CHECK_EQ(image_entry_block(&volume, 0), 8192 + 32 + 2 * volume.fat_size);
}

// fatgen103, "FAT12 and FAT16": 1 reserved sector, 512 root entries (32
// sectors), and the FAT size from the same computation, (200,000 - 33 +
// 1,025) / 1,026 = 195, so (200,000 - 1 - 390 - 32) / 4 = 49,894 clusters,
// a FAT16 volume.
TEST(image_fat16_follows_fatgen103) {
    card_init(&card, 200000);
    image_fat16(&card, 0, 200000, 4, "FAT16   ");
    static const uint8_t boot[62] = {
        0xeb, 0x3c, 0x90, 'M', 'S', 'W', 'I', 'N', '4', '.', '1',
        0x00, 0x02, // BPB_BytsPerSec
        0x04, // BPB_SecPerClus
        0x01, 0x00, // BPB_RsvdSecCnt
        0x02, // BPB_NumFATs
        0x00, 0x02, // BPB_RootEntCnt 512
        0x00, 0x00, // BPB_TotSec16: the count needs BPB_TotSec32
        0xf8, // BPB_Media
        0xc3, 0x00, // BPB_FATSz16 195
        0x3f, 0x00, 0xff, 0x00, 0x00, 0x00, 0x00, 0x00,
        0x40, 0x0d, 0x03, 0x00, // BPB_TotSec32 200,000
        0x80, 0x00, 0x29, // DrvNum, Reserved1, BootSig
        0x78, 0x56, 0x34, 0x12,
        'N', 'O', ' ', 'N', 'A', 'M', 'E', ' ', ' ', ' ', ' ',
        'F', 'A', 'T', '1', '6', ' ', ' ', ' ',
    };
    card_read(&card, 0, block);
    CHECK_BYTES(block, boot, sizeof boot);
    CHECK_EQ(block[510], 0x55);
    CHECK_EQ(block[511], 0xaa);
    card_read(&card, 1, block);
    CHECK_BYTES(block, ((const uint8_t[]){0xf8, 0xff, 0xff, 0xff}), 4);
}

// exFAT specification, 3.1: JumpBoot EBh 76h 90h, "EXFAT   ", 53 bytes that
// must be zero where FAT's BPB would be, then the volume's own fields.
TEST(image_exfat_follows_its_specification) {
    card_init(&card, 1000000);
    image_exfat(&card, 0, 1000000);
    card_read(&card, 0, block);
    CHECK_BYTES(block, ((const uint8_t[]){0xeb, 0x76, 0x90, 'E', 'X', 'F', 'A', 'T', ' ', ' ', ' '}), 11);
    static const uint8_t zeros[53] = {0};
    CHECK_BYTES(block + 11, zeros, sizeof zeros);
    CHECK_BYTES(block + 64, ((const uint8_t[]){0, 0, 0, 0, 0, 0, 0, 0, 0x40, 0x42, 0x0f, 0, 0, 0, 0, 0}), 16);
    CHECK_BYTES(block + 104, ((const uint8_t[]){0x00, 0x01, 0x00, 0x00, 0x09, 0x06, 0x01}), 7);
    CHECK_EQ(block[510], 0x55);
    CHECK_EQ(block[511], 0xaa);
}

// UEFI 2.10, 5.2.1, tables 5.1 and 5.2: four 16-byte records from byte 446,
// each with OSType at 4, StartingLBA at 8 and SizeInLBA at 12, and the
// signature 0xAA55 in bytes 510 and 511.
TEST(image_mbr_follows_uefi_5_2_1) {
    card_init(&card, 1000000);
    image_mbr(&card, (const Partition[4]){{0x0c, 8192, 991808}, {0}, {0x83, 0x01020304, 0x05060708}, {0}});
    card_read(&card, 0, block);
    static const uint8_t records[64] = {
        0x00, 0xfe, 0xff, 0xff, 0x0c, 0xfe, 0xff, 0xff, 0x00, 0x20, 0x00, 0x00, 0x40, 0x22, 0x0f, 0x00,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        0x00, 0xfe, 0xff, 0xff, 0x83, 0xfe, 0xff, 0xff, 0x04, 0x03, 0x02, 0x01, 0x08, 0x07, 0x06, 0x05,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    };
    CHECK_BYTES(block + 446, records, sizeof records);
    CHECK_EQ(block[510], 0x55);
    CHECK_EQ(block[511], 0xaa);
}

// The card keeps only blocks that hold something; the others read as zeros.
// Two cards are the same when every block reads the same.
TEST(image_card_reads_zeros_and_compares_by_content) {
    static Card other;
    card_init(&card, 100);
    card_init(&other, 100);
    card_read(&card, 99, block);
    static const uint8_t zeros[IMAGE_BLOCK_SIZE] = {0};
    CHECK_BYTES(block, zeros, IMAGE_BLOCK_SIZE);
    CHECK(card_same(&card, &other));
    card_at(&card, 7)[3] = 1;
    CHECK(!card_same(&card, &other));
    CHECK(!card_same(&other, &card));
    card_at(&other, 7)[3] = 1;
    CHECK(card_same(&card, &other));
    card_at(&other, 8);
    CHECK(card_same(&card, &other));
    card_init(&other, 101);
    card_at(&other, 7)[3] = 1;
    CHECK(!card_same(&card, &other));
}

// D8: a read-only lend writes nothing, the name included. The module doesn't
// even read: the first action is already the end.
TEST(name_read_only_lend_touches_nothing) {
    Fat32 fat;
    memset(&fat, 0xaa, sizeof fat);
    Fat32Action action = fat32_name(&fat, 1000000, buffer, FAT32_NAME, true);
    CHECK_EQ(action.op, Fat32Done);
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonReadOnly);
}

#define NONE UINT32_MAX

// What the card does besides keeping blocks.
typedef struct {
    uint32_t fail_read; // a read that covers this block fails
    bool fail_writes; // a write fails and changes nothing
    bool lose_writes; // a write reports success and changes nothing
    bool fail_reads_after_write; // once a write was made, every read fails
    int flip_after_write; // once a write was made, this byte reads flipped, or -1
} Faults;

static const Faults no_faults = {.fail_read = NONE, .flip_after_write = -1};

// What the card saw.
typedef struct {
    unsigned reads, writes, reads_after_write;
    uint32_t last_read; // the first block of the last read, or NONE
    uint32_t written; // the block last written, or NONE
} Seen;

// pristine is the card as the test built it, want what the test wants on it
// once the module has written.
static Card pristine, want;

// begin takes the card as built as the model of a card that nothing changed.
static void begin(void) {
    pristine = card;
    want = card;
}

// inside tells whether size bytes at data lie within the caller's buffer.
static bool inside(const uint8_t* data, size_t size) {
    uintptr_t at = (uintptr_t)data, from = (uintptr_t)buffer;
    return at >= from && at - from <= sizeof buffer && size <= sizeof buffer - (at - from);
}

// run carries out the module's actions on the card, as the glue does on the
// Flipper, until the module is done. After every step the card must hold what
// it held as built until a write, and what the test wants from then on.
static Seen run(Fat32* fat, Fat32Action action, const Faults* faults) {
    Seen seen = {.last_read = NONE, .written = NONE};
    for(unsigned steps = 0; action.op != Fat32Done; steps++) {
        if(!CHECK(steps < 1000)) break;
        if(!CHECK(action.count >= 1 && (uint64_t)action.block + action.count <= card.blocks)) break;
        bool ok = true;
        if(action.op == Fat32Read) {
            if(!CHECK(inside(action.data, (size_t)action.count * IMAGE_BLOCK_SIZE))) break;
            seen.reads++;
            seen.last_read = action.block;
            if(seen.writes) seen.reads_after_write++;
            for(uint32_t i = 0; i < action.count; i++) {
                uint8_t* data = action.data + (size_t)i * IMAGE_BLOCK_SIZE;
                card_read(&card, action.block + i, data);
                if(action.block + i == faults->fail_read) ok = false;
                if(seen.writes && faults->fail_reads_after_write) ok = false;
                if(seen.writes && faults->flip_after_write >= 0) data[faults->flip_after_write] ^= 0xff;
            }
        } else {
            seen.writes++;
            seen.written = action.block;
            CHECK_EQ(action.count, 1);
            CHECK(action.block != 0); // never block 0, whatever it holds
            ok = !faults->fail_writes;
            if(ok && !faults->lose_writes) card_write(&card, action.block, action.data);
        }
        CHECK(card_same(&card, seen.writes ? &want : &pristine));
        action = fat32_step(fat, ok);
    }
    return seen;
}

static Fat32 fat;

// name runs the name step of a read-write lend on the card.
static Seen name(const Faults* faults) {
    memset(&fat, 0xaa, sizeof fat);
    return run(&fat, fat32_name(&fat, card.blocks, buffer, FAT32_NAME, false), faults);
}

// clean runs the clean-shutdown read on the card.
static Seen clean(const Faults* faults) {
    memset(&fat, 0xaa, sizeof fat);
    return run(&fat, fat32_clean(&fat, card.blocks, buffer), faults);
}

// A block 0 that is neither a FAT32 boot sector nor a legacy MBR, here all
// zeros, is left alone after one read.
TEST(name_blank_card_left_alone) {
    card_init(&card, 1000000);
    begin();
    Seen seen = name(&no_faults);
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(seen.reads, 1);
    CHECK_EQ(seen.writes, 0);
}

// fat32_test's usual card: a FAT32 volume of 1,000,000 sectors from block 0,
// with 4 KiB clusters and an empty root directory.
static Volume plain(void) {
    card_init(&card, 1000000);
    Volume volume = image_volume(0, 1000000, 8);
    image_fat32(&card, &volume);
    return volume;
}

// D8: a read that fails leaves the name alone, and says why.
TEST(name_read_of_block_0_fails) {
    plain();
    begin();
    Faults faults = no_faults;
    faults.fail_read = 0;
    Seen seen = name(&faults);
    CHECK_EQ(fat.naming, Fat32Failed);
    CHECK_EQ(fat.reason, Fat32ReasonReadError);
    CHECK_EQ(seen.reads, 1);
    CHECK_EQ(seen.writes, 0);
}

// fatgen103, "FAT Directory Structure": a volume label entry as the module
// adds it. DIR_Name holds the name, padded with a space to 11 bytes, DIR_Attr
// is ATTR_VOLUME_ID, and the rest, first cluster and size included, is 0.
static const uint8_t new_label[IMAGE_ENTRY_SIZE] = {
    'F', 'l', 'i', 'p', 'p', 'e', 'r', '_', 'S', 'D', ' ', 0x08,
};

// wants sets the entry that the test wants on the card once the module has
// written.
static void wants(const Volume* volume, uint32_t index, const uint8_t entry[IMAGE_ENTRY_SIZE]) {
    memcpy(image_entry(&want, volume, index), entry, IMAGE_ENTRY_SIZE);
}

// check_named checks that the module wrote only the block that holds entry
// index, read it back, and named the card, which now holds what the test
// wants.
static void check_named(const Seen* seen, const Volume* volume, uint32_t index) {
    CHECK_EQ(fat.naming, Fat32Named);
    CHECK_EQ(fat.reason, Fat32ReasonNone);
    CHECK_EQ(seen->writes, 1);
    CHECK_EQ(seen->written, image_entry_block(volume, index));
    CHECK_EQ(seen->reads_after_write, 1);
    CHECK(card_same(&card, &want));
}

// D8: no label entry yet. The new entry goes in the first free slot, here
// the first entry of an empty root directory.
TEST(name_new_label_in_an_empty_root) {
    Volume volume = plain();
    begin();
    wants(&volume, 0, new_label);
    Seen seen = name(&no_faults);
    check_named(&seen, &volume, 0);
}

// D8 and U4b: a write that fails, a read-back that fails, and a read-back
// that differs. The name failed, nothing more is written, and the lend goes
// on.
TEST(name_write_or_read_back_fails) {
    static const struct {
        const char* name;
        Faults faults;
        bool lands; // whether the write reaches the card
        Fat32Reason reason;
        unsigned reads_after_write;
    } rows[] = {
        {"the write fails",
         {.fail_read = NONE, .fail_writes = true, .flip_after_write = -1},
         false,
         Fat32ReasonWriteError,
         0},
        {"the read-back fails",
         {.fail_read = NONE, .fail_reads_after_write = true, .flip_after_write = -1},
         true,
         Fat32ReasonReadError,
         1},
        {"the write is lost", {.fail_read = NONE, .lose_writes = true, .flip_after_write = -1}, false, Fat32ReasonMismatch, 1},
        {"a byte of the entry reads back wrong", {.fail_read = NONE, .flip_after_write = 5}, true, Fat32ReasonMismatch, 1},
        {"a byte past the entry reads back wrong", {.fail_read = NONE, .flip_after_write = 511}, true, Fat32ReasonMismatch, 1},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = plain();
        begin();
        if(rows[i].lands) wants(&volume, 0, new_label);
        Seen seen = name(&rows[i].faults);
        CHECK_EQ(fat.naming, Fat32Failed);
        CHECK_EQ(fat.reason, rows[i].reason);
        CHECK_EQ(seen.writes, 1);
        CHECK_EQ(seen.reads_after_write, rows[i].reads_after_write);
    }
}

// lay writes a root directory from its first entry, one letter per entry:
//   F a file           x a deleted file, its first byte 0xE5 (fatgen103)
//   L a long-name entry, ATTR_LONG_NAME     l a deleted long-name entry
//   H a long-name entry with the attribute's two reserved bits set, 0x4F,
//     which fatgen103 says are never looked at
//   5 a file whose name starts with 0xE5, stored as 0x05 (fatgen103)
//   V a volume label, attribute 0x08     A a volume label, attribute 0x28
//   C the name in capitals, a label      N the name already, a label
//   D the name but its last byte, a label
//   E the name but its first byte, a label
//   I the volume and directory bits together, 0x18: fatgen103 calls this
//     "an invalid directory entry", not a label
//   0 the directory's end, all zeros
// Entries after the layout stay as built: zeros.
static void kind(uint8_t* entry, char kind, uint32_t index) {
    char file[12] = "FILE    TXT";
    file[4] = (char)('A' + index % 26);
    file[5] = (char)('A' + index / 26 % 26);
    switch(kind) {
    case 'F':
        entry_short(entry, file, 0x20);
        break;
    case 'x':
        entry_short(entry, file, 0x20);
        entry[0] = 0xe5;
        break;
    case 'L':
        entry_long(entry, 0x41);
        break;
    case 'l':
        entry_long(entry, 0x41);
        entry[0] = 0xe5;
        break;
    case 'H':
        entry_long(entry, 0x41);
        entry[11] = 0x4f;
        break;
    case '5':
        entry_short(entry, file, 0x20);
        entry[0] = 0x05;
        break;
    case 'V':
        entry_short(entry, "MY CARD    ", 0x08);
        break;
    case 'A':
        entry_short(entry, "UNTITLED   ", 0x28);
        break;
    case 'C':
        entry_short(entry, "FLIPPER_SD ", 0x08);
        break;
    case 'N':
        entry_short(entry, FAT32_NAME, 0x08);
        break;
    case 'D':
        entry_short(entry, "Flipper_SD2", 0x08);
        break;
    case 'E':
        entry_short(entry, "flipper_SD ", 0x08);
        break;
    case 'I':
        entry_short(entry, "ODD ENTRY  ", 0x18);
        break;
    default:
        memset(entry, 0, IMAGE_ENTRY_SIZE);
        break;
    }
}

static void lay(const Volume* volume, const char* layout) {
    for(uint32_t i = 0; layout[i]; i++) kind(image_entry(&card, volume, i), layout[i], i);
}

// U4b: where a new label goes, as fatgen103 lays out a directory. A row
// either names the card in entry at, or leaves it alone for a reason.
#define LEFT_ALONE -1
TEST(name_new_label_slot) {
    static const struct {
        const char* name;
        const char* layout;
        int at;
        Fat32Reason reason; // when left alone
    } rows[] = {
        {"after two files, at the directory's end", "FF", 2, Fat32ReasonNone},
        {"a deleted file's slot", "FxF", 1, Fat32ReasonNone},
        // D8: never a free slot right after a long-name entry, here an
        // orphan whose short entry was deleted.
        {"not right after a long name", "FLxFx", 4, Fat32ReasonNone},
        {"not right after a long name, so at the end", "FLx", 3, Fat32ReasonNone},
        // fatgen103, "FAT Long Directory Entries": an entry is a long name
        // when (attr & ATTR_LONG_NAME_MASK) == ATTR_LONG_NAME, 0x3F and 0x0F.
        {"not right after a long name with the reserved bits", "FHxFx", 4, Fat32ReasonNone},
        // A deleted long-name entry is free like any deleted entry, and the
        // slot after it doesn't follow a long name in use.
        {"a deleted long name's slot", "Flx", 1, Fat32ReasonNone},
        {"right after a deleted long name", "FLlx", 3, Fat32ReasonNone},
        // fatgen103, "FAT Long Directory Entries": a short entry is a label
        // only when (DIR_Attr & (ATTR_DIRECTORY | ATTR_VOLUME_ID)) ==
        // ATTR_VOLUME_ID. With both bits it is an invalid entry, in use, and
        // stays as it is.
        {"not an entry with the volume and directory bits", "FI", 2, Fat32ReasonNone},
        // fatgen103: the directory's end follows the long name, and nothing
        // after the end may be used, so there is no room.
        {"the end right after a long name", "FL", LEFT_ALONE, Fat32ReasonNoRoom},
        // fatgen103: 0x05 stands for a name that starts with 0xE5, so that
        // entry is in use.
        {"not an entry that starts with 0x05", "5", 1, Fat32ReasonNone},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = plain();
        lay(&volume, rows[i].layout);
        begin();
        if(rows[i].at == LEFT_ALONE) {
            Seen seen = name(&no_faults);
            CHECK_EQ(fat.naming, Fat32LeftAlone);
            CHECK_EQ(fat.reason, rows[i].reason);
            CHECK_EQ(seen.writes, 0);
            continue;
        }
        wants(&volume, (uint32_t)rows[i].at, new_label);
        Seen seen = name(&no_faults);
        check_named(&seen, &volume, (uint32_t)rows[i].at);
    }
}

// D8: an entry to update. Only its 11-byte name changes: its attribute, 0x08
// or 0x28 as newfs_msdos writes it, and its dates stay. A label is an entry
// in use with (attr & 0x18) == 0x08 that isn't a long name.
TEST(name_label_updated) {
    static const struct {
        const char* name;
        const char* layout;
        uint32_t at;
    } rows[] = {
        {"attribute 0x08", "FV", 1},
        {"attribute 0x28, volume and archive", "FA", 1},
        {"the name in capitals", "FC", 1},
        {"a label after a free slot", "xV", 1},
        {"a label before a free slot", "VxF", 0},
        {"a long name with the reserved bits is no label", "VH", 0},
        // All 11 bytes count: one byte off is another name.
        {"the name but its last byte", "FD", 1},
        {"the name but its first byte", "FE", 1},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = plain();
        lay(&volume, rows[i].layout);
        begin();
        memcpy(image_entry(&want, &volume, rows[i].at), FAT32_NAME, 11);
        Seen seen = name(&no_faults);
        check_named(&seen, &volume, rows[i].at);
    }
}

// files puts files in the entries from first up to before last.
static void files(const Volume* volume, uint32_t first, uint32_t last) {
    for(uint32_t i = first; i < last; i++) {
        char file[12] = "FULL    TXT";
        file[4] = (char)('A' + i % 26);
        file[5] = (char)('A' + i / 26 % 26);
        entry_short(image_entry(&card, volume, i), file, 0x20);
    }
}

// D8: a name that is already right is not written again. That holds where no
// write could be made either, a first cluster without the end or with an
// entry in use after it: the card is named, and the screen says so.
TEST(name_already_right_writes_nothing) {
    static const struct {
        const char* name;
        const char* layout;
        uint32_t files_from, files_to; // files in these entries too
    } rows[] = {
        {"after a file", "FN", 0, 0},
        {"in a first cluster without the end", "N", 1, 128},
        {"with an entry in use after the end", "N0F", 0, 0},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = plain();
        files(&volume, rows[i].files_from, rows[i].files_to);
        lay(&volume, rows[i].layout);
        begin();
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32AlreadyNamed);
        CHECK_EQ(fat.reason, Fat32ReasonNone);
        CHECK_EQ(seen.writes, 0);
    }
}

// U4b: layouts of the root directory's first cluster where the name is left
// alone, with nothing written. The usual card's first cluster holds 128
// entries.
TEST(name_left_alone_by_the_root_directory) {
    static const struct {
        const char* name;
        const char* layout;
        uint32_t files_from, files_to; // files in these entries too
        Fat32Reason reason;
    } rows[] = {
        {"two labels", "VV", 0, 0, Fat32ReasonTwoLabels},
        {"two labels, the first of them right", "NxV", 0, 0, Fat32ReasonTwoLabels},
        {"two labels, 0x28 and 0x08", "FAFV", 0, 0, Fat32ReasonTwoLabels},
        // fatgen103: the directory's end is an entry whose first byte is 0,
        // after which no entry is in use. Without it in the first cluster a
        // label could sit further on.
        {"a full first cluster", "", 0, 128, Fat32ReasonNoEnd},
        {"a deleted slot but no end", "x", 1, 128, Fat32ReasonNoEnd},
        {"a label to update but no end", "V", 1, 128, Fat32ReasonNoEnd},
        {"an entry in use after the end", "F0F", 0, 0, Fat32ReasonNoEnd},
        {"a label after the end", "F0V", 0, 0, Fat32ReasonNoEnd},
        // fatgen103: after the end, "all of the DIR_Name[0] bytes in all of
        // the entries after this one are also set to 0", so a deleted entry
        // there is no end either. A label in the end's slot would leave the
        // first cluster without one, and drivers would read on.
        {"a deleted entry after the end", "F0x", 0, 0, Fat32ReasonNoEnd},
        // A label in the end's own slot, the cluster's last entry, would
        // leave the first cluster without its end. Drivers would then read
        // on into clusters that the module never read.
        {"the end as the first cluster's last entry", "", 0, 127, Fat32ReasonNoRoom},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = plain();
        files(&volume, rows[i].files_from, rows[i].files_to);
        lay(&volume, rows[i].layout);
        begin();
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32LeftAlone);
        CHECK_EQ(fat.reason, rows[i].reason);
        CHECK_EQ(seen.writes, 0);
    }
}

// A made-up card of 32 GB, 62,500,000 blocks, with 32 KiB clusters, as U4b
// asks: the root directory's first cluster holds 64 blocks, 8 times the
// buffer.
static Volume large(void) {
    card_init(&card, 62500000);
    Volume volume = image_volume(0, 62500000, 64);
    image_fat32(&card, &volume);
    return volume;
}

// U4b: a first cluster larger than the buffer. The module reads all of it,
// a buffer at a time, before it chooses, finds the end, a free slot or a
// label in a later block, and writes only the block that holds the entry.
TEST(name_first_cluster_larger_than_the_buffer) {
    static const struct {
        const char* name;
        uint32_t files; // files in the entries before this one
        struct {
            uint32_t at;
            char kind;
        } put[2]; // then these entries
        uint32_t at; // the entry named
    } rows[] = {
        {"the end in block 20", 330, {{0, 0}, {0, 0}}, 330},
        {"a free slot in block 10", 300, {{170, 'x'}, {0, 0}}, 170},
        {"a label in block 37, after a free slot in block 2", 596, {{40, 'x'}, {595, 'V'}}, 595},
        {"the end in the last block", 1008, {{0, 0}, {0, 0}}, 1008},
        // The end stays in the cluster when the label takes a deleted slot.
        {"a free slot, and the end as the cluster's last entry", 1023, {{500, 'x'}, {0, 0}}, 500},
        // D8 across a refill: a long name as the last entry of the first
        // buffer (127, block 7), so the deleted slot that starts the next
        // buffer (128, block 8) is skipped and the label goes to the end.
        {"not right after a long name that ends a buffer", 127, {{127, 'L'}, {128, 'x'}}, 129},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = large();
        files(&volume, 0, rows[i].files);
        for(int p = 0; p < 2 && rows[i].put[p].kind; p++) {
            kind(image_entry(&card, &volume, rows[i].put[p].at), rows[i].put[p].kind, rows[i].put[p].at);
        }
        begin();
        uint8_t* entry = image_entry(&want, &volume, rows[i].at);
        if(entry[11] == 0x08) {
            memcpy(entry, FAT32_NAME, 11);
        } else {
            memcpy(entry, new_label, IMAGE_ENTRY_SIZE);
        }
        Seen seen = name(&no_faults);
        check_named(&seen, &volume, rows[i].at);
        CHECK_EQ(seen.reads, 1 + 64 / FAT32_BUFFER_BLOCKS + 1);
    }
}

// The same card, left alone with nothing written, and a read that fails in a
// later part of the first cluster.
TEST(name_first_cluster_larger_than_the_buffer_left_alone) {
    static const struct {
        const char* name;
        uint32_t files; // files in the entries before this one
        uint32_t at; // then this entry, unless kind is 0
        char kind;
        Fat32Reason reason;
    } rows[] = {
        {"a full first cluster", 1024, 0, 0, Fat32ReasonNoEnd},
        {"the end as the cluster's last entry", 1023, 0, 0, Fat32ReasonNoRoom},
        // The end's rule holds across the buffer's refills: the end in block
        // 20, in the third buffer, and entry 640 the first of block 40, which
        // starts the sixth.
        {"the end in block 20, a file in block 40", 330, 640, 'F', Fat32ReasonNoEnd},
        {"the end in block 20, a deleted entry in block 40", 330, 640, 'x', Fat32ReasonNoEnd},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = large();
        files(&volume, 0, rows[i].files);
        if(rows[i].kind) kind(image_entry(&card, &volume, rows[i].at), rows[i].kind, rows[i].at);
        begin();
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32LeftAlone);
        CHECK_EQ(fat.reason, rows[i].reason);
        CHECK_EQ(seen.writes, 0);
    }

    test_row("a read that fails in block 40");
    Volume volume = large();
    files(&volume, 0, 20);
    begin();
    Faults faults = no_faults;
    faults.fail_read = image_entry_block(&volume, 40 * 16);
    Seen seen = name(&faults);
    CHECK_EQ(fat.naming, Fat32Failed);
    CHECK_EQ(fat.reason, Fat32ReasonReadError);
    CHECK_EQ(seen.writes, 0);
}

// fatgen103 allows clusters of 1, 2 and 4 sectors, smaller than the buffer.
// The module reads the root directory's first cluster and nothing past it, so
// a full one has no end, whatever the next blocks of the card hold.
TEST(name_first_cluster_smaller_than_the_buffer) {
    static const uint8_t clusters[] = {1, 2, 4};
    for(size_t i = 0; i < sizeof clusters; i++) {
        char row[48];
        snprintf(row, sizeof row, "%u sectors per cluster, all in use", clusters[i]);
        test_row(row);
        card_init(&card, 1000000);
        Volume volume = image_volume(0, 1000000, clusters[i]);
        image_fat32(&card, &volume);
        files(&volume, 0, 16u * clusters[i]);
        begin();
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32LeftAlone);
        CHECK_EQ(fat.reason, Fat32ReasonNoEnd);
        CHECK_EQ(seen.reads, 2);
        CHECK_EQ(seen.last_read, image_entry_block(&volume, 0));
        CHECK_EQ(seen.writes, 0);
    }
}

// put writes a little-endian number of size bytes into the card's block.
static void put(uint32_t block_number, uint32_t offset, int size, uint32_t value) {
    uint8_t* bytes = card_at(&card, block_number) + offset;
    for(int i = 0; i < size; i++) bytes[i] = (uint8_t)(value >> (8 * i));
}

// U4b: the boot sector and the volume are checked against the card before
// anything is trusted, one field at a time, as fatgen103 defines them. A
// card that fails a check is left alone like a card that isn't FAT32. The
// usual card has 124,752 clusters, so its last cluster is 124,753.
TEST(name_boot_sector_checked_field_by_field) {
    static const struct {
        const char* name;
        uint32_t offset;
        int size;
        uint32_t value;
        bool named;
    } rows[] = {
        {"no 0x55 in byte 510", 510, 1, 0x00, false},
        {"no 0xAA in byte 511", 511, 1, 0x00, false},
        // jmpBoot "has two allowed forms": EB ?? 90 and E9 ?? ??.
        {"jmpBoot 00 00 00", 0, 3, 0x000000, false},
        {"jmpBoot EB 58 00, no 0x90", 0, 3, 0x0058eb, false},
        {"jmpBoot 00 58 90, no 0xEB", 0, 3, 0x905800, false},
        {"jmpBoot EA 00 00", 0, 3, 0x0000ea, false},
        {"jmpBoot EB 00 90, any second byte", 0, 3, 0x9000eb, true},
        {"jmpBoot E9 00 00, the other form", 0, 3, 0x0000e9, true},
        // BPB_Media: "The legal values for this field are 0xF0, 0xF8, 0xF9,
        // 0xFA, 0xFB, 0xFC, 0xFD, 0xFE, and 0xFF."
        {"BPB_Media 0x00", 21, 1, 0x00, false},
        {"BPB_Media 0xF1", 21, 1, 0xf1, false},
        {"BPB_Media 0xF7", 21, 1, 0xf7, false},
        {"BPB_Media 0xF0", 21, 1, 0xf0, true},
        {"BPB_Media 0xFF", 21, 1, 0xff, true},
        {"BPB_BytsPerSec 1024", 11, 2, 1024, false},
        {"BPB_BytsPerSec 4096", 11, 2, 4096, false},
        {"BPB_BytsPerSec 0", 11, 2, 0, false},
        {"BPB_SecPerClus 0", 13, 1, 0, false},
        {"BPB_SecPerClus 3, not a power of 2", 13, 1, 3, false},
        {"BPB_SecPerClus 96, not a power of 2", 13, 1, 96, false},
        {"BPB_SecPerClus 255", 13, 1, 255, false},
        {"BPB_RsvdSecCnt 0", 14, 2, 0, false},
        {"BPB_NumFATs 0", 16, 1, 0, false},
        {"BPB_FATSz32 0", 36, 4, 0, false},
        {"FATs that fill the volume", 36, 4, 499985, false},
        {"FATs past 32 bits", 36, 4, 0x80000000, false},
        {"BPB_FATSz16 not 0", 22, 2, 976, false},
        {"BPB_RootEntCnt not 0", 17, 2, 16, false},
        {"BPB_FSVer 0:1", 42, 2, 0x0001, false},
        {"BPB_FSVer 1:0", 42, 2, 0x0100, false},
        {"BPB_RootClus 0", 44, 4, 0, false},
        {"BPB_RootClus 1", 44, 4, 1, false},
        {"BPB_RootClus past the last cluster", 44, 4, 124754, false},
        {"BPB_RootClus the last cluster", 44, 4, 124753, true},
        {"BPB_ExtFlags: only FAT 2 active, of 2", 40, 2, 0x82, false},
        {"BPB_ExtFlags: only FAT 1 active", 40, 2, 0x81, true},
        {"BPB_ExtFlags: mirrored, bits 0-3 ignored", 40, 2, 0x0f, true},
        {"BPB_TotSec32 past the card", 32, 4, 1000001, false},
        {"BPB_TotSec32 the whole card", 32, 4, 1000000, true},
        {"BPB_TotSec32 less than the card", 32, 4, 999999, true},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        Volume volume = plain();
        put(0, rows[i].offset, rows[i].size, rows[i].value);
        if(rows[i].offset == 44) volume.root = rows[i].value;
        begin();
        if(rows[i].named) {
            wants(&volume, 0, new_label);
            Seen seen = name(&no_faults);
            check_named(&seen, &volume, 0);
            continue;
        }
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32LeftAlone);
        CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
        CHECK_EQ(seen.reads, 1);
        CHECK_EQ(seen.writes, 0);
        // And no clean-shutdown bit is read.
        seen = clean(&no_faults);
        CHECK_EQ(fat.shutdown, Fat32NoVolume);
        CHECK_EQ(seen.reads, 1);
        CHECK_EQ(seen.writes, 0);
    }
}

// fatgen103: BPB_TotSec16 must be 0 on FAT32. A volume of 65,535 sectors
// with 1 sector per cluster, 1 reserved sector and one FAT of 1 sector has
// 65,533 clusters, a FAT32 count, yet its BPB_TotSec16 isn't 0.
TEST(name_boot_sector_with_bpb_totsec16) {
    card_init(&card, 1000000);
    Volume volume = image_volume(0, 65535, 1);
    volume.reserved = 1;
    volume.fats = 1;
    volume.fat_size = 1;
    image_fat32(&card, &volume);
    begin();
    wants(&volume, 0, new_label);
    Seen seen = name(&no_faults);
    check_named(&seen, &volume, 0);

    test_row("BPB_TotSec16 65,535");
    card_init(&card, 1000000);
    image_fat32(&card, &volume);
    put(0, 19, 2, 65535);
    begin();
    seen = name(&no_faults);
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(seen.writes, 0);
}

// fatgen103, "FAT Type Determination": the type comes from the count of
// clusters and nothing else, never from FilSysType. Fewer than 65,525 is
// FAT12 or FAT16, which the module leaves alone, as it does exFAT, whose boot
// sector has 0 where FAT's BPB would be (exFAT specification, 3.1.3).
TEST(name_fat_type_from_the_count_of_clusters) {
    test_row("FAT16");
    card_init(&card, 1000000);
    image_fat16(&card, 0, 200000, 4, "FAT16   ");
    begin();
    Seen seen = name(&no_faults);
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(seen.writes, 0);

    test_row("FAT16 that calls itself FAT32");
    card_init(&card, 1000000);
    image_fat16(&card, 0, 200000, 4, "FAT32   ");
    begin();
    seen = name(&no_faults);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(seen.writes, 0);

    test_row("exFAT");
    card_init(&card, 1000000);
    image_exfat(&card, 0, 1000000);
    begin();
    seen = name(&no_faults);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(seen.writes, 0);

    test_row("FAT32 that calls itself FAT16");
    card_init(&card, 1000000);
    Volume volume = image_volume(0, 1000000, 8);
    volume.type = "FAT16   ";
    image_fat32(&card, &volume);
    begin();
    wants(&volume, 0, new_label);
    seen = name(&no_faults);
    check_named(&seen, &volume, 0);

    // With 32 reserved sectors and two FATs of 512 sectors, 1,056 sectors
    // come before the data region: 1,056 + 65,525 * 8 = 525,256.
    test_row("65,525 clusters, the fewest of FAT32");
    card_init(&card, 1000000);
    volume = image_volume(0, 525256, 8);
    volume.fat_size = 512;
    image_fat32(&card, &volume);
    begin();
    wants(&volume, 0, new_label);
    seen = name(&no_faults);
    check_named(&seen, &volume, 0);

    test_row("65,524 clusters, FAT16");
    card_init(&card, 1000000);
    volume = image_volume(0, 525255, 8);
    volume.fat_size = 512;
    image_fat32(&card, &volume);
    begin();
    seen = name(&no_faults);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(seen.writes, 0);
}

// The usual card behind a legacy MBR: one FAT32 partition from block 8192 to
// the card's end (UEFI 2.10, 5.2.1).
static Volume partitioned(void) {
    card_init(&card, 1000000);
    image_mbr(&card, (const Partition[4]){{0x0c, 8192, 991808}, {0}, {0}, {0}});
    Volume volume = image_volume(8192, 991808, 8);
    image_fat32(&card, &volume);
    return volume;
}

// D8, partition tables: a first block that isn't a boot sector but ends with
// 0x55AA is read as a legacy MBR. With exactly one partition record in use,
// whose first block is a FAT32 boot sector, the name is written in that
// volume, whose blocks count from the partition's start. Block 0 and the
// boot sector stay unchanged.
TEST(name_in_the_one_partition) {
    Volume volume = partitioned();
    begin();
    wants(&volume, 0, new_label);
    Seen seen = name(&no_faults);
    check_named(&seen, &volume, 0);
    CHECK_EQ(seen.written, 8192 + 32 + 2 * volume.fat_size);
    CHECK_EQ(seen.reads, 4);
}

// D8 and UEFI 2.10, 5.2.1: the volume behind a legacy MBR is used only if
// exactly one of the four records is in use (OSType other than 0), starts
// after block 0, ends within the card, and starts with a FAT32 boot sector
// whose volume ends within the partition. The type byte isn't trusted.
TEST(name_partition_tables) {
    static const struct {
        const char* name;
        Partition records[4];
        char inside; // block 8192 holds F a FAT32 volume of 991,808 sectors, E exFAT, or 0 nothing
        bool named;
        unsigned reads; // when left alone
    } rows[] = {
        {"the one record in use is the last", {{0}, {0}, {0}, {0x0c, 8192, 991808}}, 'F', true, 0},
        {"records of type 0 aren't in use, whatever else they hold",
         {{0x00, 100, 200}, {0x0c, 8192, 991808}, {0x00, 8192, 991808}, {0}},
         'F',
         true,
         0},
        {"the type isn't trusted", {{0x83, 8192, 991808}, {0}, {0}, {0}}, 'F', true, 0},
        {"two records in use", {{0x0c, 8192, 991808}, {0x0c, 8192, 991808}, {0}, {0}}, 'F', false, 1},
        {"two records in use, the second of size 0", {{0x0c, 8192, 991808}, {0x0c, 5000, 0}, {0}, {0}}, 'F', false, 1},
        {"a record that starts at block 0", {{0x0c, 0, 1000000}, {0}, {0}, {0}}, 'F', false, 1},
        {"a record that runs past the card", {{0x0c, 8192, 991809}, {0}, {0}, {0}}, 'F', false, 1},
        {"a record that starts past the card", {{0x0c, 1000000, 1}, {0}, {0}, {0}}, 'F', false, 1},
        {"a record whose end passes 32 bits", {{0x0c, 8192, 0xffffe000}, {0}, {0}, {0}}, 'F', false, 1},
        {"no record in use", {{0}, {0}, {0}, {0}}, 'F', false, 1},
        // An empty partition holds no volume, not even its first block.
        {"a record of size 0 at the card's end", {{0x0c, 1000000, 0}, {0}, {0}, {0}}, 'F', false, 1},
        {"a record of size 0", {{0x0c, 8192, 0}, {0}, {0}, {0}}, 'F', false, 1},
        {"an exFAT partition", {{0x07, 8192, 991808}, {0}, {0}, {0}}, 'E', false, 2},
        {"a protective MBR for a GPT card", {{0xee, 1, 999999}, {0}, {0}, {0}}, 0, false, 2},
        {"a volume larger than its partition", {{0x0c, 8192, 991807}, {0}, {0}, {0}}, 'F', false, 2},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        card_init(&card, 1000000);
        image_mbr(&card, rows[i].records);
        Volume volume = image_volume(8192, 991808, 8);
        if(rows[i].inside == 'F') image_fat32(&card, &volume);
        if(rows[i].inside == 'E') image_exfat(&card, 8192, 991808);
        begin();
        if(rows[i].named) {
            wants(&volume, 0, new_label);
            Seen seen = name(&no_faults);
            check_named(&seen, &volume, 0);
            continue;
        }
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32LeftAlone);
        CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
        CHECK_EQ(seen.reads, rows[i].reads);
        CHECK_EQ(seen.writes, 0);
        // And no clean-shutdown bit is read.
        seen = clean(&no_faults);
        CHECK_EQ(fat.shutdown, Fat32NoVolume);
        CHECK_EQ(seen.reads, rows[i].reads);
        CHECK_EQ(seen.writes, 0);
    }
}

// A read of the partition's first block that fails.
TEST(name_read_of_the_partition_fails) {
    partitioned();
    begin();
    Faults faults = no_faults;
    faults.fail_read = 8192;
    Seen seen = name(&faults);
    CHECK_EQ(fat.naming, Fat32Failed);
    CHECK_EQ(fat.reason, Fat32ReasonReadError);
    CHECK_EQ(seen.reads, 2);
    CHECK_EQ(seen.writes, 0);
}

// UEFI 2.10, 5.2.1: a legacy MBR's Signature "must be 0xaa55", 0x55 in byte
// 510 and 0xAA in byte 511. Without it block 0 is no MBR, so its one record
// in use, and the FAT32 volume it leads to, are never looked at.
TEST(name_mbr_needs_its_signature) {
    static const struct {
        const char* name;
        uint32_t byte;
    } rows[] = {
        {"no 0x55 in byte 510", 510},
        {"no 0xAA in byte 511", 511},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        partitioned();
        card_at(&card, 0)[rows[i].byte] = 0;
        begin();
        Seen seen = name(&no_faults);
        CHECK_EQ(fat.naming, Fat32LeftAlone);
        CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
        CHECK_EQ(seen.reads, 1);
        CHECK_EQ(seen.writes, 0);
        seen = clean(&no_faults);
        CHECK_EQ(fat.shutdown, Fat32NoVolume);
        CHECK_EQ(seen.reads, 1);
    }
}


// D4 and fatgen103, "FAT Data Structure": bit 27 of FAT entry 1,
// ClnShutBitMask 0x08000000, is 1 when the volume was dismounted cleanly and
// 0 when it wasn't. Bit 26, HrdErrBitMask, is another matter. Entry 1 is the
// second 4 bytes of the FAT's first sector. Only the first FAT changes here,
// and the second keeps the bit set.
TEST(clean_bit_27_of_fat_entry_1) {
    static const struct {
        const char* name;
        uint32_t entry;
        Fat32Shutdown want;
    } rows[] = {
        {"set, as formatted", 0x0fffffff, Fat32Clean},
        {"clear", 0x07ffffff, Fat32Clear},
        {"set, with the hard-error bit clear", 0x0bffffff, Fat32Clean},
        {"clear, with only the hard-error bit set", 0x04000000, Fat32Clear},
        {"set alone", 0x08000000, Fat32Clean},
        {"all bits but this one", 0xf7ffffff, Fat32Clear},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        plain();
        put(32, 4, 4, rows[i].entry);
        begin();
        Seen seen = clean(&no_faults);
        CHECK_EQ(fat.shutdown, rows[i].want);
        CHECK_EQ(seen.reads, 2);
        CHECK_EQ(seen.last_read, 32);
        CHECK_EQ(seen.writes, 0);
    }
}

// D4: a read error counts as a clear bit.
TEST(clean_read_errors_count_as_clear) {
    static const struct {
        const char* name;
        bool partitioned;
        uint32_t fail;
        unsigned reads;
    } rows[] = {
        {"block 0", false, 0, 1},
        {"the FAT's first sector", false, 32, 2},
        {"the partition's first block", true, 8192, 2},
        {"the partition's FAT", true, 8192 + 32, 3},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        if(rows[i].partitioned) {
            partitioned();
        } else {
            plain();
        }
        begin();
        Faults faults = no_faults;
        faults.fail_read = rows[i].fail;
        Seen seen = clean(&faults);
        CHECK_EQ(fat.shutdown, Fat32Clear);
        CHECK_EQ(seen.reads, rows[i].reads);
        CHECK_EQ(seen.writes, 0);
    }
}

// U4b: a card without a FAT32 volume has no bit, so no unchecked-card text.
TEST(clean_no_fat32_volume) {
    test_row("a blank card");
    card_init(&card, 1000000);
    begin();
    Seen seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32NoVolume);
    CHECK_EQ(seen.reads, 1);

    test_row("FAT16");
    card_init(&card, 1000000);
    image_fat16(&card, 0, 200000, 4, "FAT16   ");
    begin();
    seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32NoVolume);

    test_row("exFAT");
    card_init(&card, 1000000);
    image_exfat(&card, 0, 1000000);
    begin();
    seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32NoVolume);

    test_row("a volume past the card");
    plain();
    put(0, 32, 4, 1000001);
    begin();
    seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32NoVolume);
    CHECK_EQ(seen.reads, 1);

    test_row("two partitions");
    card_init(&card, 1000000);
    image_mbr(&card, (const Partition[4]){{0x0c, 8192, 491808}, {0x0c, 500000, 500000}, {0}, {0}});
    begin();
    seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32NoVolume);
    CHECK_EQ(seen.reads, 1);
    CHECK_EQ(seen.writes, 0);
}

// fatgen103, BPB_ExtFlags: with bit 7 set the FAT isn't mirrored, and only
// the FAT that bits 0-3 name is active, so entry 1 is read from it. With bit
// 7 clear, bits 0-3 mean nothing and the first FAT is read.
TEST(clean_bit_of_the_active_fat) {
    static const struct {
        const char* name;
        uint16_t flags;
        uint32_t first, second; // entry 1 of each FAT
        uint32_t read; // the sector read
        Fat32Shutdown want;
    } rows[] = {
        {"only FAT 1 active, clear there", 0x81, 0x0fffffff, 0x07ffffff, 32 + 976, Fat32Clear},
        {"only FAT 1 active, set there", 0x81, 0x07ffffff, 0x0fffffff, 32 + 976, Fat32Clean},
        {"only FAT 0 active", 0x80, 0x07ffffff, 0x0fffffff, 32, Fat32Clear},
        {"mirrored, bits 0-3 meaning nothing", 0x01, 0x0fffffff, 0x07ffffff, 32, Fat32Clean},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        plain();
        put(0, 40, 2, rows[i].flags);
        put(32, 4, 4, rows[i].first);
        put(32 + 976, 4, 4, rows[i].second);
        begin();
        Seen seen = clean(&no_faults);
        CHECK_EQ(fat.shutdown, rows[i].want);
        CHECK_EQ(seen.last_read, rows[i].read);
        CHECK_EQ(seen.writes, 0);
    }
}

// D8: behind a legacy MBR, the bit comes from the partition's volume, whose
// FAT starts 32 sectors into it.
TEST(clean_bit_of_the_partition) {
    partitioned();
    put(8192 + 32, 4, 4, 0x07ffffff);
    begin();
    Seen seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32Clear);
    CHECK_EQ(seen.last_read, 8192 + 32);
    CHECK_EQ(seen.reads, 3);

    test_row("set");
    partitioned();
    begin();
    seen = clean(&no_faults);
    CHECK_EQ(fat.shutdown, Fat32Clean);
    CHECK_EQ(seen.writes, 0);
}

// The screen says why the name was left alone or failed (D8), without the
// card's old label: one short line for each reason. The bound here is 21
// characters; U5 sets the screen's own from its font.
TEST(reason_texts) {
    static const struct {
        Fat32Reason reason;
        const char* text;
    } rows[] = {
        {Fat32ReasonNone, ""},
        {Fat32ReasonReadOnly, "Lent read-only."},
        {Fat32ReasonNoVolume, "No FAT32 volume."},
        {Fat32ReasonNoEnd, "Root folder too long."},
        {Fat32ReasonNoRoom, "No room for the name."},
        {Fat32ReasonTwoLabels, "Card has two names."},
        {Fat32ReasonReadError, "Card read failed."},
        {Fat32ReasonWriteError, "Card write failed."},
        {Fat32ReasonMismatch, "Name read back wrong."},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].text);
        const char* text = fat32_reason_text(rows[i].reason);
        CHECK(strcmp(text, rows[i].text) == 0);
        CHECK(strlen(text) <= 21);
    }
    test_row("not a reason");
    CHECK(strcmp(fat32_reason_text((Fat32Reason)(Fat32ReasonMismatch + 1)), "") == 0);
    CHECK(strcmp(fat32_reason_text((Fat32Reason)99), "") == 0);
}

// fatgen103, "FAT Directory Structure": DIR_Name[0] may not be 0x20, and no
// byte may be below 0x20 or one of 0x22, 0x2A-0x2C, 0x2E, 0x2F, 0x3A-0x3F,
// 0x5B-0x5D and 0x7C. The plan departs from it in one point: lower case is
// kept, because Finder shows it and macOS's checker accepts it (D8). The
// module also keeps to plain ASCII, so 0x7F and bytes from 0x80 are refused.
// A name that breaks a rule is refused before anything is read, wherever the
// byte sits: first, inside, or last of the 11.
TEST(name_checked_against_fat_label_rules) {
    static const char* const allowed[] = {
        FAT32_NAME,
        "FLIPPER SD ",
        "ABCDEFGHIJK",
        "a          ",
        "!#$%&'()-@^",
        "_`{}~09AZaz",
    };
    for(size_t i = 0; i < sizeof allowed / sizeof allowed[0]; i++) {
        test_row(allowed[i]);
        Volume volume = plain();
        begin();
        uint8_t label[IMAGE_ENTRY_SIZE] = {0};
        memcpy(label, allowed[i], 11);
        label[11] = 0x08;
        wants(&volume, 0, label);
        memset(&fat, 0xaa, sizeof fat);
        Seen seen = run(&fat, fat32_name(&fat, card.blocks, buffer, allowed[i], false), &no_faults);
        check_named(&seen, &volume, 0);
    }
    static const char refused[] = "\"*+,./:;<=>?[\\]|\x01\x05\x1f\x7f\x80\xe5\xff";
    static const int places[] = {0, 3, FAT32_LABEL_SIZE - 1};
    for(size_t i = 0; i < sizeof refused - 1; i++) {
        for(size_t p = 0; p < sizeof places / sizeof places[0]; p++) {
            char label[12] = "FLIPPER SD ";
            label[places[p]] = refused[i];
            char row[32];
            snprintf(row, sizeof row, "byte 0x%02x at %d", (uint8_t)refused[i], places[p]);
            test_row(row);
            plain();
            begin();
            memset(&fat, 0xaa, sizeof fat);
            Seen seen = run(&fat, fat32_name(&fat, card.blocks, buffer, label, false), &no_faults);
            CHECK_EQ(fat.naming, Fat32LeftAlone);
            CHECK_EQ(fat.reason, Fat32ReasonBadName);
            CHECK_EQ(seen.reads, 0);
        }
    }
    test_row("a space first");
    plain();
    begin();
    memset(&fat, 0xaa, sizeof fat);
    Seen seen = run(&fat, fat32_name(&fat, card.blocks, buffer, " FLIPPERSD ", false), &no_faults);
    CHECK_EQ(fat.reason, Fat32ReasonBadName);
    CHECK_EQ(seen.reads, 0);
    CHECK(strcmp(fat32_reason_text(Fat32ReasonBadName), "Name not allowed.") == 0);
}

// The module takes a result only when it asked for one. After the end, or on
// a Fat32 that never started, fat32_step gives the end again and changes no
// result.
TEST(step_after_the_end_changes_nothing) {
    Volume volume = plain();
    begin();
    wants(&volume, 0, new_label);
    name(&no_faults);
    for(int ok = 0; ok < 2; ok++) {
        CHECK_EQ(fat32_step(&fat, ok).op, Fat32Done);
        CHECK_EQ(fat.naming, Fat32Named);
        CHECK_EQ(fat.reason, Fat32ReasonNone);
    }

    test_row("after the clean-shutdown bit");
    plain();
    begin();
    clean(&no_faults);
    CHECK_EQ(fat32_step(&fat, false).op, Fat32Done);
    CHECK_EQ(fat.shutdown, Fat32Clean);

    test_row("after a read-only lend");
    memset(&fat, 0xaa, sizeof fat);
    fat32_name(&fat, card.blocks, buffer, FAT32_NAME, true);
    CHECK_EQ(fat32_step(&fat, false).op, Fat32Done);
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonReadOnly);

    test_row("never started");
    static Fat32 zero;
    CHECK_EQ(fat32_step(&zero, true).op, Fat32Done);
    CHECK_EQ(fat32_step(&zero, false).op, Fat32Done);
    CHECK_EQ(zero.naming, 0);
    CHECK_EQ(zero.shutdown, 0);
}

// The name and the bit are separate results, which the caller may keep in one
// Fat32 for a whole lend: a job sets only its own, however it ends.
TEST(each_job_sets_only_its_own_results) {
    Faults fail_block_0 = no_faults;
    fail_block_0.fail_read = 0;

    test_row("the bit unread after the name");
    Volume volume = plain();
    begin();
    wants(&volume, 0, new_label);
    name(&no_faults);
    begin();
    run(&fat, fat32_clean(&fat, card.blocks, buffer), &fail_block_0);
    CHECK_EQ(fat.shutdown, Fat32Clear);
    CHECK_EQ(fat.naming, Fat32Named);
    CHECK_EQ(fat.reason, Fat32ReasonNone);

    test_row("no volume for the bit after the name");
    put(0, 510, 1, 0);
    begin();
    run(&fat, fat32_clean(&fat, card.blocks, buffer), &no_faults);
    CHECK_EQ(fat.shutdown, Fat32NoVolume);
    CHECK_EQ(fat.naming, Fat32Named);
    CHECK_EQ(fat.reason, Fat32ReasonNone);

    test_row("the name unread after the bit");
    plain();
    begin();
    clean(&no_faults);
    run(&fat, fat32_name(&fat, card.blocks, buffer, FAT32_NAME, false), &fail_block_0);
    CHECK_EQ(fat.naming, Fat32Failed);
    CHECK_EQ(fat.reason, Fat32ReasonReadError);
    CHECK_EQ(fat.shutdown, Fat32Clean);

    test_row("no volume for the name after the bit");
    put(0, 510, 1, 0);
    begin();
    run(&fat, fat32_name(&fat, card.blocks, buffer, FAT32_NAME, false), &no_faults);
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonNoVolume);
    CHECK_EQ(fat.shutdown, Fat32Clean);
}

// name_again runs the name step on the card with the Fat32 as the last job
// left it.
static Seen name_again(void) {
    return run(&fat, fat32_name(&fat, card.blocks, buffer, FAT32_NAME, false), &no_faults);
}

// The scan of the root directory starts afresh with each job, also on a
// Fat32 that earlier jobs used. Each card here would be misread with what the
// card before it left behind: a long name last, the end, an entry in use
// after it, a label, a free slot, entries after the end, and the blocks
// scanned.
TEST(name_scan_starts_afresh_for_each_job) {
    memset(&fat, 0xaa, sizeof fat);
    test_row("no end, and a long name last");
    Volume volume = plain();
    files(&volume, 0, 127);
    kind(image_entry(&card, &volume, 127), 'L', 127);
    begin();
    Seen seen = name_again();
    CHECK_EQ(fat.reason, Fat32ReasonNoEnd);
    CHECK_EQ(seen.writes, 0);

    test_row("then a free slot first");
    volume = plain();
    lay(&volume, "xF");
    begin();
    wants(&volume, 0, new_label);
    seen = name_again();
    check_named(&seen, &volume, 0);

    test_row("then an entry in use after the end");
    volume = plain();
    lay(&volume, "F0F");
    begin();
    seen = name_again();
    CHECK_EQ(fat.reason, Fat32ReasonNoEnd);
    CHECK_EQ(seen.writes, 0);

    test_row("then a label to update");
    volume = plain();
    lay(&volume, "FV");
    begin();
    memcpy(image_entry(&want, &volume, 1), FAT32_NAME, 11);
    seen = name_again();
    check_named(&seen, &volume, 1);

    test_row("then the end as the first cluster's last entry");
    volume = plain();
    files(&volume, 0, 127);
    begin();
    seen = name_again();
    CHECK_EQ(fat.naming, Fat32LeftAlone);
    CHECK_EQ(fat.reason, Fat32ReasonNoRoom);
    CHECK_EQ(seen.writes, 0);
}
