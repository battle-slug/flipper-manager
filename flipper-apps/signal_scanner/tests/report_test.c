#include "../core/report.h"

#include <string.h>

#include "check.h"

static const ListenStop stop = {
    .since = 5000, .until = 5152, .strong = 61, .band = 3, .fm = false, .strength = -67, .floor = -98};

static void same(const char* got, const char* want) {
    test_row(got);
    CHECK(strcmp(got, want) == 0);
    test_row(NULL);
}

TEST(a_stop_is_a_line_of_a_table) {
    char line[REPORT_LINE];
    same(report_stops, "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file\n");
    report_stop(line, 10 * 3600 + 42 * 60 + 7, 12345, &stop, 1204, 12);
    same(line, "10:42:07,12345,433.92,AM,-67,-98,152,61,1204,00012.sub\n");
    ListenStop other = stop;
    other.band = 5;
    other.fm = true;
    other.until = other.since;
    report_stop(line, 0, 0, &other, 0, 0);
    same(line, "00:00:00,0,915.00,FM,-67,-98,0,61,0,\n");
}

static const Report early = {
    .clock = 86399, .ms = 754321, .rounds = 60000, .stopped = 26321, .tune = 812,
    .stops = {3, 0, 1, 128, 12, 431}, .saved = 575, .lost = 2, .free = 62500, .least = 58000,
    .floors = {-101, -100, -99, -98, -97, -96}, .saving = true};

TEST(a_minute_is_a_line_of_another) {
    char line[REPORT_LINE];
    same(report_minutes, "time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915\n");
    report_minute(line, &early);
    same(line, "23:59:59,754321,60000,26321,812,575,2,62500,58000,-101,-100,-99,-98,-97,-96\n");
}

TEST(the_screen_tells_how_the_listening_goes) {
    char text[REPORT_TEXT];
    report_text(text, &early);
    same(text,
         "Listening     0:12:34\n"
         "315     3   345     0\n"
         "390     1   433   128\n"
         "868    12   915   431\n"
         "Saved   575  Lost   2\n"
         "Round 12.1  Tune 0.81\n"
         "Free  61K  Back=leave");
    Report report = {0};
    report_text(text, &report);
    same(text,
         "Listening     0:00:00\n"
         "315     0   345     0\n"
         "390     0   433     0\n"
         "868     0   915     0\n"
         "No SD card   Lost   0\n"
         "Round  0.0  Tune 0.00\n"
         "Free   0K  Back=leave");
}

TEST(no_number_is_too_long_for_its_row_or_line) {
    Report report;
    memset(&report, 0xFF, sizeof report);
    report.saving = true;
    for(uint32_t i = 0; i < LISTEN_BANDS; i++) report.floors[i] = -128;
    for(uint32_t rounds = 0; rounds < 2; rounds++) {
        report.rounds = rounds ? 1 : UINT32_MAX;
        report.stopped = rounds ? 0 : UINT32_MAX;
        char text[REPORT_TEXT];
        report_text(text, &report);
        uint32_t rows = 0;
        for(const char* row = text; row; rows++) {
            const char* end = strchr(row, '\n');
            CHECK((end ? (size_t)(end - row) : strlen(row)) <= 21);
            row = end ? end + 1 : NULL;
        }
        CHECK_EQ(rows, 7);
    }
    char line[REPORT_LINE];
    report_minute(line, &report);
    CHECK(line[strlen(line) - 1] == '\n');
    ListenStop longest = {.since = 0, .until = UINT32_MAX, .strong = UINT32_MAX, .strength = -128, .floor = -128};
    report_stop(line, 86399, UINT32_MAX, &longest, UINT32_MAX, 99999);
    CHECK(line[strlen(line) - 1] == '\n');
}
