#include "recording.h"

#include <stdio.h>
#include <string.h>

// snprintf is called as a function, not through the C library's checking
// macro, whose size test the tests can't run both ways.

#define LONGEST     UINT16_MAX // us
#define LINE_VALUES 512 // the most that the Flipper's own files have in a line
#define SLOW        100 // us
#define SLOW_ROW    12
#define FAST        150 // us
#define FAST_ROW    24
#define SURE        8

void recording_start(Recording* recording) {
    recording->quiet = false;
    recording->count = recording->even = recording->slow = recording->fast = 0;
}

bool recording_full(const Recording* recording) {
    return recording->count == RECORDING_MAX;
}

bool recording_holds_a_sender(const Recording* recording) {
    return recording->even >= SURE;
}

static void compare(Recording* recording, uint32_t us) {
    recording->slow = us >= SLOW ? recording->slow + 1 : 0;
    recording->fast = us <= FAST ? recording->fast + 1 : 0;
    if(recording->slow >= SLOW_ROW || recording->fast >= FAST_ROW) recording->even++;
}

void recording_add(Recording* recording, bool on, uint32_t us) {
    uint32_t count = recording->count;
    if(recording->quiet) on = false;
    if(us > LONGEST) us = LONGEST;
    // An even count means that the next length is on. A length of the other
    // kind goes on with the last one. Before the first pulse there is none.
    if(on != (count % 2 == 0)) {
        if(count == 0) return;
        uint32_t sum = recording->lengths[count - 1] + us;
        recording->lengths[count - 1] = (uint16_t)(sum > LONGEST ? LONGEST : sum);
    } else if(count < RECORDING_MAX) {
        if(count) compare(recording, recording->lengths[count - 1]); // now it is whole
        recording->lengths[count] = (uint16_t)us;
        recording->count = count + 1;
    }
}

// Text on its way to the card, in pieces, because each write takes long.
typedef struct {
    RecordingWrite write;
    void* context;
    size_t size;
    char text[512];
} Out;

static bool flush(Out* out) {
    size_t size = out->size;
    out->size = 0;
    return out->write(out->context, out->text, size);
}

static bool put(Out* out, const char* text) {
    size_t size = strlen(text);
    if(out->size + size > sizeof out->text && !flush(out)) return false;
    memcpy(out->text + out->size, text, size);
    out->size += size;
    return true;
}

bool recording_save(const Recording* recording, uint32_t frequency, bool fm, RecordingWrite write, void* context) {
    Out out = {.write = write, .context = context};
    char text[192];
    // The names of the firmware's own settings, because it knows no others.
    // Ours differ only in what matters to receiving.
    (snprintf)(
        text,
        sizeof text,
        "Filetype: "
        "Flipper SubGhz RAW File\nVersion: 1\nFrequency: %u\nPreset: %s\nProtocol: RAW\n",
        (unsigned)frequency,
        fm ? "FuriHalSubGhzPreset2FSKDev476Async" : "FuriHalSubGhzPresetOok650Async");
    bool ok = put(&out, text);
    for(uint32_t i = 0; ok && i < recording->count; i++) {
        bool last = i % LINE_VALUES == LINE_VALUES - 1 || i == recording->count - 1;
        (snprintf)(
            text,
            sizeof text,
            "%s %s%u%s",
            i % LINE_VALUES ? "" : "RAW_Data:",
            i % 2 ? "-" : "",
            recording->lengths[i],
            last ? "\n" : "");
        ok = put(&out, text);
    }
    return ok && flush(&out);
}
