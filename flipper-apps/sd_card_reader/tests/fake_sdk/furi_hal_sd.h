// A fake of furi_hal_sd (decision D10), written by hand to the signatures of
// the pinned SDK's targets/furi_hal_include/furi_hal_sd.h.

#pragma once

#include <furi.h>

typedef struct {
    uint64_t capacity;
    uint32_t block_size;
    uint32_t logical_block_count;
    uint32_t logical_block_size;
    uint8_t manufacturer_id;
    char oem_id[3];
    char product_name[6];
    uint8_t product_revision_major;
    uint8_t product_revision_minor;
    uint32_t product_serial_number;
    uint8_t manufacturing_month;
    uint16_t manufacturing_year;
} FuriHalSdInfo;

bool furi_hal_sd_is_present(void);
FuriStatus furi_hal_sd_read_blocks(uint32_t* buff, uint32_t sector, uint32_t count);
FuriStatus furi_hal_sd_write_blocks(const uint32_t* buff, uint32_t sector, uint32_t count);
FuriStatus furi_hal_sd_info(FuriHalSdInfo* info);
