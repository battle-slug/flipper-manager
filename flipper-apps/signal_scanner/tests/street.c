#include "street.h"

#include <stddef.h>

#include "../core/listen.h"
#include "../core/recording.h"
#include "receiver.h"

// What the radio needs, in us: to change the band, to change the setting and
// the band, and for one reading of the strength.
#define TUNE    1250
#define SETTING 1650
#define READING 30

typedef struct {
    uint32_t frequency; // MHz, rounded down
    bool fm;
    bool steady; // sends in a rhythm, not when somebody comes or presses
    uint32_t period; // s between two transmissions
    uint32_t packet; // us
    uint8_t packets; // in a transmission
    uint8_t needed; // whole packets that a decoder needs
    uint32_t on, cycle; // us: the pulse of a bit in AM, and the whole bit
} Sender;

static const Sender senders[STREET_SENDERS] = {
    {433, false, true, 57, 75000, 9, 2, 500, 2000}, // thermometer
    {433, false, true, 50, 60000, 12, 2, 300, 625}, // another make
    {433, false, true, 60, 90000, 6, 2, 500, 2500}, // and one with long gaps
    {915, false, true, 48, 60000, 2, 1, 500, 1000}, // rain gauge
    {915, true, true, 16, 11000, 1, 1, 0, 0}, // weather station, one short packet
    {915, true, true, 64, 28000, 1, 1, 0, 0}, // weather station, one longer packet
    {345, false, false, 600, 20000, 6, 1, 140, 280}, // door
    {315, false, false, 300, 45000, 8, 2, 400, 1600}, // remote
    {433, true, true, 60, 10000, 4, 1, 0, 0}, // tyre
};

typedef struct {
    uint64_t start; // us
    bool caught;
} Burst;

#define BURSTS 256
static Burst bursts[STREET_SENDERS][BURSTS];
static uint32_t counts[STREET_SENDERS], first[STREET_SENDERS];

static uint32_t random_state;

static uint32_t random_below(uint32_t limit) {
    random_state = random_state * 1664525 + 1013904223;
    return (uint32_t)((uint64_t)random_state * limit >> 32);
}

// sends says whether an AM sender is on at a time into its packet. Its data
// move every other pulse or so, so that no sender keeps step with the readings.
static bool sends(const Sender* sender, uint32_t into) {
    uint32_t bit = into / sender->cycle, at = into % sender->cycle;
    uint32_t late = bit * 2654435761u >> 31 ? (sender->cycle - sender->on) / 2 : 0;
    return at >= late && at < late + sender->on;
}

static uint64_t burst_length(const Sender* sender) {
    return (uint64_t)sender->packet * sender->packets;
}

static uint8_t tuned; // the band
static uint64_t started; // the recording
static bool fm;
static Noise noise;

// sender_at finds who sends on the band at a time in us, and whether it is on.
static const Sender* sender_at(uint64_t at, bool* on) {
    const Sender* found = NULL;
    for(uint32_t i = 0; i < STREET_SENDERS; i++) {
        const Sender* sender = &senders[i];
        if(listen_bands[tuned] / 1000000 != sender->frequency) continue;
        while(first[i] < counts[i] && bursts[i][first[i]].start + burst_length(sender) <= at) first[i]++;
        if(first[i] == counts[i] || bursts[i][first[i]].start > at) continue;
        uint32_t into = (uint32_t)((at - bursts[i][first[i]].start) % sender->packet);
        found = sender;
        *on = sender->fm || sends(sender, into);
    }
    return found;
}

// strength is what is on the air. The noise is 3 dB more or less at each look.
static int strength(uint64_t at) {
    bool on = false;
    sender_at(at, &on);
    if(on) return -75 + (int)random_below(3);
    int sum = 0;
    for(uint32_t i = 0; i < 4; i++) sum += (int)random_below(5);
    return -91 - 8 + sum;
}

// level is what the receiver makes of it: a sender's pulses, or noise.
static bool level(uint64_t at) {
    bool on = false;
    const Sender* sender = sender_at(at, &on);
    if(sender && !fm) return on;
    if(sender && sender->fm) return (at / 60 * 2654435761u >> 31) & 1;
    return noise_level(&noise, at);
}

static Recording recording;

// record takes the lengths up to a time. It returns the level at the end.
static bool record(uint64_t* at, uint64_t to) {
    static uint64_t edge;
    static bool was;
    if(*at == started) {
        edge = *at;
        was = level(*at);
    }
    for(; *at + 40 <= to; *at += 40) {
        bool on = level(*at);
        if(on == was) continue;
        recording_add(&recording, was, (uint32_t)(*at - edge));
        was = on;
        edge = *at;
    }
    return was;
}

// note marks the transmissions that a recording holds well enough.
static void note(uint8_t band, bool in_fm, uint64_t from, uint64_t to) {
    for(uint32_t i = 0; i < STREET_SENDERS; i++) {
        const Sender* sender = &senders[i];
        if(listen_bands[band] / 1000000 != sender->frequency || sender->fm != in_fm) continue;
        for(uint32_t n = 0; n < counts[i]; n++) {
            uint32_t whole = 0;
            for(uint32_t p = 0; p < sender->packets; p++) {
                uint64_t start = bursts[i][n].start + (uint64_t)p * sender->packet;
                if(start >= from && start + sender->packet <= to) whole++;
            }
            if(whole >= sender->needed) bursts[i][n].caught = true;
        }
    }
}

static void fill(uint32_t seed) {
    random_state = seed;
    for(uint32_t i = 0; i < STREET_SENDERS; i++) {
        const Sender* sender = &senders[i];
        uint32_t period = sender->period * 1000;
        uint64_t at = random_below(period);
        counts[i] = first[i] = 0;
        while(at < STREET_MS && counts[i] < BURSTS) {
            bursts[i][counts[i]++] = (Burst){at * 1000 + random_below(1000), false};
            // A rhythm is a little late or early. The others come any time.
            at += sender->steady ? period - 2 + random_below(5) : period / 4 + random_below(period * 3 / 2);
        }
    }
}

Street street_listen(uint32_t seed) {
    Street street = {0};
    Listen listen;
    fill(seed);
    listen_start(&listen);
    ListenStep step = ListenTune;
    Meter meter;
    uint64_t at = 0, heard = 0;
    bool records = false;
    fm = false;
    noise = (Noise){.state = seed};
    while(at < (uint64_t)STREET_MS * 1000) {
        if(step == ListenEnd) {
            note(listen.stop.band, listen.stop.fm, started, at);
            street.stops++;
            if(listen.stop.signs == 0) street.empty += (uint32_t)(at / 1000) - listen.stop.since;
            at += listen.stop.fm ? SETTING : TUNE;
            records = fm = false;
        } else if(step == ListenTune) {
            at += TUNE;
        } else if(step == ListenRecordFm) {
            at += SETTING;
            fm = true;
        }
        if(step == ListenRecord || step == ListenRecordFm) {
            recording_start(&recording);
            records = true;
            started = heard = at;
        }
        if(step != ListenStay && step != ListenRecord) meter_start(&meter, at, fm);
        tuned = listen.band;
        if(listen.pause >= 1000) at = (at / 1000 + listen.pause / 1000) * 1000;
        at += listen.pause % 1000;
        ListenReading reading = {.strength = (int)meter_read(&meter, at, strength)};
        at += READING;
        if(records) {
            reading.on = record(&heard, at);
            reading.even = recording.even;
        }
        step = listen_next(&listen, (uint32_t)(at / 1000), &reading);
    }
    for(uint32_t i = 0; i < STREET_SENDERS; i++) {
        street.sent[i] = counts[i];
        for(uint32_t n = 0; n < counts[i]; n++) street.caught[i] += bursts[i][n].caught;
    }
    street.rounds = listen.rounds;
    return street;
}

uint32_t street_share(const Street* street) {
    uint32_t sent = 0, caught = 0;
    for(uint32_t i = 0; i < STREET_SENDERS; i++) {
        sent += street->sent[i];
        caught += street->caught[i];
    }
    return caught * 100 / sent;
}
