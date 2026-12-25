// Set My Watch's fake of the clock and the power calls, and the hardware calls
// that only this app uses, written by hand to the signatures of the pinned
// SDK's headers (targets/f7/furi_hal, targets/furi_hal_include). No call that
// sends is here, so an app that names one can't be built for the tests.

#pragma once

#include "../../../set_my_watch/tests/fake_sdk/furi_hal.h"

void furi_hal_power_suppress_charge_enter(void);
void furi_hal_power_suppress_charge_exit(void);

typedef struct {
    uint32_t start;
    uint32_t value;
} FuriHalCortexTimer;

FuriHalCortexTimer furi_hal_cortex_timer_get(uint32_t timeout_us);
uint32_t furi_hal_cortex_instructions_per_microsecond(void);

typedef struct {
    int unused;
} GpioPin;

bool furi_hal_gpio_read(const GpioPin* gpio);
const GpioPin* furi_hal_subghz_get_data_gpio(void);

typedef void (*FuriHalSubGhzCaptureCallback)(bool level, uint32_t duration, void* context);

void furi_hal_subghz_load_custom_preset(const uint8_t* preset_data);
uint32_t furi_hal_subghz_set_frequency_and_path(uint32_t value);
void furi_hal_subghz_idle(void);
void furi_hal_subghz_rx(void);
void furi_hal_subghz_sleep(void);
float furi_hal_subghz_get_rssi(void);
void furi_hal_subghz_start_async_rx(FuriHalSubGhzCaptureCallback callback, void* context);
void furi_hal_subghz_stop_async_rx(void);
