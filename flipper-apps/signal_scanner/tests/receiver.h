// What the Flipper's real receiver does and a simple fake would not, as its first
// recordings on 2026-12-25 showed.

#pragma once

#include <stdbool.h>
#include <stdint.h>

// In the setting for AM, the strength is right soon after the receiver's start. From
// then on it follows only slowly. A thermometer with pulses of 0.5 ms and gaps of up to 2 ms looked
// constant for more than 2 ms after each start, and 5 ms later was not to be seen
// any more, though its pulses came as clearly as before. In the setting for FM, it
// follows each pulse: of a sender in AM, as many readings are strong as it is on.
#define METER_SETTLES 150 // us after the start
#define METER_SLOW    10000 // us in which it goes about two thirds of the way
#define METER_STEP    200 // us

typedef struct {
    uint64_t start, at; // us
    double says; // dBm
    bool fm;
} Meter;

static inline void meter_start(Meter* meter, uint64_t at, bool fm) {
    *meter = (Meter){.start = at, .fm = fm};
}

// meter_read takes the strength on the air at a time.
static inline double meter_read(Meter* meter, uint64_t at, int (*strength)(uint64_t at)) {
    if(at < meter->start + METER_SETTLES) return -120;
    if(meter->fm) return strength(at);
    if(meter->at == 0) {
        meter->at = at;
        meter->says = strength(at);
    }
    for(; meter->at + METER_STEP <= at; meter->at += METER_STEP) {
        meter->says += (strength(meter->at) - meter->says) * METER_STEP / METER_SLOW;
    }
    return meter->says;
}

// Without a signal, the setting for AM gives lengths by chance. A third of them are
// short, and some are very long.
typedef struct {
    uint64_t edge; // us, the next one
    uint32_t state;
    bool on;
} Noise;

static inline bool noise_level(Noise* noise, uint64_t at) {
    static const uint16_t lengths[] = {33, 33, 65, 97, 131, 165, 231, 331, 563, 1421, 2393, 4982};
    if(at >= noise->edge) {
        noise->on = !noise->on;
        noise->state = noise->state * 1664525 + 1013904223;
        noise->edge = at + lengths[(uint64_t)noise->state * 12 >> 32];
    }
    return noise->on;
}
