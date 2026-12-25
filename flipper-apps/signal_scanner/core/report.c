#include "report.h"

#include <stdio.h>

// snprintf is called as a function, not through the C library's checking
// macro, whose size test the tests can't run both ways.

const char report_stops[] = "time,ms,band,mode,strength,quiet,length_ms,strong,lengths,file\n";
const char report_minutes[] = "time,ms,rounds,stopped_ms,tune_us,saved,lost,free,least,q315,q345,q390,q433,q868,q915\n";

// A time of the day or a duration, in seconds, as three arguments of printf.
#define TIME(s) (unsigned)((s) / 3600), (unsigned)((s) / 60 % 60), (unsigned)((s) % 60)

void report_stop(
    char line[REPORT_LINE],
    uint32_t clock,
    uint32_t ms,
    const ListenStop* stop,
    uint32_t lengths,
    uint32_t file) {
    uint32_t band = listen_bands[stop->band] / 10000;
    char name[16] = "";
    if(file) (snprintf)(name, sizeof name, "%05u.sub", (unsigned)file);
    (snprintf)(
        line,
        REPORT_LINE,
        "%02u:%02u:%02u,%u,%u.%02u,%s,%d,%d,%u,%u,%u,%s\n",
        TIME(clock),
        (unsigned)ms,
        (unsigned)(band / 100),
        (unsigned)(band % 100),
        stop->fm ? "FM" : "AM",
        stop->strength,
        stop->floor,
        (unsigned)(stop->until - stop->since),
        (unsigned)stop->strong,
        (unsigned)lengths,
        name);
}

void report_minute(char line[REPORT_LINE], const Report* report) {
    const int8_t* quiet = report->floors;
    (snprintf)(
        line,
        REPORT_LINE,
        "%02u:%02u:%02u,%u,%u,%u,%u,%u,%u,%u,%u,%d,%d,%d,%d,%d,%d\n",
        TIME(report->clock),
        (unsigned)report->ms,
        (unsigned)report->rounds,
        (unsigned)report->stopped,
        (unsigned)report->tune,
        (unsigned)report->saved,
        (unsigned)report->lost,
        (unsigned)report->free,
        (unsigned)report->least,
        quiet[0],
        quiet[1],
        quiet[2],
        quiet[3],
        quiet[4],
        quiet[5]);
}

// most keeps a number in its columns.
static unsigned most(uint64_t number, uint32_t limit) {
    return (unsigned)(number < limit ? number : limit);
}

void report_text(char text[REPORT_TEXT], const Report* report) {
    const uint32_t* stops = report->stops;
    // The time of a round, in tenths of a ms.
    uint64_t listened = report->ms - report->stopped;
    unsigned round = report->rounds ? most(listened * 10 / report->rounds, 999) : 0;
    char saved[16] = "No SD card ";
    if(report->saving) (snprintf)(saved, sizeof saved, "Saved%6u", most(report->saved, 999999));
    (snprintf)(
        text,
        REPORT_TEXT,
        "Listening  %4u:%02u:%02u\n"
        "315%6u   345%6u\n"
        "390%6u   433%6u\n"
        "868%6u   915%6u\n"
        "%s  Lost%4u\n"
        "Round %2u.%u  Tune %u.%02u\n"
        "Free %3uK  Back=leave",
        TIME(report->ms / 1000),
        most(stops[0], 999999),
        most(stops[1], 999999),
        most(stops[2], 999999),
        most(stops[3], 999999),
        most(stops[4], 999999),
        most(stops[5], 999999),
        saved,
        most(report->lost, 9999),
        round / 10,
        round % 10,
        most(report->tune, 9999) / 1000,
        most(report->tune, 9999) % 1000 / 10,
        most(report->free / 1024, 999));
}
