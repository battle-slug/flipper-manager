// A fake of the firmware's settings for the receiver: pairs of a register and
// its value, a pair of zeros, and 8 bytes for sending. world.c has made-up ones
// with the registers that matter.

#pragma once

#include <stdint.h>

extern const uint8_t subghz_device_cc1101_preset_ook_650khz_async_regs[];
extern const uint8_t subghz_device_cc1101_preset_2fsk_dev47_6khz_async_regs[];
