// The screen that shows how to receive on the watch, spelled out for the tests.

#pragma once

#define GUIDE(time, last)       \
    "GW-9400J Mac=" time "\n"   \
    " /--\\   /--\\  L1=weak\n" \
    "|R/C | |RC  | L3=best\n"   \
    "|    | |Hold| wait...\n"   \
    "1\\--/   \\--/2 GET=set\n" \
    "1:tap 2:hold ERR=fail\n" last
