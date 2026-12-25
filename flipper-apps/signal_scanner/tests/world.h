// The Flipper around the app: its two threads on one clock, its receiver, its
// SD card and its screen, sounds on the air, and an owner who presses Back.
// The fakes count as violations what would crash a real Flipper, block one of
// its threads, or leave the receiver on.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

// What a sender sends, from a time in ms after the app's start.
typedef struct {
    uint32_t at;
    uint32_t frequency; // Hz
    bool fm;
    const uint16_t* lengths; // us, on and off in turns
    size_t count;
    uint32_t times; // one after the other
} Sound;

typedef struct {
    const Sound* sounds;
    size_t sound_count;
    uint32_t leave; // ms after the start at which the owner presses Back
    uint32_t write_ms; // how long the SD card takes for each write
    uint32_t first_tick; // of the processor, when the app starts
    uint32_t fails_from; // the storage call from which on all fail. 0: none does
    bool fails_once; // only that call fails
    // What happened.
    uint32_t storage_calls;
    uint32_t waited; // ms, the longest from a signal to its line in the table
    char screen[256]; // the last draw
    uint32_t left; // ms after the start at which the app ended
    uint32_t violations;
    char violation[512];
} World;

extern World world;

void world_reset(void);

// world_run runs the app until it ends.
void world_run(void);

// world_file is the text of a file in the app's folder, and NULL if there is
// none with that name. world_folder is the folder's own name.
const char* world_file(const char* name);
const char* world_folder(void);
size_t world_files(void);
