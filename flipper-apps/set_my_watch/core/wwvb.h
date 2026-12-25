// The US time signal WWVB, as NIST SP 432 (2002) describes it. Every second
// starts with the carrier off, for 0.2 s to send a 0, 0.5 s for a 1 and 0.8 s
// for a marker. The 60 of a minute make a frame, which holds that minute's time
// and date in UTC. Times here are ms of UTC since 1970, until 2099.

#pragma once

#include <stdbool.h>
#include <stdint.h>

// wwvb_carrier says whether the carrier is on.
bool wwvb_carrier(uint64_t utc);

// wwvb_next_edge is the time until the carrier next changes, 1 to 800 ms. It
// always changes at the start of a second.
uint32_t wwvb_next_edge(uint64_t utc);
