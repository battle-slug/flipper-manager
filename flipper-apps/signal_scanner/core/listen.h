// Where to listen, and for how long: the rounds through the bands, what stops
// them, and when a signal is over. Nothing here touches the radio. The caller
// does what each step says and gives back the strength it measures then.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#define LISTEN_BANDS 6

// The bands' frequencies in Hz.
extern const uint32_t listen_bands[LISTEN_BANDS];

typedef enum {
    ListenTune, // go to listen->band, with the AM setting
    ListenStay, // stay there, and go on with what you do
    ListenRecord, // record from now on, with the AM setting
    ListenRecordFm, // forget what was recorded, and record with the FM setting
    ListenRecordAm, // forget it once more: it is AM after all
    ListenEnd, // the recording is over, and listen->stop describes it. Then tune
} ListenStep;

// What the radio tells after each pause.
typedef struct {
    int strength; // dBm
    bool on; // the level of the receiver's data, while it records
    uint32_t even; // lengths of this recording that came as a sender's do
    bool full; // the recording has no more room
} ListenReading;

// A stop of the rounds, for a signal or for noise.
typedef struct {
    uint32_t since, until; // the ticks of the first and the last sign of it
    uint32_t signs; // readings with a sign of it, once AM or FM was known. 0: nothing
    uint8_t band;
    bool fm;
    int8_t strength; // dBm, the strongest reading
    int8_t floor; // dBm, the band's strength without a signal
} ListenStop;

typedef struct {
    uint8_t band;
    // How long to wait before the next reading, in us. Whole ms end with a tick
    // of the processor, and the rest counts from there: 1250 is 250 us after
    // the next tick, and 100 is 100 us from now.
    uint32_t pause;
    bool quiet; // an FM recording gets noise now, because the signal is away
    uint32_t rounds; // finished rounds through all bands
    ListenStop stop; // the present one, or else the last
    // The rest is listen.c's own.
    uint8_t state, looks, checks, falls;
    bool gaps;
    uint32_t even, fell;
    uint8_t learned[LISTEN_BANDS]; // readings so far, up to those it learns from
    int32_t floors[LISTEN_BANDS]; // in parts of a dB
    int32_t needs[LISTEN_BANDS]; // parts of a dB over the floor that stop the rounds
    int32_t before[LISTEN_BANDS]; // the floor before a sender that went on and on. 0: none did
    uint8_t calm[LISTEN_BANDS]; // readings in a row that were near that
} Listen;

// listen_start begins with the first band: the first step is ListenTune.
void listen_start(Listen* listen);

// listen_next takes what the radio tells at the tick now, and returns the next
// step.
ListenStep listen_next(Listen* listen, uint32_t now, const ListenReading* reading);

// listen_floor is a band's strength without a signal, in dBm.
int listen_floor(const Listen* listen, uint8_t band);
