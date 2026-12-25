// The time code: what a receiver reads off the carrier, NIST's two examples,
// and the calendar of 2026-2099.

#include "../core/wwvb.h"

#include <string.h>

#include "check.h"
#include "decoder.h"

// receive reads a minute's frame off the carrier: each second starts with the
// carrier off, and how long it stays off is the symbol.
static void receive(uint32_t minute, char symbols[61]) {
    for(uint32_t second = 0; second < 60; second++) {
        uint64_t start = (uint64_t)minute * 60000 + second * 1000;
        uint32_t off = wwvb_next_edge(start);
        bool whole = !wwvb_carrier(start) && !wwvb_carrier(start + off - 1) && wwvb_carrier(start + off) &&
                     wwvb_carrier(start + 999) && wwvb_next_edge(start + off) == 1000 - off;
        symbols[second] = !whole ? '?' : off == 200 ? '0' : off == 500 ? '1' : off == 800 ? 'M' : '?';
    }
    symbols[60] = 0;
}

TEST(nists_examples_decode) {
    // The figure of SP 432: 2001, day 258, 18:42 UTC, DUT1 -0.7.
    Frame frame;
    CHECK(decode("M10000010M000101000M001000101M100000010M011100000M000100000M", &frame));
    CHECK_EQ(frame.year, 1);
    CHECK_EQ(frame.day, 258);
    CHECK_EQ(frame.hour, 18);
    CHECK_EQ(frame.minute, 42);
    CHECK_EQ(frame.sign, 2);
    CHECK_EQ(frame.dut1, 7);
    CHECK_EQ(frame.leap + frame.leap_second + frame.dst, 0);
    // Table 10 of "Enhanced WWVB Broadcast Format": 4 July 2012, 17:30 UTC, DUT1 +0.4.
    CHECK(decode("M01100000M000100111M000101000M011000101M010000001M001001011M", &frame));
    CHECK_EQ(frame.year, 12);
    CHECK_EQ(frame.day, 186);
    CHECK_EQ(frame.hour, 17);
    CHECK_EQ(frame.minute, 30);
    CHECK_EQ(frame.sign, 5);
    CHECK_EQ(frame.dut1, 4);
    CHECK_EQ(frame.leap, 1);
    CHECK_EQ(frame.leap_second, 0);
    CHECK_EQ(frame.dst, 3);
}

TEST(the_app_sends_nists_example_with_a_dut1_of_0) {
    // NIST counts that minute as the 6,578,970th since 2000, which began 10,957 days after 1970.
    char symbols[61];
    receive(10957 * 1440 + 6578970, symbols);
    CHECK(strcmp(symbols, "M01100000M000100111M000101000M011000101M000000001M001001011M") == 0);
}

TEST(the_next_edge_is_the_next_change_of_the_carrier) {
    // The first ten seconds of a minute 42: markers, ones and zeros.
    uint64_t start = (uint64_t)(20812 * 1440 + 42) * 60000;
    uint64_t change = start + 10000;
    for(uint64_t at = change - 1; at >= start; at--) {
        if(wwvb_carrier(at) != wwvb_carrier(at + 1)) change = at + 1;
        CHECK_EQ(wwvb_next_edge(at), change - at);
    }
}

// The days on which US clocks change in some of the years.
static const struct {
    uint32_t year, month, date, dst;
} changes[] = {
    {2026, 3, 8, 2}, {2026, 11, 1, 1}, {2027, 3, 14, 2}, {2027, 11, 7, 1},
    {2028, 3, 12, 2}, {2028, 11, 5, 1}, {2099, 3, 8, 2}, {2099, 11, 1, 1},
};

// is says whether a date is the wanted one.
static bool is(uint32_t year, uint32_t month, uint32_t date, uint32_t want_year, uint32_t want_month, uint32_t want_date) {
    return year == want_year && month == want_month && date == want_date;
}

TEST(every_day_of_2026_to_2099_decodes) {
    static const uint32_t lengths[13] = {0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31};
    uint32_t day = 20454; // 1 January 2026, a Thursday
    uint32_t weekday = 4;
    bool summer = false;
    size_t changed = 0;
    for(uint32_t year = 2026; year < 2100; year++) {
        uint32_t day_of_year = 0, leap = year % 4 == 0;
        for(uint32_t month = 1; month <= 12; month++) {
            uint32_t sundays = 0;
            for(uint32_t date = 1; date <= lengths[month] + (month == 2 ? leap : 0); date++) {
                day_of_year++;
                if(weekday == 0) sundays++;
                uint32_t dst = summer ? 3 : 0;
                if(weekday == 0 && month == 3 && sundays == 2) {
                    dst = 2;
                    summer = true;
                } else if(weekday == 0 && month == 11 && sundays == 1) {
                    dst = 1;
                    summer = false;
                }
                for(size_t i = 0; i < sizeof changes / sizeof changes[0]; i++) {
                    if(is(year, month, date, changes[i].year, changes[i].month, changes[i].date) && dst == changes[i].dst) changed++;
                }
                // Every minute of the days on which something turns over, and one of any other.
                bool whole = is(year, month, date, 2026, 3, 8) || is(year, month, date, 2026, 11, 1) ||
                             is(year, month, date, 2028, 2, 29) || is(year, month, date, 2028, 12, 31) ||
                             is(year, month, date, 2029, 1, 1);
                for(uint32_t i = 0; i < (whole ? 1440 : 1); i++) {
                    uint32_t minute = whole ? i : day * 7919 % 1440;
                    char symbols[61];
                    receive(day * 1440 + minute, symbols);
                    test_row(symbols);
                    Frame frame;
                    if(!CHECK(decode(symbols, &frame))) return;
                    CHECK_EQ(frame.minute, minute % 60);
                    CHECK_EQ(frame.hour, minute / 60);
                    CHECK_EQ(frame.day, day_of_year);
                    CHECK_EQ(frame.year, year % 100);
                    CHECK_EQ(frame.sign, 5);
                    CHECK_EQ(frame.dut1, 0);
                    CHECK_EQ(frame.leap, leap);
                    CHECK_EQ(frame.leap_second, 0);
                    CHECK_EQ(frame.dst, dst);
                }
                day++;
                weekday = (weekday + 1) % 7;
            }
        }
    }
    test_row(NULL);
    CHECK_EQ(changed, sizeof changes / sizeof changes[0]);
    CHECK_EQ(day, 47482); // 1 January 2100
}
