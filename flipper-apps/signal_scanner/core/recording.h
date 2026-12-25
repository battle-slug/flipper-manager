// What the receiver gives while the app stays with a signal: how long it was
// on and off, in turns. It is saved as a raw .sub file, which the Flipper's
// own Sub-GHz app opens.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define RECORDING_MAX 4096

typedef struct {
    uint16_t lengths[RECORDING_MAX]; // us, on and off in turns, on first
    // The receiver's interrupt adds lengths while a thread looks at these two.
    volatile uint32_t count;
    volatile bool quiet; // what comes now is noise, and counts as off
} Recording;

void recording_start(Recording* recording);

// recording_add takes the next length from the interrupt. A length without
// room is lost.
void recording_add(Recording* recording, bool on, uint32_t us);

bool recording_full(const Recording* recording);

// recording_save gives the file's text to write, in pieces of at most 512
// bytes. It stops when write returns false, and then returns false too.
typedef bool (*RecordingWrite)(void* context, const char* text, size_t size);
bool recording_save(const Recording* recording, uint32_t frequency, bool fm, RecordingWrite write, void* context);
