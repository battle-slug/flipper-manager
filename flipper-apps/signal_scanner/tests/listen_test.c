#include "../core/listen.h"

#include "check.h"
#include "street.h"

#define QUIET (-98)
#define LOUD  (-70)

// hear is a reading in which the data say the same as the strength.
static ListenStep hear(Listen* listen, uint32_t now, int strength) {
    const ListenReading reading = {.strength = strength, .on = strength > QUIET + 9};
    return listen_next(listen, now, &reading);
}

// begin listens until every band's quiet is known, and leaves the band's
// second reading as the next one due.
static uint32_t begin(Listen* listen) {
    uint32_t now = 1000;
    listen_start(listen);
    while(listen->rounds < 20) hear(listen, ++now, QUIET);
    CHECK_EQ(listen->band, 0);
    return now;
}

TEST(a_round_reads_every_band_twice) {
    Listen listen;
    listen_start(&listen);
    CHECK_EQ(listen.band, 0);
    for(uint32_t band = 0; band < LISTEN_BANDS; band++) {
        CHECK_EQ(listen.band, band);
        // Tuning takes up to 1.3 ms, and the receiver needs a while after it. If
        // the second reading came much later, a band would take 3 ms.
        CHECK_EQ(listen.pause, 200);
        CHECK_EQ(hear(&listen, band * 2 + 1, QUIET), ListenStay);
        CHECK(listen.pause >= 1000 && listen.pause <= 1375);
        CHECK_EQ(hear(&listen, band * 2 + 2, QUIET), ListenTune);
    }
    CHECK_EQ(listen.band, 0);
    CHECK_EQ(listen.rounds, 1);
}

// A sender whose bits last whole ms would otherwise be off at every reading.
TEST(the_readings_dont_keep_step_with_a_signal) {
    Listen listen;
    uint32_t now = begin(&listen), seen = 0;
    for(uint32_t round = listen.rounds; round < 24; round = listen.rounds) {
        while(listen.rounds == round) {
            if(listen.pause >= 1000) seen |= 1u << listen.pause % 1000 / 125;
            hear(&listen, ++now, QUIET);
        }
    }
    CHECK_EQ(seen, 15);
    CHECK_EQ(hear(&listen, ++now, LOUD), ListenRecord);
    for(uint32_t i = 0; listen.pause < 1000; i++) hear(&listen, now, i % 2 ? LOUD : QUIET);
    seen = 0;
    for(uint32_t i = 0; i < 4; i++) {
        seen |= 1u << listen.pause % 1000 / 250;
        CHECK_EQ(hear(&listen, ++now, LOUD), ListenStay);
        CHECK(listen.pause >= 1000 && listen.pause < 2000);
    }
    CHECK_EQ(seen, 15);
}

TEST(the_bands_are_those_of_the_plan) {
    static const uint32_t bands[] = {315000000, 345000000, 390000000, 433920000, 868350000, 915000000};
    for(uint32_t i = 0; i < LISTEN_BANDS; i++) CHECK_EQ(listen_bands[i], bands[i]);
}

TEST(a_strong_reading_stops_the_round) {
    Listen listen;
    uint32_t now = begin(&listen);
    CHECK_EQ(hear(&listen, ++now, QUIET + 6), ListenStay);
    CHECK_EQ(hear(&listen, ++now, QUIET + 8), ListenRecord);
    CHECK_EQ(listen.band, 0);
    CHECK_EQ(listen.stop.since, now);
    CHECK_EQ(listen.stop.band, 0);
    CHECK(listen.stop.floor == QUIET);
    CHECK(listen.pause > 0 && listen.pause <= 200);
}

// The strength stays up in the gaps of a sender in AM. Its data don't.
TEST(gaps_in_the_first_ms_mean_am) {
    for(uint32_t gap = 0; gap < 24; gap++) {
        Listen listen;
        uint32_t now = begin(&listen);
        CHECK_EQ(hear(&listen, ++now, LOUD), ListenRecord);
        uint32_t readings = 0;
        while(listen.pause < 1000) {
            const ListenReading reading = {.strength = LOUD, .on = readings++ != gap};
            CHECK_EQ(listen_next(&listen, now, &reading), ListenStay);
        }
        CHECK_EQ(readings, 24);
        CHECK(!listen.stop.fm);
        CHECK(!listen.quiet);
    }
}

TEST(data_without_a_gap_mean_fm) {
    Listen listen;
    uint32_t now = begin(&listen);
    CHECK_EQ(hear(&listen, ++now, LOUD), ListenRecord);
    ListenStep step = ListenStay;
    while(step == ListenStay) step = hear(&listen, now, LOUD);
    CHECK_EQ(step, ListenRecordFm);
    CHECK(listen.stop.fm);
    CHECK(listen.pause >= 1000);
    CHECK_EQ(listen.stop.signs, 0);
    // In a gap, the receiver gives noise. The recording must know.
    CHECK_EQ(hear(&listen, ++now, QUIET), ListenStay);
    CHECK(listen.quiet);
    CHECK_EQ(hear(&listen, ++now, LOUD), ListenStay);
    CHECK(!listen.quiet);
    CHECK_EQ(listen.stop.signs, 1);
}

// On the Flipper, a strength often is steady for a while and gone as soon as
// the setting for FM is there.
TEST(a_strength_that_the_setting_for_fm_doesnt_have_is_nothing) {
    Listen listen;
    uint32_t start = begin(&listen) + 1, now = start;
    CHECK_EQ(hear(&listen, now, LOUD), ListenRecord);
    ListenStep step = ListenStay;
    while(step == ListenStay) step = hear(&listen, now, LOUD);
    CHECK_EQ(step, ListenRecordFm);
    while(now < start + 11) CHECK_EQ(hear(&listen, ++now, QUIET), ListenStay);
    CHECK_EQ(hear(&listen, ++now, QUIET), ListenEnd);
    CHECK_EQ(listen.stop.signs, 0);
    CHECK_EQ(listen.stop.strength, LOUD);
}

// record stops a round for a signal in AM, and leaves the check behind.
static uint32_t record(Listen* listen, uint32_t now, int first) {
    CHECK_EQ(hear(listen, now, first), ListenRecord);
    for(uint32_t i = 0; listen->pause < 1000; i++) hear(listen, now, i % 2 ? first : QUIET);
    return now;
}

// pulses is a reading of a sender whose strength is gone, after so many lengths
// that came evenly.
static ListenStep pulses(Listen* listen, uint32_t now, uint32_t even) {
    const ListenReading reading = {.strength = QUIET, .even = even};
    return listen_next(listen, now, &reading);
}

TEST(even_pulses_keep_a_sender_that_seems_to_be_gone) {
    Listen listen;
    uint32_t start = record(&listen, begin(&listen) + 1, QUIET + 9), now = start, even = 0;
    while(now < start + 29) CHECK_EQ(pulses(&listen, ++now, even), ListenStay);
    for(uint32_t i = 0; i < 20; i++) {
        CHECK_EQ(pulses(&listen, now += 39, even += 1 + i % 3), ListenStay);
    }
    uint32_t last = now;
    while(now < last + 39) CHECK_EQ(pulses(&listen, ++now, even), ListenStay);
    CHECK_EQ(pulses(&listen, ++now, even), ListenEnd);
    CHECK_EQ(listen.stop.since, start);
    CHECK_EQ(listen.stop.until, last);
    CHECK_EQ(listen.stop.signs, 20);
    CHECK(listen.stop.strength == QUIET + 9);
    CHECK(!listen.quiet);
    CHECK_EQ(listen.band, 1); // so that one busy band can't keep the others waiting
    CHECK_EQ(hear(&listen, ++now, QUIET), ListenStay);
}

// After a click, the strength stays up for a while.
TEST(strength_alone_is_nothing_in_am) {
    Listen listen;
    uint32_t start = record(&listen, begin(&listen) + 1, LOUD), now = start;
    while(now < start + 29) CHECK_EQ(hear(&listen, ++now, LOUD + 5), ListenStay);
    CHECK_EQ(hear(&listen, ++now, LOUD), ListenEnd);
    CHECK_EQ(listen.stop.signs, 0);
    CHECK_EQ(listen.stop.until, start);
    CHECK(listen.stop.strength == LOUD + 5);
}

// One recording says nothing about the next.
TEST(a_click_after_a_signal_is_a_click) {
    Listen listen;
    uint32_t now = record(&listen, begin(&listen) + 1, LOUD);
    for(uint32_t even = 1; even < 30; even++) CHECK_EQ(pulses(&listen, ++now, even), ListenStay);
    while(pulses(&listen, ++now, 29) != ListenEnd) {
    }
    while(listen.band) hear(&listen, ++now, QUIET);
    uint32_t start = record(&listen, ++now, LOUD);
    while(now < start + 29) CHECK_EQ(hear(&listen, ++now, QUIET), ListenStay);
    CHECK_EQ(hear(&listen, ++now, QUIET), ListenEnd);
    CHECK_EQ(listen.stop.signs, 0);
}

// record_fm stops a round for a signal without gaps.
static uint32_t record_fm(Listen* listen, uint32_t now, int strength) {
    const ListenReading reading = {.strength = strength, .on = true};
    CHECK_EQ(listen_next(listen, now, &reading), ListenRecord);
    for(uint32_t i = 0; i < 23; i++) CHECK_EQ(listen_next(listen, now, &reading), ListenStay);
    CHECK_EQ(listen_next(listen, now, &reading), ListenRecordFm);
    return now;
}

// Some remotes begin with a carrier of 10 ms, which has no gaps either. After it, the
// strength is that of their pulses.
TEST(a_strength_that_comes_and_goes_means_am_after_all) {
    Listen listen;
    uint32_t start = record_fm(&listen, begin(&listen) + 1, LOUD), now = start;
    // The noise between the pulses may come evenly too.
    const ListenReading on = {.strength = LOUD, .even = 9}, off = {.strength = QUIET, .even = 9};
    for(uint32_t i = 0; i < 8; i++) CHECK_EQ(listen_next(&listen, ++now, &on), ListenStay);
    for(uint32_t i = 0; i < 5; i++) {
        CHECK_EQ(listen_next(&listen, ++now, &off), ListenStay);
        CHECK_EQ(listen_next(&listen, ++now, &off), ListenStay);
        CHECK_EQ(listen_next(&listen, ++now, &on), ListenStay);
    }
    CHECK_EQ(listen_next(&listen, ++now, &off), ListenRecordAm);
    CHECK(!listen.stop.fm);
    CHECK(!listen.quiet);
    CHECK(listen.pause >= 1000);
    CHECK_EQ(listen.stop.since, start);
    CHECK(listen.stop.strength == LOUD);
    // From now on, only pulses are a sign, and the recording begins anew.
    uint32_t again = now;
    CHECK_EQ(listen.stop.signs, 0);
    for(uint32_t i = 0; now < again + 29; i++) CHECK_EQ(hear(&listen, ++now, i % 2 ? LOUD : QUIET), ListenStay);
    CHECK_EQ(pulses(&listen, ++now, 1), ListenStay);
    CHECK_EQ(listen.stop.signs, 1);
    uint32_t last = now;
    while(now < last + 39) CHECK_EQ(pulses(&listen, ++now, 1), ListenStay);
    CHECK_EQ(pulses(&listen, ++now, 1), ListenEnd);
    CHECK_EQ(listen.stop.until, last);
}

TEST(short_packets_in_fm_stay_in_fm) {
    Listen listen;
    uint32_t now = record_fm(&listen, begin(&listen) + 1, LOUD);
    for(uint32_t i = 0; i < 400; i++) CHECK_EQ(hear(&listen, ++now, i % 12 < 6 ? LOUD : QUIET), ListenStay);
    CHECK(listen.stop.fm);
}

// Its strength is now and then a little less than what counts as strong.
TEST(a_weak_sender_in_fm_stays_in_fm) {
    Listen listen;
    uint32_t now = record_fm(&listen, begin(&listen) + 1, QUIET + 9);
    for(uint32_t i = 0; i < 400; i++) CHECK_EQ(hear(&listen, ++now, i % 2 ? QUIET + 8 : QUIET + 3), ListenStay);
    CHECK(listen.stop.fm);
}

// Somebody walks away with it.
TEST(a_sender_in_fm_that_becomes_weaker_stays_in_fm) {
    Listen listen;
    uint32_t now = record_fm(&listen, begin(&listen) + 1, LOUD);
    for(int i = 0; i < 180; i++) CHECK_EQ(hear(&listen, ++now, LOUD - i / 10), ListenStay);
    CHECK(listen.stop.fm);
}

// Each recording counts for itself.
TEST(the_end_of_one_signal_says_nothing_about_the_next) {
    Listen listen;
    uint32_t now = begin(&listen);
    for(uint32_t i = 0; i < 8; i++) {
        while(listen.band) hear(&listen, ++now, QUIET);
        now = record_fm(&listen, now + 1, LOUD);
        for(uint32_t n = 0; n < 4; n++) CHECK_EQ(hear(&listen, ++now, n % 2 ? QUIET : LOUD), ListenStay);
        while(listen.band == 0) CHECK(hear(&listen, ++now, QUIET) != ListenRecordAm);
    }
}

// A full recording can be over in the middle of its pulses.
TEST(pulses_before_a_signal_say_nothing_about_it) {
    Listen listen;
    uint32_t now = record_fm(&listen, begin(&listen) + 1, LOUD);
    for(uint32_t i = 0; i < 5; i++) {
        CHECK_EQ(hear(&listen, ++now, LOUD), ListenStay);
        CHECK_EQ(hear(&listen, ++now, QUIET), ListenStay);
    }
    CHECK_EQ(listen_next(&listen, ++now, &(ListenReading){.strength = LOUD, .full = true}), ListenEnd);
    now = record_fm(&listen, now + 1, LOUD);
    CHECK_EQ(listen.stop.band, 1);
    CHECK_EQ(hear(&listen, ++now, LOUD), ListenStay);
    CHECK_EQ(hear(&listen, ++now, QUIET), ListenStay);
}

// In FM, the noise can come evenly too.
TEST(pulses_alone_are_nothing_in_fm) {
    Listen listen;
    uint32_t now = begin(&listen) + 1, start = now;
    CHECK_EQ(hear(&listen, now, LOUD), ListenRecord);
    for(uint32_t i = 0; i < 23; i++) CHECK_EQ(hear(&listen, now, LOUD), ListenStay);
    CHECK_EQ(hear(&listen, now, LOUD), ListenRecordFm);
    while(now < start + 11) CHECK_EQ(pulses(&listen, now + 1, now), ListenStay), now++;
    CHECK_EQ(pulses(&listen, now + 1, now), ListenEnd);
}

// stops counts the stops for nothing in a minute in which every so many readings
// are this much above the band's quiet.
static uint32_t stops(Listen* listen, uint32_t* now, int above, uint32_t every) {
    uint32_t count = 0, readings = 0;
    for(uint32_t end = *now + 60000; *now < end; ++*now) {
        bool click = listen->band == 0 && listen->pause >= 1000 && ++readings % every == 0;
        count += hear(listen, *now, click ? QUIET + above : QUIET) == ListenRecord;
        while(listen->pause < 200) hear(listen, *now, QUIET);
    }
    return count;
}

TEST(a_band_that_stops_the_rounds_for_nothing_needs_more) {
    Listen listen;
    uint32_t now = begin(&listen);
    // At first, 60 stops in a minute would be possible. 1 dB more ends them.
    CHECK(stops(&listen, &now, 8, 80) < 15);
    CHECK_EQ(stops(&listen, &now, 5, 80), 0);
    // A sender that is louder is still found, however noisy the band is.
    for(uint32_t i = 0; i < 5; i++) stops(&listen, &now, 40, 2);
    CHECK(stops(&listen, &now, 15, 80) > 30);
    // And after some quiet minutes, all is as before.
    for(uint32_t i = 0; i < 6; i++) stops(&listen, &now, 0, 80);
    CHECK(stops(&listen, &now, 8, 3000) > 0);
}

TEST(a_band_with_many_senders_needs_no_more) {
    Listen listen;
    uint32_t now = begin(&listen);
    for(uint32_t i = 0; i < 30; i++) {
        record(&listen, ++now, QUIET + 8);
        CHECK_EQ(pulses(&listen, ++now, 1), ListenStay);
        while(pulses(&listen, ++now, 1) != ListenEnd) {
        }
        while(listen.band) hear(&listen, ++now, QUIET);
    }
}

TEST(a_constant_sender_stops_the_rounds_once) {
    Listen listen;
    uint32_t start = record(&listen, begin(&listen) + 1, LOUD), now = start;
    while(now < start + 2999) CHECK_EQ(pulses(&listen, now + 1, now), ListenStay), now++;
    CHECK_EQ(pulses(&listen, now + 1, now), ListenEnd), now++;
    // From now on it is the band's quiet, for as long as it lasts.
    CHECK(listen_floor(&listen, 0) == LOUD);
    while(now < start + 60000) CHECK(hear(&listen, ++now, listen.band ? QUIET : LOUD + 3) != ListenRecord);
    // After it, the band's own quiet comes back within a minute.
    while(now < start + 120000) CHECK(hear(&listen, ++now, QUIET) != ListenRecord);
    CHECK(listen_floor(&listen, 0) <= QUIET + 3);
}

// constant is a sender that went on for longer than a recording may last.
static uint32_t constant(Listen* listen, uint32_t now, int strength) {
    uint32_t start = record(listen, now, strength);
    while(now < start + 2999) CHECK_EQ(pulses(listen, now + 1, now), ListenStay), now++;
    CHECK_EQ(pulses(listen, now + 1, now), ListenEnd);
    return now + 1;
}

// A button that is pressed for long would make a band deaf for a minute.
TEST(after_a_constant_sender_a_band_hears_weak_ones_at_once) {
    Listen listen;
    uint32_t now = begin(&listen);
    for(uint32_t time = 0; time < 2; time++) {
        now = constant(&listen, now + 1, LOUD);
        // A louder one doesn't make this the band's quiet for good.
        while(listen.band) hear(&listen, ++now, QUIET);
        now = constant(&listen, now + 1, LOUD + 30);
        // It still sends for 3 s, and its pauses are not the end of it.
        uint32_t start = listen.rounds, rounds = 0;
        while(listen.rounds <= start + 240) {
            int strength = listen.band || (listen.rounds - start) % 24 ? QUIET : LOUD + 30;
            CHECK(hear(&listen, ++now, strength) != ListenRecord);
        }
        CHECK(listen_floor(&listen, 0) > LOUD);
        // After it, 32 rounds take 0.4 s.
        for(start = listen.rounds; listen_floor(&listen, 0) > QUIET && rounds < 99; rounds = listen.rounds - start) {
            CHECK(hear(&listen, ++now, QUIET) != ListenRecord);
        }
        CHECK_EQ(rounds, 31);
        while(listen.looks || listen.band) hear(&listen, ++now, QUIET);
    }
    CHECK_EQ(hear(&listen, ++now, QUIET + 8), ListenRecord);
    CHECK_EQ(listen.stop.band, 0);
}

// What the band had before counts only until the sender has ended.
TEST(after_a_constant_sender_a_bands_quiet_can_still_change) {
    Listen listen;
    uint32_t now = constant(&listen, begin(&listen) + 1, LOUD);
    while(listen.rounds < 100) hear(&listen, ++now, QUIET);
    CHECK(listen_floor(&listen, 0) == QUIET);
    for(uint32_t end = now + 60000; now < end;) hear(&listen, ++now, QUIET + 5);
    CHECK(listen_floor(&listen, 0) >= QUIET + 4);
}

TEST(a_full_recording_is_over) {
    Listen listen;
    uint32_t now = record(&listen, begin(&listen) + 1, LOUD);
    CHECK_EQ(hear(&listen, ++now, LOUD), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, &(ListenReading){.strength = LOUD, .full = true}), ListenEnd);
    CHECK(listen_floor(&listen, 0) == LOUD);
}

TEST(a_signal_during_the_first_readings_is_not_taken_for_quiet) {
    Listen listen;
    listen_start(&listen);
    uint32_t now = 0;
    while(listen.rounds < 20) {
        CHECK(hear(&listen, ++now, listen.rounds < 5 ? LOUD : QUIET) != ListenRecord);
    }
    for(uint8_t band = 0; band < LISTEN_BANDS; band++) CHECK(listen_floor(&listen, band) == QUIET);
}

TEST(the_ticks_may_wrap) {
    Listen listen;
    begin(&listen);
    uint32_t now = record(&listen, UINT32_MAX - 20, LOUD), even = 0;
    for(uint32_t i = 0; i < 30; i++) CHECK_EQ(pulses(&listen, ++now, ++even), ListenStay);
    for(uint32_t i = 0; i < 39; i++) CHECK_EQ(pulses(&listen, ++now, even), ListenStay);
    CHECK_EQ(pulses(&listen, ++now, even), ListenEnd);
}

// The rounds alone can't catch a sender's single short packet. The others they
// must. Part 2 of the plan adds the rhythm, which catches the rest.
TEST(the_rounds_catch_the_senders_that_repeat) {
    uint32_t sent = 0, caught = 0;
    for(uint32_t seed = 1; seed <= 3; seed++) {
        Street street = street_listen(seed);
        CHECK(street_share(&street) >= 45);
        CHECK(street.empty <= STREET_MS / 20);
        for(uint32_t i = 0; i < STREET_SENDERS; i++) {
            if(i == 4 || i == 5) continue;
            sent += street.sent[i];
            caught += street.caught[i];
        }
    }
    CHECK(caught * 100 >= sent * 90);
}
