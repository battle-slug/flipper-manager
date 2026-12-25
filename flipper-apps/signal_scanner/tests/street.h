// A street of made-up senders: thermometers, a rain gauge, weather stations, a
// door, a remote and tyres. Their timings are those that rtl_433's device
// notes give for such devices, and nobody's own.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#define STREET_SENDERS 9
#define STREET_MS      (30 * 60 * 1000) // how long the street sends

typedef struct {
    uint32_t sent[STREET_SENDERS]; // transmissions of each sender
    uint32_t caught[STREET_SENDERS]; // those recorded well enough to be read
    uint32_t stops; // of the rounds
    uint32_t empty; // ms of stops with nothing there
    uint32_t rounds;
} Street;

// street_listen lets listen.c listen to the street. Each seed is another half
// hour of the same senders.
Street street_listen(uint32_t seed);

// street_share is the share caught in per cent, of all senders.
uint32_t street_share(const Street* street);
