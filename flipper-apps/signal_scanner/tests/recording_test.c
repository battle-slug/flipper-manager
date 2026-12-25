#include "../core/recording.h"

#include <stdlib.h>
#include <string.h>

#include "check.h"

static Recording recording;
static char text[64 * 1024];
static size_t length, pieces, room;

static bool take(void* context, const char* piece, size_t size) {
    CHECK(context == &length);
    CHECK(size > 0 && size <= 512);
    if(length + size > room) return false;
    memcpy(text + length, piece, size);
    length += size;
    text[length] = 0;
    pieces++;
    return true;
}

static bool save(uint32_t frequency, bool fm, size_t space) {
    length = pieces = 0;
    room = space;
    return recording_save(&recording, frequency, fm, take, &length);
}

TEST(lengths_come_in_turns_and_the_first_is_on) {
    recording_start(&recording);
    recording_add(&recording, false, 900); // before the first pulse
    recording_add(&recording, true, 500);
    recording_add(&recording, false, 1000);
    recording_add(&recording, true, 510);
    CHECK_EQ(recording.count, 3);
    CHECK_EQ(recording.lengths[0], 500);
    CHECK_EQ(recording.lengths[1], 1000);
    CHECK_EQ(recording.lengths[2], 510);
}

TEST(two_lengths_of_a_kind_are_one) {
    recording_start(&recording);
    recording_add(&recording, true, 500);
    recording_add(&recording, true, 20);
    recording_add(&recording, false, 1000);
    recording_add(&recording, false, 30);
    CHECK_EQ(recording.count, 2);
    CHECK_EQ(recording.lengths[0], 520);
    CHECK_EQ(recording.lengths[1], 1030);
}

TEST(a_long_length_stays_the_longest_there_is) {
    recording_start(&recording);
    recording_add(&recording, true, 70000);
    recording_add(&recording, false, 65000);
    recording_add(&recording, false, 1000);
    recording_add(&recording, true, UINT32_MAX);
    recording_add(&recording, true, UINT32_MAX);
    CHECK_EQ(recording.count, 3);
    for(uint32_t i = 0; i < 3; i++) CHECK_EQ(recording.lengths[i], 65535);
}

TEST(noise_between_two_packets_is_one_gap) {
    recording_start(&recording);
    recording.quiet = true;
    recording_add(&recording, true, 40); // before the first packet
    recording.quiet = false;
    recording_add(&recording, true, 58);
    recording_add(&recording, false, 116);
    recording.quiet = true;
    recording_add(&recording, true, 30);
    recording_add(&recording, false, 20);
    recording.quiet = false;
    recording_add(&recording, true, 60);
    recording.quiet = true;
    recording_add(&recording, true, 25);
    CHECK_EQ(recording.count, 4);
    CHECK_EQ(recording.lengths[1], 166);
    CHECK_EQ(recording.lengths[2], 60);
    CHECK_EQ(recording.lengths[3], 25);
    recording_start(&recording);
    CHECK(!recording.quiet);
    CHECK_EQ(recording.count, 0);
}

// even is how many of these lengths, again and again, are a sign of a sender.
static uint32_t even(const uint16_t* lengths, size_t count, uint32_t times) {
    recording_start(&recording);
    for(uint32_t i = 0; i < times * count; i++) recording_add(&recording, i % 2 == 0, lengths[i % count]);
    return recording.even;
}

TEST(lengths_in_a_row_are_a_sign_of_a_sender) {
    static const uint16_t slow[] = {500, 1000, 100, 2000}, fast[] = {50, 60, 150, 31};
    // The last length isn't whole, and may still get longer.
    CHECK_EQ(even(slow, 4, 3), 0);
    CHECK_EQ(even(slow, 4, 4), 4);
    CHECK_EQ(even(fast, 4, 6), 0);
    CHECK_EQ(even(fast, 4, 7), 4);
    CHECK(!recording_holds_a_sender(&recording));
    CHECK_EQ(even(fast, 4, 8), 8);
    CHECK(recording_holds_a_sender(&recording));
    recording_start(&recording);
    CHECK_EQ(recording.even, 0);
}

TEST(lengths_side_by_side_are_none) {
    static const uint16_t noise[] = {99, 1000, 500, 2000, 300, 400, 151, 700};
    CHECK_EQ(even(noise, 8, 100), 0);
    static const uint16_t dense[] = {33, 65, 97, 131, 33, 65, 97, 131, 33, 65, 97, 131, 33, 65, 97, 131, 33, 65, 97, 131, 33, 65, 97, 151};
    CHECK_EQ(even(dense, 24, 100), 0);
}

TEST(a_full_recording_takes_no_more) {
    recording_start(&recording);
    for(uint32_t i = 0; i < RECORDING_MAX; i++) {
        CHECK(!recording_full(&recording));
        recording_add(&recording, i % 2 == 0, i + 1);
    }
    CHECK(recording_full(&recording));
    recording_add(&recording, true, 7);
    recording_add(&recording, false, 7);
    CHECK_EQ(recording.count, RECORDING_MAX);
    CHECK_EQ(recording.lengths[RECORDING_MAX - 1], RECORDING_MAX + 7);
}

TEST(a_file_is_one_that_the_flipper_opens) {
    recording_start(&recording);
    recording_add(&recording, true, 500);
    recording_add(&recording, false, 1980);
    recording_add(&recording, true, 65535);
    CHECK(save(433920000, false, sizeof text - 1));
    CHECK(strcmp(text,
                 "Filetype: "
                 "Flipper SubGhz RAW File\n"
                 "Version: 1\n"
                 "Frequency: 433920000\n"
                 "Preset: FuriHalSubGhzPresetOok650Async\n"
                 "Protocol: RAW\n"
                 "RAW_Data: 500 -1980 65535\n") == 0);
    CHECK(save(915000000, true, sizeof text - 1));
    CHECK(strstr(text, "Frequency: 915000000\nPreset: FuriHalSubGhzPreset2FSKDev476Async\n") != NULL);
}

TEST(a_long_file_has_lines_of_512_lengths) {
    recording_start(&recording);
    for(uint32_t i = 0; i < 1300; i++) recording_add(&recording, i % 2 == 0, 10000 + i);
    CHECK(save(315000000, false, sizeof text - 1));
    uint32_t lines = 0, at = 0;
    for(const char* line = strstr(text, "RAW_Data:"); line; line = strstr(line, "RAW_Data:")) {
        line += strlen("RAW_Data:");
        uint32_t values = 0;
        while(*line == ' ') {
            char* end;
            CHECK(strtol(line, &end, 10) == (at % 2 ? -1 : 1) * (long)(10000 + at));
            line = end;
            values++;
            at++;
        }
        CHECK(*line == '\n');
        CHECK_EQ(values, ++lines < 3 ? 512 : 1300 - 1024);
    }
    CHECK_EQ(lines, 3);
    CHECK_EQ(at, 1300);
}

TEST(an_empty_recording_has_no_data) {
    recording_start(&recording);
    CHECK(save(315000000, false, sizeof text - 1));
    CHECK(strstr(text, "RAW_Data") == NULL);
    if(CHECK(length > 14)) CHECK(strcmp(text + length - 14, "Protocol: RAW\n") == 0);
}

// Every piece can be the one that the SD card doesn't take.
TEST(a_file_that_cant_be_written_ends_at_once) {
    recording_start(&recording);
    for(uint32_t i = 0; i < 1300; i++) recording_add(&recording, i % 2 == 0, 10000 + i);
    CHECK(save(315000000, false, sizeof text - 1));
    size_t whole = length, all = pieces;
    CHECK(all > 10);
    for(size_t i = 0; i < all; i++) {
        CHECK(!save(315000000, false, i * 512));
        CHECK(pieces <= i);
    }
    CHECK(save(315000000, false, whole));
}
