---
title: "feat: Set My Watch, the simple version"
type: feat
status: completed
date: 2026-12-25
origin: docs/brainstorms/2026-12-18-wwvb-watch-sync-requirements.md
supersedes: docs/plans/2026-12-18-001-feat-set-my-watch-wwvb-plan.md
---

# feat: Set My Watch, the Simple Version

The owner cut the scope on 2026-12-25. All that is needed: connect the Flipper, give the command to receive the time from the source, confirm the new time on the Flipper, and broadcast it until a timeout that can be changed (5 minutes by default).

This plan replaces the one of 2026-12-18. That one stays only as a reference for its facts: NIST's time code, the coil's timer and the watch.

## What the owner does

1. **Connect.** The Flipper is on USB and the manager runs, as today.
2. **Give the command.** "Set my watch" on the manager's page sends the Mac's time to the Flipper and opens the app there.
3. **Confirm.** The Flipper shows the time it received, running, and how long it will send. Left and Right change that from 1 to 20 minutes; it starts at 5. OK starts sending. The page's remote can press these keys too.
4. **Broadcast.** The Flipper sends the US time signal (WWVB) and shows the time and what is left. The owner starts a receive on the watch, which lies next to the Flipper. Back stops at once.
5. **Timeout.** Sending stops by itself, and the screen says so.

Left out: Bluetooth, because the manager speaks USB only; measuring the clock's drift; the night rule; the tin, the loop and the other fallbacks; any storage of settings.

## How it works

- **The time.** The manager sets the Flipper's clock to the Mac's local time, then asks for it again and again until the second changes. That shows how far the Flipper's clock is from UTC, to a few ms. If no change is seen within 3 s, an answer takes longer than 200 ms, or the clock jumps by more than a second, it says so and starts nothing.
- **The start argument** is `wwvb1,D`. D is the Flipper's clock minus UTC in ms, a signed decimal number of at most 14 hours and 1 second. For example `wwvb1,20700004` is a made-up zone at +05:45, 4 ms ahead. With any other argument, or none, the app says to start it from the manager.
- **The app** waits for the Flipper's clock to change its second, notes the tick, and counts ticks from there. The Flipper's crystal is good to 50 ppm, which is 15 ms in 5 minutes and 60 ms in 20. The watch needs no better.
- **The time code** is the WWVB frame of NIST SP 432: 60 seconds, each starting with the carrier off for 0.2 s (0), 0.5 s (1) or 0.8 s (marker). It holds the UTC minute, hour, day of the year and year, the leap year, DUT1 as +0.0, no leap second, and the two DST bits by the US rule. The frame describes the minute it is sent in.
- **The carrier** comes from the coil's own timer, TIM1: 1,067 counts of the 64 MHz clock, which is 59,981 Hz. Compare 533 is on and 0 is off. It is on only between OK and the end. Every way out turns it off: the timeout, Back, and an error.
- **One thread** does it all: it waits for a key until the next edge is due.

## Steps

- [x] **Room for a second app.** The gate checks each app in `flipper-apps/`, and the SD reader moved there (units G1 and G2 of the old plan).
- [x] **A. The app**, `flipper-apps/set_my_watch/`: the time code and the session in `core/`, one file of SDK calls in `flipper/`, and tests that run on the Mac against small fakes, with all of `core/` and `flipper/` covered. The test's decoder reads frames on its own terms and never calls the encoder.
- [x] **B. The manager and the page:** the clock step, the start, and the button.
- [x] **C. On the Flipper, with the owner's OK:** install the app, press the button, compare the time shown with the Mac's, send, and see the watch set itself.

## Done when

- [x] The button leads to the received time on the Flipper within about 5 s, equal to the Mac's to the second.
- [x] OK starts sending. It stops after the chosen time, and at once on Back.
- [x] A frame made for any minute of 2026-2099 that the tests try decodes to that minute, with the right leap-year and DST bits. NIST's own example decodes too.
- [x] The watch sets itself.

## The first try, on 2026-12-25

- The app opened 1.5 s after the button, with the Mac's time. Each new second reached the live screen 12 ms after it began on the Mac.
- With 10 minutes chosen, the watch showed its strongest signal, reported a good receive, and has matched the Mac to the second since. Sending stopped by itself.
- The app also starts from the list on the page, where it got no time at first. Now the list does the same as the button.

Not tried on the Flipper: Back during a send, which only the tests cover. Nobody has measured the carrier itself.
