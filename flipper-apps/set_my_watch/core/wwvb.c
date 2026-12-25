#include "wwvb.h"

// A day as a frame gives it.
typedef struct {
    uint32_t year; // its last two digits
    uint32_t day; // of the year, from 0
    uint32_t leap; // 1 in a leap year
} Date;

// date_of finds the date of a day, counted since 1 January 1970. Four years
// have 1,461 days. The first four begin on 1 January 1969, so that the leap
// year is their last.
static Date date_of(uint32_t day) {
    uint32_t fours = (day + 365) / 1461, rest = (day + 365) % 1461;
    uint32_t year = (rest - rest / 1460) / 365;
    return (Date){.year = (69 + 4 * fours + year) % 100, .day = rest - 365 * year, .leap = year == 3};
}

// summer is 1 on the days from the second Sunday of March, which is the first
// from 8 March on, up to but not including the first Sunday of November.
static uint32_t summer(uint32_t day) {
    Date date = date_of(day);
    // The latest Sunday, that day included, as a day of the year. The 7 keeps
    // it above 0 in the first week. 1 January 1970 was a Thursday.
    uint32_t sunday = 7 + date.day - (day + 4) % 7;
    return sunday >= 7 + 66 + date.leap && sunday < 7 + 304 + date.leap;
}

// off_ms is how long the carrier is off at the start of a second.
static uint32_t off_ms(uint64_t utc) {
    uint32_t second = (uint32_t)(utc / 1000 % 60);
    if(second == 0 || second % 10 == 9) return 800;
    uint32_t minutes = (uint32_t)(utc / 60000);
    uint32_t minute = minutes % 60, hour = minutes / 60 % 24, days = minutes / 1440;
    Date date = date_of(days);
    uint32_t day = date.day + 1;
    // Each five seconds hold a digit, as 8, 4, 2 and 1, and then a 0 or a
    // marker. The 5 is the plus sign of DUT1, and the 0 after it is DUT1. The
    // last digit is the leap year, no leap second, and the two bits of
    // daylight time, the second of which changes a day after the first.
    const uint32_t digits[12] = {
        minute / 10, minute % 10, hour / 10, hour % 10, day / 100, day / 10 % 10,
        day % 10, 5, 0, date.year / 10, date.year % 10,
        date.leap << 3 | summer(days) << 1 | summer(days - 1),
    };
    return digits[second / 5] << second % 5 & 8 ? 500 : 200;
}

bool wwvb_carrier(uint64_t utc) {
    return utc % 1000 >= off_ms(utc);
}

uint32_t wwvb_next_edge(uint64_t utc) {
    uint32_t ms = (uint32_t)(utc % 1000), off = off_ms(utc);
    return (ms < off ? off : 1000) - ms;
}
