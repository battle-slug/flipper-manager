#include "listen.h"

// Start values from the plan. The early build's recordings set the final ones.
#define LOUD        10 // dB over a band's quiet that stop the rounds
#define LOOKS       2 // readings of a band in a round
#define LEARN       16 // readings of a band before it can stop the rounds
#define CHECKS      24 // readings after a stop that tell AM from FM: about 3 ms
#define CHECK_PAUSE 100 // us between them
#define SILENCE     40 // ms after which a signal is over
#define NOTHING     12 // ms, if no strong reading followed the first
#define LONGEST     3000 // ms

// The ticks of the processor are 1 ms apart. Readings at every tick keep step
// with a signal whose bits last whole ms, and may always find it off. So the
// readings come 0, 250, 500 and 750 us after their ticks, in turns.
#define TICK       1000
#define SHIFTED(n) (TICK + (n) % 4 * 250)

// Tuning takes 1.0 to 1.3 ms, more than a tick. So the first reading of a band
// comes as soon as the receiver has settled, and the second one after the next
// tick. That one is shifted less, or else a band would take 3 ms and not 2.
#define SETTLE        200 // us
#define SECOND(round) (TICK + (round) % 4 * 125)

// The quiet of a band is kept in parts of a dB, and moves by one part per dB
// and reading. So it follows the readings within half a minute.
#define PARTS 4096

const uint32_t listen_bands[LISTEN_BANDS] = {
    315000000,
    345000000,
    390000000,
    433920000,
    868350000,
    915000000,
};

enum {
    Watching, // the rounds
    Checking, // the first ms of a recording
    Recording,
};

void listen_start(Listen* listen) {
    *listen = (Listen){.pause = SETTLE};
}

static void move_on(Listen* listen) {
    listen->state = Watching;
    listen->looks = 0;
    listen->quiet = false;
    if(++listen->band == LISTEN_BANDS) {
        listen->band = 0;
        listen->rounds++;
    }
    listen->pause = SETTLE;
}

static ListenStep stop(Listen* listen, uint32_t now, int strength) {
    listen->state = Checking;
    listen->checks = 0;
    listen->pause = CHECK_PAUSE;
    listen->stop = (ListenStop){
        .since = now,
        .until = now,
        .band = listen->band,
        .strength = (int8_t)strength,
        .floor = (int8_t)listen_floor(listen, listen->band),
    };
    return ListenRecord;
}

static ListenStep watch(Listen* listen, uint32_t now, int strength, bool strong) {
    int32_t* floor = &listen->floors[listen->band];
    uint8_t* learned = &listen->learned[listen->band];
    if(*learned < LEARN) {
        // The weakest reading, because a signal may be there already.
        if(*learned == 0 || strength * PARTS < *floor) *floor = strength * PARTS;
        ++*learned;
    } else if(strong) {
        return stop(listen, now, strength);
    } else {
        *floor += strength - *floor / PARTS;
    }
    listen->pause = SECOND(listen->rounds);
    if(++listen->looks < LOOKS) return ListenStay;
    move_on(listen);
    return ListenTune;
}

static ListenStep check(Listen* listen, uint32_t now) {
    if(++listen->checks < CHECKS) return ListenStay;
    listen->state = Recording;
    listen->pause = SHIFTED(now);
    // An AM signal goes off and on much faster than this.
    listen->stop.fm = listen->stop.strong == CHECKS;
    if(!listen->stop.fm) return ListenStay;
    // What the setting for FM doesn't hear is nothing.
    listen->stop.strong = 0;
    return ListenRecordFm;
}

static ListenStep record(Listen* listen, uint32_t now, bool strong, bool full) {
    const ListenStop* stop = &listen->stop;
    listen->pause = SHIFTED(now);
    listen->quiet = stop->fm && !strong;
    bool constant = full || now - stop->since >= LONGEST;
    if(!constant && now - stop->until < (stop->strong ? SILENCE : NOTHING)) return ListenStay;
    // What goes on and on is the band's quiet from now on.
    if(constant) listen->floors[stop->band] = stop->strength * PARTS;
    move_on(listen);
    return ListenEnd;
}

ListenStep listen_next(Listen* listen, uint32_t now, int strength, bool full) {
    bool strong = strength * PARTS >= listen->floors[listen->band] + LOUD * PARTS;
    if(listen->state == Watching) return watch(listen, now, strength, strong);
    if(strong) {
        listen->stop.until = now;
        listen->stop.strong++;
        if(strength > listen->stop.strength) listen->stop.strength = (int8_t)strength;
    }
    if(listen->state == Checking) return check(listen, now);
    return record(listen, now, strong, full);
}

int listen_floor(const Listen* listen, uint8_t band) {
    // Rounded to the nearest, for floors are below 0.
    return (listen->floors[band] - PARTS / 2) / PARTS;
}
