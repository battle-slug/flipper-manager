// The Flipper around the app: its clock, its coil, and an owner who presses
// keys. The fakes count as violations what would reboot a real Flipper, block
// one of its threads, or leave the carrier on.

#pragma once

#include "fake.h"

// A key, how many ms after the app's start the owner presses it, and what the
// screen says just before, or NULL.
typedef struct {
    uint32_t at;
    InputKey key;
    const char* screen;
} Step;

typedef struct {
    bool clock_stands; // the Flipper's clock never changes its second
    bool coil_taken; // TIM1 is in use already
    uint32_t starts, stops; // of the coil's timer
    uint32_t stopped_at, left_at; // ms after the app's start
    char first_screen[64]; // while the app waits for the clock
} World;

extern World world;

void world_reset(void);

// world_run runs the app until it leaves, which must be at the last step. The
// Flipper's clock says 14:05:08 at first, on 25 December 2026, and 14:05:09
// after 990 ms, almost the longest wait there is.
void world_run(const char* argument, const Step* steps, size_t count);

// world_carrier says whether the carrier was on at a time after the start.
bool world_carrier(uint32_t at);
