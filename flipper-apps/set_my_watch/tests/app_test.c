// The app on a fake Flipper, from its start until the owner leaves it.

#include <string.h>

#include "check.h"
#include "decoder.h"
#include "screens.h"
#include "world.h"

#define COUNT(steps) (sizeof(steps) / sizeof((steps)[0]))
// As the manager sends it: the Flipper's clock is 4 ms ahead of the Mac's.
#define ARGUMENT "wwvb1,20700004"

TEST(the_time_received_goes_out_until_the_timeout) {
    static const Step steps[] = {
        {5000, InputKeyLeft, GUIDE("14:05:13", "<  5 min >    OK=send")},
        {5200, InputKeyLeft, NULL},
        {5400, InputKeyLeft, NULL},
        {5500, InputKeyLeft, GUIDE("14:05:13", "<  2 min >    OK=send")},
        {5600, InputKeyRight, GUIDE("14:05:13", "<  1 min >    OK=send")},
        {10000, InputKeyOk, GUIDE("14:05:18", "<  2 min >    OK=send")},
        {10001, InputKeyUp, GUIDE("14:05:18", "ON AIR  2:00 Back=off")},
        {129993, InputKeyDown, GUIDE("14:07:17", "ON AIR  0:01 Back=off")},
        {130500, InputKeyBack, "Done: sent 2 min.\nBack leaves."},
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
        {7560, InputKeyBack, GUIDE("14:05:15", "ON AIR  4:58 Back=off")},
        {7560, InputKeyOk, "Stopped.\nNothing is sent now.\nBack leaves."},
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
        {1, InputKeyOk, "Start it from the\nmanager on your Mac.\nBack leaves."},
        {2, InputKeyBack, "Start it from the\nmanager on your Mac.\nBack leaves."},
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
        {1, InputKeyOk, "The Flipper's clock\nstands still. Restart\nthe Flipper.\nBack leaves."},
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
        {5001, InputKeyBack, "The coil is busy.\nRestart the Flipper,\nthen start again from\nthe Mac.\nBack leaves."},
    };
    world_reset();
    world.coil_taken = true;
    world_run(ARGUMENT, steps, COUNT(steps));
    CHECK_EQ(world.starts, 0);
    CHECK_EQ(world.stops, 0);
}
