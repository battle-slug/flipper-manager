// The radio's own thread. It does what core/listen.c says, and records.

#pragma once

#include <furi.h>

#include "../core/listen.h"
#include "../core/recording.h"
#include "../core/report.h"

// Three, so that one records while two wait for the SD card. It takes longest while
// the manager reads from it too.
#define RADIO_TAKES 3

// A stop of the rounds and what was recorded of it.
typedef struct {
    ListenStop stop;
    Recording recording;
} Take;

typedef struct Radio Radio;

// radio_start listens from now on. Every finished take goes into the queue,
// which holds pointers to takes and needs room for all of them.
Radio* radio_start(FuriMessageQueue* finished);

// radio_reuse gives a take back, so that it can be filled again.
void radio_reuse(Radio* radio, Take* take);

// radio_count puts what the radio counts into the report.
void radio_count(const Radio* radio, Report* report);

// radio_stop ends the listening. A take in the making is finished first. The
// takes are there until radio_free.
void radio_stop(Radio* radio);
void radio_free(Radio* radio);
