#include "fat32.h"

#include <string.h>

enum {
    JobName = 1,
    JobClean,
};

// What the last action was for.
enum {
    StepNone, // nothing: the job ended, or never started
    StepBoot, // block 0
    StepPartition, // the first block of the partition in a legacy MBR
    StepRoot, // a part of the root directory's first cluster
    StepWrite, // the label's block, written
    StepReadBack, // the label's block, read back
    StepFat, // the active FAT's first sector
};

static uint16_t get_le16(const uint8_t* bytes) {
    return (uint16_t)(bytes[0] | bytes[1] << 8);
}

static uint32_t get_le32(const uint8_t* bytes) {
    return (uint32_t)get_le16(bytes) | (uint32_t)get_le16(bytes + 2) << 16;
}

// stop ends the job. Until the next start the module asks for nothing.
static Fat32Action stop(Fat32* fat) {
    fat->step = StepNone;
    return (Fat32Action){.op = Fat32Done};
}

static Fat32Action done(Fat32* fat, Fat32Naming naming, Fat32Reason reason) {
    fat->naming = naming;
    fat->reason = reason;
    return stop(fat);
}

// bit ends the clean-shutdown job with its result.
static Fat32Action bit(Fat32* fat, Fat32Shutdown shutdown) {
    fat->shutdown = shutdown;
    return stop(fat);
}

// no_volume ends either job on a card without a FAT32 volume.
static Fat32Action no_volume(Fat32* fat) {
    if(fat->job == JobClean) return bit(fat, Fat32NoVolume);
    return done(fat, Fat32LeftAlone, Fat32ReasonNoVolume);
}

static Fat32Action read_block(Fat32* fat, uint8_t step, uint32_t block) {
    fat->step = step;
    return (Fat32Action){.op = Fat32Read, .block = block, .count = 1, .data = fat->buffer};
}

// allowed checks a label against fatgen103's rules for DIR_Name, but keeps
// lower case, as D8 does, and plain ASCII.
static bool allowed(const char name[FAT32_LABEL_SIZE]) {
    static const char refused[] = "\"*+,./:;<=>?[\\]|";
    if(name[0] == ' ') return false;
    for(int i = 0; i < FAT32_LABEL_SIZE; i++) {
        uint8_t c = (uint8_t)name[i];
        if(c < 0x20 || c > 0x7e || memchr(refused, c, sizeof refused - 1)) return false;
    }
    return true;
}

Fat32Action fat32_name(
    Fat32* fat,
    uint32_t card_blocks,
    uint8_t buffer[FAT32_BUFFER_SIZE],
    const char name[FAT32_LABEL_SIZE],
    bool read_only) {
    if(read_only) return done(fat, Fat32LeftAlone, Fat32ReasonReadOnly);
    if(!allowed(name)) return done(fat, Fat32LeftAlone, Fat32ReasonBadName);
    fat->job = JobName;
    fat->card_blocks = card_blocks;
    fat->buffer = buffer;
    memcpy(fat->name, name, FAT32_LABEL_SIZE);
    return read_block(fat, StepBoot, 0);
}

// read_root asks for the next part of the root directory's first cluster,
// as much of it as the buffer holds.
static Fat32Action read_root(Fat32* fat) {
    fat->part = fat->cluster - fat->scanned;
    if(fat->part > FAT32_BUFFER_BLOCKS) fat->part = FAT32_BUFFER_BLOCKS;
    fat->step = StepRoot;
    return (Fat32Action){.op = Fat32Read, .block = fat->root + fat->scanned, .count = fat->part, .data = fat->buffer};
}

// volume checks a boot sector, of a volume that may span limit blocks, as
// fatgen103 defines its fields ("Boot Sector and BPB", "FAT Type
// Determination"), and takes from it where the root directory starts.
static bool volume(Fat32* fat, const uint8_t* sector, uint32_t start, uint32_t limit) {
    if(sector[510] != 0x55 || sector[511] != 0xaa) return false;
    // jmpBoot has two allowed forms, EB ?? 90 and E9 ?? ??.
    if(!(sector[0] == 0xeb && sector[2] == 0x90) && sector[0] != 0xe9) return false;
    if(sector[21] != 0xf0 && sector[21] < 0xf8) return false; // BPB_Media: 0xF0, or 0xF8 to 0xFF
    if(get_le16(sector + 11) != FAT32_BLOCK_SIZE) return false; // BPB_BytsPerSec
    uint8_t cluster = sector[13]; // BPB_SecPerClus: 1, 2, 4, ... 128
    if(cluster == 0 || (cluster & (cluster - 1)) != 0) return false;
    uint16_t reserved = get_le16(sector + 14); // BPB_RsvdSecCnt
    uint8_t fats = sector[16]; // BPB_NumFATs
    uint16_t root_entries = get_le16(sector + 17); // BPB_RootEntCnt
    uint16_t total16 = get_le16(sector + 19); // BPB_TotSec16
    uint16_t fat_size16 = get_le16(sector + 22); // BPB_FATSz16
    uint32_t fat_size = fat_size16 ? fat_size16 : get_le32(sector + 36); // or BPB_FATSz32
    uint32_t total = total16 ? total16 : get_le32(sector + 32); // or BPB_TotSec32
    if(reserved == 0 || fats == 0 || fat_size == 0) return false;
    // The sectors in front of the data region, as fatgen103 counts them.
    uint64_t front = reserved + (uint64_t)fats * fat_size + ((uint32_t)root_entries * 32 + 511) / 512;
    if(front >= total) return false;
    uint32_t clusters = (uint32_t)((total - front) / cluster);
    // The type comes from the count of clusters and nothing else.
    if(clusters < 65525) return false;
    // On FAT32 these must be 0, and the version 0:0.
    if(total16 != 0 || fat_size16 != 0 || root_entries != 0) return false;
    if(get_le16(sector + 42) != 0) return false; // BPB_FSVer
    uint32_t root = get_le32(sector + 44); // BPB_RootClus
    if(root < 2 || root > (uint64_t)clusters + 1) return false;
    uint16_t flags = get_le16(sector + 40); // BPB_ExtFlags: bit 7 set, only FAT bits 0-3 is active
    if((flags & 0x80) && (flags & 0x0f) >= fats) return false;
    if(total > limit) return false;
    // Each block below lies before start + total, and so within the card:
    // none of the sums can pass 32 bits.
    fat->fat = start + reserved + ((flags & 0x80) ? (flags & 0x0f) : 0) * fat_size;
    fat->cluster = cluster;
    fat->root = start + (uint32_t)front + (root - 2) * cluster;
    return true;
}

// found starts on the volume: the clean-shutdown bit, or the scan of the
// root directory's first cluster.
static Fat32Action found(Fat32* fat) {
    if(fat->job == JobClean) return read_block(fat, StepFat, fat->fat);
    fat->after_long = fat->end = fat->broken = fat->after_end = fat->free_slot = false;
    fat->labels = 0;
    fat->scanned = 0;
    return read_root(fat);
}

// boot reads block 0: a boot sector, or else a legacy MBR (UEFI 2.10, 5.2.1)
// whose partition record in use leads to one.
static Fat32Action boot(Fat32* fat) {
    const uint8_t* block = fat->buffer;
    if(volume(fat, block, 0, fat->card_blocks)) return found(fat);
    if(block[510] == 0x55 && block[511] == 0xaa) {
        int used = 0;
        for(int i = 0; i < 4; i++) {
            const uint8_t* record = block + 446 + 16 * i;
            if(record[4] == 0) continue; // OSType 0: not in use
            used++;
            fat->start = get_le32(record + 8); // StartingLBA
            fat->size = get_le32(record + 12); // SizeInLBA
        }
        // The partition must hold at least its first block, after block 0.
        if(used == 1 && fat->start > 0 && fat->size > 0 && (uint64_t)fat->start + fat->size <= fat->card_blocks) {
            return read_block(fat, StepPartition, fat->start);
        }
    }
    return no_volume(fat);
}

// partition reads the first block of the partition.
static Fat32Action partition(Fat32* fat) {
    if(!volume(fat, fat->buffer, fat->start, fat->size)) return no_volume(fat);
    return found(fat);
}

// keep saves the block that holds the entry the name may go in.
static void keep(Fat32* fat, const uint8_t* block, uint32_t number, uint32_t offset) {
    memcpy(fat->saved, block, FAT32_BLOCK_SIZE);
    fat->slot = number;
    fat->offset = offset;
}

// scan looks at the entry at offset in a block of the root directory's first
// cluster, in their order (fatgen103, "FAT Directory Structure").
static void scan(Fat32* fat, const uint8_t* block, uint32_t number, uint32_t offset) {
    const uint8_t* entry = block + offset;
    if(fat->end) {
        // After the end every entry starts with 0, deleted ones included.
        if(entry[0] != 0x00) fat->broken = true;
        fat->after_end = true;
        return;
    }
    bool is_free = entry[0] == 0x00 || entry[0] == 0xe5;
    bool is_long = !is_free && (entry[11] & 0x3f) == 0x0f;
    if(!is_free && !is_long && (entry[11] & 0x18) == 0x08) {
        fat->labels++;
        keep(fat, block, number, offset);
    } else if(is_free && !fat->after_long && !fat->free_slot) {
        fat->free_slot = true;
        if(fat->labels == 0) keep(fat, block, number, offset);
    }
    fat->end = entry[0] == 0x00;
    fat->after_long = is_long;
}

// choose writes the name into the label, or into a new label in the free
// slot, if the first cluster allows it. keep() saved the label's block, or
// else the free slot's. Without either, offset is stale, so no pointer is
// made from it until one of them is known.
static Fat32Action choose(Fat32* fat) {
    if(fat->labels > 1) return done(fat, Fat32LeftAlone, Fat32ReasonTwoLabels);
    if(fat->labels == 1 && memcmp(fat->saved + fat->offset, fat->name, FAT32_LABEL_SIZE) == 0) {
        return done(fat, Fat32AlreadyNamed, Fat32ReasonNone);
    }
    if(!fat->end || fat->broken) return done(fat, Fat32LeftAlone, Fat32ReasonNoEnd);
    if(fat->labels == 0 && !fat->free_slot) return done(fat, Fat32LeftAlone, Fat32ReasonNoRoom);
    uint8_t* entry = fat->saved + fat->offset;
    if(fat->labels == 0) {
        // The end's own slot only while an entry follows it in the first
        // cluster, so that the cluster still holds the end.
        if(entry[0] == 0x00 && !fat->after_end) return done(fat, Fat32LeftAlone, Fat32ReasonNoRoom);
        memset(entry, 0, 32);
        entry[11] = 0x08;
    }
    memcpy(entry, fat->name, FAT32_LABEL_SIZE);
    fat->step = StepWrite;
    return (Fat32Action){.op = Fat32Write, .block = fat->slot, .count = 1, .data = fat->saved};
}

// root scans the part of the root directory's first cluster in the buffer,
// and chooses once it has seen all of it.
static Fat32Action root(Fat32* fat) {
    for(uint32_t b = 0; b < fat->part; b++) {
        for(uint32_t offset = 0; offset < FAT32_BLOCK_SIZE; offset += 32) {
            scan(fat, fat->buffer + b * FAT32_BLOCK_SIZE, fat->root + fat->scanned + b, offset);
        }
    }
    fat->scanned += fat->part;
    if(fat->scanned < fat->cluster) return read_root(fat);
    return choose(fat);
}

Fat32Action fat32_step(Fat32* fat, bool ok) {
    if(fat->step == StepNone) return stop(fat);
    if(!ok) {
        if(fat->job == JobClean) return bit(fat, Fat32Clear); // a read error counts as clear
        return done(fat, Fat32Failed, fat->step == StepWrite ? Fat32ReasonWriteError : Fat32ReasonReadError);
    }
    switch(fat->step) {
    case StepBoot:
        return boot(fat);
    case StepPartition:
        return partition(fat);
    case StepRoot:
        return root(fat);
    case StepWrite:
        return read_block(fat, StepReadBack, fat->slot);
    case StepFat:
        // FAT entry 1 is the second of the sector's 4-byte entries.
        return bit(fat, (get_le32(fat->buffer + 4) & 0x08000000) ? Fat32Clean : Fat32Clear);
    default:
        if(memcmp(fat->buffer, fat->saved, FAT32_BLOCK_SIZE) != 0) return done(fat, Fat32Failed, Fat32ReasonMismatch);
        return done(fat, Fat32Named, Fat32ReasonNone);
    }
}

Fat32Action fat32_clean(Fat32* fat, uint32_t card_blocks, uint8_t buffer[FAT32_BUFFER_SIZE]) {
    fat->job = JobClean;
    fat->card_blocks = card_blocks;
    fat->buffer = buffer;
    return read_block(fat, StepBoot, 0);
}

const char* fat32_reason_text(Fat32Reason reason) {
    static const char* const texts[] = {
        [Fat32ReasonNone] = "",
        [Fat32ReasonReadOnly] = "Lent read-only.",
        [Fat32ReasonBadName] = "Name not allowed.",
        [Fat32ReasonNoVolume] = "No FAT32 volume.",
        [Fat32ReasonNoEnd] = "Root folder too long.",
        [Fat32ReasonNoRoom] = "No room for the name.",
        [Fat32ReasonTwoLabels] = "Card has two names.",
        [Fat32ReasonReadError] = "Card read failed.",
        [Fat32ReasonWriteError] = "Card write failed.",
        [Fat32ReasonMismatch] = "Name read back wrong.",
    };
    if((unsigned)reason >= sizeof texts / sizeof texts[0]) return "";
    return texts[reason];
}
