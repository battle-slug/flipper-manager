---
date: 2026-12-18
topic: wwvb-watch-sync
---

# WWVB Watch Sync V1: Set the G-Shock from the Mac's Time

## Problem Frame

The owner has a radio-only Casio G-Shock. It sets itself from WWVB, the US time signal broadcast from Colorado, whenever it can hear the signal. Whether it hears it where it is kept is unknown. The owner wants to set it on demand: the Mac supplies the exact time over USB, and the Flipper Zero sends it as a WWVB signal, so the watch sets itself the normal way. V1 proves the Flipper can do this and makes it a one-click routine from the manager page.

Source: `docs/ideation/2026-12-18-wwvb-watch-sync-ideation.md` (ideas 1-4, with idea 5 as a prerequisite).

## Requirements

**Starting a sync from the Mac**
- R1. The manager page has a "Set my watch" action. If another app is open on the Flipper, the action follows the existing confirm-before-closing flow.
- R2. The action sets the Flipper's clock to the Mac's local time, landing on the second. It then checks how far the Flipper's clock is from the Mac's. If it cannot confirm a close match, it says so and does not start the watch app. Planning sets the bound; the initial target is 0.02 s.
- R3. The action then starts the watch app and gives it the difference between the Flipper's clock and UTC. The Mac's time zone is used only at that moment and is never written to the repository.
- R4. If the watch app is not installed, or is built for other firmware, the page says so and says how to install it.
- R5. During a session, the page shows what the manager did (clock set, measured match), a countdown to the next minute and the Flipper's live screen.

**Never a wrong time**
- R6. The app transmits only with a time the manager handed over at that start. Opened from the Flipper's menu, it says that a sync starts on the Mac, and it does not transmit.
- R7. The app never treats the Flipper's own clock as UTC. That clock holds local time and has no time zone.
- R8. If the Flipper's clock jumps during a session (for example, another tool resets it), the app stops transmitting and says why. After the Flipper restarts, a new sync from the Mac is needed.
- R9. The app transmits only during a session the owner started, at the weakest signal that reliably sets the watch, so that it does not set other radio clocks nearby.

**Transmitting**
- R10. The app sends the WWVB time code minute after minute. It starts at once, even in the middle of a minute, so the watch can begin receiving at any moment.
- R11. The code carries UTC, with the US daylight-saving bits and the leap-year bit correct for the date. The watch's home city converts this to local time, so the app needs no time zone.
- R12. Throughout a session, the transmitted seconds stay locked to the time the manager gave, with no drift.
- R13. A session lasts up to about 20 minutes, the longest a reception can take. The owner can end it earlier with Back on the Flipper or from the page. Unplugging USB does not end it.

**Guiding the owner**
- R14. While transmitting, the Flipper shows the time to the next minute, the minute being sent, and when to start the watch's receive.
- R15. The Flipper ticks each second and sounds a distinct tone at the start of each minute. The owner can mute both.
- R16. A placement guide shows where to hold the watch against the Flipper, based on what the first device session found. It includes a checklist: a US home city, automatic DST on, and enough charge for solar models.

**Fallback emitter**
- R17. If the built-in coil cannot set the watch at any placement or setting, a small wire loop on the GPIO header becomes a supported option. It is chosen in the app and connected with the owner's approval.

**First device session (go/no-go)**
- R18. Before the rest is built, a first slice (the time code and a plain transmission) is tried on the watch in one owner-approved session. It answers three questions: does the built-in coil set the watch, at which placement and distance, and does it overload the watch up close. The session stops at the first success. Only on failure does it try cleaner or stronger signal options, and then the wire loop.
- R19. The session proves that the Flipper set the watch:
  - The owner sets the watch a few minutes wrong by hand.
  - The owner first tries a normal receive without the Flipper. In daytime this should fail.
  - The owner then receives next to the Flipper.
  - If the receive without the Flipper succeeds, the real station reaches the watch there, and that is recorded. The proof then uses a brief, owner-approved broadcast a few minutes off, with other radio clocks out of the room, followed by a correct sync.
- R20. Findings are recorded as facts: the placements, distances and settings that worked, with their margins. They use UTC only and contain no times read off the watch.

**Repository**
- R21. Both apps keep today's strictness (test-first, full coverage, mutation tests), each with its own fakes, tests and time budget. The commit checks cover every app.
- R22. The pinned Flipper SDK can be fetched again and is checked against a stored checksum. Today its only copy is in a temporary folder.

## Success Criteria
- With the Flipper on USB and the watch in the recorded placement, one click on "Set my watch" and a manual receive set the watch, as its receive-check screen shows.
- Side by side afterwards, the watch's seconds change together with the Mac's clock: within about 0.1 s, with no visible lag.
- The test in R19 shows that the Flipper, not the real station, set the watch.
- Tests on the Mac prove the time code against NIST's published example and against every DST change, leap day and year end through 2099. They use a decoder written separately from the encoder.
- Opened without the Mac, the app never transmits.
- After a sync, the Flipper's own clock shows the correct local time.
- The commit checks pass for both apps at today's strictness.

## Scope Boundaries
- Not in V1:
  - Bluetooth.
  - A rough mode on the Flipper alone.
  - A hands-off nightly mode. It is deferred until we know whether the watch hears WWVB at home and how far the Flipper's signal reaches.
  - Other countries' stations.
  - A millisecond measuring rig.
  - Permanently trimming the Flipper's clock.
  - Installing the app from the page. It is installed with ufbt, as today.
  - A new data channel from the app to the Mac. The page mirrors the Flipper's screen instead.
- Built only if the first device session shows a need: a cleaner or exactly 60 kHz signal, hardware-timed second edges, and the wire loop.
- One watch (radio-only, with a US home city), one Flipper, one Mac.

## Key Decisions
- **Mac only:** Exact time comes from the Mac. The Flipper's clock has no zone, so on its own it cannot know UTC.
- **"Exact" means flipping with the Mac, within about 0.1 s:** A precise clock set from the Mac reaches this. Millisecond machinery is not needed.
- **Set the Flipper's clock on the second, in local time:** The Flipper's own clock becomes right as a side effect. Every sync sets and checks it again, so another tool resetting it does no harm.
- **Refuse rather than guess:** With no fresh time, the app does not transmit. A watch set hours wrong is the worst outcome.
- **Device first:** Whether the built-in coil can set the watch is the largest unknown, so it is tried before anything else is built.
- **Wire loop as a fallback:** The owner accepted it, to keep V1 viable if the coil cannot couple to the watch.
- **One folder per app:** Each app keeps its own fakes, tests and time budget. The gate checks every app folder, and that change is made test-first.

## Dependencies / Assumptions
- The firmware stays pinned at 1.5.1 (API 88.2).
- Assumed from the SDK's own documentation, and to be confirmed on the device: setting the clock restarts its count of fractions of a second, so a set made on the second leaves the clock aligned.
- The watch's home city is a US city, so it listens for WWVB. The checklist in R16 confirms this.
- Every new kind of device step (installing the app, setting the Flipper's clock, transmitting, connecting a wire loop) needs the owner's explicit OK, with a fresh backup first.
- The bar is relative to the Mac's clock, so the Mac's own small error from true time does not count against it.

## Outstanding Questions

### Resolve Before Planning
None.

### Deferred to Planning
- [Affects R2][Technical] How does the manager measure the Flipper's clock after the set, and what bound does USB allow?
- [Affects R12][Technical] How does the app keep its second edges locked for 20 minutes? Measure scheduled waits on the device first, and use hardware timing only if needed.
- [Affects R3, R6][Technical] How does the time difference reach the app at start, and what does the app do with a missing or malformed one?
- [Affects R11][Needs research] What exactly do WWVB's DST and leap bits mean, and when do they change? Take this from NIST's public description (clean-room).
- [Affects R18][Needs research] If the plain signal fails, which signal options are tried, in what order, and how is it safe to switch between them?
- [Affects R16][Needs research] What are the receive steps and reception time for the owner's watch model? Take them from Casio's public manual.
- [Affects R21][Technical] How do we move the SD reader into the per-app layout and change the gate, test-first?

## Next Steps
→ `/ce:plan` for structured implementation planning
