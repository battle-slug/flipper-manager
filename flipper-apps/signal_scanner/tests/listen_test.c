#include "../core/listen.h"

#include "check.h"
#include "street.h"

#define QUIET (-98)
#define LOUD  (-70)

// begin listens until every band's quiet is known, and leaves the band's
// second reading as the next one due.
static uint32_t begin(Listen* listen) {
    uint32_t now = 1000;
    listen_start(listen);
    while(listen->rounds < 20) listen_next(listen, ++now, QUIET, false);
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
        CHECK_EQ(listen_next(&listen, band * 2 + 1, QUIET, false), ListenStay);
        CHECK(listen.pause >= 1000 && listen.pause <= 1375);
        CHECK_EQ(listen_next(&listen, band * 2 + 2, QUIET, false), ListenTune);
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
            listen_next(&listen, ++now, QUIET, false);
        }
    }
    CHECK_EQ(seen, 15);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenRecord);
    for(uint32_t i = 0; listen.pause < 1000; i++) listen_next(&listen, now, i % 2 ? LOUD : QUIET, false);
    seen = 0;
    for(uint32_t i = 0; i < 4; i++) {
        seen |= 1u << listen.pause % 1000 / 250;
        CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenStay);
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
    CHECK_EQ(listen_next(&listen, ++now, QUIET + 9, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, QUIET + 11, false), ListenRecord);
    CHECK_EQ(listen.band, 0);
    CHECK_EQ(listen.stop.since, now);
    CHECK_EQ(listen.stop.band, 0);
    CHECK(listen.stop.floor == QUIET);
    CHECK(listen.pause > 0 && listen.pause <= 200);
}

TEST(gaps_in_the_first_ms_mean_am) {
    Listen listen;
    uint32_t now = begin(&listen);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenRecord);
    uint32_t readings = 0;
    while(listen.pause < 1000) {
        CHECK_EQ(listen_next(&listen, now + readings / 8, readings % 8 ? LOUD : QUIET, false), ListenStay);
        readings++;
    }
    CHECK(readings >= 20 && readings <= 30);
    CHECK(!listen.stop.fm);
    CHECK(!listen.quiet);
}

TEST(a_steady_strength_means_fm) {
    Listen listen;
    uint32_t now = begin(&listen);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenRecord);
    ListenStep step = ListenStay;
    while(step == ListenStay) step = listen_next(&listen, now, LOUD, false);
    CHECK_EQ(step, ListenRecordFm);
    CHECK(listen.stop.fm);
    CHECK(listen.pause >= 1000);
    CHECK_EQ(listen.stop.strong, 0);
    // In a gap, the receiver gives noise. The recording must know.
    CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenStay);
    CHECK(listen.quiet);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenStay);
    CHECK(!listen.quiet);
    CHECK_EQ(listen.stop.strong, 1);
}

// On the Flipper, a strength often is steady for a while and gone as soon as
// the setting for FM is there.
TEST(a_strength_that_the_setting_for_fm_doesnt_have_is_nothing) {
    Listen listen;
    uint32_t start = begin(&listen) + 1, now = start;
    CHECK_EQ(listen_next(&listen, now, LOUD, false), ListenRecord);
    ListenStep step = ListenStay;
    while(step == ListenStay) step = listen_next(&listen, now, LOUD, false);
    CHECK_EQ(step, ListenRecordFm);
    while(now < start + 11) CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenEnd);
    CHECK_EQ(listen.stop.strong, 0);
    CHECK_EQ(listen.stop.strength, LOUD);
}

TEST(a_single_gap_is_enough_for_am) {
    Listen listen;
    uint32_t now = begin(&listen);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenRecord);
    for(uint32_t i = 0; listen.pause < 1000; i++) {
        CHECK_EQ(listen_next(&listen, now, i == 11 ? QUIET : LOUD, false), ListenStay);
    }
    CHECK(!listen.stop.fm);
}

// record stops a round for a signal in AM, and leaves the check behind.
static uint32_t record(Listen* listen, uint32_t now, int first) {
    CHECK_EQ(listen_next(listen, now, first, false), ListenRecord);
    for(uint32_t i = 0; listen->pause < 1000; i++) listen_next(listen, now, i % 2 ? first : QUIET, false);
    return now;
}

TEST(a_signal_is_over_after_40_ms_of_silence) {
    Listen listen;
    uint32_t start = record(&listen, begin(&listen) + 1, LOUD), now = start;
    for(uint32_t i = 0; i < 500; i++) CHECK_EQ(listen_next(&listen, ++now, i % 39 ? QUIET : -60, false), ListenStay);
    uint32_t last = now - (499 % 39);
    while(now < last + 39) CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenEnd);
    CHECK_EQ(listen.stop.since, start);
    CHECK_EQ(listen.stop.until, last);
    CHECK(listen.stop.strong > 13);
    CHECK(listen.stop.strength == -60);
    CHECK(!listen.quiet);
    CHECK_EQ(listen.band, 1); // so that one busy band can't keep the others waiting
    CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenStay);
}

TEST(a_stop_with_nothing_there_is_over_sooner) {
    Listen listen;
    uint32_t start = begin(&listen) + 1, now = start;
    CHECK_EQ(listen_next(&listen, now, LOUD, false), ListenRecord);
    while(listen.pause < 1000) CHECK_EQ(listen_next(&listen, now, QUIET, false), ListenStay);
    while(now < start + 11) CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenEnd);
    CHECK_EQ(listen.stop.strong, 0);
    CHECK_EQ(listen.stop.until, start);
}

TEST(a_constant_sender_stops_the_rounds_once) {
    Listen listen;
    uint32_t start = record(&listen, begin(&listen) + 1, LOUD), now = start;
    while(now < start + 2999) CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenEnd);
    // From now on it is the band's quiet, for as long as it lasts.
    CHECK(listen_floor(&listen, 0) == LOUD);
    while(now < start + 60000) CHECK(listen_next(&listen, ++now, listen.band ? QUIET : LOUD + 3, false) != ListenRecord);
    // After it, the band's own quiet comes back within a minute.
    while(now < start + 120000) CHECK(listen_next(&listen, ++now, QUIET, false) != ListenRecord);
    CHECK(listen_floor(&listen, 0) <= QUIET + 3);
}

TEST(a_full_recording_is_over) {
    Listen listen;
    uint32_t now = record(&listen, begin(&listen) + 1, LOUD);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, LOUD, true), ListenEnd);
    CHECK(listen_floor(&listen, 0) == LOUD);
}

TEST(a_signal_during_the_first_readings_is_not_taken_for_quiet) {
    Listen listen;
    listen_start(&listen);
    uint32_t now = 0;
    while(listen.rounds < 20) {
        CHECK(listen_next(&listen, ++now, listen.rounds < 5 ? LOUD : QUIET, false) != ListenRecord);
    }
    for(uint8_t band = 0; band < LISTEN_BANDS; band++) CHECK(listen_floor(&listen, band) == QUIET);
}

TEST(the_ticks_may_wrap) {
    Listen listen;
    begin(&listen);
    uint32_t now = record(&listen, UINT32_MAX - 20, LOUD);
    for(uint32_t i = 0; i < 30; i++) CHECK_EQ(listen_next(&listen, ++now, LOUD, false), ListenStay);
    for(uint32_t i = 0; i < 39; i++) CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenStay);
    CHECK_EQ(listen_next(&listen, ++now, QUIET, false), ListenEnd);
}

// The rounds alone can't catch a sender's single short packet. The others they
// must. Part 2 of the plan adds the rhythm, which catches the rest.
TEST(the_rounds_catch_the_senders_that_repeat) {
    uint32_t sent = 0, caught = 0;
    for(uint32_t seed = 1; seed <= 3; seed++) {
        Street street = street_listen(seed);
        CHECK(street_share(&street) >= 45);
        CHECK(street.empty * 10 <= street.stops);
        for(uint32_t i = 0; i < STREET_SENDERS; i++) {
            if(i == 4 || i == 5) continue;
            sent += street.sent[i];
            caught += street.caught[i];
        }
    }
    CHECK(caught * 100 >= sent * 90);
}
