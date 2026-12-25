// What the early build says about its listening: a line for each stop, a line
// for each minute, and the screen.

#pragma once

#include <stddef.h>
#include <stdint.h>

#include "listen.h"

#define REPORT_LINE 160 // bytes, with the 0 at the end
#define REPORT_TEXT 160

// The first lines of the two tables.
extern const char report_stops[];
extern const char report_minutes[];

typedef struct {
    uint32_t clock; // the second of the day
    uint32_t ms; // since the start of the app
    uint32_t rounds;
    uint32_t stopped; // ms spent in stops
    uint32_t tune; // us, the longest change of the band
    uint32_t stops[LISTEN_BANDS];
    uint32_t saved; // recordings
    uint32_t lost; // signals without room for a recording
    uint32_t free, least; // bytes of memory, now and at the worst moment
    int8_t floors[LISTEN_BANDS]; // dBm
    bool saving; // the SD card takes the files
} Report;

// report_stop writes a stop's line. ms is when it began, and file the number
// of its recording, or 0 for none.
void report_stop(char line[REPORT_LINE], uint32_t clock, uint32_t ms, const ListenStop* stop, uint32_t lengths, uint32_t file);
void report_minute(char line[REPORT_LINE], const Report* report);

// report_text writes the screen: 7 rows of 21 characters at most.
void report_text(char text[REPORT_TEXT], const Report* report);
