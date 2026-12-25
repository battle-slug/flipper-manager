#include "listen.h"

// Settled by the early build's first hour of recordings.
#define LOUD        7 // dB over a band's quiet that stop the rounds, at least
#define LOUDEST     14 // dB, at most: see learn()
#define LOOKS       2 // readings of a band in a round
#define LEARN       16 // readings of a band before it can stop the rounds
#define CHECKS      24 // looks at the data after a stop that tell AM from FM: about 3 ms
#define CHECK_PAUSE 100 // us between them
#define SILENCE     40 // ms after which a signal is over
#define NOTHING     30 // ms, if nothing followed the first strong reading
#define NOTHING_FM  12 // ms, the same in FM, where the strength is enough to know
#define LONGEST     3000 // ms
#define FALLS       6 // times that the strength goes away in FM, for a sender in AM
#define FALLS_MS    50 // ms in which it does so
#define CALM        64 // readings, about 0.4 s, after which a constant sender has ended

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
    for(uint32_t band = 0; band < LISTEN_BANDS; band++) listen->needs[band] = LOUD * PARTS;
}

// A stop for nothing raises what the band needs by half a dB, and each reading
// lowers it a little. So a band with much noise stops the rounds for nothing about
// once in 12 s, however strong its noise is.
#define LESSON (PARTS / 2)

static void learn(Listen* listen, uint8_t band) {
    if(listen->needs[band] < LOUDEST * PARTS) listen->needs[band] += LESSON;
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
    listen->gaps = false;
    listen->falls = 0;
    listen->even = 0;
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

// recover ends the deafness of a band whose quiet is that of a constant sender. As
// soon as it has ended, the quiet from before is right again. The pauses of a sender
// in AM are too short for that.
static void recover(Listen* listen, int strength) {
    uint8_t band = listen->band;
    if(listen->before[band] == 0) return;
    bool calm = strength * PARTS < listen->before[band] + listen->needs[band];
    listen->calm[band] = calm ? listen->calm[band] + 1 : 0;
    if(listen->calm[band] < CALM) return;
    listen->floors[band] = listen->before[band];
    listen->before[band] = listen->calm[band] = 0;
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
        if(listen->needs[listen->band] > LOUD * PARTS) listen->needs[listen->band]--;
        recover(listen, strength);
    }
    listen->pause = SECOND(listen->rounds);
    if(++listen->looks < LOOKS) return ListenStay;
    move_on(listen);
    return ListenTune;
}

// The strength can't tell AM from FM, because the receiver tells it too slowly.
// Its data can: with the setting for AM, they are on as long as a sender in FM
// is there, and off between the pulses of one in AM.
static ListenStep check(Listen* listen, uint32_t now, bool on) {
    if(!on) listen->gaps = true;
    if(++listen->checks < CHECKS) return ListenStay;
    listen->state = Recording;
    listen->pause = SHIFTED(now);
    listen->stop.fm = !listen->gaps;
    return listen->stop.fm ? ListenRecordFm : ListenStay;
}

// A sender in AM may begin with a carrier of some ms, and so pass for one in FM. But
// then its strength goes away between its pulses, again and again, because the setting
// for FM follows it at once.
static bool pulses(Listen* listen, uint32_t now, int strength, bool strong) {
    if(strong || listen->quiet || strength + LOUD > listen->stop.strength) return false;
    if(now - listen->fell > FALLS_MS) {
        listen->fell = now;
        listen->falls = 0;
    }
    return ++listen->falls == FALLS;
}

static ListenStep record(Listen* listen, uint32_t now, const ListenReading* reading, bool strong) {
    int strength = reading->strength;
    ListenStop* stop = &listen->stop;
    // In AM, only the pulses are a sign. The strength stays up for a while after a
    // click, and goes down although a sender that is far away still sends.
    if(stop->fm ? strong : reading->even != listen->even) {
        stop->until = now;
        stop->signs++;
    }
    if(strength > stop->strength) stop->strength = (int8_t)strength;
    listen->even = reading->even;
    listen->pause = SHIFTED(now);
    if(stop->fm && pulses(listen, now, strength, strong)) {
        stop->fm = false;
        stop->until = now;
        listen->even = stop->signs = 0;
        return ListenRecordAm;
    }
    listen->quiet = stop->fm && !strong;
    bool constant = reading->full || now - stop->since >= LONGEST;
    uint32_t patience = stop->signs ? SILENCE : stop->fm ? NOTHING_FM : NOTHING;
    if(!constant && now - stop->until < patience) return ListenStay;
    if(constant) {
        // What goes on and on is the band's quiet, until it ends.
        if(listen->before[stop->band] == 0) listen->before[stop->band] = listen->floors[stop->band];
        listen->floors[stop->band] = stop->strength * PARTS;
    }
    if(stop->signs == 0) learn(listen, stop->band);
    move_on(listen);
    return ListenEnd;
}

ListenStep listen_next(Listen* listen, uint32_t now, const ListenReading* reading) {
    int strength = reading->strength;
    bool strong = strength * PARTS >= listen->floors[listen->band] + listen->needs[listen->band];
    if(listen->state == Watching) return watch(listen, now, strength, strong);
    if(listen->state == Checking) return check(listen, now, reading->on);
    return record(listen, now, reading, strong);
}

int listen_floor(const Listen* listen, uint8_t band) {
    // Rounded to the nearest, for floors are below 0.
    return (listen->floors[band] - PARTS / 2) / PARTS;
}
