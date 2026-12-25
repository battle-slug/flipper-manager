// The app on a fake Flipper, from its start until the owner leaves it.

#include <string.h>

#include "check.h"
#include "decoder.h"
#include "world.h"

#define COUNT(steps) (sizeof(steps) / sizeof((steps)[0]))
// As the manager sends it: the Flipper's clock is 4 ms ahead of the Mac's.
#define ARGUMENT "wwvb1,20700004"
#define KEYS     "\nLeft and Right change that.\nOK sends, Back leaves."
#define SENDING  "\nStart a receive on the watch.\nBack stops it now."

TEST(the_time_received_goes_out_until_the_timeout) {
    static const Step steps[] = {
        {5000, InputKeyLeft, "Time received: 14:05:13\nSend it for 5 minutes." KEYS},
        {5200, InputKeyLeft, NULL},
        {5400, InputKeyLeft, NULL},
        {5500, InputKeyLeft, "Time received: 14:05:13\nSend it for 2 minutes." KEYS},
        {5600, InputKeyRight, "Time received: 14:05:13\nSend it for 1 minute." KEYS},
        {10000, InputKeyOk, "Time received: 14:05:18\nSend it for 2 minutes." KEYS},
        {10001, InputKeyUp, "Sending: 14:05:18\nStops in 2:00." SENDING},
        {129993, InputKeyDown, "Sending: 14:07:17\nStops in 0:01." SENDING},
        {130500, InputKeyBack, "Done: sent for 2 minutes.\nBack leaves."},
    };
    world_reset();
    fake.now = UINT32_MAX - 60000; // the tick wraps while the app sends
    world_run(ARGUMENT, steps, COUNT(steps));
    CHECK(strcmp(world.first_screen, "Reading the clock") == 0);
    CHECK_EQ(world.starts, 1);
    CHECK_EQ(world.stops, 1);
    CHECK_EQ(world.stopped_at, 129994);
    for(uint32_t at = 0; at < 10000; at++) CHECK(!world_carrier(at));
    // The Mac's clock changed to 14:05:09 after 994 ms, so the frame of the
    // next minute, 08:21 UTC, begins 51 s later.
    char symbols[61] = {0};
    for(uint32_t second = 0; second < 60; second++) {
        uint32_t start = 51994 + second * 1000, off = 0, on = 0;
        while(off < 1000 && !world_carrier(start + off)) off++;
        while(off + on < 1000 && world_carrier(start + off + on)) on++;
        symbols[second] = off + on != 1000 ? '?' : off == 200 ? '0' : off == 500 ? '1' : off == 800 ? 'M' : '?';
    }
    test_row(symbols);
    Frame frame;
    CHECK(decode(symbols, &frame));
    CHECK_EQ(frame.minute, 21);
    CHECK_EQ(frame.hour, 8);
    CHECK_EQ(frame.day, 359);
    CHECK_EQ(frame.year, 26);
    test_row(NULL);
}

TEST(back_stops_the_carrier_at_once) {
    static const Step steps[] = {
        {5000, InputKeyOk, NULL},
        {7560, InputKeyBack, "Sending: 14:05:15\nStops in 4:58." SENDING},
        {7560, InputKeyOk, "Stopped. Nothing is sent now.\nBack leaves."},
        {9000, InputKeyBack, NULL},
    };
    world_reset();
    world_run(ARGUMENT, steps, COUNT(steps));
    CHECK(world_carrier(7559)); // so Back came with the carrier on
    CHECK(!world_carrier(7560));
    CHECK_EQ(world.stopped_at, 7560);
    CHECK_EQ(world.starts, 1);
    CHECK_EQ(world.stops, 1);
    CHECK_EQ(world.left_at, 9000);
}

TEST(only_the_manager_starts_a_session) {
    static const Step steps[] = {
        {1, InputKeyOk, "Start it from the manager\non your Mac.\nBack leaves."},
        {2, InputKeyBack, "Start it from the manager\non your Mac.\nBack leaves."},
    };
    static const char* const arguments[] = {NULL, "/ext/a.txt"};
    for(size_t i = 0; i < COUNT(arguments); i++) {
        world_reset();
        world_run(arguments[i], steps, COUNT(steps));
        CHECK_EQ(world.starts, 0);
        CHECK_EQ(world.left_at, 2);
    }
}

TEST(a_clock_that_stands_still_starts_nothing) {
    static const Step steps[] = {
        {1, InputKeyOk, "The Flipper's clock stands\nstill. Restart the Flipper.\nBack leaves."},
        {1, InputKeyBack, NULL},
    };
    world_reset();
    world.clock_stands = true;
    world_run(ARGUMENT, steps, COUNT(steps));
    CHECK_EQ(world.starts, 0);
    CHECK_EQ(world.left_at, 1500);
}

TEST(a_busy_coil_is_left_alone) {
    static const Step steps[] = {
        {5000, InputKeyOk, NULL},
        {5001, InputKeyBack, "The coil is busy.\nRestart the Flipper, then\nstart again from the Mac.\nBack leaves."},
    };
    world_reset();
    world.coil_taken = true;
    world_run(ARGUMENT, steps, COUNT(steps));
    CHECK_EQ(world.starts, 0);
    CHECK_EQ(world.stops, 0);
}
