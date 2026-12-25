// The app on a fake Flipper, from its start until the owner leaves it. All
// signals are made up.

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "../flipper/files.h"
#include "check.h"
#include "world.h"

#define COUNT(list) (sizeof(list) / sizeof((list)[0]))

// A packet in AM: a pulse of 500 us and a gap for each bit, 1 ms for 0 and 2 ms
// for 1, and 4 ms at the end.
static uint16_t am[2 * 21];
// A packet in FM, 58 us for each bit, on for 1. It starts with 5 bytes of 10
// in turns, by which a receiver finds it.
static uint16_t fm[200];
static size_t fm_count;

__attribute__((constructor)) static void make(void) {
    static const uint8_t bytes[] = {0xAA, 0xAA, 0xAA, 0xAA, 0xAA, 0x2D, 0xD4, 0x5A, 0x13, 0x07, 0xE0, 0x32};
    for(size_t i = 0; i < 21; i++) {
        am[2 * i] = 500;
        am[2 * i + 1] = i == 20 ? 4000 : 0x5A3C9 >> i & 1 ? 2000 : 1000;
    }
    bool last = false;
    for(size_t i = 0; i < sizeof bytes * 8; i++) {
        bool bit = bytes[i / 8] >> (7 - i % 8) & 1;
        if(bit != last) fm_count++;
        fm[fm_count - 1] += 58;
        last = bit;
    }
}

// packets counts how often a file holds a packet, whose lengths may be off by
// 20 us each. The last one may be longer, because of the silence after it.
static uint32_t packets(const char* file, const uint16_t* lengths, size_t count) {
    static long values[RECORDING_MAX];
    size_t have = 0;
    for(const char* at = file ? strstr(file, "RAW_Data:") : NULL; at; at = strstr(at, "RAW_Data:")) {
        at += strlen("RAW_Data:");
        for(char* end; *at == ' '; at = end) values[have++] = strtol(at, &end, 10);
    }
    uint32_t found = 0;
    for(size_t i = 0; i + count <= have; i++) {
        size_t n = 0;
        while(n < count) {
            long off = (n % 2 ? -1 : 1) * values[i + n] - lengths[n];
            if(off < -20 || (off > 20 && n < count - 1)) break;
            n++;
        }
        if(n == count) found++;
    }
    return found;
}

static void same(const char* got, const char* want) {
    test_row(got);
    CHECK(got && strcmp(got, want) == 0);
    test_row(NULL);
}

// line is a line of a table, from 1. The first one has the names.
static const char* line(const char* file, uint32_t number) {
    static char copy[200];
    while(number-- && file) file = strchr(file, '\n') ? strchr(file, '\n') + 1 : NULL;
    size_t length = file ? strcspn(file, "\n") : 0;
    snprintf(copy, sizeof copy, "%.*s", (int)length, file ? file : "");
    return copy;
}

static uint32_t lines(const char* file) {
    uint32_t count = 0;
    for(; file && *file; file++) count += *file == '\n';
    return count;
}

TEST(a_quiet_place_has_rounds_and_no_stops) {
    world_reset();
    world.leave = 5500;
    world_run();
    same(world.screen,
         "Listening     0:00:05\n"
         "315     0   345     0\n"
         "390     0   433     0\n"
         "868     0   915     0\n"
         "Saved     0  Lost   0\n"
         "Round 12.0  Tune 1.25\n"
         "Free  61K  Back=leave");
    CHECK(world.left <= 5505);
    same(world_folder(), "/data/2026-12-25_104207");
    CHECK_EQ(world_files(), 2);
    same(world_file("stops.csv"), report_stops);
    same(line(world_file("minutes.csv"), 0), line(report_minutes, 0));
    const char* minute = line(world_file("minutes.csv"), 1);
    static const char counts[] = "10:42:12,5503,458,0,1250,0,0,62500,58000,";
    CHECK(strncmp(minute, counts, strlen(counts)) == 0);
    for(minute += strlen(counts); *minute; minute += 3 + (minute[3] == ',')) {
        long floor = strtol(minute, NULL, 10);
        CHECK(floor >= -99 && floor <= -97);
    }
}

TEST(a_sender_in_am_is_recorded) {
    const Sound sounds[] = {{1500, 433920000, false, am, COUNT(am), 6}};
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.first_tick = 5000000;
    world.leave = 3000;
    world_run();
    CHECK_EQ(world_files(), 3);
    const char* file = world_file("00001.sub");
    if(!CHECK(file)) return;
    CHECK(strstr(file, "Frequency: 433920000\nPreset: FuriHalSubGhzPresetOok650Async\n"));
    CHECK(packets(file, am, COUNT(am)) >= 4);
    const char* stop = line(world_file("stops.csv"), 1);
    test_row(stop);
    CHECK(strstr(stop, ",433.92,AM,-59,-99,") && strstr(stop, ",00001.sub"));
    long ms = strtol(stop + strlen("10:42:08,"), NULL, 10);
    CHECK(ms >= 1500 && ms < 1600);
    CHECK_EQ(lines(world_file("stops.csv")), 2);
    CHECK(strstr(world.screen, "433     1"));
    CHECK(strstr(world.screen, "Saved     1  Lost   0"));
}

TEST(a_sender_in_fm_is_recorded_without_the_noise_in_its_gaps) {
    // 8 packets in 45 ms, and one more after 20 ms.
    const Sound sounds[] = {
        {1500, 915000000, true, fm, fm_count, 8},
        {1565, 915000000, true, fm, fm_count, 1},
        {2000, 433920000, false, am, COUNT(am), 5},
    };
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.leave = 3000;
    world_run();
    const char* file = world_file("00001.sub");
    if(!CHECK(file)) return;
    CHECK(strstr(file, "Frequency: 915000000\nPreset: FuriHalSubGhzPreset2FSKDev476Async\n"));
    CHECK(packets(file, fm, fm_count) >= 5);
    CHECK(strstr(line(world_file("stops.csv"), 1), ",915.00,FM,-59,-99,"));
    // The gap is one length, but for the ms in which the silence is noticed.
    long longest = 0;
    for(const char* at = strstr(file, "RAW_Data:") + 9; *at == ' ' || *at == '\n';) {
        char* end;
        long value = strtol(at, &end, 10);
        if(end == at) break;
        if(value < longest) longest = value;
        at = end;
    }
    CHECK(longest < -15000);
    // After it, the rounds go on in AM.
    CHECK_EQ(lines(world_file("stops.csv")), 3);
    CHECK(packets(world_file("00002.sub"), am, COUNT(am)) >= 3);
}

// Its carrier of 9 ms looks like FM, if the round stops within it.
TEST(a_remote_that_begins_with_a_carrier_is_recorded_in_am) {
    static const uint16_t carrier[] = {9000};
    Sound sounds[16];
    for(uint32_t i = 0; i < COUNT(sounds) / 2; i++) {
        sounds[2 * i] = (Sound){1500 + 1003 * i, 433920000, false, carrier, 1, 1};
        sounds[2 * i + 1] = (Sound){1510 + 1003 * i, 433920000, false, am, COUNT(am), 12};
    }
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.leave = 10000;
    world_run();
    CHECK_EQ(lines(world_file("stops.csv")), 9);
    CHECK_EQ(world_files(), 10);
    for(uint32_t i = 1; i <= COUNT(sounds) / 2; i++) {
        char name[16];
        snprintf(name, sizeof name, "0000%u.sub", (unsigned)i);
        const char* file = world_file(name);
        test_row(line(world_file("stops.csv"), i));
        CHECK(strstr(line(world_file("stops.csv"), i), ",433.92,AM,-59,"));
        CHECK(file && strstr(file, "Ook650") && packets(file, am, COUNT(am)) >= 8);
        test_row(NULL);
    }
}

// 61 ms apart, the clicks come at every point of a round of 12 ms.
TEST(a_click_is_a_stop_without_a_file) {
    static const uint16_t click[] = {1000};
    Sound sounds[24];
    for(uint32_t i = 0; i < COUNT(sounds); i++) sounds[i] = (Sound){1500 + 61 * i, 390000000, false, click, 1, 1};
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.leave = 4000;
    world_run();
    CHECK_EQ(world_files(), 2);
    uint32_t stops = lines(world_file("stops.csv"));
    CHECK(stops >= 2);
    for(uint32_t i = 1; i < stops; i++) {
        const char* stop = line(world_file("stops.csv"), i);
        test_row(stop);
        CHECK(strstr(stop, ",390.00,AM,-59,-99,") && stop[strlen(stop) - 1] == ',');
        test_row(NULL);
    }
}

// The setting for FM hears nothing of it.
TEST(a_strength_that_is_gone_in_fm_has_no_file) {
    static const uint16_t ghost[] = {5000};
    Sound sounds[24];
    for(uint32_t i = 0; i < COUNT(sounds); i++) sounds[i] = (Sound){1500 + 101 * i, 315000000, true, ghost, 1, 1};
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.leave = 5000;
    world_run();
    uint32_t steady = 0;
    for(uint32_t i = 1; i < lines(world_file("stops.csv")); i++) {
        const char* stop = line(world_file("stops.csv"), i);
        if(!strstr(stop, ",315.00,FM,-59,-99,")) continue; // it began too late
        test_row(stop);
        CHECK(stop[strlen(stop) - 1] == ',');
        test_row(NULL);
        steady++;
    }
    CHECK(steady > 0);
}

// lost is how many stops had no free take, as the screen says.
static long lost(void) {
    const char* at = strstr(world.screen, "Lost");
    return at ? strtol(at + strlen("Lost"), NULL, 10) : -1;
}

TEST(a_slow_card_holds_nothing_up_until_no_take_is_free) {
    // Four senders one after the other, on four bands. The card is still busy
    // with the first when the fourth comes.
    const Sound sounds[] = {
        {1500, 315000000, false, am, COUNT(am), 4},
        {1800, 433920000, false, am, COUNT(am), 4},
        {2100, 868350000, false, am, COUNT(am), 4},
        {2400, 915000000, false, am, COUNT(am), 4},
        {9000, 345000000, false, am, COUNT(am), 4},
    };
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.write_ms = 700;
    world.leave = 10000;
    world_run();
    CHECK(lost() > 0);
    CHECK(strstr(line(world_file("stops.csv"), 1), ",315.00,AM,"));
    CHECK(strstr(line(world_file("stops.csv"), 2), ",433.92,AM,"));
    CHECK(strstr(line(world_file("stops.csv"), 3), ",868.35,AM,"));
    CHECK(strstr(line(world_file("stops.csv"), 4), ",345.00,AM,"));
    CHECK_EQ(lines(world_file("stops.csv")), 5);
    CHECK_EQ(world_files(), 6);
}

TEST(a_signal_in_fm_without_a_free_take_is_lost_too) {
    const Sound sounds[] = {
        {1500, 315000000, false, am, COUNT(am), 4},
        {1800, 433920000, false, am, COUNT(am), 4},
        {2100, 868350000, false, am, COUNT(am), 4},
        {2400, 915000000, true, fm, fm_count, 20},
        {9000, 915000000, true, fm, fm_count, 20},
    };
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.write_ms = 700;
    world.leave = 10000;
    world_run();
    CHECK(lost() > 0);
    CHECK(strstr(line(world_file("stops.csv"), 4), ",915.00,FM,"));
    CHECK(packets(world_file("00004.sub"), fm, fm_count) >= 15);
}

TEST(a_sender_that_never_ends_leaves_the_other_bands_alone) {
    const Sound sounds[] = {
        {1500, 868350000, true, fm, fm_count, 4000},
        {9000, 433920000, false, am, COUNT(am), 6},
    };
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.leave = 11000;
    world_run();
    CHECK(strstr(line(world_file("stops.csv"), 1), ",868.35,FM,") && strstr(line(world_file("stops.csv"), 1), ",4096,00001.sub"));
    CHECK(strstr(line(world_file("stops.csv"), 2), ",433.92,AM,"));
    CHECK_EQ(lines(world_file("stops.csv")), 3);
}

TEST(back_in_the_middle_of_a_signal_saves_what_there_is) {
    const Sound sounds[] = {{1500, 433920000, false, am, COUNT(am), 40}};
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.leave = 2000;
    world_run();
    CHECK(world.left <= 2005);
    CHECK(world_file("00001.sub") && packets(world_file("00001.sub"), am, COUNT(am)) >= 8);
}

// The firmware lets nobody read a file that is open, and makes them wait. So
// the tables are closed, but for the moment in which lines are added.
TEST(others_can_read_the_tables_while_it_listens) {
    const Sound sounds[] = {
        {500, 433920000, false, am, COUNT(am), 3},
        {9100, 433920000, false, am, COUNT(am), 3},
        {10900, 433920000, false, am, COUNT(am), 3},
        {60500, 433920000, false, am, COUNT(am), 3},
        {121000, 433920000, false, am, COUNT(am), 3},
    };
    world_reset();
    world.sounds = sounds;
    world.sound_count = COUNT(sounds);
    world.first_tick = UINT32_MAX - 90000; // the tick wraps meanwhile
    world.leave = 130000;
    world_run();
    CHECK_EQ(lines(world_file("stops.csv")), 6);
    CHECK(world.waited > 5000 && world.waited < 10500);
    CHECK_EQ(lines(world_file("minutes.csv")), 4);
    // The thread of the radio comes first, so this one is a few ms late.
    CHECK(strncmp(line(world_file("minutes.csv"), 1), "10:43:07,6000", 13) == 0);
    CHECK(strncmp(line(world_file("minutes.csv"), 2), "10:44:07,12000", 14) == 0);
    CHECK(strstr(world.screen, "0:02:10"));
}

// Whichever call to the card fails first, the app goes on listening, says that
// it doesn't save, and leaves the card alone but for closing its files.
TEST(a_card_that_fails_stops_the_saving_and_not_the_listening) {
    const Sound sounds[] = {
        {1500, 433920000, false, am, COUNT(am), 3},
        {2500, 315000000, false, am, COUNT(am), 3},
    };
    uint32_t calls = 1;
    for(uint32_t from = 0; from < 2 * calls; from++) {
        world_reset();
        world.sounds = sounds;
        world.sound_count = COUNT(sounds);
        world.leave = 61000;
        world.fails_once = from > calls;
        world.fails_from = from > calls ? from - calls : from;
        world_run();
        if(from == 0) calls = world.storage_calls;
        if(from == 0) CHECK(strstr(world.screen, "Saved     2"));
        // The last calls come after the last screen.
        if(from % calls && from % calls < calls - 6) CHECK(strstr(world.screen, "No SD card "));
        CHECK(strstr(world.screen, "315     1") && strstr(world.screen, "433     1"));
        CHECK_EQ(world.left, 61002);
    }
    CHECK(calls > 15);
}

// The files alone, because so many recordings take the whole app too long.
TEST(a_folder_takes_no_more_than_3000_recordings) {
    static Take take = {.stop = {.signs = 5}, .recording = {.count = 16, .even = 7}};
    Files files;
    const DateTime now = {.year = 2026, .month = 1, .day = 2, .hour = 3, .minute = 4, .second = 5};
    world_reset();
    files_open(&files, &now);
    same(world_folder(), "/data/2026-01-02_030405");
    // Too few pulses for anything: in AM, those that come evenly, and in FM all.
    files_take(&files, &take, 0, 0);
    take.stop.fm = true;
    take.recording.count = 15;
    files_take(&files, &take, 0, 0);
    take.stop.signs = 0;
    take.recording.count = 16;
    files_take(&files, &take, 0, 0);
    CHECK_EQ(files.saved, 0);
    take.stop.signs = 5;
    files_take(&files, &take, 0, 0);
    CHECK_EQ(files.saved, 1);
    take.stop.fm = false;
    take.recording.even = 8;
    for(uint32_t i = 0; i < FILES_MAX + 1; i++) files_take(&files, &take, 0, i);
    CHECK_EQ(files.saved, FILES_MAX);
    CHECK_EQ(world_files(), FILES_MAX + 2);
    // No line is lost when more come than there is room for.
    files_close(&files);
    CHECK_EQ(lines(world_file("stops.csv")), FILES_MAX + 6);
    same(line(world_file("stops.csv"), FILES_MAX + 5), "00:00:00,3000,315.00,AM,0,0,0,5,16,");
    CHECK_EQ(world.violations, 0);
    world_reset();
}
