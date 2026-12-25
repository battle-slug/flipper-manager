// A fake of the hardware calls that the app uses, written by hand to the
// signatures of the pinned SDK's headers (targets/f7/furi_hal, lib/datetime).

#pragma once

#include <stdbool.h>
#include <stdint.h>

typedef struct {
    uint8_t hour, minute, second, day, month;
    uint16_t year;
    uint8_t weekday;
} DateTime;

uint32_t datetime_datetime_to_timestamp(DateTime* datetime);
void furi_hal_rtc_get_datetime(DateTime* datetime);

typedef enum {
    FuriHalBusTIM1,
} FuriHalBus;

bool furi_hal_bus_is_enabled(FuriHalBus bus);

void furi_hal_power_insomnia_enter(void);
void furi_hal_power_insomnia_exit(void);

void furi_hal_rfid_tim_read_start(float freq, float duty_cycle);
void furi_hal_rfid_tim_read_stop(void);
void furi_hal_rfid_set_read_period(uint32_t period);
void furi_hal_rfid_set_read_pulse(uint32_t pulse);
void furi_hal_rfid_pin_pull_release(void);
void furi_hal_rfid_pins_reset(void);
