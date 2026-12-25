// A receiver's reading of a WWVB frame, written from Table 2.3 of NIST SP 432
// (2002). It never calls the app's own code.

#pragma once

#include <stdbool.h>
#include <stdint.h>

typedef struct {
    uint32_t minute, hour, day, year; // the day of the year, and the year's last two digits
    uint32_t sign, dut1; // 5 is plus and 2 is minus; tenths of a second
    uint32_t leap, leap_second, dst;
} Frame;

// decode reads the 60 symbols of a frame: M for a marker, 1 and 0. It returns
// false for what no frame has: a marker missing or elsewhere, a reserved second
// that isn't 0, or a decimal digit above 9.
bool decode(const char* symbols, Frame* frame);
