---
title: "feat: Set My Watch: the Flipper sends WWVB so a radio-only G-Shock sets itself from the Mac's time"
type: feat
status: superseded
date: 2026-12-18
deepened: 2026-12-18
origin: docs/brainstorms/2026-12-18-wwvb-watch-sync-requirements.md
---

# feat: Set My Watch

> Superseded on 2026-12-25 by [the simple version](2026-12-25-001-feat-set-my-watch-simple-plan.md). The owner needs much less. This plan stays as a reference for its facts.

## Enhancement Summary

**Deepened on:** 2026-12-18

**Sections enhanced:** all 15 sections from Overview to Sources, and all 23 units, with 59 Research Insights blocks. Corrections are made in place, and each replaced point keeps a "(Deepened: ...)" note that says what it replaces.

**Research agents used:** 24 review lenses: SDK API, firmware RPC, STM32 RTC and timers, embedded, RF engineering, radio facts, performance, architecture, patterns, simplicity, security, privacy and integrity, agent-native, test-first, Go tooling, page tooling, page races, TypeScript, go/no-go, owner experience, document review, repository check, git history and past learnings. 14 verifiers then tried to refute each finding against the firmware, the datasheets and the repository. Of 305 findings, 181 were confirmed, 60 corrected, 10 were duplicates and none was refuted. The 54 left unverified, suggestions and questions, were weighed by hand. 8 section writers applied the results. Four consistency rounds over the merged plan, the second through five topic lenses, the third by region and the fourth along end-to-end threads and fact citations, found 36, then 95, then 49, then 55 disagreements between sections, all fixed.

### Key Improvements

1. **The coil's reach is likely metres, and placement matters as much as distance.** A flat watch centred under the coil likely sits in a null (facts 70, 71). D1 now sweeps from far to near, starting at about 3 m, and compares two placement families. Other radio clocks stay 10 m away until the reach is known.
2. **Keying by compare value.** 533 on and 0 off, with the outputs left on, so the pin is driven low between pulses (fact 55). The start runs in one critical section that also releases PA2 (fact 54). The 60,037.5 Hz setting, the DEBUG build and the hand-over's carrier field are gone. One release build has a diagnostics page.
3. **One owner for the stop.** Callbacks only set a sticky request. The UI thread stops the carrier after joining the keying thread, and every acquisition has exactly one release (facts 51-53, 57, 58). The edge wait checks `furi_thread_flags_wait`'s error codes.
4. **The clock step's numbers.** "USB too slow" above about 12 ms round trip, four attempts in 13-18 s, and the set's own bracket to tell a kept phase. The jump window narrows to ±10 ms. Each anchor is six RTC reads stamped with the tick and SysTick, and the cycle counter is never used (fact 56).
5. **The session window.** One rule for the night and for leap seconds: a start is refused when the time from the start to the latest end touches them. The latest end adds the wait for OK (owner question 19). The app and the manager both check the firmware version (fact 59).
6. **A stricter proof.** The tin needs a closed seam and two tin controls (fact 72). The check screen counts only when its last success falls inside the attempt (fact 17). The 30 minutes count from the control's start, or in the tin from the second tin control's start.
7. **Sounds.** Some speaker tones put a harmonic exactly on 60 kHz (fact 65), and the stock sequences run the vibration motor (fact 66). A tone table is tested against both.
8. **A durable SDK.** The SDK zip, toolchain 39 and the three Python wheels are kept as archives pinned by SHA-256 in Application Support, and the deployed tree lives in Caches. The .fap's SHA-256 can't prove the move, because its debug link holds the CRC32 of a debug file that names the build folder (fact 60).
9. **One shared kit.** `flipper-apps/kit/`, reached through `$(abspath ...)`. G1 and G2 land as one commit, each app's `tests/` is flat, and the gate requires the kit's pass lines.
10. **Zones in tests.** The page's tests run in the fixed +14:00 zone, never in UTC. The manager reads the bytes of `/etc/localtime`, because Go silently falls back to UTC (fact 61). A Go test generates `contract.h`, constants only, and `tests/handover_examples.h`, whose example rows carry meaning.

### New Considerations Discovered

- The wire loop is likely 21-46 dB weaker than the coil (fact 75), so W8 waits for a coil rerun with both placement families.
- The odd harmonics come from the coil's tuning, not the duty. In a series-tuned model the 3rd is within about 3 dB of the fundamental (fact 74). Transmit rule 9 says they are unmeasured, and the docs make no claim of compliance.
- Nothing authenticates the start argument. New transmit rule 10: no transmission starts without the owner's go.
- The desktop auto-lock fires only while no app is open (fact 64), so the manager checks the lock again just before StartApp.
- At log level Debug, each RPC request can cost up to about 36 ms (fact 82), so the probe records the log level.
- ST's errata list the OK and Back lines as disturbing the 32.768 kHz crystal (fact 83). D2 checks it.
- H.R. 139, permanent DST, was blocked in the Senate on 15 December 2026 (fact 78). The 2027 dates stand.
- Whether `make fap` links libgcc statically is still open (fact 84). The object scan allows only `__aeabi_uldivmod` and the memory helpers.

### For the Owner: Conflicts and Changed Defaults

- **Owner question 19 (new): OK on the Flipper arms the carrier.** Default: yes. If no, the reverse rule applies: no script or agent ever sends a launch of Set My Watch.
- **Owner question 16: Bluetooth.** The app can tell when Bluetooth is on, so a hard refusal is possible. The default stays a checklist line.
- **Owner question 7: the wrong-time broadcast** stays the last resort, now one fixed skew of +3 minutes, with its own OK.
- **Owner question 8: the wire loop** is likely useless where the coil fails, so it waits for a coil rerun.
- **Decision 2: the kit.** One shared folder is chosen. The first version copied it into each app, and one reviewer suggested dropping G4.
- **Decision 2: `make fap` in the gate**, only if S0.2 shows that it takes under about 30 s.
- **The guide's placement.** WR16 now gives a distance and an orientation from D1, in place of "rests against the Flipper".
- **Judging.** The check screen now counts when its last success falls inside the attempt. The first version never counted it.
- **A possible trim.** What research changed, Deferred Questions Answered, Options Compared, Alternatives Considered and the Settled table repeat each other. Deepening keeps them all; they could be shortened later.

## Overview

The owner has a radio-only Casio G-Shock that sets itself from WWVB, the US time signal from Colorado. The owner wants to set it on demand: the Mac supplies the exact time over USB, and the Flipper Zero sends it as a WWVB signal, so the watch sets itself the normal way (see origin: `docs/brainstorms/2026-12-18-wwvb-watch-sync-requirements.md`, Problem Frame). V1 proves the Flipper can do this and makes it a one-click routine from the manager page.

The work has two parts, in this repository:

- **A second Flipper app, "Set My Watch", written from scratch in `flipper-apps/set_my_watch/`.** It turns the Flipper's 125 kHz coil into a weak 60 kHz WWVB beacon. It sends the time code minute after minute, from the moment it starts sending, with each second's edge locked to the Flipper's clock. It sends only with a fresh hand-over from the Mac, and only on firmware 1.5.1 (fact 59): opened from the Flipper's menu, it shows how to start a sync and sends nothing. If the owner agrees, the first carrier also waits for OK pressed on the Flipper itself (owner question 19).
- **A "Set my watch" action in the manager.** It sets the Flipper's clock to the Mac's local time on the second and measures how close it landed. Then it starts the app with the difference between that clock and UTC. Meanwhile the page shows what was done, the seconds to the next minute, the time left and the live screen.

The order is device first, as the owner decided (see origin: Key Decisions). Four small prerequisites, G1-G4, come before any new code. The gate learns one folder per app, the SD Card Reader moves into `flipper-apps/sd_card_reader/`, the SDK, its toolchain and ufbt get archives pinned by checksum (facts 45, 79), and both apps get one shared test kit in `flipper-apps/kit/`. Without them the new app's folder would skip every commit check. Then comes the smallest slice that can set the watch: the time code, a keyed coil and a tested way to start it with a correct hand-over. It is tried on the watch in the first device session, D1. Only after that are the rest of the app, the page and the final checklists built.

Research changed several things the brainstorm assumed. The details are under What Research Changed. The largest:

- The Flipper's timer can't make exactly 60 kHz. The nearest settings are 18.7 Hz below and 37.5 Hz above, and watch receivers filter to within about ±5-10 Hz. D1 sends the one below. (Deepened: the one above is worse on every count and is dropped, decision 20.)
- The coil has one level, because FCC rules keep the duty at 50%. That duty removes only the even harmonics; the odd ones are set by the coil's tuning and are unmeasured (fact 74).
- Nobody documents that setting the Flipper's clock restarts its fraction of a second.
- Good receivers can hear the real WWVB by day, so R19's proof starts with a control receive at the proof's spot. If the station reaches that spot, the proof moves to another spot, room or day, or into a closed steel tin whose seam is bare metal under copper tape with conductive glue (fact 72, decision 13).
- Midnight to 5 a.m. is when most radio clocks listen, so no sync runs then. NIST says some sync more often, for example every 6 hours, so by day only distance protects them. (Deepened: replaces "every radio clock's listening window".)
- The coil's reach is likely metres, not centimetres. A model puts the watch's first level at about 0.4-3 m, a watch held against the coil likely overloads, and a flat watch centred under it likely sits in a null (facts 70, 71). D1 sweeps from far to near.

What to expect:

- Unknowns:
  - Whether the coil can set the watch at all: D1 answers this first.
  - At what distance the watch first hears the coil, and how close it can come before it overloads. A model puts the first at about 0.4-3 m (fact 71). (Deepened: was the overload distance only.)
  - Whether the watch accepts the 59,981 Hz carrier, or needs the exact 60 kHz average. (Deepened: replaces "which of the two near-60 kHz carriers"; 60,037.5 Hz is dropped.)
- If the coil works, a sync takes one click, a press of OK on the Flipper if the owner agrees (owner question 19), a held button on the watch and typically 2-10 minutes until the watch shows GET.
- The Flipper keeps its edges within about 42 ms of the Mac's clock at the 20-minute cap (Budgets). At a typical lock, 2-10 minutes in, the drift adds only 2.4-12 ms of its 24 ms. The watch adds its own receiver delay of tens of ms, as it does with the real station; a model says it sees the Flipper's fully-off drop 0-23 ms sooner than the station's 17 dB drop. (Deepened: replaces "about 40 ms"; the Budgets rows add up to 42.)

## Problem Frame

### What the owner asked for

- **The request, in the owner's words:** "I have a Casio gshock watch that accepts signals of exact time in the US. I want flipper zero to have an app that takes the exact time via USB or bluetooth and transmts it so the watch understands it and sets the time like it's supposed to." The brainstorm narrowed it (see origin: Key Decisions):
  - **Mac only.** The exact time comes from the Mac over USB. The Flipper's own clock has no time zone, so on its own it can't know UTC. Bluetooth is not in V1.
  - **"Exact" means flipping with the Mac, within about 0.1 s.** A precise clock set from the Mac reaches it. Millisecond machinery is not needed.
  - **The Flipper's clock is set on the second, in local time.** Every sync sets and checks it again.
  - **Refuse rather than guess.** A watch set hours wrong is the worst outcome.
  - **Device first,** because whether the coil can set the watch is the largest unknown.
  - **A wire loop on the GPIO header is the fallback** if the coil can't reach the watch.
  - **One folder per app**, each with its own fakes, tests and time budget. The gate checks every app.
- **The watch:** a radio-only G-Shock with a US home city. Whether it hears WWVB where it is kept is unknown (see origin: Problem Frame).

### What stands in the way

- **The coil.**
  - It is tuned for 125 kHz, and its timer runs in whole counts of 64 MHz, so it can't produce exactly 60 kHz (fact 20).
  - Watch receivers filter to within about ±5-10 Hz (fact 6).
  - How far the coil's 60 kHz field reaches is unmeasured. A model puts the watch's first level at about 0.4-3 m, so a watch held against the coil likely overloads, and a flat watch centred under it likely sits in a null (facts 7, 9, 70, 71). (Deepened: replaces "is unknown" with the model's numbers.)
- **The Flipper's clock.**
  - It holds local time with no zone.
  - Over RPC it can be set and read only in whole seconds (fact 35).
  - Whether a set restarts its fraction of a second is unproven (fact 27).
  - It drifts against the processor's tick (fact 30).
  - Other programs can set it at any moment: the peer of any RPC session over USB, Bluetooth or the expansion port, the console's `date` command and the Clock settings app (fact 33).
- **The rules.**
  - Part 15 allows a weak unlicensed transmitter only if it causes no harmful interference, and a time signal that sets someone else's clock wrong is interference (fact 46).
  - The coil has a single level once the duty is fixed (fact 47). The 50% duty removes only the even harmonics; the odd ones, from about 180 kHz, are set by the coil's tuning and are unmeasured (fact 74).
- **The manager.**
  - It has no clock calls yet. The probe already times a key press to the next screen picture over RPC, but no plain request and reply, such as Ping or GetDateTime, has been timed (fact 38). (Deepened: replaces "nothing in it measures RPC timing".)
  - Three of its paths would start the app without its hand-over, or give no message (fact 39).
- **The repository.**
  - The gate checks only one app folder, and skips silently when that folder is missing (fact 43).
  - The only local copies of the pinned SDK, ufbt 0.2.6 and toolchain 39 sit in a temporary folder, and the toolchain is there only unpacked, with no archive (fact 45). fbtenv would download a new one without checking a hash (fact 79). (Deepened: "the only copy" becomes "the only local copies"; Flipper's server still serves the zip.) (Work, 2026-12-25: a restart emptied that folder on 2026-12-20. S0.1 downloaded both archives again.)

#### Research Insights

**Edge cases**
- Where the real station is heard, the Flipper's carrier, 18.7 Hz off, beats with it and ripples the envelope the watch slices. The Flipper must then be about 10-20 dB above the station after the watch's filter, 22-44 dB above it in the air, and open-air distances count only where a control receive fails (fact 73).
- Desktop auto-lock can fire during the clock step, while keys are paused: it fires only while no app is open, and only a key Press restarts its timer. A locked Flipper still accepts StartApp, so the manager asks DesktopIsLocked again right before StartApp (fact 64; firmware `applications/services/desktop/desktop.c:140-143,172-180`).
- Any local client whose Host and Origin match the manager's address may open `/ws`, and a launch with no app open goes straight to the start (this repository's `internal/web/server.go:101-113`, `internal/web/socket.go:38-41`, `internal/device/launch.go:62-74`). So a script on the Mac could start the carrier with nobody at the watch. Owner question 19 makes OK on the Flipper the real start, since RPC keys carry the SOFTWARE source (fact 81).
- At log level Debug with the log port at 9,600 baud, every RPC request waits 33-36 ms on its log line, so every clock attempt fails as "USB too slow". Troubleshooting names both settings, Log Level and baud rate, and the probe reads `system.log.level` (fact 82; firmware `furi/core/log.c:110-114`).
- ST's errata say toggling the OK and Back lines disturbs the 32.768 kHz crystal, with no size given. D2 presses OK 20 times in a minute and compares the tick-against-RTC rate with a quiet minute; a clock that stops gets its own text, "The Flipper's clock stopped." (fact 83; ES0394 Rev 18 §2.2.15 p. 12, §2.2.6 p. 10).
- The commit hook's `go run ./cmd/gate` compiles untracked .go files in cmd/gate and internal/gate, which `git diff` reports as clean, and a GOFLAGS saved with `go env -w` reaches it. G1 refuses when `git status --porcelain --untracked-files=all -- cmd/gate internal/gate go.mod go.sum` prints anything, and hook.sh sets a non-empty GOFLAGS (fact 80; this repository's `internal/gate/hook.sh:10-12`).

### Facts that shape the plan

Sources and how they are cited:

- **Firmware:** flipperzero-firmware tag `1.5.1`, cited by path from the firmware's root. It is read only to learn how an API behaves (decision 3). SDK paths are relative to the 1.5.1 f7 SDK (API 88.2). Its `targets/f7/api_symbols.csv` is identical to the firmware's.
- **Web sources:** read on 2026-12-17 and 2026-12-18.
- **What is not cited:** other Flipper apps and other WWVB emulators. None was read for this plan.
- **Behaviour that only the device or the watch can show:** "likely" until D1 or M1d measures it.
- **Models:** facts 7 and 70-75 rest on computed models of the receiver's filter, the coil, the tin and the loop. They stay "likely (model)" or "guess" until D1 measures them.
- **Tools:** Go 1.26.12, Vitest 5.1.2, Playwright and ufbt 0.2.6 are cited by file and line in their released sources, or by their own documentation.

| # | Fact | Evidence | Certainty |
|---|---|---|---|
| 1 | WWVB's time code works like this. Each second the carrier power drops by 17 dB at the start of the second. Full power returns after 0.2 s for a 0, 0.5 s for a 1 and 0.8 s for a marker. Markers come at seconds 0, 9, 19, 29, 39, 49 and 59. The drop's falling edge is the on-time point | NIST, "Enhanced WWVB Broadcast Format", revision 1.01 (2013); NIST SP 250-67 (2009). SP 432 still gives the pre-2006 10 dB | proven |
| 2 | The frame's fields: minutes at seconds 1-3 and 5-8; hours at 12-13 and 15-18; day of year at 22-23, 25-28 and 30-33; DUT1 sign at 36-38 (101 is +, 010 is -); DUT1 size at 40-43; year at 45-48 and 50-53; leap year at 55; leap-second warning at 56; DST at 57-58. Seconds 4, 10, 11, 14, 20, 21, 24, 34, 35, 44 and 54 are always 0. A frame gives the UTC minute that began at its own second-0 marker | the same | proven |
| 3 | The DST bits read 00 for standard time, 10 on the day DST begins, 11 while it is in effect and 01 on the day it ends. Bit 57 changes at 00:00 UTC on the change day, and bit 58 changes 24 hours later. From the UTC date: bit 57 is 1 from the second Sunday of March up to, but not including, the first Sunday of November. Bit 58 uses both dates plus one day. The change dates in 2026 are 8 March and 1 November; in 2027, 14 March and 7 November; in 2028, 12 March and 5 November; in 2099, 8 March and 1 November. In every US zone that keeps DST, the 24 hours around each change contain the local 2 a.m. switch. NIST recommends that receivers use the bits, and warns that some manufacturers misread them | NIST SP 432 (2009); Enhanced format p. 8; 15 U.S.C. 260a; NIST SP 960-14 (2009) p. 27; dates computed with the tz database | proven |
| 4 | NIST publishes two worked frames. The SP 432 figure is 2001, day 258, 18:42 UTC, with DUT1 -0.7 and flags 00. Its DST bits don't follow the 2001 rule, so tests pass its flags explicitly. Enhanced Table 10 is 4 July 2012, 17:30 UTC, with DUT1 +0.4, the leap-year bit 1 and DST 11 | NIST SP 432 figure; Enhanced format Table 10 | proven |
| 5 | As of December 2026: no leap second comes at the end of December 2026. DUT1 has been -0.1 s since 29 October 2026, so the real WWVB likely sends DUT1 -0.1. UT1-UTC was -0.108 s on 18 December 2026, and Bulletin A's table predicts about -0.305 s on 30 June 2027, so a June 2027 leap second is unlikely. DUT1 likely becomes -0.2 from about February 2027 (Bulletin D 148). A positive leap second could come around 2028-2030 if the current rate holds. Bulletin C 73 (early January 2027) and D 148 are read again before release. V1 always sends DUT1 +0.0 and a leap-second warning of 0 | IERS Bulletin C 72 (2026-07-06); IERS Bulletin D 147 (2026-10-12); IERS Bulletin A Vol. XXXIX No. 051 (2026-12-17), datacenter.iers.org | proven; the outlook is IERS's prediction |
| 6 | AM time-code receivers use a quartz filter about 10 Hz wide. NIST says low-cost receivers filter to "±10 Hz or less", and datasheets test at ±5 Hz | NIST SP 960-14 (2009); CME6005, MAS6180D and T4225B datasheets | proven |
| 7 | A carrier 18.7 Hz or 37.5 Hz off is outside that passband. It is weakened, not blocked. A single-filter model gives 12-24 dB of loss and ringing at the beat frequency when the carrier comes back. A WWVB AM receiver can't use a filter much narrower than 5 Hz, so 12-24 dB (up to about 28 dB with two resonators) is the likely worst case. The offset doesn't move the drop that the watch times, the on-time point; only the rise comes early, so low pulses get 18-37 ms shorter (Deepened: was 20-40 ms). Fully-off keying likely makes low pulses about 10-20 ms longer on such chips, which offsets part of that; both stay far inside the 100 ms decode windows. The watch's real filter is unknown | computed from the model; T4225B p. 7; MAS6181C datasheet DA6181C.003 (4 March 2025), its MSF and DCF77 pulse figures | guess |
| 8 | Receivers delay their output edge 20-100 ms behind the carrier's edge. NIST recommends comparing at least two consecutive frames and trying for at least five minutes. NIST also says good receivers should sync in daytime as well as at night | datasheets; NIST SP 960-14 pp. 13, 17 | proven |
| 9 | Receiver chips overload at about 20-80 mV at their input, and detect 0.4-1.5 µV. A coil a few centimetres from the watch likely overloads it | CME6005 p. 7; MAS6180D p. 3; T4225B p. 6 | proven for the chips, likely for the watch |
| 10 | No public source names the receiver chip in any Casio watch. A watch that also receives the European and Japanese stations must decode AM. The owner's watch is assumed to decode WWVB's AM code, not only its newer phase code | Casio product pages; Everset ES100 datasheet (phase only) | guess |
| 11 | A manual receive works like this. Hold a button about 2 s until RCVD or RC flashes. A level from L1 to L3 shows after about 10 s. The result is GET with the date, or ERR. Hands-only models point the second hand at Y or N. The button and the mode differ by module | Casio operation guides for modules 3159, 3195, 3405, 3495, 3537 and 5121 | proven |
| 12 | Receives take 2-7 minutes, up to 14, on modules 3159, 3179, 3193, 3195, 3405, 3537 and 3547; 3-8, up to 16, on 3260, 3495 and 5444; 2-10, up to 20, on 3410, 3553, 5463 and 5678; and 1-7, up to 13, on 3061 | the same guides | proven |
| 13 | The watch receives by itself between midnight and 5 a.m. by its own clock, up to six times a night | the same | proven |
| 14 | These block a receive: low charge; charge recovery, about 15 minutes, after receives, alarms, the hourly signal or the light are used close together; Level 2 power saving (light or a button press ends it); the wrong mode; a running countdown timer; a sensor reading, or a sensor state such as those in fact 77; and a home city that isn't a reception city. The charge level that blocks differs by module: Level 2 on the hands-only 5121 and 5423, Level 3 on the digital 3495 (Deepened: replaces "low charge (Level 3)"). An alarm cancels a receive. The charge indicators differ by module | the same; module 3537 and 5678 HTML guides; the 3495 troubleshooting page; the 5121 and 5423 guides | proven |
| 15 | Los Angeles, Denver, Chicago and New York are reception cities on every module checked; other cities vary. On older modules a dead battery resets the home city to Tokyo | the same | proven |
| 16 | With DST on AUTO, the watch takes summer time from the signal; Casio says to set OFF where DST isn't observed. On ON or OFF the watch likely ignores the bits, so a wrong bit can go unseen | the same | proven; ignoring the bits is likely |
| 17 | Changing the time by hand clears RCVD and doesn't block reception. RCVD plus GET with today's date shows a reception of time and date. The check screen shows the date and time of the last successful receive, so it still shows an earlier success after a later failure. A time inside this attempt, with today's date, can't be an earlier success, so then it counts | 3159 "Signal Reception Troubleshooting"; the 3495 check-screen page | proven |
| 18 | Casio promises a received time "off by less than one second" (older guides: up to one second). NIST asks products for ±0.5 s and calls ±0.2 s desirable | 3495 and 3553 guides; NIST SP 960-14 §3 | proven |
| 19 | The side to face a window differs by module: 12 o'clock in the 2406, 2583 and 2587 guide, 6 o'clock in 5423 (E-20), which doesn't name its antenna side (Deepened: replaces "the antenna sits on the watch's 12 o'clock side"). No guide gives the antenna's axis; both window rules point to a bar along the 3-9 axis. The watch must not move during a receive. Appliances, office machines and phones disturb it, and strong static can set a wrong time | Casio guides; operation guides 2406/2583/2587 and 5423 (E-20) | proven; the axis is likely |
| 20 | `furi_hal_rfid_tim_read_start(freq, duty)` drives TIM1's CH1N on PB13, the coil driver. It runs at 64 MHz/N for whole N, with ARR = (64 MHz/freq) - 1 truncated and CCR = ARR × duty truncated. Asking for 60,000 gives N = 1,066 (60,037.52 Hz, +625 ppm). N = 1,067 gives 59,981.26 Hz (-312 ppm). No fixed N gives 60 kHz. The firmware itself drives this coil at 62.5 kHz for some readers. Every carrier, the exact 60 kHz average included, is exact only to the 32 MHz crystal: ±50 ppm, about ±3 Hz | firmware `targets/f7/furi_hal/furi_hal_rfid.c:182-202`; SDK `targets/f7/api_symbols.csv:1621`; firmware `lib/lfrfid/lfrfid_worker_modes.c:111`; DS11929 Rev 18 Table 54 p. 118; firmware `targets/f7/furi_hal/furi_hal_clock.c:35` (one fixed trim) | proven |
| 21 | `furi_hal_rfid_set_read_period` and `set_read_pulse` write ARR and CCR as raw counts, and take effect at once, since preload is off. Writing an ARR below the running count likely leaves a gap of about 1 ms | firmware `furi_hal_rfid.c:422-429`; SDK `api_symbols.csv:1613-1614` | proven; the gap is likely |
| 22 | `tim_read_pause` and `tim_read_continue` only clear and set MOE, so the counter and the carrier's phase run on. While MOE is 0 the timer releases the pin to the GPIO, which holds it Hi-Z (OSSI is 0), so the pin floats. The firmware's own T5577 writer gates its field this way, but only for gaps of 144-240 µs, while WWVB's lows last 200-800 ms. Ringing isn't the risk: about 125 kHz, for tens of µs. The unknown is the coil driver's input left floating for up to 0.8 s each second. A compare value of 0 holds the pin low instead (fact 55) (Deepened: the float is proven; "gates its field exactly this way" was too strong) | firmware `furi_hal_rfid.c:204-214`; `lib/lfrfid/tools/t5577.c:5-7,28-32`; RM0434 Rev 16 pp. 733, 784 (Table 177), 791-792 | proven at the pin; the driver's behaviour is unknown |
| 23 | Nothing owns TIM1 except its bus bit. The Flipper crashes (furi_check) on a second start without a stop, a second stop, `furi_hal_pwm_start` on PA7, or field detection during a session. `furi_hal_pwm_set_params` on PA7 silently rewrites TIM1 under a running carrier | firmware `targets/f7/furi_hal/furi_hal_bus.c:200,266`; `furi_hal_pwm.c:22-45,99-110` | proven |
| 24 | PA7, GPIO header pin 2, set to alternate function 1, carries TIM1's CH1N. Switched after the start, it likely carries the same keyed carrier as the coil | firmware `furi_hal_pwm.c:22-45`; SDK `api_symbols.csv:3908`; SDK `furi_hal_gpio.h:87` | likely |
| 25 | N = 1,067 needs a request at or below 59,981.2558 Hz, so asking for the rounded 59,981.3 Hz gives N = 1,066 (60,037.5 Hz) without a warning. Every FAP is also built with `-fsingle-precision-constant`, `-Wdouble-promotion` and `-Werror`, so a frequency in the code is a single-precision value. Carrier settings are best given as whole counts | computed from fact 20; SDK `sdk.opts` | proven |
| 26 | With N = 1,066, duty 0.5 gives a compare value of 532 (49.9%), and `set_read_pulse(533)` gives exactly 50%. N = 1,067 is odd: 533/1,067 is as near as it gets | computed from fact 20 | proven |
| 27 | `furi_hal_rtc_set_datetime` writes the time and date in the RTC's init mode, inside a critical section, without checking them. ST says counting restarts 4 RTCCLK cycles (about 122 µs) after init mode ends. Neither ST's documents nor the SDK say whether the fraction of a second restarts too. On an STM32L4R5, which has the same RTC type, a user reads the fraction's start value right after a set. Leaving init mode waits for RSF inside the same critical section, so the next GetDateTime already reads the new time. If only the 256 Hz stage restarts, the error left is under 3.9 ms | firmware `targets/f7/furi_hal/furi_hal_rtc.c:71-80,226-231,395-428`; RM0434 p. 974; AN4759 Rev 12 Table 6; SDK `lib/stm32wb_hal/Inc/stm32wbxx_ll_rtc.h:868`; ST community forum | likely, to be measured in M1d (Deepened: was M1) |
| 28 | Every boot re-enters the RTC's init mode, which likely shifts the second's phase. An aligned clock stays aligned only within one boot | firmware `targets/f7/furi_hal/furi_hal.c:39`; `furi_hal_rtc.c:206-211` | likely |
| 29 | The RTC's sub-second register counts from 255 down to 0 at 256 Hz, in 3.906 ms steps. Reading it, or the time register, freezes the time and date until the date register is read. So reads go sub-second, time, date, inside one critical section. The LL read is a header inline that needs no exported symbol. All this holds only while BYPSHAD is 0: 1.5.1 never sets it, but RTC_CR survives a system reset | RM0434 pp. 972, 976, 987, 997; SDK `stm32wbxx_ll_rtc.h:948,1260-1263,1357` | proven |
| 30 | The tick and the RTC run on different crystals. The tick is SysTick at 1 kHz from the 32 MHz crystal. The RTC counts the 32.768 kHz crystal without calibration: about ±20 ppm is typical, which is 24 ms per 20 minutes, and the chip allows up to ±500 ppm. A schedule that runs free on the tick drifts against the clock. Nothing in 1.5.1 writes the RTC's calibration register (CALR), but a value another program left there survives resets; only a backup-domain reset clears it | firmware `targets/f7/furi_hal/furi_hal_clock.c`; RM0434 (Rev 16 pp. 976-977 for CALR); Epson FC-135 datasheet | likely |
| 31 | `furi_delay_until_tick` returns at once, without waiting, for a deadline that has passed. The tick wraps after about 49.7 days. External apps run with insomnia, so the processor never enters STOP2, and TIM1 and the tick keep running | firmware `furi/core/kernel.c:141-167`; `applications/services/loader/loader.c:400-406`; `furi_hal_power.c:191-257` | proven |
| 32 | Thread priorities: an app's main thread and the RPC worker run at 16, the Bluetooth event thread at 17 and serial control at 18. Time slicing is on. The "Elevated" timer priority lifts the timer task above every thread, for the whole system. A wait inside a critical section passes its check, but likely doesn't wait | SDK `furi/core/thread.h:33-43`; firmware `targets/f7/ble_glue/ble_event_thread.c:94`; `furi_hal_serial_control.c:273`; `furi/core/timer.c:157-170` | proven |
| 33 | These can set the Flipper's clock during a session: the peer of an RPC session over USB, Bluetooth (the phone app) or the expansion port; the console's `date` command; and the Clock settings app. After boot the firmware never sets the clock by itself (Deepened: "boot recovery" dropped; it runs only at boot, and a restart ends the session, fact 28). A Bluetooth RPC session takes the same busy mutex as USB, so a connected phone app can also lengthen the clock step's round trips | firmware `applications/services/rpc/rpc_system.c:149-175`; `rpc/rpc.c:280-282`; `bt/bt_service/bt.c:264-287`; `expansion/expansion_worker.c:193-195`; `cli/cli_main_commands.c:109` | proven |
| 34 | Notifications use a queue of eight, and a full queue blocks the caller. Sequences follow the volume and silent mode unless forced. `view_port_update` can block for up to 2 ms | firmware `applications/services/notification/notification_app.c:169-182,517`; `gui/view_port.c:187,208` | proven |
| 35 | RPC SetDateTime copies its fields without checks: weekday 1-7, with Monday 1 and Sunday 7, and the year stored minus 2000. Weekday 0 is forbidden, and Go's Sunday is 0. GetDateTime returns whole seconds only. A number too large for its field ends the RPC session | firmware `rpc_system.c:120-175`; `assets/protobuf/system.options` | proven |
| 36 | RPC StartApp passes the argument unchanged, and with none the app gets NULL. Exactly "RPC" is replaced, and anything that reads as "RPC" and a hex number is refused with status 15. Status 15 means not found, 16 means any load or API failure (with no reason given) and 17 means an app is open. The 512-byte limit isn't enforced | firmware `applications/services/rpc/rpc_app.c:123-180`; `lib/nanopb/pb_decode.c` | proven |
| 37 | `loader close` sends an exit signal. An app with a signal callback, or an event loop, obeys it, and one without is reported as "has to be closed manually". AppExitRequest works only for apps started in RPC mode | firmware `applications/services/loader/loader_cli.c:95-104`; `furi/core/event_loop.c:213-216`; `rpc_app.c:208-236` | proven |
| 38 | Screen frames go out from another firmware thread through the same send path as replies. The manager's writer sleeps 10 ms when the port is full. The probe already times a key press to the next picture over RPC: 95% of 60 menu presses within 31 ms, 1,200 page presses none over 32 ms, and the slowest of 20 console-session switches 0.34 s. None was measured again after commit 78c6194 changed key handling. Press-to-picture includes a redraw and a frame, so it is an upper reference, not a round trip. A plain request and reply, such as Ping or GetDateTime, has never been timed (Deepened: replaces "nothing in this repository measures RPC timing") | firmware `applications/services/rpc/rpc_gui.c:84-131`; this repository's `internal/usb/stream.go:190-213`, `internal/session/`, `cmd/probe/menu.go:37-95`, `cmd/probe/main.go:138-159` and `docs/plans/2026-12-17-001-feat-flipper-live-remote-plan.md:51,278,327` | proven |
| 39 | Three traps in the manager. After status 16, an app that takes no USB is retried in the console with its path and no argument; the trap is the missing argument, since `loader open` passes the text after the app's quoted name to the app as its argument. A launch for an app that isn't listed returns without a word. If the target app is already open, the manager only focuses it | this repository's `internal/device/launch.go:70-82,219-221`; `internal/device/tabs.go:353-355`; firmware `applications/services/loader/loader_cli.c:46-79` | proven |
| 40 | More from the manager. The page can send exactly nine message types. Tabs get a new state only when it changes. The fake Flipper answers date and time requests with "not implemented" and replies without delay. Tests run in synctest bubbles that start at midnight UTC on 2000-01-01. Outside the gate, no code handles time zones | this repository's `internal/web/socket.go:121-142`; `internal/fakeflipper/session.go:92-149`; `internal/device/tabs.go:302-305` | proven |
| 41 | The gate passes make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables. So the C tests run in the Mac's own time zone even under `TZ=UTC git commit`. Go and page tests run in the committer's environment | this repository's `internal/gate/code.go:74,137,165-168` | proven |
| 42 | The privacy gate refuses a clock time with seconds followed by a non-zero numeric offset, made-up offsets included, and the Mac's own zone name (Deepened: replaces "a clock time followed by a numeric offset"). It also refuses a field named local read with one dot, any path into a temporary folder and four-part dotted numbers. Private terms under five characters match whole words only | this repository's `internal/gate/patterns.go:36-67`; `internal/gate/terms.go:38`; `internal/gate/scan.go:47-56` | proven |
| 43 | The gate checks one app folder, `flipper-app/`, and silently runs no app check when it is missing. The hook runs the gate source in the work folder | this repository's `internal/gate/gate.go:143`; `internal/gate/code.go:146-148` (the silent skip; Deepened: the lines were 154-170); `internal/gate/hook.sh:6-14` | proven |
| 44 | The reader's Makefile and its 485 mutant patches use paths relative to the app folder, so `git mv` keeps `make check` working. One continuous run of 481 of those mutants (67 of them in the glue), four at a time, took 131.8 s, about 93% of `make check` (Deepened: was 484 mutants and about 131 s). That is already above plan 003's 2-minute budget. Each mutant rebuilds 18-19 files, though 476 of the 485 patches change one .c file, and run.c runs all 238 tests for each | this repository's `flipper-app/Makefile`, `flipper-app/tests/mutant.sh:30-31`; file times of that run, in an ignored build folder of an earlier work tree | proven; the time is measured from file times |
| 45 | The 1.5.1 f7 SDK zip (19,604,363 B) has the SHA-256 `dfde39df32ba8a9789b26afc1d702579ad8399a1c285770637cfe3287b2e2ffe`, the value Flipper publishes for it. Flipper's `directory.json` lists only the current release, so that second source of the hash goes away at the next release; the zips of older releases (1.4.3, 1.3.4, 1.0.1, 0.103.1) still download today. ufbt 0.2.6 checks no hash, and asks for oslex 0.1.3 or newer, which resolves to oslex 2.0.0 and mslex 1.3.0. The only local copies of that zip, ufbt 0.2.6 and toolchain 39 are in an earlier session's temporary folder. Toolchain 39 is there only as an unpacked folder (19,592 files, about 1.2 GB), with no archive, and the old venv's scripts (9 files in its bin) and `toolchain/current` name that folder by absolute path, so a plain copy breaks once it is emptied. Flipper's server still serves the zip and the toolchain-39 archive (303,427,796 B), and PyPI the three wheels (Deepened: "the only copies" becomes "the only local copies"). (Work, 2026-12-25: a restart emptied that folder on 2026-12-20, and both archives were downloaded again. The zip matches the hash above, which `directory.json` still listed that day. Flipper's own toolchain-39 archive has the SHA-256 `d6c6fc35607af9aa357d549d29f230799c91b973b938ce776e55e1a8b99daea0`; it unpacks to VERSION 39 and the same 19,592 files, about 1.1 GB. Flipper publishes no hash for it) | computed; `update.flipperzero.one/firmware/directory.json`; ufbt 0.2.6 `bootstrap.py`; pypi.org JSON pages for ufbt, oslex and mslex; HEAD requests on 2026-12-18 | proven |
| 46 | Part 15 sets a limit of 40 µV/m at 300 m at 60 kHz, with an average detector, and the coil very likely stays far below it. The rules that matter are no harmful interference (15.5(b)), the least field needed (15.15) and unwanted emissions no stronger than the fundamental (15.209(c)). For stopping at GET the firmer basis is 15.5(b); 15.15(c) only encourages the least field. The 50% duty removes only the even harmonics; the odd ones are set by the coil's tuning (fact 74). 59-61 kHz is a protected time-signal band. Interference includes "misinterpretation", and 47 U.S.C. 333 forbids willful interference | 47 CFR 2.1, 2.106 footnote 5.56, 15.5, 15.15, 15.209 | proven for the text, likely for the margin |
| 47 | A duty other than 50% raises the 120 kHz harmonic near the coil's 125 kHz tuning. A 50% duty removes only the even harmonics; the odd ones are set by the coil's tuning (fact 74). The driver's own edge asymmetry matters more than a compare value of 532 against 533: 0.3% gives a 120 kHz line 15-19 dB below the fundamental. A 20 kHz square wave, whose third harmonic is exactly 60 kHz, puts a strong 100 kHz line into the restricted 90-110 kHz band | 47 CFR 15.205(a); computed | likely |
| 48 | An intentional radiator may be used only with its own antenna (15.203, 15.204(c)). A wire loop on the GPIO header is neither supplied nor authorized. No grant row lists 125 kHz or 60 kHz. fccid.io's frequency summary shows 0.125 MHz from the 2022 filing. Nothing covers 60 kHz (Deepened: replaces "The Flipper's public grants list nothing at 125 kHz or 60 kHz"). A home-built device for personal use needs no authorization, but must meet the technical rules as far as it can (15.23) | 47 CFR 15.203, 15.204, 15.23; fccid.io grant list and frequency summary for the Flipper | proven for the text, likely in how it applies |
| 49 | StartApp's OK comes after the app thread has started: `rpc_app` calls `loader_start`, which loads and maps the FAP and starts its thread, and only then replies. An app started with a plain argument has no tie to the RPC session, so an unplug or a manager restart leaves it running | firmware `applications/services/rpc/rpc_app.c:139-179` (159 `loader_start`, 179 the reply), `:561-586`; `applications/services/loader/loader.c:392-415,499-569` | proven |
| 50 | The RPC path has no timers and no batching. CliVcp (1 KB stack) feeds a 192-byte pipe, then a 1,024-byte stream buffer, then RpcSessionWorker (3 KB stack); all run at Normal priority (16), each buffer wakes its reader at 1 byte, and replies leave in 64-byte packets. Requests run one at a time under one busy mutex shared with Bluetooth and expansion sessions. `rpc_send` holds the send mutex for a whole message, so a reply can wait behind a screen frame, and StopScreen joins the frame worker before its OK | firmware `applications/services/cli/cli_vcp.c:14-15,67-80,235`; `applications/services/rpc/rpc_cli.c:49-79`; `rpc/rpc.c:89-91,254-349,390,459-489` (the busy mutex at 280-282); `rpc/rpc_gui.c:104-131,159-160` | proven |
| 51 | The exit signal callback runs synchronously on the loader's thread (2 KB stack), with no lock. `loader close` prints "was closed" as soon as the callback returns true, before the app has ended. The signal reaches any running FAP, however it was started; an RPC AppExitRequest reaches only an app with RPC callbacks. `furi_thread_set_signal_callback` works only from the thread itself or on a stopped thread. A put with a timeout of 0 into a full queue is dropped | firmware `applications/services/loader/loader.c:791-797,884-887`; `furi/core/thread.c:364-373,381-391`; `loader/loader_cli.c:95-107`; `rpc/rpc_app.c:215-235`; `furi/core/message_queue.c:83-87` | proven |
| 52 | Input and draw callbacks run on the GUI thread (2 KB stack) while it holds the ViewPort's mutex. The GUI's input queue holds 8 events, and its publisher, the RPC worker for page keys, waits forever. So a blocking put from an input callback can stall the GUI, and then every RPC reply | firmware `applications/services/gui/gui.c:45-53,273-325,542,558-570`; `gui/application.fam:11`; `gui/view_port.c:182-193`; `rpc/rpc_gui.c:238` | proven |
| 53 | `furi_thread_flags_wait` takes a relative timeout in ticks. It returns 0xFFFFFFFE on timeout, and 0xFFFFFFFD at once for a timeout of 0; 0xFFFFFFFF waits forever. Each error code has every bit set but one, so it reads as a set of flags unless the error bit is checked first. Each unwanted wake shortens the rest of the wait by the whole time since the call | firmware `furi/core/thread.c:559-627` (579, 607-614, 617, 619); SDK `furi/core/base.h:13,21-24`; firmware `targets/f7/inc/FreeRTOSConfig.h:28,85`; `furi/core/kernel.c:141-167` | proven |
| 54 | `furi_hal_rfid_tim_read_start` returns with the carrier on: it ends with `tim_read_continue`. It drives PA2, the "pull" line shared with the NFC IRQ, low, and holds header pin 17 (PB14, the iButton pin) open-drain low. `pins_reset` leaves PB13 driven low and PA2 high. The firmware's send-only writers (T5577, EM4305) release PA2 right after the start ("do not ground the antenna"); its 125 kHz reader keeps PA2 low | firmware `targets/f7/furi_hal/furi_hal_rfid.c:98-112,136-151,174-176,182-202`; `furi_hal_ibutton.c:93-105`; `furi_hal_resources.c:139-143`; `lib/lfrfid/tools/t5577.c:16-21`; `lib/lfrfid/tools/em4305.c:58-63`; SDK `targets/f7/api_symbols.csv:1610-1611` | proven |
| 55 | A compare value of 0 holds the coil pin low with the outputs left on. `tim_read_start` enables only CH1N, with default polarity, so the pin follows OC1REF, which a compare value of 0 holds at 0. With MOE off the pin floats | RM0434 Rev 16 Table 177 p. 784, pp. 733, 740, 792; firmware `furi_hal_rfid.c:192-197`; SDK `lib/stm32wb_hal/Inc/stm32wbxx_ll_tim.h:764` | likely (RM0434); the float is proven |
| 56 | The cycle counter stops while the core sleeps between ticks (WFI, under the loader's insomnia) unless the Flipper's Debug setting is on, and it wraps every 67.1 s. SysTick keeps counting in that sleep | RM0434 Rev 16 pp. 146, 1393, 1417; firmware `targets/f7/furi_hal/furi_hal_os.c:169-172`; `furi_hal_debug.c:11-14`; `furi_hal_cortex.c:8-11`; `furi_hal_clock.c:191` | likely (ST's text, not measured) |
| 57 | `furi_hal_rfid_tim_read_stop` only turns TIM1's bus clock off. Turning off a bus that is already off fails a furi_check, and the Flipper reboots; a start while TIM1's bus is on fails the same way | firmware `targets/f7/furi_hal/furi_hal_rfid.c:212-214`; `furi_hal_bus.c:200,266` | proven |
| 58 | The backlight enforce calls drive a counter that nothing resets when an app exits, so every `enforce_on` needs exactly one `enforce_auto`. An extra `enforce_auto` only logs an error | firmware `applications/services/notification/notification_app.c:229-248` | proven |
| 59 | The loader refuses an app only for a different API major version, another target or a missing import; the minor check is commented out. `version_get_version(NULL)` gives the running firmware's version | firmware `lib/flipper_application/application_manifest.c:23-25,37-39`; `lib/flipper_application/flipper_application.c:109-116`; SDK `targets/f7/api_symbols.csv:3759` | proven |
| 60 | A .fap's `.gnu_debuglink` section holds the CRC32 of a debug file that names the absolute build folder and the SDK and toolchain paths (70 string lines), so the .fap's hash changes with the folder it was built in | the reader's .fap and its debug file, in an ignored build folder of this repository (`flipper-app/build/fap/dist/`) | proven |
| 61 | Go's `time.Local` follows TZ, is loaded once, and falls back to UTC without an error: an empty TZ means UTC, and so does an unreadable `/etc/localtime`. `time.LoadLocation`'s error text contains the zone's name. Go itself loads the local zone from the bytes of `/etc/localtime` | Go 1.26.12 `src/time/zoneinfo_unix.go:28-69`; `src/time/zoneinfo.go:88-97`; `src/time/zoneinfo_read.go:118,568`; a scratch run | proven |
| 62 | A synctest bubble starts at midnight UTC on 2000-01-01, only moves forward, and its times carry no monotonic reading | `go doc testing/synctest` (Go 1.26.12); Go `src/runtime/time.go:17-28` | proven |
| 63 | Vitest's forks pool, the page's default, gives each test file the config's env. Node ignores offset-only and POSIX TZ strings and silently uses the Mac's own zone, and a scratch run found WebKit's engine ignores POSIX ones too. Playwright's `timezoneId` changes only the browser context, not a spawned devfake or the test's own clock. `process.env.TZ` fails tsc with TS4111; `process.env['TZ']` passes | Vitest 5.1.2 `dist/chunks/index.6pLw0FLK.js:8943,6218-6236`; vitest.dev/guide/common-errors; playwright.dev/docs/api/class-testoptions; this repository's `web/browser/manager.ts:36` | proven |
| 64 | The Flipper's desktop auto-lock fires only while no app is open, and only a key Press restarts its timer. A lock turns on GUI lockdown, and StartApp still starts an app | firmware `applications/services/desktop/desktop.c:125-143,172-180,390-410`; `desktop/scenes/desktop_scene_locked.c:45-48`; `gui/gui.c:252-257,302-303`; `loader/loader.c:604-683`; `rpc/rpc_desktop.c:14-27` | proven |
| 65 | Every speaker tone is 128,000/k Hz (TIM16, prescaler 500, auto-reload truncated), so any k that is a multiple of 32 puts a harmonic exactly on 60,000 Hz: 4,000, 2,000, 1,333, 1,000, 800, 500 and 400 Hz, and the notes B6 and B7. Computed: the 4,000 Hz tone's 15th harmonic is about 48 dB down at full volume, about 27.5 dB at volume 0.5 or lower; 2,000 Hz's 30th about 33.5 dB; 1,000 Hz's 60th about 40 dB | firmware `targets/f7/furi_hal/furi_hal_speaker.c`; `applications/services/notification/notification_messages_notes.c` (B7 at 510-513); SDK `targets/f7/api_symbols.csv:4005-4006` | proven; the 60 kHz field's strength is a guess |
| 66 | The stock sequences `sequence_success`, `sequence_semi_success` and `sequence_error` turn the vibration motor on; `sequence_audiovisual_alert` forces it even when vibration is off in Settings | firmware `applications/services/notification/notification_messages.c:508,525,543,549,559` | proven |
| 67 | FontSecondary is proportional: digits 6 px, "1" 3 px, space and colon 2 px, m, w, M and W 8 px, lowercase about 4.7 px on average, so 27 characters can take 134-215 px on the 128 px screen. FontBigNumbers has 18 glyphs (space, `* + , - . /`, the digits and the colon), 12 px apart, at most 10 a line. FontKeyboard is 6 px monospaced, so 21 characters fit | firmware `applications/services/gui/canvas.c:159-166,229-232`; `gui/gui_i.h:20`; `lib/u8g2/u8g2_fonts.c` (widths only); SDK `targets/f7/api_symbols.csv:855,864` | proven |
| 68 | The loader puts every section of a FAP, .bss included, on the heap: the reader takes 26,532 B (.text 18,920, .rodata 2,236, .data 36, .bss 5,340). The minimum-free-heap figure is the lowest since boot, and apps can't reset it | firmware `lib/flipper_application/elf/elf_file.c:488`; `furi/core/memmgr.c:58-60`; `furi/core/memmgr_heap.c:542-544`; `applications/services/loader/loader.c:777`; llvm-size on the reader's build | proven |
| 69 | Stack overflow checking is off. The only guard is a 32 B read-only region at the bottom of each thread's stack, and the firmware only logs a thread that ends with under 256 B free | firmware `targets/f7/inc/FreeRTOSConfig.h:46`; `targets/f7/furi_hal/furi_hal_mpu.c:10,63-71`; `furi/core/thread.c:27,119-131` | proven |
| 70 | A flat watch picks up only the horizontal part of the coil's field, which is zero on the coil's axis and in the coil's plane. So a flat watch centred under the coil, or flat beside it in the coil's plane, is likely a null, and turning it in place keeps it one. The horizontal field peaks at a sideways offset of about half the height, about 7.3 dB below the on-axis field. A ferrite bar turned 5-10 degrees from a null picks up 15-21 dB less than one aligned with the field | computed from the magnetic dipole field | likely (model) |
| 71 | The watch likely shows its first level at about 0.4-3 m from the coil (0.42-2.94 m), not within 30 cm. The coil likely carries about 0.02-0.35 A-turns at 60 kHz, and its near field falls as the cube of the distance. With 20 dB less current, or a watch ten times less sensitive, the first level still lies beyond about 20 cm. At 2 cm the field is likely 72-123 dB over the threshold, and a sensitive clock may hear the coil at about 1-6 m | computed (a series-tuned coil about 3.5 cm across, driven between 0 and 3.3 V) | likely (model) |
| 72 | A seamless steel tin likely shields WWVB's horizontal field by about 25-45 dB. A lacquered slip-lid seam (0.2-3.3 nF) is an open circuit at 60 kHz for the currents that do the shielding, and likely spoils it; tape with insulating glue doesn't close it. Inside, the walls change the Flipper's field at the watch by only about 0.3-3 dB | computed (a spherical-shell model; tinplate 0.18-0.25 mm) | likely (model) |
| 73 | Where the station is heard, the Flipper's carrier, 18.7 Hz off, beats with it and ripples the envelope: 0.68-1.32 with the station 10 dB below the Flipper after the filter, 0.90-1.10 at 20 dB below. So the Flipper must be about 10-20 dB above the station after the watch's filter, which is 22-44 dB above it in the air | computed; fact 7's filter loss of 12-24 dB at 18.7 Hz (11.8 dB for one 10 Hz filter, 17.6 dB for one 5 Hz filter, more with two resonators) | likely (model) |
| 74 | The odd harmonics, from about 180 kHz, are set by the coil's tuning, not the duty. In a series-tuned model the 3rd is within about 3 dB of the fundamental, the 5th about 16 dB and the 7th about 22.5 dB below; in a parallel tank fed through a resistor they are 12-19 dB below. At the 300 m reference the 3rd likely comes out about 1 dB below the fundamental, and 10-16 dB above it farther out. Nothing is measured, and the driver circuit isn't known from allowed sources | computed | guess |
| 75 | The wire loop likely has 21-46 dB less magnetic moment than the coil at its 330 Ω floor, and 63-88 dB less at 47 kΩ. Its harmonics radiate more than its fundamental: the 3rd about 9.5 dB and the 5th about 14 dB more. Its DC current is about 4.5 mA at 330 Ω; 33 Ω would draw roughly 40-50 mA, 2-3 times the pin's 20 mA absolute maximum | computed (a loop of 1 cm radius, about 47 nH) | likely (model) |
| 76 | Some Casio guides give no step to cancel a receive (3495, 3553). Hands-only modules show no level, only R or W, which may alternate. A digital watch's check screen shows the date and time of its last successful receive; on 5121, A in Timekeeping shows the latest result, Y or N, for about 5 s | support.casio.com pages 3495_en/UQIDSYvxzldrfv.html, 3553_en/AHNISYdjhozemp.html and 3495_en/UQIDSYzxmxtxlo.html; the 5121 operation guide (PDF) | proven for the guides read |
| 77 | On a sensor watch (3553), reception is off while the pressure-change indicator is on, which turns itself off after 24 hours, or while a climb record runs, up to 12 hours | support.casio.com page 3553_en/AHNISYghvxcsyd.html | proven |
| 78 | H.R. 139 (permanent DST) passed the House on 2026-07-14 and was blocked in the Senate on 15 December 2026 by an objection to unanimous consent. The 119th Congress ends on 3 January 2027, and bills not enacted by then lapse. Its text has no delayed start. NIST hasn't said what bits it would send: "NIST always sends this information to agree with the current DST rules". The 2027 dates in fact 3 stand | govinfo.gov, BILLS-119hr139rfs (as referred in the Senate); senate.gov, New Congress FAQ; NIST's daylight saving time page (updated 2026-02-09) | proven |
| 79 | fbtenv downloads the toolchain with curl and checks no hash, then deletes the archive unless FBT_PRESERVE_TAR is set. It skips the download when FBT_TOOLCHAIN_PATH holds a folder with VERSION 39. It puts the toolchain's bin first on PATH, which brings Python 3.11, SCons 4.7.0 and gcc 12.3.1; FBT_NOENV skips all this, and a prompt that already shows `[fbt]` skips the PATH change | SDK `scripts/toolchain/fbtenv.sh:30,79-81,107-110,182,231,265-271,309,318,325`; ufbt 0.2.6 `ufbt/__init__.py:75,85,102` | proven |
| 80 | The commit hook's `go run ./cmd/gate` compiles every non-test .go file in cmd/gate and internal/gate, tracked or not, while `git diff` reports untracked files as clean. A GOFLAGS saved with `go env -w` reaches it, unless the hook sets a non-empty GOFLAGS | this repository's `internal/gate/hook.sh:10-12`; `go help environment`; a scratch test | proven |
| 81 | Key events carry their source: `InputEvent.sequence_source` is HARDWARE (0) for the Flipper's own buttons and SOFTWARE (1) for RPC keys, and the console's `input send` leaves it unset. Long comes 300 ms after Press, and Short only at release | SDK `applications/services/input/input.h:15-16,30-41` (public, `api_symbols.csv:36`); firmware `input/input.c:13-14,39,133,146-148`; `rpc/rpc_gui.c:223`; `input/input_cli.c:53,94` | proven |
| 82 | At log level Debug each RPC request's log line busy-waits on the serial port: about 1.4 ms at 230,400 baud, 33-36 ms at 9,600. At Info it costs nothing. The probe can read `system.log.level` through DeviceInfo; the baud rate isn't reported | firmware `applications/services/rpc/rpc_system.c:21,124,153`; `furi/core/log.c:9,110-114`; `targets/f7/furi_hal/furi_hal_rtc.c:60-61`; `furi_hal_serial_control.c:57-59` | proven |
| 83 | ST's errata list the OK line (PH3) and the Back line (PC13) as disturbing the 32.768 kHz crystal when they toggle, with no workaround; the size of the effect is unknown. If the crystal check trips, the RTC stops, and a restart may not start it again | ES0394 Rev 18 §2.2.15 p. 12 (PH3), §2.2.6 p. 10 (PC13); RM0434 Rev 16 p. 201; firmware `targets/f7/furi_hal/furi_hal_resources.c:31-32`; `furi_hal_interrupt.c:270-280` | proven; the size is unknown |
| 84 | API 88.2 exports `__aeabi_uldivmod` but not `__aeabi_ldivmod`, and none of the conversions between float and 64-bit integers (`__aeabi_f2lz`, `__aeabi_f2ulz`, `__aeabi_l2f`). The reader's .fap defines `__aeabi_uldivmod` and `__udivmoddi4` itself | SDK `targets/f7/api_symbols.csv:425-426`; a scratch compile with the compiler flags from `sdk.opts`; the toolchain's nm on the reader's .fap | proven; whether `make fap` links libgcc statically is open |

### What research changed

The brainstorm was written before this research. These findings change the plan, and each one is carried into a decision or a requirement below:

1. **The carrier can't be exactly 60 kHz, and receivers filter narrowly** (facts 6, 7, 20). D1 tries 59,981 Hz. An exact 60 kHz average is a later rung, built only if needed (decisions 4, 20). It needs no DMA: TIM1's repetition counter raises an update interrupt every 100 carrier periods, and a small handler steps the auto-reload value through 1,066, 1,066 and 1,065. Like every carrier, it is exact only to the crystal, about ±3 Hz (fact 20). (Deepened: replaces "59,981 Hz first and 60,037.5 Hz second"; 60,037.5 Hz is worse than 59,981 Hz on every count and is dropped.)
2. **The duty stays at 50%** (facts 46, 47).
   - The ideation's level control through the duty is dropped, and so is the 20 kHz square.
   - The coil has one level, set by distance, or for the loop by its resistor (decision 6). Placement matters as much: even 5-10 degrees from a null the watch picks up 15-21 dB less, and more nearer the null (fact 70).
   - The duty removes only the even harmonics. The odd ones, from about 180 kHz, are set by the coil's tuning and are unmeasured, so the docs make no claim about them (Transmit rule 9; fact 74).
   - For the coil, R9 rests on time and distance: short attended sessions, the night rule, and other clocks beyond ten times the reach. The guide's placement is chosen for reliability, 2 GETs in 2 receives, in the middle of the working range, not at its edge.
3. **Whether a clock set restarts the fraction of a second is unproven** (fact 27). The brainstorm assumed "the SDK's own documentation" says so. It doesn't: only ST's header text and user reports point that way. M1d, M1's device step, measures it first, and decision 8 has a fallback.
4. **The real station may reach the watch in daytime** (fact 8). NIST expects good receivers to sync by day, so R19's control receive may succeed. The proof then uses a closed steel tin, and a broadcast of a wrong time becomes the last resort, with limits (decision 13). Where the station is heard, the Flipper's carrier also beats with it, so the Flipper works closer: at about 0.3 × d_level instead of 0.5-0.7 × (fact 73).
5. **Midnight to 5 a.m. is when most radio clocks listen** (facts 13, 46). No sync reaches into it (WR23). NIST says some clocks sync more often, for example every 6 hours, so by day only distance protects them: other clocks stay farther than ten times the reach (Transmit rule 7). (Deepened: replaces "every radio clock's listening window".)
6. **A wire loop raises the antenna rule** (fact 48). It stays the fallback, but only with the owner's OK given knowing that (owner question 8). A model also puts the loop 21-46 dB below the coil (fact 75), so W8 comes only after the coil is tried again with both placement families (item 17).
7. **DST AUTO is right only where US daylight saving time applies** (fact 16). The checklist says AUTO where it applies and OFF elsewhere (WR16).
8. **The 0.1 s criterion is tighter than Casio's own promise** (facts 8, 18). It splits into a Flipper side, which is measured, and a watch side, which is judged by eye (Acceptance Criteria).
9. **Three manager traps** would start the app without its hand-over or give no message (fact 39). WR4 and WR24 close them.
10. **Other programs can set the Flipper's clock mid-session** (fact 33). The app stops on a jump, and the checklist asks for Bluetooth off and qFlipper closed (WR8, WR16). The jump window narrows from ±50 ms to ±10 ms: a foreign set that restarts the fraction lands at a random phase, so the wider window would miss one in ten, and the narrower one misses one in fifty.
11. **UTC clock times of a daytime session reveal the time zone** (fact 42). Results record dates and durations only (WR20). No picture of the real Flipper's screen, or of the page connected to it, enters the repository, since the page's heading shows the Flipper's name (this repository's `web/src/status.ts:42`). Pictures come from devfake only.
12. **The C tests run in the Mac's own zone, and the Go tests in the committer's** (fact 41). No test may depend on the process's time zone (decision 18). Go falls back to UTC without an error, and Node treats an offset-only TZ as the Mac's own zone (facts 61, 63). So the manager reads the bytes of `/etc/localtime` at each attempt and refuses with one fixed text if that fails, and the page tests pin the tz database's fixed +14:00 zone and check its offset first.
13. **The only local copies of the pinned SDK and its tools are in a temporary folder** (facts 45, 79). S0.1 copies and checks the zip, and packs toolchain 39 into an archive, first (item 26). (Deepened: replaces "the only copy"; the server still serves the zip, and the toolchain had no archive.) (Work: a restart emptied the folder before S0.1 ran; S0.1 below says what replaced the copies.)
14. **The reader's mutants already take 131.8 s** (fact 44). Each app gets its own limit and a budget, and the gate runs the apps in turn (decision 2). G4 builds the objects once and recompiles only the patched file, aiming at about 30 s for the reader. (Deepened: was "about 131 s".)
15. **The session cap and the receive time.** Casio's longest receives take 20 minutes (fact 12), and typical ones take 2-10. V1 keeps R13's 20 minutes, counted from the first carrier, and tells the owner to start the receive at once (WR13, owner question 3).
16. **The coil's reach is likely metres, not centimetres** (fact 71). D1 sweeps from far to near at one upright placement, at about 3 m, 1.5 m, 75, 40 and 20 cm, and stops at the first level. It compares the placements near that distance, not at 10 cm. Until the reach is known, other radio clocks stay at least 10 m away (was 5 m). WR9 and WR16 give a distance and an orientation, not "rests against the Flipper".
17. **Placement geometry and nulls** (facts 19, 70). A flat watch centred under the coil, or flat in the coil's plane, is likely a null, and turning it in place can't show that. D1 uses two families: the watch upright on its edge beside the Flipper, and the watch flat, slid sideways by about half its distance below the coil. "No level" counts only after both families fail in a far-to-near sweep. S0.3 reads the module's antenna side.
18. **The tin's seam** (fact 72). A lacquered slip-lid seam likely spoils the shield. The seam gets bare metal at the rim and lid skirt and copper tape with conductive glue all round, checked with a meter. The tin is sized after the sweep, and counts as blocking only after two tin controls both end in ERR or N (decision 13).
19. **Compare-value keying and PA2** (facts 22, 54, 55, 57). The default keys with the compare value: 533 on, 0 off, MOE left on, so the coil pin is never left floating. The start runs in one critical section: the bus check, `tim_read_start`, compare 0, then PA2 released, as the firmware's writers do. MOE gating becomes a D1 comparison, and the other PA2 state a rung. Nothing writes OSSI. (Deepened: replaces MOE keying as the default and OSSI keying as a rung.)
20. **One owner for the stop** (facts 51, 52, 57, 58, 81). The exit signal and the input and draw callbacks only set a sticky stop request and return. Only the UI thread stops the carrier, after joining the keying thread. Each release is paired with its one acquisition: TIM1's bus, the backlight's enforce, expansion and insomnia. While sending, Back acts on its Press, on every screen.
21. **flags_wait's error codes** (fact 53). Every wait checks the error bit before reading flags. It computes its timeout from one signed tick difference, never passes 0 or a negative value, refuses anything above about 1,100 ticks, and uses `furi_delay_until_tick` for the last tick. The fakes return the real codes.
22. **The watch status lifecycle** (this repository's `internal/device/service.go:25,52,67,219,551`). Each of these lines replaces the whole State, so a status kept only in State would vanish on an unplug or an error. The status becomes a Service field copied into every State, like the lent card. It ends when the Mac's clock passes `latestEndAt`, when a check while connected finds no app open or answers late (over 300 ms), when the manager closes or relaunches the app, or when a new start replaces it. While the Flipper is unplugged, the page says it may still be sending and to press Back on the Flipper.
23. **The clock step's numbers** (facts 38, 50). With one request in flight and back-to-back polls, the uncertainty u is about 1.0 × the shortest round trip after one edge and 0.75 × after three, and never below half. "USB too slow" refuses above about 12 ms, not 20. Stamps go just before the write and when the reply is decoded. An attempt takes about 3.3-4.5 s, and four take about 13-18 s; the night check uses 18 s.
24. **Speaker harmonics and no vibration** (facts 65, 66). A core test refuses any tone with a harmonic within ±100 Hz of 60,000 Hz. D2 compares receives with sound on and muted, and muting is the first step after an ERR. No sound turns the vibration motor on. The sound check moves to D2 (owner question 10).
25. **The firmware check** (fact 59). The loader would run the app on any firmware with API major 88. So the app refuses unless `version_get_version` gives 1.5.1, before TIM1 starts, and the manager refuses unless the Flipper runs 1.5.1 (WR25). setup.md warns against updating the Flipper's firmware.
26. **The SDK and toolchain archives** (facts 45, 60, 79). The SDK zip, a packed toolchain-39 archive and the wheels for ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0 live in `~/Library/Application Support/flipper-manager/`, which Time Machine backs up. The deployed tree and a fresh venv live in `~/Library/Caches/flipper-manager/`, which it skips (decision 15). `make fap` runs under `env -i` with FBT_TOOLCHAIN_PATH set, so fbtenv never downloads. G2 proves the reader's move by 100% renames, not by the .fap's hash (fact 60).
27. **OK on the Flipper may start the carrier** (fact 81). Any local client of the manager's `/ws` can start a launch. If the owner agrees, the carrier starts only after OK is pressed on the Flipper itself, within about 60 s of the start, and the latest end adds that wait (owner question 19).

#### Research Insights

**References**
- NIST, "Help with WWVB Radio Controlled Clocks": "Most clocks only decode the signal once per day, but some do it more often (for example, every 6 hours)." The same page says the once-a-day clocks usually decode at midnight or in the early morning (https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/help-wwvb-radio-controlled).

### Deferred Questions, Answered

The brainstorm left seven questions to planning (see origin: Outstanding Questions):

| Question (origin) | Answer in this plan |
|---|---|
| R2: how does the manager measure the Flipper's clock after the set, and what bound does USB allow? | It brackets the clock's second edge. The set's own request and reply bracket the new second. Then it polls GetDateTime back to back around the next edges, one request in flight, stamps each request just before its write and each reply when it is decoded, and intersects the intervals. The edge is then known to about 1.0 × the shortest round trip after one edge and 0.75 × after three, never better than half. It confirms when the edge is within 20 ms of the Mac's and known within 10 ms, after up to four attempts of about 3.3-4.5 s each. It refuses with "USB too slow" when the shortest round trip is above about 12 ms. The round trip is measured in M1d before the bounds are final (Setting and Checking the Clock) (Deepened: M1d, not M1; 12 ms, not 20) |
| R12: how does the app keep its edges locked for 20 minutes? | A keying thread waits on absolute tick deadlines and re-anchors to the RTC every second. Each anchor is six RTC reads one tick apart near 900 ms of the second, each stamped with the tick and SysTick's count in one critical section; the cycle counter is never used (fact 56). Every wait checks flags_wait's error codes (fact 53). So the tick's drift never adds up, and the RTC's own drift is measured. Hardware timing is built only if D1 shows edges later than WR12's 8 ms, or missed edges (decision 20). It goes through a timer, with DMA only if it is ever needed (W9) (Deepened: replaces "one atomic read"; the RTC alarm is dropped, since it steps in 3.9 ms and alarm A belongs to the firmware) |
| R3 and R6: how does the difference reach the app, and what if it is missing or malformed? | As the start argument `wwvb1,<D>,<T>`. D is the Flipper's clock minus UTC in milliseconds, and T is the floor of the clock's reading when it was issued, at most 3,155,759,999, the last second of 2099. The parser is strict and hand-written. A missing, malformed, stale or wrong-version argument shows a screen that says why, and the coil never starts; a newer and an older version each get their own text. A Go test generates `core/contract.h` and a table of example rows with their meaning, which the Go formatter, the C parser and the fake app all walk (The Time Hand-over) |
| R11: what do the DST and leap bits mean, and when do they change? | From NIST and IERS (facts 2-5): the DST bits follow the UTC date by the rule in fact 3, in one replaceable function. The leap-year bit is 1 for the whole UTC leap year. V1 sends a leap-second warning of 0 and DUT1 +0.0. Instead of stopping mid-session, both sides refuse a start whose session window contains the end of 30 June or 31 December UTC, or leaves the years 2026-2099 (The Time Code) |
| R18: if the plain signal fails, which options come next, in what order, and how is switching made safe? | The decision table in D1. After levels but ERR: farther away (toward 0.5-0.7 × d_level), then USB unplugged (a noise test), then the other PA2 state, then the exact 60 kHz average (D1b); MOE gating only as a comparison. "No level" counts only after both placement families fail in a far-to-near sweep with the release carrier, the other PA2 state and the exact 60 kHz average; only then the loop. Each rung that needs other code is a build-time choice from the closed set, refused by `#error` outside it, with every carrier set in whole counts of the period. Switching means one stop, then a new session with a fresh hand-over. A rung that needs new code ends the sitting, and is built test-first before the next one (Deepened: the 60,037.5 Hz rung is dropped) |
| R16: what are the receive steps and times for the owner's model? | From Casio's guides (facts 11-19, 76, 77). The button, the longest time, the result display, the cancel step, whether a level shows, how to show the last result, the antenna side, the blocking charge level and the sensor states depend on the module number, which the owner reads in S0.3. The guide marks those parts until then (WR16) |
| R21: how do we move the SD reader and change the gate, test-first? | In one commit, test-first: the gate fails closed, learns `flipper-apps/<appid>/`, and the reader moves in (G1 and G2 together). The move is proven by `git diff --cached -M --name-status` showing only 100% renames, not by the .fap's hash (fact 60) (Deepened: replaces commits A and B) |

### Before Building

Steps before any code. No hardware IDs, serial numbers, zone, home city or clock times are recorded.

- [x] **S0.1, on the Mac, no device, do this first:**
  - Done on 2026-12-25, by download instead of by copy. A restart on 2026-12-20 had emptied the temporary folder, so there was nothing left to copy or pack, and no old folder to move aside.
    - The SDK zip came from Flipper's server again and matches the SHA-256 in fact 45.
    - The toolchain is Flipper's own archive, `gcc-arm-none-eabi-12.3-arm64-darwin-flipper-39.tar.gz`, 303,427,796 B, SHA-256 `d6c6fc35607af9aa357d549d29f230799c91b973b938ce776e55e1a8b99daea0`. It unpacks to VERSION 39 and 19,592 files, the count recorded from the lost copy, and holds no absolute link. No publisher's hash exists, so this pin is the first one.
    - Because the pin is of an archive that anyone can download, `make sdk` fetches it when it's missing (G3), and a new Mac needs no copy from this one.
    - The eight old work trees went with the restart. Their branches are all merged, and Git's entries for them are pruned.
  - Copy the SDK zip from the earlier session's temporary folder into `~/Library/Application Support/flipper-manager/` (decision 15). Check it with `shasum -a 256 -c` against the SHA-256 in fact 45.
  - Pack the unpacked toolchain 39 folder into an archive, record its SHA-256, and keep it beside the zip (facts 45, 79).
  - Copy no venv, no `toolchain/current`, no `.sconsign.dblite` and no `build/`: they name the temporary folder by absolute path (fact 45). The wheels for ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0 come from PyPI in G3, with pinned hashes. (Deepened: replaces copying ufbt 0.2.6 and toolchain 39 as they are.)
  - A restart or a cleanup may empty that folder. Flipper's server still serves the zip, but `directory.json`, the second source of its hash, goes away at the next release (fact 45). (Deepened: replaces "would then serve only the newer release".)
  - Before any old folder is removed, move it aside and prove `make fap` still builds. The old work trees of earlier sessions are removed only after that, with the owner's OK (owner questions 17, 18).
- [x] **S0.2, on the Mac, no device:**
  - Done on 2026-12-25, with Xcode 26.2, Apple clang 17.0.0 and Homebrew clang 22.1.8:
    - The reader's `make check` took 183, 183 and 190 s, with about 410 s of CPU.
    - A commit with only documents staged took 211 s, almost all of it the gate. That misses the 2.5-minute aim, so G4's faster mutants matter.
    - `make fap` took 11 s the first time and 0.6 s after that, with 0 warnings and API 88.2. So the gate builds each changed app itself (G3), and no commit message needs a "make fap: passed" line.
  - Time `make -C flipper-app check` three times, wall clock and CPU, with the Xcode and LLVM versions.
  - Time a whole `TZ=UTC go run ./cmd/gate pre-commit` with a docs-only change staged. The 2.5-minute aim is judged on that run.
  - Time `make fap`. If it takes under about 30 s, the gate runs it for each app with an entry point whose folder, `sdk.mk` or `kit/` changed; otherwise the commit-msg hook asks for a "make fap: passed" line. (Deepened: replaces recording the `.fap`'s SHA-256, which changes with the build folder, fact 60.)
- [ ] **S0.3, the owner, read-only, on the watch:** read the four-digit module number on the case back. Check four things:
  - The home city is a reception city in the Mac's own time zone (fact 15).
  - DST is AUTO where US daylight saving time applies, and OFF otherwise (fact 16).
  - The charge is above the module's blocking level, with nothing flashing; on a hands-only watch the second hand moves in one-second steps (fact 14). (Deepened: replaces "Level 1 or 2", since Level 2 already blocks on some modules.)
  - On a sensor watch, the pressure-change indicator is off and no climb record runs (fact 77).

  From the module's guide, read: the cancel step, whether a level shows and after how long, how to show the last result, the antenna side, the charge level that blocks a receive, and the sensor states that block it (facts 14, 19, 76, 77). If the guide gives no cancel step, test once without the Flipper: start a receive, press the receive button once, then the mode button once, and note which ends it. If neither ends it, replan D1 with the owner before sitting 1.

  The owner adds the zone's two abbreviations and the watch's home-city code to `.git/info/private-terms`, so the commit gate refuses them.

  The repository records only what follows from the module: the receive button, the longest receive time and the result display (owner question 1). The other guide items shape D1.
- [ ] **S0.4, the owner, read-only:**
  - List the radio-controlled clocks, watches and weather stations at home, and where they are, so that each can stay at least 10 m away until the coil's reach is known (fact 71).
  - Gather the props: a tape measure to 3 m; non-metal stands and spacers, such as books and boxes, for heights from 2 cm to 1.5 m; tape to mark spots; a bright lamp or a window; a meter for the tin's seam and the loop's resistor.
  - Look for a closed steel tin whose lid seam can be closed with copper tape with conductive glue over bare metal (fact 72). The tin is chosen after D1's sweep: it holds the Flipper, the operating distance and the watch, plus 2 cm at each wall. (Deepened: replaces "about 2 cm to spare".)
  - Say when the first device sittings can take place: in daytime, at least 2 hours from local sunrise and sunset (neither time is recorded), and with the owner present (owner questions 6, 12).
- [ ] **S0.5, the owner, read-only:** does the watch's check screen show a successful receive in the last few days? On a hands-only watch, use the module's way to show the last result (on 5121, A in Timekeeping): does it show Y? Answer yes or no only. A yes means the real station likely reaches the watch at home (fact 8), so D1's control decides whether the proof moves to another spot, room or day, or into the tin (decision 13), and the Flipper needs a larger margin over the station (fact 73).

The RPC round trip, whether a set restarts the second's fraction, and the RTC's drift are measured in M1d, M1's device step. They need M1's probe, and setting the clock needs the owner's OK (decision 16).

#### Research Insights

**Implementation details**
- The three wheels' SHA-256 values, from PyPI's JSON pages on 2026-12-18: ufbt-0.2.6-py3-none-any.whl `ee3b5788b4034694aea594fd44777eab4049968d94c5f39ad93df8b05d8c8849`; oslex-2.0.0-py3-none-any.whl `f1c2944072aafcb06b6ee8a6c018d9ebb8a7f43d7cf0b6630b4f5d7be45f6ae4`; mslex-1.3.0-py3-none-any.whl `c7074b347201b3466fc077c5692fbce9b5f62a63a51f537a53fbbd02eff2eea4` (pypi.org/pypi/ufbt/0.2.6/json, and the same for the other two).
- HEAD requests on 2026-12-18 found the SDK zip at 19,604,363 B, the same size as the local copy, and the toolchain-39 arm64-darwin archive at 303,427,796 B. The local toolchain folder holds 19,592 files, about 1.2 GB, and names no temporary folder, so packing it is safe.
- `shasum -a 256 -c` reads lines of the form "hash, two spaces, file name". Built from the pinned value, such a line fails on a missing file and on an empty hash, so a lost pin can't pass silently (macOS `shasum` manual).
- If a hash of the built .fap is wanted anyway, take it after `objcopy --remove-section .gnu_debuglink`, which drops the one section that changes with the build folder (fact 60).

**Edge cases**
- A 20-minute drift run resolves the RTC's rate only to ±(u1 + u2)/1,200 s: about ±5 ppm at u = 3 ms and ±17 ppm at 10 ms. So M1d's drift run lasts 3 hours or more within one boot (fact 28), which brings the error under 2 ppm.

## Options Compared

| | A: the manager sets the Flipper's clock, then hands over the difference (recommended) | B: the manager only measures the Flipper's clock, then hands over the difference | C: the app alone, with a time zone stored on the Flipper | D: hardware-timed edges from the start |
|---|---|---|---|---|
| Where UTC comes from | The Mac, at every start | The Mac, at every start | The Flipper's clock and a stored zone. Wrong after any clock change, and the Flipper's clock is only as right as its last set | The Mac, as in A |
| The Flipper's own clock | Right to within about 20 ms after every sync (see origin: Key Decisions) | Left as it is, possibly seconds off | Unchanged | As in A |
| How close to the Mac | Within the clock check's uncertainty, about 10 ms, at the start. Plus the clock's drift: at 20 ppm, 2.4-12 ms by the time a typical receive locks, 2-10 minutes in, and about 24 ms only at the 20-minute cap | The same, because the measured phase goes into the hand-over | Seconds, or worse | About 1 ms better per edge than A, the same at the start |
| Risk of a wrong time | Low. No hand-over, no sending. Every check is test-first | Low, as in A | High: an old or wrong zone sets the watch hours wrong | Low, as in A |
| What it depends on | A clock set that restarts the fraction of a second (fact 27). If M1d finds that it doesn't, M2 builds decision 8's keep-phase branch instead, which works like B | Nothing new on the device | Nothing | A timer path, or DMA if it is ever needed. Other code uses TIM1 (fact 23) and the DMA controllers. Hard to test on the Mac. (Deepened: replaces "DMA channels or the RTC alarm". The RTC alarm is dropped; see Research Insights below) |
| Verdict | **Build** | **Fallback**, if M1d shows that a set doesn't restart the fraction | Out of scope (see origin: Scope Boundaries) | Only if D1 shows edges later than WR12's 8 ms per edge, or missed edges (decision 20). (Deepened: replaces "more than 5 ms late") |

A and B share all their code except the set. B is the probe's path in D1 (decision 17).

### Research Insights

**Edge cases**

- The RTC alarm can't time edges much better than the tick. It matches the sub-second counter, so it fires only on a 3.906 ms grid: edges at 0.2 s and 0.8 s fall between steps (51.2 and 204.8 steps into the second) and land up to 0.78 ms off. The firmware owns Alarm A, its handler checks only Alarm A, and one RTC interrupt can mask another. Sources: RM0434 Rev 16 p. 1006; firmware `targets/f7/furi_hal/furi_hal_rtc.c:149-160, 487-521`; ES0394 Rev 18 §2.12.1 p. 26.
- If DMA is ever used, three traps apply. Never switch the DMA1, DMA2 or DMAMUX1 bus: boot turns them on for every driver, and a bus disable resets them all. Turn ARR preload back on after each start, because the start clears it. At the stop, turn the channel off and set its DMAMUX request id back to 0: RFID field detection routes TIM1's update to DMA2 channels 1 and 2, and ST forbids one request id on two channels that can be active at once. Sources: firmware `targets/f7/furi_hal/furi_hal_dma.c:5-7`, `furi_hal_bus.c:80-82`, `furi_hal_rfid.c:39, 187-190, 536, 550`; RM0434 Rev 16 pp. 387, 706.

**Performance**

- Measuring with an unknown phase, as B does, costs polls. Both schemes below end about 2.5 s in. Back-to-back polls at a 2 ms round trip send a median of 189 requests (at most 381). One poll every 50 ms until the first edge, then back-to-back, sends 26 (at most 46), with u about 11% wider. Source: a simulation in which each reply's read lies anywhere between its send and its reply.

## Decisions

1. **Build option A, with B as its fallback.** The manager sets the Flipper's clock to the Mac's local time on the second and measures how close it landed. Then it starts Set My Watch with the difference between that clock and UTC. The app sends WWVB on the Flipper's own 125 kHz coil and never sends without that hand-over (see origin: Key Decisions, "Refuse rather than guess"). By default the carrier starts only after OK is pressed on the Flipper itself, within about 60 s of the start (owner question 19).
2. **One folder per app, and the gate checks each one** (see origin: Key Decisions).
   - The apps live in `flipper-apps/<appid>/`: `flipper-apps/sd_card_reader/` (moved) and `flipper-apps/set_my_watch/` (new). Each has its own Makefile, fakes, tests, mutants and README, and uses the shared kit below.
   - The gate runs `make check` in every app folder, one app at a time, in name order. Each run has its own 5-minute limit, and each app aims to finish within 2.5 minutes (fact 44). The aim is judged on a whole gate run with a docs-only change staged, and the gate prints each app's time. A missed aim means a note in `docs/development.md`. The hard limit stays 5 minutes per app.
   - The gate fails closed: an `application.fam` in a folder it doesn't check stops the commit, where today it would be skipped (fact 43).
   - The change comes in one commit, test-first: G1 and G2 stay two units that land together. G1's two lasting rules are G1's own test scenarios: an `application.fam` outside `flipper-apps/<appid>/` is refused, and unstaged changes to the gate refuse the commit. (Deepened: replaces two commits. G1's main rule would be reversed one commit later, and the hook runs the gate's source from the work folder, so G1 couldn't guard G2's commit anyway: fact 43.)
   - One shared `flipper-apps/kit/` holds `mutant.sh`, `run.c`, `check.h`, `coverage.awk`, `kit.mk` and the other generic parts that G4 names. Each app's Makefile refers to it through `$(abspath ...)`, and the gate allows `kit/` beside the app folders. Each app keeps the reader's flat `tests/` layout, such as `tests/decoder.c` and `tests/glue_carrier_test.c`, because a mutant's copy takes only flat test files. (Deepened: replaces a copy of the harness in each app and a Go test that the copies are identical.)
   - The kit builds every object once. Each mutant then recompiles only its patched file and links, `run.c` stops at the first failed check in mutant runs only, and the number of jobs follows the core count. The target is the reader's mutants in about 30 s, and the kit prints "all N mistakes caught in X s" on every run (G4).
   - `make fap` joins the gate only if S0.2 shows it takes under about 30 s. Then the gate runs it for each app with an entry point whose folder, `sdk.mk` or `kit/` changed, and refuses with "run make sdk first" when the cache isn't ready. Otherwise the commit message carries a "make fap: passed" line.
3. **Clean-room: every line is written for this project.**
   - The time code follows NIST's public descriptions only: SP 432 (2009 edition), SP 250-67 (2009) and "Enhanced WWVB Broadcast Format" revision 1.01 (2013). Receiver behaviour comes from NIST SP 960-14 and public receiver datasheets.
   - The Flipper code uses the SDK's public headers. The firmware's source (tag `1.5.1`) is read only to learn how an API behaves, never copied. ST's reference manual RM0434, application note AN4759, errata sheet ES0394, datasheet DS11929 and the LL headers in the SDK describe the RTC, TIM1 and the chip's clocks. (Deepened: ES0394 and DS11929 added. The crystal tolerances and fact 83 rest on them.)
   - The fit test's width tables record what `canvas_string_width` returns, which is the API's behaviour, as the reader's fake already keeps a width table. No font data is copied. A check on the device draws every app text once and reports any text wider than its line. FontSecondary is proportional, so widths count pixels, not characters (fact 67).
   - No other Flipper app and no other WWVB transmitter or emulator is read, locally or online. They may be named as products, nothing more.
   - The test decoder is written by a different helper session, from NIST's documents only, without reading the encoder (W1). W1 builds it and its tests without any `core/` source, so it can't use the encoder's code.
   - Casio's public operation guides and product pages are the only sources for the watch.
   - Tools are fine: ufbt, Apple clang, llvm-cov and Homebrew's LLVM, as for the SD reader.
4. **The carrier is one of a closed set of whole counts, always at 50% duty.**
   - The release carrier is N = 1,067: 59,981.26 Hz, with ARR 1,066 and compare value 533. It is the nearer of the two whole counts: 18.7 Hz below 60 kHz, where N = 1,066 is 37.5 Hz above (facts 20, 26).
   - N = 1,066 (60,037.52 Hz) is no longer a rung. (Deepened: replaces the second carrier. It is twice as far off and worse on every count. It would help only if the watch's filter sat more than 9.4 Hz above 60 kHz, and no tested path sends it.)
   - An exactly 60 kHz average, from periods of 1,067, 1,067 and 1,066 counts in turn (ARR 1,066, 1,066 and 1,065), is built only if the ladder reaches it (decision 20). It needs no DMA. ARR preload is on, TIM1's repetition counter is set to 99 so that an update comes every 100 periods (1.67 ms), and a small update interrupt writes the next ARR. "Exact" means exact to the 32 MHz crystal: ±50 ppm, about ±3 Hz. (Deepened: replaces W9's DMA table.)
   - The start runs inside one critical section, and nothing in it blocks: the bus check, `furi_hal_rfid_tim_read_start` with the one request that gives N = 1,067 (fact 25), the compare value 0 at once, then `furi_hal_rfid_pin_pull_release` (PA2 high, as the firmware's send-only writers leave it). `tim_read_start` returns with the carrier on (fact 54), so it is on for microseconds only. Then the app writes ARR as a whole count (fact 21) and reads back ARR, the compare value and MOE. Any other value stops the app before the first carrier. (Deepened: replaces "pauses it at once".)
   - Keying switches the compare value: 533 for on, 0 for off, with MOE left on. A compare value of 0 holds the pin low (fact 55), and the counter keeps the carrier's phase. Keying with MOE, which lets the pin float (fact 22), is only a comparison in D1, with the battery current on the diagnostics page. No other compare value is ever written, and nothing writes OSSI. (Deepened: replaces keying by pause and continue, and the held-low (OSSI) rung.)
   - No setting, argument or menu accepts a frequency or a duty, and no build accepts a carrier field. There is one build, with a diagnostics page as the guide's last page. It shows ARR, the compare value and the keying mode. D1's experiments that need other code (the other PA2 state, MOE keying, the exact average) are build variants made with `make fap RUNG=...`. A name outside the closed set fails with `#error`, each variant builds into its own folder, and `make install` says which variant it installs. (Deepened: replaces the DEBUG build and its carrier field.)
5. **The hand-over is the start argument `wwvb1,<D>,<T>`.** It is exactly that, in every build. (Deepened: the optional carrier field went with the DEBUG build, decision 4.)
   - D is the Flipper's clock minus UTC, in milliseconds: the Mac's zone offset at that moment, minus the measured lag of the Flipper's clock. It is an `int32_t` from -43,201,000 to +50,401,000, that is -12 h - 1 s to +14 h + 1 s.
   - T is the floor of the Flipper's clock reading when the manager built it: the clock's local fields counted as whole seconds since 2000-01-01, as if they were UTC. It is at most 3,155,759,999, the last second of 2099. (Deepened: "floor" added, so T never lies ahead of the app's own reading.)
   - The parser is a hand-written loop over `unsigned char` that compares each character with '0' to '9'. It uses no `strtol` family, `atoi`, `sscanf`, `strint` or `ctype`. T accumulates in a `uint64_t`, takes at most 10 digits, and is refused above its bound before it becomes a `uint32_t`.
   - The hand-over is fresh when T is at most the app's first clock reading, and that reading minus T is at most 30 s.
   - Any change to the format bumps the tag (WR26). The prefix is frozen in `contract.h`: `wwvb`, 1-3 digits without a leading zero, and a comma. A number newer than the app's gets the reinstall text. An older one gets "This Set My Watch is newer than the manager. Build the manager again as the setup guide says, then start it again."
   - A Go test generates `contract.h`, constants only, and `tests/handover_examples.h`, and fails unless both match byte for byte. Each example row carries its meaning: the Mac's UTC instant, a made-up offset, the lag, the Flipper's reading, the expected argument or refusal, and the UTC minute and second of the first edge, which W1's decoder must read back. The details are under The Time Hand-over.
6. **One level.** The duty stays at 50% (fact 47), so the coil has a single level. There is no level setting in the app (see origin: R9).
   - The 50% duty removes only the even harmonics, so the 120 kHz line stays small next to the coil's 125 kHz tuning. The odd ones, from about 180 kHz, are set by that tuning, not by the duty, and are unmeasured (fact 74). No text in the plan or the docs says the harmonics are low (Transmit rule 9).
   - With one level, the coil meets R9 by time and distance: short attended sessions that stop at GET (WR13), the night rule (decision 12), and other radio clocks beyond ten times the measured reach (Transmit rule 7). (Deepened: replaces "its strength at the watch is set only by distance".)
   - The guide's placement is chosen for reliability, 2 GETs in 2 receives, in the middle of the working range and never at its edge (D1).
   - Two levers lower the field beyond the watch: unplugging USB after the start, if D1 shows a shorter reach without it, and the closed tin as an outward shield, as D1's tin controls measure it.
   - The wire loop's level is set by its series resistor: the largest that works, never below 330 Ω, measured with a meter before each connection (W8).
7. **Only the Mac's tools set the Flipper's clock: the manager in every sync, and the probe's `-set` under decision 16's row 2.** The app reads the clock and never writes it. It never treats it as UTC (WR7).
8. **If a set doesn't restart the fraction of a second (M1d measures it, fact 27), the manager passes the phase instead of retrying.**
   - It sets the clock to the nearest second, measures the lag, which can then be up to half a second, and puts it in D.
   - The watch is still set as exactly as in A. The Flipper's own clock may then be up to half a second off the Mac's.
   - The manager refuses only when the measurement itself is too uncertain (WR2).
   - The manager tells this case from the set's own bracket, at once. The RTC is written before the set's OK is encoded, so the time from just before the set's write to its OK holds the new second's start if the fraction restarts. If that bracket doesn't overlap the poll brackets, shifted by whole seconds, the set kept the old phase. (Deepened: replaces "if e stays the same over two attempts".)
   - This branch is built only if M1d finds the case. M1 builds what the probe needs: the bracket, a single set with its field checks, and the formatter. M2 builds the retrying set-and-check after M1d, with only the branch M1d found. On a build with only option A's branch, a set that keeps the old phase ends in `clock_unconfirmed`, and nothing is sent. (Deepened: replaces building both branches, and "M1 measures it".)
   - A fine shift of the RTC (RTC_SHIFTR, steps of 1/256 s) is not built in V1 (owner question 11).
9. **Edges come from scheduled waits on the 1 kHz tick, re-anchored to the RTC every second.**
   - A keying thread at High priority waits for each edge with a timeout on a thread flag, so a stop wakes it at once. The timeout is relative and counts ticks from one tick read. It comes from a signed difference and is never 0, negative or "wait forever". A return with bit 31 set is a timeout or an error, never a flag (fact 53). An edge more than a small tolerance late counts as missed, and `furi_delay_until_tick` may cover the last tick.
   - Every second it reads the RTC's sub-second, time and date together and moves its schedule to the RTC (fact 30). The anchor takes six such reads one tick apart near 900 ms, after the last on-edge at 800 ms. Each read is stamped, in the same critical section, with the tick count and SysTick's current value, plus one tick if the SysTick interrupt is pending. The cycle counter is never used (fact 56). (Deepened: replaces the cycle counter and its vernier.)
   - It also checks that the RTC moved by one second, within ±10 ms (WR8). That window assumes each anchor meets its 2 ms budget, and D2 reads the worst anchor spread on the diagnostics page. (Deepened: replaces ±50 ms.)
   - Hardware timing is built only if D1 shows edges later than WR12's 8 ms, or missed edges (decision 20; see origin: Scope Boundaries). It would use a timer path, with DMA only if it is ever needed, and never the RTC alarm (Options Compared). The exact 60 kHz average needs no DMA (decision 4). (Deepened: the RTC alarm is dropped.)
10. **The manager reuses the page's `launch` message.**
    - The page's "Set my watch" button sends `launch` with the watch app's path. The manager knows that app needs a hand-over, and runs the clock set and check before the start. Its app list marks the app with `NeedsTime` (JSON `needsTime`), as it marks the reader for lends, and the page finds the app by that flag.
    - The same happens when the owner starts Set My Watch from the page's app list. No new page message is needed: the page can send only nine kinds today, and each new one touches many files (fact 40).
    - "Stop sending" in the page sends Back, down then up, through the existing key messages, behind the same live-screen check as the other keys.
    - While sending, Back acts on its Press, on every screen, the guide's pages included: the stop runs, then the app exits at once. The app remembers that press's sequence, its source and counter, and ignores the press's later events. OK, Up and Down act on Short only. A Release without its Press does nothing, since the manager sends six of them each time its keys start. (Deepened: replaces Back acting on a short or long press. Long comes 300 ms after the Press and Short only at the release, fact 81.)
    - The Ended screen appears only after stops the owner didn't ask for: the cap, midnight, a clock change, a stopped clock, three missed edges, a busy coil, no OK in time, or the watchdog. It closes by itself after about 15 s, or sooner on a new Back press. So "no app open" means "carrier off" within a bounded time.
11. **Only the app's UI thread makes sounds, updates what the screen shows, and runs the stop.** (Deepened: replaces "makes sounds and draws". The draw callback runs on the GUI thread (fact 52), and the stop had no single owner.)
    - The keying thread keys the carrier and posts events. When it sees a reason to stop, it keys the carrier off as its last act, stores the reason, posts a best-effort event and returns. It never calls the stop and never takes a mutex. It does no logging or formatting, uses no float, and keeps no local array over 64 B.
    - The UI thread waits at most 1 s at a time, and reads the stored reason and the sticky stop request on every wake. To stop, it sets STOP, joins the keying thread, then runs the stop, which releases in reverse order only what its flags say is held (fact 57). No app thread is alive when the entry point returns.
    - Callbacks never block. The exit signal runs on the loader's thread (fact 51), and input and draw on the GUI thread (fact 52). The signal and input callbacks only set a sticky atomic request and post a wake-up with a timeout of 0. The signal callback returns true for the exit signal only. The app thread sets it as its first act and clears it as the first step of teardown. The draw callback reads the model under its own mutex, and nothing calls `view_port_update` while holding it.
    - A watchdog on the UI thread runs the same stop if no keying event comes for 3 s, or if its own tick count passes the cap plus 2 s.
    - Notifications block when their queue is full, and `view_port_update` can block for up to 2 ms (fact 34). There is at most one sound a second (WR15).
    - No sound turns the vibration motor on. The app plays only its own note sequences, kept in static storage (fact 66).
    - No tone has a harmonic within ±100 Hz of 60,000 Hz. Each tone's real frequency is 128,000/k Hz, and any k that is a multiple of 32 puts a harmonic exactly on 60 kHz (fact 65). The core computes the real frequencies, and a test refuses a bad one.
    - The backlight is forced on once per session, when the carrier starts, and set back to auto once, in the stop (fact 58).
12. **No sync between midnight and 5 a.m.** That is when most radio clocks listen for the real station, though NIST notes that some also try during the day (facts 13, 46; owner question 4). (Deepened: "most radio clocks", where the plan implied all; see Research Insights.)
    - The night window is [00:00, 05:00) local time, so a start at 05:00 is allowed. (Deepened: replaces "after midnight" and "before 5 a.m.", which disagreed about 05:00.)
    - The manager refuses a sync whose session window, from its start to its latest end, touches the night window on the Mac's clock. The latest end is one value from T and the limits in `contract.h`: the freshness window, the wait for OK, the start bound and the cap. The manager's check adds the clock step's true maximum, about 18 s, and the close's 5 s when an app must close.
    - The app also refuses a start whose session window touches the night window on the Flipper's clock, and stops at 00:00 if it is still sending (WR23).
13. **The proof uses a closed steel tin, and a broadcast of a wrong time is the last resort** (see origin: R19; owner question 7).
    - D1 first runs a control receive without the Flipper, at the proof's exact spot, to the watch's own end. If the control shows any level, or GET (even the time only), the station reaches that spot. The proof then moves to another spot, room or day, or into the tin. (Deepened: replaces "if the watch receives the real station".)
    - The tin counts only with a closed seam: bare metal at the rim and the lid's skirt, copper tape with conductive glue all round, and lid-to-body continuity checked with a meter (fact 72). It blocks the station only if two tin controls, each with the watch alone in its final spot, both end in ERR or N with the hand-set minutes unchanged. Inside the tin the Flipper runs on battery, and the owner stays at the tin: only opening it and pressing Back, or the cap, stops the Flipper.
    - Only if the tin doesn't block the station either may a wrong time be sent: 3 minutes off, for at most one receive, with other radio clocks out of the room, followed at once by a correct `probe -watch` run and a check of the other clocks. This needs its own OK from the owner, who may also rule it out (owner question 7). (Deepened: replaces "2 or 3 minutes".)
    - The only sender is one probe option, used with `-watch` (decision 17). It adds a fixed skew of +3 minutes from `contract.h`. The manager's formatter refuses that skew, which a Go test checks, and the probe prints nothing of D. (Deepened: the plan named no sender.)
14. **Privacy.**
    - No time zone, offset, clock time, hand-over value, home city, DST setting or module number enters the repository (WR20, owner question 1).
    - Results record UTC dates and durations only. They never hold the Flipper's name, the probe's description lines or a whole-second lag, which equals the zone offset.
    - Tests use made-up zones and made-up instants.
    - The manager never logs the hand-over or the zone, and no error text from the zone read reaches the page, since it can name the zone (fact 61). The app never logs D, T, the argument, a clock reading or the local minute.
    - No screen shows UTC and local time together. The sending screen shows local time only. The diagnostics page shows UTC only, and never D (decision 4). (Deepened: replaces the DEBUG screen.)
    - No picture of the real Flipper's screen, or of the page while it is connected to the real Flipper, enters the repository: no screenshot and no photo. The diagnostics page's numbers are read and written down. Pictures come only from devfake, with a made-up clock and offset (decision 18). (Deepened: replaces "screens are recorded only from a made-up clock and offset".)
15. **The SDK is pinned by checksum and cached outside temporary folders.**
    - `flipper-apps/sdk.mk` holds the firmware version, API, URL and a SHA-256 for each archive: the SDK zip, the toolchain 39 archive, and the wheels of ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0 (ufbt asks only for "oslex>=0.1.3"). The pins, the `sdk` rule, the checker and its self-test live there once. Both apps' Makefiles include it.
    - Two folders. The archives live in `~/Library/Application Support/flipper-manager/`, which Time Machine backs up. What `make sdk` rebuilds from them lives in `~/Library/Caches/flipper-manager/`, which it skips: the `UFBT_HOME` deployed with `ufbt update --hw-target f7 --local`, the unpacked toolchain, and a fresh venv made with `pip install --require-hashes --no-deps` (G3). (Deepened: replaces one cache folder.)
    - Each download goes to a unique temporary name and is checked with `shasum -a 256 -c` on a line built from the pinned value, which refuses an empty value and a missing file. The self-test runs the real recipe on a local sample. One `mkdir` lock covers `sdk` and `fap`. A hash of the deployed tree sits in the stamp and is checked before each build.
    - `make fap` runs ufbt by its absolute path under `env -i`, with only `PATH=/usr/bin:/bin:/usr/sbin:/sbin`, `HOME`, `TMPDIR`, `UFBT_HOME` and `FBT_TOOLCHAIN_PATH`. So fbtenv neither skips the toolchain nor downloads one (fact 79).
    - S0.1 copies the hash-checked zip there first, and packs the toolchain 39 folder into an archive with a recorded SHA-256 (fact 45; owner question 17). The old venv isn't copied, because its scripts start a Python in the old temporary folder. Old folders are moved aside first, and `make fap` must still build before anything is removed. (Work: S0.1 saved Flipper's own toolchain archive instead, because the old folders were gone.)
16. **Every new kind of device step needs the owner's explicit OK, with a fresh backup first** (see origin: Dependencies). None is approved yet. Stopping Set My Watch never needs an OK.

    The kinds of step in this plan are below, with what undoes each. Steps 1-6 keep their numbers, and 7 and 8 are new. (Deepened: replaces a plain list that missed replacement builds, the manager's clock set in every sync, the rungs, unplugging, restarts and every rollback.)

    | Step | Kind of step | Units | What it covers | Rollback |
    |---|---|---|---|---|
    | 1 | Install or replace a build | D1, D1b, D1c, D2, D3; G2 | Set My Watch's release build or a variant, MD5-checked with the manager stopped. The SD reader again only if its build inputs change (G2) | With the manager stopped, `storage remove /ext/apps/Tools/set_my_watch.fap`, then the card compared with the backup's manifest |
    | 2 | Set the Flipper's clock | M1d, D2, D3, every later sync | The probe's trial sets, the manager's set in every sync, and D2's clock jump through the probe | One aligned `probe -set`, or one sync. `probe -clock` then shows a lag within 20 ms, or within half a second if decision 8 applies |
    | 3 | Transmit with the coil | D1, D2, D3 | The release build, with USB on or off | If no proof passed, the watch set to the Mac's time by hand. Its alarms back on, and every clock on S0.4's list checked |
    | 4 | Transmit inside the tin | D1 | Two tin controls and the proof, the Flipper on battery | As step 3. The owner stays at the tin, and only opening it and pressing Back, or the cap, stops the Flipper |
    | 5 | Broadcast a wrong time | D1, only if the tin fails | One receive with the fixed skew (decision 13) | A correct `probe -watch` at once, then every clock on S0.4's list checked |
    | 6 | Connect and use the wire loop | D1c, W8 | Pin 2 and GND only, connected with the app closed, the resistor measured first | The loop removed, with the app closed, at the end of every sitting |
    | 7 | Try a rung built as its own variant | D1, D1b | A `RUNG=` build: the other PA2 state, MOE keying, the exact average or hardware timing. Each with its own OK and a fresh backup | The card compared with the manifest, and the release build installed again |
    | 8 | Pull USB or restart the Flipper mid-session, `power reboot` included. The stop ladder's last-resort `power reboot` is a stop and needs no OK in any unit, but the card is still compared with the manifest after it | D2, D3 | What the manager and the page do when the Flipper goes away mid-session | One sync after any restart (fact 28). The card compared with the manifest after any crash or restart |

    - Only the coordinating session touches the Flipper, never a helper session.
    - Before each device day with a new kind of step, the coordinator makes a fresh, MD5-verified backup of the SD card.
17. **The first slice is small, and the probe starts it.**
    - The first slice is the time code (W1-W5) plus the glue with its diagnostics page (W6). It has no guide and no page. (Deepened: replaces the debug screen.)
    - For D1, the repository's probe (`cmd/probe`) measures the Flipper's clock without setting it, builds the hand-over with the tested formatter, and starts the app with RPC StartApp (M1). This is option B. A hand-made argument typed into the console is never used, because a wrong D sets the watch wrong. The one exception is `wwvb1,0,0`, typed once to see the refusal: T = 0 is never fresh, and D = 0 says nothing. (Deepened: replaces "a stale argument typed in the console".)
    - The probe gets five modes, exactly one per run: `-clock`, `-watch`, `-set`, `-stop` and `-status`. They skip today's description, picture count and console switches. Each uses one session with at most one DTR reset, and prints only lines from an allowed list: never the Flipper's name, an app path, the battery or the card. (Deepened: replaces the three flags.)
    - `-set` and `-watch` need `-approved=` with the UTC date of the owner's OK. `-watch` runs the same start checks as the manager, which M1 builds: the night window, the session-window guard, the UTC year, the firmware and the zone read. It prints how to stop and stays attached until the app ends, a `-for` limit of at most 20 minutes passes, or it gets an interrupt or a termination signal. Then it stops the app. A background job runs `probe -stop` at the `-for` limit as a second guard.
    - `-stop` works whether or not the manager runs. With the port free, it sends `loader close`, then polls `loader info` until no app runs. With the manager holding the port, it joins the page's socket as a tab and sends Back, down then up. It retries once, tries the other route, and exits with an error if an app is still open after about 10 s. Stopping never needs an OK.
    - `-status` only reads, and prints durations, never instants. It counts as a tab and turns the screen stream on, so it never runs during D1's screen-off timing.
    - The wrong-time skew (decision 13) is one other option. The other is `-stream`, which turns the screen stream on in `-watch`'s own session for D1's timing step. Both work only with `-watch`.
18. **No test depends on the process's time zone.**
    - The C tests run in the Mac's own zone and the Go tests in the committer's (fact 41). So C code never calls the C library's time-zone functions, and Go code takes its zone from an injected source.
    - The real source reads the bytes of `/etc/localtime` on each attempt and loads them with `time.LoadLocationFromTZData` under a fixed, neutral name. It keeps only the offset at one instant, never the zone's name or abbreviation. It never uses `readlink`, `time.Local` or `time.LoadLocation` with a name (fact 61). Any failure refuses with one fixed text before anything changes. Under `testing.Testing()` the real source returns an error. (Deepened: names the mechanism behind owner question 14's default.)
    - In each Go package that touches zones, a `TestMain` sets `time.Local` to a made-up zone that no test expects. Nothing else writes it, and no package-level value uses it: those are built before `TestMain` runs and keep the real zone, and a write inside a test races `time.Now`.
    - The page's tests run in the tz database's fixed +14:00 zone, not in UTC, where local and UTC reads agree and a wrong local read would pass. `web/vite.config.ts` sets `process.env['TZ']` at its top, the pool is set to `forks`, and a setup file asserts that `new Date(0).getTimezoneOffset()` is -840. The panel's tests make every local-time read throw. Playwright's top-level `timezoneId` and devfake's environment use the same zone, and devfake still injects its own made-up offset and instant. (Deepened: replaces "the page's tests pin TZ to UTC".)
    - Test offsets are made up and are not US whole hours. The list is the same everywhere: +05:45, -03:30, -09:45, +14:00, -12:00 and 0. The page's tests can't run in the zones that aren't whole hours, because Node and WebKit ignore offset-only and POSIX zone strings (fact 63). So the page and browser tests use the tz database's fixed +14:00 zone, never UTC, and each first asserts its offset.
19. **Tests from the start, at the SD reader's strictness** (see origin: R21).
    - Test-first, with each red-green cycle logged.
    - 100% of lines, functions, regions and branches in `core/` and `flipper/`.
    - The sanitizers, the 32-bit check and mutants for both core and glue.
    - Each app has its own fakes. The watch app's fakes refuse every misuse that crashes or misleads the real firmware (Test and Coverage Strategy).
20. **The ladder, if the plain signal fails.** D1 stops at the first rung that sets the watch. Each rung is one of the closed set, built as its own variant where it needs other code (decision 4). Switching means one stop, a reinstall if the build changes, then a new start with a fresh hand-over, and only on the owner's go. The rows apply in this order. (Deepened: two rows added in front, and one at the end.)
    - **The receive didn't start, or the watch was recovering:** fix the watch and repeat. Climb no rung.
    - **GET with a wrong date, hour or minute:** stop. No new start until the cause is found.
    - **The watch shows a level but ends with ERR:** first place the watch farther away, toward 0.5-0.7 × d_level, then unplug USB, as a noise test, then the other PA2 state, then the exact 60 kHz average (D1b). MOE keying is only a comparison. Before blaming overload, suspect the watch's orientation, the real station or the sounds: full on-off keying still decodes when a front end clips. With sounds on (the release build), mute first. (Deepened: replaces the other carrier and keying with the pin held low (OSSI).)
    - **The watch shows no level at any placement:** the wire loop (W8, D1c), with its own OK (owner question 8). This row applies only when neither placement family, upright or flat and offset, shows a level in a far-to-near sweep with the release carrier, the other PA2 state and the exact average. That one trigger holds everywhere. The loop is likely weaker than the coil (fact 75). (Deepened: replaces a trigger that named neither placement family nor the rungs before it.)
    - **The diagnostics page shows edges later than WR12's 8 ms, or missed edges:** hardware timing, then D1b. (Deepened: replaces "the debug screen shows edges more than 5 ms late".)
    - **The control succeeds and the tin, after two controls, doesn't block:** the wrong-time broadcast, with its own OK (decision 13).

    A rung that needs new code ends the sitting. That code is written test-first before the next sitting.

### Research Insights

**Best practices**

- Decision 11: two firmware facts shape the stop. A put with a timeout of 0 into a full queue returns an error and the event is lost, yet the signal callback still returns true and `loader close` prints "was closed"; a static atomic flag, set before the best-effort post, can't be lost. And the loader joins only the app's main thread, then ends insomnia and frees the FAP image, so a keying thread still alive at that point runs freed code; the UI thread joins it first. Sources: firmware `furi/core/message_queue.c:83-87`; `applications/services/loader/loader_cli.c:100-103`; `applications/services/loader/loader.c:754, 762-767`.
- Decision 15: a plain `ufbt` lets the caller's environment steer the build. `FBT_NOENV` skips fbtenv, an exported prompt that contains `[fbt]` skips its PATH setup, and ufbt sets `FBT_TOOLCHAIN_PATH` only when it is missing, then sources fbtenv and runs `python3 -m SCons`. Under `env -i` none of these leaks in, and the fixed list points `FBT_TOOLCHAIN_PATH` at the cache's toolchain. Sources: SDK `scripts/toolchain/fbtenv.sh:79-81, 107-110`; ufbt 0.2.6 `ufbt/__init__.py:75, 102`.
- Decision 18: `time.LoadLocationFromTZData` loads `/etc/localtime`'s bytes under any name and ignores TZ. The file is a world-readable TZif2 file, so no admin rights are needed. `systemsetup -gettimezone` needs them, prints a refusal and still exits with status 0, and `readlink` returns the zone's name. Sources: Go 1.26 `src/time/zoneinfo_read.go:118`; a run of `systemsetup -gettimezone` without admin rights.
- Decision 18: Vitest's docs say a TZ set in a setup file or a test has no effect in the `threads` and `vmThreads` pools, while one set at the top of the config works in every pool. Written as `process.env.TZ`, it fails `tsc` with TS4111 under the page's settings, hence `process.env['TZ']`. Sources: https://vitest.dev/guide/common-errors; `web/tsconfig.json:11, 25`.

**Implementation details**

- Decision 4: the fake `tim_read_start` computes ARR and the compare value as the device does, in single precision with truncation. 59,981.0f gives ARR 1,066 and compare 533, and 59,981.3f gives ARR 1,065 (60,037.5 Hz). Any request above about 59,925.1 Hz and at most 59,981.2558 Hz gives ARR 1,066. Sources: firmware `targets/f7/furi_hal/furi_hal_rfid.c:182-202`; SDK `sdk.opts`.
- Decision 4: with only CH1N enabled at default polarity, the pin follows OC1REF, which a compare value of 0 holds low. A write of 533 turns the carrier on within at most 534 counts (8.3 µs), since preload is off. ST's errata list no timer-output problem outside toggle mode. Sources: RM0434 Rev 16 Table 177 p. 784, pp. 733, 740; firmware `furi_hal_rfid.c:426`; ES0394 Rev 18 §2.10.2 p. 23.
- Decision 4: the exact average's interrupt. `furi_hal_interrupt_set_isr` is exported. Its vector, `FuriHalInterruptIdTim1UpTim16`, is shared with TIM16, the speaker's timer, so the handler checks TIM1's own update flag. A second `set_isr` fails a `furi_check`, and so does an enabled interrupt with no handler. Start: preload on, repetition counter, handler set, update interrupt on. Stop: update interrupt off, handler cleared, carrier off, timer stopped. Sources: SDK `targets/f7/api_symbols.csv:1489`, `targets/f7/furi_hal/furi_hal_interrupt.h:16`, `lib/stm32wb_hal/Inc/stm32wbxx_ll_tim.h:1631, 1801`; firmware `furi_hal_interrupt.c`.
- Decision 4: the firmware's own 125 kHz reader keeps PA2 low with the field on, while its send-only writers release it ("do not ground the antenna"). Nothing shows which state suits a 60 kHz beacon, so the default follows the writers and the other state is a build variant. Sources: firmware `targets/f7/furi_hal/furi_hal_rfid.c:141-143, 174-180, 185`; `lib/lfrfid/tools/t5577.c:16-21`; `lib/lfrfid/tools/em4305.c:58-63`.
- Decision 5: the parser's traps differ between the Mac and the Flipper. On the Mac `long` is 8 bytes and `char` is signed; for thumbv7em `long` is 4 bytes and `char` is unsigned. So `strtol` saturates after 2068-01-19 on the Flipper only, `strtoul` accepts a minus sign, and `strint` accepts leading spaces and a sign. A `uint32_t` digit loop wraps 5,145,877,696 to 850,910,400 with no sanitizer report, so a T 2^32 too large could pass as fresh. Contract rows therefore sit at 2,147,483,647 and 2,147,483,648, 3,155,759,999 and 3,155,760,000, 4,294,967,295 and 4,294,967,296, and a fresh T plus 2^32. Sources: SDK `targets/f7/api_symbols.csv:3466, 3472, 3474`; `lib/toolbox/strint.h:38-42`; C11 §7.22.1.
- Decision 8: the set's own bracket rests on the set's order. RPC SetDateTime writes the RTC inside one critical section, which waits for RSF before it ends, and only then encodes its OK. Counting restarts about 122 µs after init mode ends. Sources: firmware `applications/services/rpc/rpc_system.c:149-175`; `targets/f7/furi_hal/furi_hal_rtc.c:77-80, 226-231, 395-428`; RM0434 Rev 16 p. 991.
- Decision 9: the edge wait as a loop. `left = (int32_t)(deadline - tick)`. If left is above 1, wait on the flags with a timeout of left - 1 ticks, and on any return but STOP read the tick again. The last tick goes by `furi_delay_until_tick(deadline)`. If left is between -L and 0, where L is the small lateness tolerance, key now and record the lateness. Below -L, the edge is missed. The wait reads its start tick once, so each unwanted wake shortens the rest by the whole time since the call. The header says milliseconds, but the unit is ticks. Sources: firmware `furi/core/thread.c:559-627`; SDK `furi/core/base.h:13, 21-24`, `furi/core/thread.h:440-444`.
- Decision 9: six reads, because reads one tick apart see a sub-second step only if they span 3.906 ms. Four reads (3 ms) miss it 23% of the time, and wake jitter can shrink five reads' span below 3.906 ms. Under insomnia the idle path only runs WFI, where SysTick keeps counting. Sources: firmware `targets/f7/furi_hal/furi_hal_os.c` (the idle path); RM0434 Rev 16 p. 146.
- Decision 9: fact 29's frozen read holds only while BYPSHAD is 0. Firmware 1.5.1 never sets it, but RTC_CR survives a system reset, so the app refuses at the start, with a plain text, if `LL_RTC_IsShadowRegBypassEnabled` says it is set. Sources: RM0434 Rev 16 pp. 976, 987; SDK `lib/stm32wb_hal/Inc/stm32wbxx_ll_rtc.h:948`.
- Decision 9: High priority is 17, the same as the Bluetooth event thread, and time slicing is on. Bluetooth traffic can delay a keying wake by a tick, so Bluetooth off is a precondition of D1's timing. Sources: SDK `furi/core/thread.h:33-43`; firmware `targets/f7/ble_glue/ble_event_thread.c:94`.
- Decision 10: the GUI keeps a whole press with the ViewPort that got its Press, and RPC keys arrive marked as software, with per-key counters, before the reply. A stop on Short or Long can't meet WR13's 0.2 s for a held button, and the stopping press's trailing Short and Release would close an Ended screen that exits on Back. Sources: firmware `applications/services/input/input.c:13-14, 131-153`; `applications/services/gui/gui.c:310-315`; `applications/services/rpc/rpc_gui.c:217-238`.
- Decisions 10 and 17: each time the manager's keys start, they first release all six keys, and `Down` does nothing while keys are paused, as they are during the clock step. So the app ignores lone Releases, and `probe -stop` through the page's socket needs its retry. Source: this repository's `internal/device/keys.go:70-81, 108-116`.
- Decision 11: the speaker's timer is TIM16 at a prescaler of 500 (128 kHz), with autoreload 128,000/f - 1, truncated, and a duty of half the volume cubed. At full volume the 4,000 Hz tone's 15th harmonic is about 48 dB down, and about 27.5 dB at volume 0.5 or lower. 2,000 Hz's 30th is about 33.5 dB down at any volume, and 1,000 Hz's 60th about 40 dB. The notes B6 and B7 land on 2,000 and 4,000 Hz. The speaker's field at 60 kHz is a guess, so D2 compares receives with the sound on and muted. Sources: firmware `targets/f7/furi_hal/furi_hal_speaker.c`; `applications/services/notification/notification_messages_notes.c`.
- Decision 15: the wheels' SHA-256 for `sdk.mk`: ufbt-0.2.6-py3-none-any.whl `ee3b5788b4034694aea594fd44777eab4049968d94c5f39ad93df8b05d8c8849`, oslex-2.0.0-py3-none-any.whl `f1c2944072aafcb06b6ee8a6c018d9ebb8a7f43d7cf0b6630b4f5d7be45f6ae4`, mslex-1.3.0-py3-none-any.whl `c7074b347201b3466fc077c5692fbce9b5f62a63a51f537a53fbbd02eff2eea4`. oslex 2.0.0 asks for "mslex<2,>=1.3.0". Sources: https://pypi.org/pypi/ufbt/0.2.6/json; https://pypi.org/pypi/oslex/2.0.0/json.
- Decision 15: toolchain 39 holds 19,592 files, about 1.18 GB, with its own Python 3.11, SCons 4.7.0 and arm-none-eabi-gcc 12.3.1. On the owner's Mac, `tmutil isexcluded` reports `~/Library/Caches` excluded and `~/Library/Application Support` included, so the backups hold the archive, never the unpacked folder. Sources: the unpacked toolchain 39 folder; `tmutil isexcluded`.
- Decision 16: every rollback has a console command in 1.5.1: `storage md5` and `storage remove`, `loader close` and `loader info`, and `power reboot`. `loader close` prints "was closed" before the app has ended (fact 51), so each stop is confirmed by `loader info` saying that no application is running. Sources: firmware `storage_cli.c:563, 598`; `loader_cli.c:34-41, 95-104`; `power_cli.c:88`.
- Decision 17: today's probe prints the Flipper's name and firmware and every app path, and listens only for an interrupt. The new modes skip that description, and `-watch` must also stop the app on a termination signal, which a timed-out command receives. Source: this repository's `cmd/probe/main.go:35, 99, 118-121`.

**Edge cases**

- Decision 2: a mutant's copy takes only `core/*.[ch]`, flat `tests/*.[ch]`, `flipper/*.[ch]` and `tests/fake_sdk`, then builds every file in one compiler call. A `tests/` subfolder would be missing from every copy. Of the reader's 485 patches, 476 change one `.c` file, and every one touches only `core/` or `flipper/`. Source: this repository's `flipper-app/tests/mutant.sh:18-21, 30`.
- Decision 6: a driver edge asymmetry of only 0.3% already gives a 120 kHz line 15-19 dB below the fundamental, so a compare value of 532 against 533 matters little. A 1/3 duty would remove the 3rd harmonic but put a strong 120 kHz line next to the tuning, so software can't fix the harmonics. Source: the Fourier series of a rectangular wave; likely, unmeasured.
- Decision 6: the loop's current peaks at about 10 mA at its 330 Ω floor (3.3 V / 330 Ω), with about 4.5 mA of DC (fact 75). 33 Ω would draw roughly 40-50 mA, 2-3 times the pin's 20 mA absolute maximum. Source: DS11929 Rev 18, absolute maximum ratings; likely.
- Decision 9: two anchors of at most 2 ms each, plus a tick-to-RTC gap of at most 550 ppm (the 32.768 kHz crystal's ±500 ppm and the 32 MHz crystal's 50 ppm), give about 4.6 ms between anchors a second apart, or 5.6 ms with a lost tick. A foreign set that restarts the fraction shifts the second by a uniform 0-1 s: a ±50 ms window lets 10% of such sets through, and ±10 ms 2%. Sources: DS11929 Rev 18 Table 54 p. 118, Table 57 p. 120.
- Decision 13: inside the tin the walls change the field at the watch by only about ±0.3-3 dB, but a small tin puts the watch within 5-10 cm of the coil, 40-100 dB over its threshold. So the tin is sized from D1's open-air distance, or the level is lowered inside: turning the watch's bar 5-10 degrees from a null gives 15-21 dB less. Sources: the field and tin models (facts 70-72); likely.
- Decision 15: with macOS's GNU Make 3.81, a recipe that compared a missing tool's output with a misspelled variable accepted a wrong file and exited 0. `shasum -a 256 -c` exits 1 for an empty hash and for a missing file. Source: a scratch run of both on the owner's Mac.
- Decision 20: full on-off keying is safe for AM receivers. An average-following gain control sees a minute of on-off only 0.7 dB lower than WWVB's 17 dB code, clipping in an overloaded front end can't fill a true gap, and the drop is seen 0-23 ms sooner than a 17 dB drop (the model is fitted to the T4225B's drop delay of 45-80 ms). Source: a receiver model; likely.

**Performance**

- Decision 2: in the reader's last full run, 481 mutants took 131.8 s in about 509 s of slot time: about 202 s building and 307 s running. Each mutant rebuilt 18-19 files, and `run.c` ran all 238 tests after a failure. Re-timed: a core build 0.33 s plus its run 0.65 s, one file plus the link 0.05 s; building once was 4.3 times faster on 21 sample mutants. Sources: this repository's `flipper-app/tests/mutant.sh:30-31`, `flipper-app/Makefile:38, 170`; file times of that run.
- Decisions 4 and 20: the exact average's spectrum, computed for a cycle of 3 × 100 periods. The phase wanders at most 0.39 rad, the main line drops 0.06 dB, and the first sidebands at ±200 Hz are about 22 dB down before the watch's filter and about 55 dB after. A repetition counter of 49 moves them to ±400 Hz, about 28 dB down. Removing the 18.7 Hz filter loss likely grows the reach 1.6-2.5 times. Source: computation; likely.

**References**

- Decision 3: DS11929 Rev 18 Table 54 p. 118 gives the 32 MHz crystal 50 ppm for Bluetooth, and the firmware puts one fixed trim (0x26) on every unit, so every carrier, the exact average included, is within about ±3 Hz. ES0394 Rev 18 §2.2.6 p. 10 and §2.2.15 p. 12 list the OK (PH3) and Back (PC13) lines as disturbing the 32.768 kHz crystal (fact 83). Sources: as named; firmware `targets/f7/furi_hal/furi_hal_clock.c:35`.
- Decision 12: NIST's words: "Most clocks only decode the signal once per day, but some do it more often (for example, every 6 hours)." Source: https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/help-wwvb-radio-controlled.

## Requirements (WR ids, so they don't clash with V1's R1-R17 or the SD reader's SR1-SR16)

WR1-WR22 restate the brainstorm's R1-R22 in the same order, with what research changed (see origin: Requirements). WR23-WR26 are new. Five terms get a one-line definition in the requirement named after each: latest end (WR5), attended and reliable (WR9), first carrier (WR10) and sitting (WR18).

**Starting a sync from the Mac**
- **WR1 (R1).** The page has a "Set my watch" action.
  - If another app is open, it asks before closing it, as other launches do.
  - If Set My Watch itself is open, it asks: "Set My Watch is already open on the Flipper. Start a new sync? If it's sending now, it stops, and your watch's receive must start again." (Deepened: replaces "Set My Watch is open. Start it again? If it is sending, your watch's receive must start again.") The confirm message carries a `restart` flag for this question, so the page never falls back to "Close Set My Watch?" and its line about unsaved work. A yes closes the app, then sets the clock and starts it fresh. The manager never only brings it to the front, as it does for other apps (fact 39). The watch status ends as soon as the manager closes the app (WR5).
  - Any other launch while a watch status is held asks first, through a second flag: "Set My Watch is sending. Closing it ends the sync, and your watch's receive fails."
- **WR2 (R2).** The manager sets the Flipper's clock to the Mac's local time on the second, then measures the lag of the Flipper's second edge and the uncertainty of that measurement.
  - It goes on when the lag is within 20 ms and the uncertainty within 10 ms. These are the starting bounds; M1d fixes them from measurements. An attempt ends as soon as both hold; with a short round trip, that is after the first edge.
  - The uncertainty is never below half the shortest round trip. With one clock request in flight and polls sent back to back, it is about 1.0 × the shortest round trip after one edge and 0.75 × after three. So the manager refuses with "USB too slow" when the shortest round trip is above about 12 ms (Deepened: corrects the earlier 20 ms). M1d measures the round trip, and the two numbers move together.
  - Otherwise it tries again, up to four attempts in all. Then it says so and doesn't start the app. An attempt that needs all three edges takes about 3.3-4.5 s, so four take at most about 13-18 s (Deepened: corrects "about 12 s"). The night check counts 18 s (WR25).
  - The app always keys from the measured lag, so the start error is the uncertainty, not the lag.
  - If a set doesn't restart the fraction of a second, decision 8 applies. M2 builds only the branch that M1d finds. On a build without decision 8's branch, a set that keeps the old phase ends in clock_unconfirmed, and nothing is sent.
- **WR3 (R3).** The manager then starts the app with the hand-over (decision 5).
  - It reads the Mac's time and zone once per attempt, the zone from the Mac's Date & Time settings (owner question 14). It reads the bytes of `/etc/localtime`, which those settings set, loads them under a fixed neutral name, and keeps only the offset at that instant, never the zone's name or abbreviation. It never uses readlink, `time.Local` or `LoadLocation(name)`: Go follows `TZ`, loads `time.Local` once and falls back to UTC silently (fact 61).
  - On any failure it refuses with one fixed text, as a WR25 check, before anything changes on the Flipper. It never falls back to UTC, and no error text from the zone read reaches the message's detail, since Go's error names the zone. The default reader returns an error under `testing.Testing()`, so no test reads the Mac's zone.
  - The zone is never logged, stored or written to the repository, and neither is the offset.
- **WR4 (R4).** If Set My Watch isn't installed, the page says so at once, before any clock set, and says how to install it.
  - The page finds the app by its `needsTime` flag in the app list, as it finds the SD reader by `lends`. While the list loads, the button is aria-disabled. Once the list is read without such an app, the page shows "Set My Watch isn't installed" with a link to the guide. (Deepened: the manager sends no app_missing for an unlisted path, WR24.)
  - If the Flipper won't start it, the page says why. If the Flipper's firmware differs from the pinned 1.5.1, it says that; WR25 checks this before anything changes. A status 16 on 1.5.1 gives start_failed, which says to restart the Flipper. (Deepened: replaces "If memory is short, it says that": RPC gives no reason, so the memory check and its text go.) It never says to rebuild for other firmware.
  - With no SD card, it says so. Status 15 still goes through the check for a missing app or card.
  - `docs/setup.md` warns: "Set My Watch runs only on firmware 1.5.1. Don't update the Flipper's firmware, in qFlipper or the phone app, until this project supports the new version. Flipper may no longer offer 1.5.1."
- **WR5 (R5).** During a session the page shows:
  - what the manager did: the clock set, and the match in milliseconds, rounded up from the lag plus the uncertainty;
  - the receive instruction, then "When your watch shows GET, click Stop sending.";
  - a countdown to the next minute, and the time left;
  - the live screen;
  - a Stop control.

  The countdown and the time left are computed in the browser from fixed UTC instants in the state, not from a state pushed every second. The page shows no clock times (owner question 5). The status survives a page reload and a reconnect.

  The state carries `watch`, an object or null: `startedAt`, in whole Unix milliseconds, when StartApp's reply arrived (null before), `latestEndAt`, and `withinMs` for the match. Latest end: one value computed from T, the Mac's instant of T plus the 30 s freshness window, the wait for OK on the Flipper (about 60 s, owner question 19), 2 s until the first carrier and the 20-minute cap, all taken from `contract.h`. The countdown shows 60 at second 0, by the same rule as the Flipper's. The time left is startedAt + 20 min + 1 s - now, rounded as the Flipper rounds, and shows only once startedAt is known. latestEndAt only hides the panel.

  (Deepened: the status's lifecycle.) The status is a field of the manager's Service, like the lent card, and is copied into every state the manager builds. It ends only when the Mac's clock passes latestEndAt, a check while connected finds no app open, an open-app answer takes over 300 ms (an app has loaded since), the manager itself closes or relaunches Set My Watch, or a new start replaces it. It never ends on a connection end, a phase change or zero tabs, so it survives an unplug, a Mac sleep, 30 s with no tab and a session error. It never ends on "another app is open" either, which the Flipper's yes-or-no answer can't show. At a reconnect, the manager asks `loader info` once and keeps the status only if Set My Watch is the open app. A switch to another app between two checks goes unseen.

  Stop is aria-disabled unless the Flipper is ready and the screen live, with the hint "Press Back on the Flipper to stop". After a click it says "Stopping"; if the status is still there 4 s later: "The Flipper hasn't stopped yet. Press Back on the Flipper." While the Flipper isn't connected, the panel keeps the countdown and the time left, hides Stop, and says: "The Flipper isn't connected. If Set My Watch is still sending, it stops by itself within N min. To stop it now, press Back on the Flipper." The panel never infers "sending" from "an app is open": "The Flipper's screen shows whether it is sending." When a shown panel goes away while the Flipper stays ready, the page says "Sending has stopped." once, then "If your watch showed GET with today's date, it's set. If not, see If the watch shows ERR in the setup guide." It stays quiet if this tab sent Stop, a restart is running, or the Flipper is no longer ready.

**Research Insights:**

- **Best practices**
  - WR5: The countdown and the time left get role=timer, labelled "Seconds to the next minute" and "Time left", outside every role=status region. The page already has five such regions (web/index.html:19, :31, :43, :61; web/src/messages.ts:13), and a timer inside one would be read out each second (https://www.w3.org/TR/wai-aria-1.2/#timer).
- **Implementation details**
  - WR1: The page words every question from Confirm's closeApp, openName, takesUSB and lends (web/src/dialog.ts:85-100; internal/device/state.go:122-129). The open app's name is shortened, and names aren't unique (internal/device/tabs.go:190; internal/device/state.go:91), so the page decides by the flag, never by name; a dialog test checks that the flag wins over closeApp.
  - WR2: Each poll's lower stamp is taken just before `conn.Write`, after the write turn (internal/usb/stream.go:190-213), and its upper stamp when the reply is decoded. Fakes cover a reply that arrives before Write returns and a goroutine held 2 ms after Write.
  - WR3: Go loads `time.Local` once (Go 1.26 src/time/zoneinfo.go:88-97), takes TZ first and falls back to UTC without an error (src/time/zoneinfo_unix.go:28-69), and LoadLocation's error ends with the zone's name (src/time/zoneinfo_read.go:568). The message detail is `err.Error()` (internal/device/messages.go:350), hence the fixed text. `systemsetup -gettimezone` needs an administrator and `date +%z` follows TZ, so neither replaces the file read.
  - WR5: The lent card already lives in the Service and outlasts the same events (internal/device/lend.go:118, :168). The status is copied at each of the five places that replace the whole State (internal/device/service.go:25, :52, :67, :219, :551). The open-app check returns only a bool (internal/session/requests.go:66-80), and any key press clears the open app's name (internal/device/tabs.go:323-329).
- **Edge cases**
  - WR3: A wrong zone would shift the Flipper's clock and the night window by its error while every frame stays right, since UTC is the reading minus D either way. Only the zone check catches it.
  - WR5: The Flipper's cap counts from its first carrier, which waits for the OK key on the Flipper, up to about 60 s after StartApp's reply. So the page's time left can reach 0 up to a minute before the Flipper stops. The panel stays until latestEndAt, and the N in the disconnected text counts to latestEndAt.
  - WR5: Chrome can limit a hidden tab's chained timers to one wake-up a minute (https://developer.chrome.com/blog/timer-throttling-in-chrome-88), so the countdown is drawn from `Date.now()` and the state's instants, never by counting, and drawn again at once on visibilitychange.
- **Performance**
  - WR2: Simulated, with the Flipper's read anywhere between send and reply: within four attempts about 99% of syncs pass at a 12 ms shortest round trip with 0.3 ms jitter (80% with 2 ms), 54% (27%) at 16 ms and 9% (6%) at 20 ms. At 2 ms, one edge gives an uncertainty of 10 ms or less in 93-100% of attempts.
  - WR2: At the Flipper's log level Debug, each Ping, GetDatetime and SetDatetime logs a line (firmware applications/services/rpc/rpc_system.c:21, :124, :153) that busy-waits on the serial port, 33-36 ms at 9,600 baud (fact 82). Troubleshooting names both settings, Log Level and the baud rate. A connected phone app shares the same busy mutex (fact 50).
  - WR2: If decision 8's branch is ever built, the phase is unknown before the first edge. One poll every 50 ms until then, and back to back around the next two, needs a median of 26 polls (at most 46) instead of 189 (at most 381) at a 2 ms round trip, with the same 2.5 s end (simulated).

**Never a wrong time**
- **WR6 (R6).** The app sends only with a valid, fresh hand-over from that start.
  - Opened from the Flipper's menu, it says that a sync starts on the Mac and sends nothing. The same goes for an argument that is malformed, stale or of another version. Each case shows its own text. Fresh: T is at most the Flipper's reading, and at most 30 s older than it.
  - It also refuses before the coil starts when the firmware isn't 1.5.1 (`version_get_version`), the RTC's prescalers aren't 127 and 255, the session window touches the night window, contains the end of 30 June or 31 December UTC or leaves 2026-2099 (WR11, WR23), the coil is busy (TIM1's bus already on), or the RTC's shadow registers are bypassed (WR8). One glue test per refusal shows that `read_start` never runs and that reason's text appears.
  - (Deepened: replaces "Starting it from the console with an argument is a developer path, used only in D1 through the probe".) D1 starts the app with the probe's RPC StartApp and the tested formatter's hand-over (decision 17). `loader open` in the console does pass text after the app's name as the argument (fact 39), but the only argument ever typed there is `wwvb1,0,0`: T = 0 is never fresh, so it checks the refusal on the device.
  - The argument isn't authenticated. WR9's OK on the Flipper guards against a start the owner didn't make.
- **WR7 (R7).** The app never treats the Flipper's clock as UTC. Every UTC instant is the clock's reading minus D.
  - T is the floor of the Flipper's reading, its local fields counted as seconds since 2000-01-01 as if they were UTC.
  - The app never logs D, T, the argument, a clock reading or the local minute, in any build. A symbol scan refuses the C library's time functions and the two exported local-time helpers, `furi_hal_rtc_get_timestamp` and `datetime_datetime_to_timestamp`.
- **WR8 (R8).** The app checks every second that the clock moved by one second, within 10 ms, measured on the tick (Deepened: replaces 50 ms).
  - The window assumes each anchor meets its 2 ms budget: six RTC reads one tick apart near 900 ms of each second, each stamped in the same critical section with `furi_get_tick()` and `SysTick->VAL`, plus one tick if the SysTick interrupt is pending. The cycle counter is never used (fact 56). D2 reads the worst anchor spread on the diagnostics page.
  - A sub-second count above 255 counts as a clock change.
  - On a jump it stops sending at once and says why. A clock that stops moving gets its own text: "The Flipper's clock stopped." Next: restart the Flipper and sync again, with no promise that the restart fixes it.
  - At the start the app refuses if the RTC's shadow-register bypass (BYPSHAD) is set, because fact 29 holds only while it is off.
  - A restart ends the session, and a new sync from the Mac is needed, because every boot likely shifts the clock's second (fact 28).
- **WR9 (R9).** The app sends only in a session that the owner started and attends. Attended: the owner stays with the Flipper until the watch shows GET or ERR, or the cap ends the session, and stops it at GET.
  - The carrier starts only after OK is pressed on the Flipper itself (the key's source is HARDWARE, fact 81), within about 60 s of the start. The screen says "Press OK on the Flipper to start sending" (owner question 19, default yes). If the owner answers no, the reverse rule applies: no script or agent ever sends a launch of Set My Watch.
  - Transmit rule 10: no new transmission starts without the owner's go. There is no scheduled, repeated or automatic start, by the page, a script or an agent. After a stop, an ERR or the cap, only the owner's explicit go starts again, rung switches included. The manager's single relaunch after status 17 comes before any carrier and stays allowed.
  - (Deepened: replaces "The coil sends at the farthest placement that D1 found reliable".) The coil has one level (decision 6), so the watch's placement doesn't change what reaches other clocks. For the coil, R9 is met by time and distance only: short attended sessions, the night rule, and other clocks beyond 10 × the reach. The guide's placement is chosen to be reliable, in the middle of the working range, never at its edge. Reliable: 2 GETs in 2 receives. D1 puts it at about 0.5-0.7 × `d_level` (where the watch's level first rises above the control's baseline) where the control fails and S0.5 is no, and about 0.3 × `d_level` where the station is heard; otherwise the reach is recorded as unknown (owner question 13). The wire loop sends with the largest resistor that worked.
  - Two levers lower the field outside: unplugging USB after the start, if D1 shows a shorter reach without it, and the closed tin as an outward shield, as D1's two tin controls measure it.
  - Other radio clocks stay out of the room, farther than 10 × the reach, never just behind a shared wall (WR16, decision 6). The reach is the larger `d_max` (the farthest distance with a level) of the USB-on and USB-off runs with the carrier that ships, measured again after any carrier change. Until it is known, other clocks stay at least 10 m away (Deepened: was 5 m).
  - In D1, the probe's `-watch` stays attached with a `-for` limit, and a background job runs `probe -stop` at that limit (owner question 12).

**Research Insights:**

- **Best practices**
  - WR9: 47 CFR 15.15(c) asks for the least field strength needed, which is about emission. The coil's emission doesn't change with where the watch sits, so a farther placement lowers only the field at the watch. Stopping at GET rests on 15.5(b), no harmful interference.
- **Implementation details**
  - WR6: The manager's console start sends only `loader open "<path>"` (internal/console/console.go:277-291), while the firmware passes any text after the quoted name to the app (applications/services/loader/loader_cli.c:46-79). A console start of Set My Watch therefore always lacks its hand-over.
  - WR6: The parser is a hand-written loop over unsigned char with '0'-'9' comparisons, never `strto*`, `atoi`, `sscanf` or `ctype`, and T accumulates in 64 bits. A 32-bit loop would wrap 5,145,877,696 to 850,910,400, noon on 2026-12-18 by the Flipper's clock, a fresh-looking reading today (computed). Boundary rows: 2,147,483,647 and 2,147,483,648; 3,155,759,999 and 3,155,760,000; 4,294,967,295 and 4,294,967,296; a fresh T plus 2^32.
  - WR7: The SDK exports two helpers that turn local date fields into seconds since 1970 (SDK targets/f7/api_symbols.csv:947, :1638; firmware lib/datetime/datetime.c:10), so the symbol scan refuses both. At a start the firmware logs only names, paths and ids, never the argument (applications/services/rpc/rpc_app.c:132, :178; applications/services/loader/loader.c:421, :513, :535). The fake FURI_LOG fails a test whose lines hold D, T or a clock field.
  - WR8: Two anchors 1 s apart differ by at most about 5.6 ms: 2 × 2 ms, plus 0.55 ms from the two clocks' rates (LSE ±500 ppm, ST DS11929 Rev 18 Table 57 p.120; HSE ±50 ppm, Table 54 p.118), plus 1 ms for a lost tick; about 2.6 ms with 1 ms anchors and no lost tick. A foreign set that restarts the fraction lands within ±50 ms of the old phase 10% of the time, within ±10 ms only 2%. Tests run at 550 ppm, a shift of 20-30 ms must stop the session, and a mutant that widens the window to 50 ms must fail.
  - WR8: The cycle counter stops in Sleep unless the Debug setting is on (RM0434 Rev 16 p.1393) and wraps every 67.1 s (p.1417). 1.5.1 sleeps with WFI between ticks (firmware targets/f7/furi_hal/furi_hal_os.c:169-172), while SysTick runs on in Sleep (RM0434 Rev 16 p.146).
  - WR9: The key's source is the guard. The Flipper's own buttons are HARDWARE (firmware applications/services/input/input.c:39, :133), RPC keys are SOFTWARE (applications/services/rpc/rpc_gui.c:223), and the console's `input send` leaves the source unset (applications/services/input/input_cli.c:53, :94), but the console needs the serial port, which the manager holds while it runs. Without that OK, any client that sends the manager's Host and a matching Origin joins /ws as a tab (internal/web/server.go:101-113; internal/web/socket.go:38-41) and can answer its own question (internal/device/tabs.go:389-409).
- **Edge cases**
  - WR7: With a made-up offset of -03:30, a flipped sign on D sends UTC minus 7 h with the same minute and second (computed). Only a check that includes the hour catches it: the example rows' expected arguments, and D1's go gate (WR19).
  - WR8: A sub-second count above 255 occurs only after a shift, and then the time and date read one second ahead (RM0434 Rev 16 p.997). RTC_CR, which holds BYPSHAD, survives a system reset (p.987), and 1.5.1 only reads the bit (firmware targets/f7/furi_hal/furi_hal_rtc.c:226-231), so a value another program left stays until the start refuses it.
  - WR8: If the 32.768 kHz crystal fails, the RTC loses its clock (RM0434 Rev 16 p.201); 1.5.1 resets the Flipper only when the crystal's security system fires and the crystal isn't ready (firmware targets/f7/furi_hal/furi_hal_interrupt.c:270-280). ST's errata list the OK (PH3) and Back (PC13) lines as disturbing the crystal when they toggle (ES0394 Rev 18 §2.2.15 p.12, §2.2.6 p.10), so D2 presses OK 20 times in a minute and compares the tick-to-RTC rate with a quiet minute.
  - WR9: Where the station is heard, the Flipper's carrier, 18.7 Hz off 60 kHz, beats with it: at 10 dB above the station after the watch's filter the envelope swings 0.68-1.32, at 20 dB 0.90-1.10 (fact 73). The near field falls 60 dB a decade, so 0.3 × `d_level` is at least 31 dB over the threshold, and 0.5-0.7 × `d_level` is 9-18 dB over it.

**Transmitting**
- **WR10 (R10).** The app sends the time code minute after minute.
  - It starts at once, even in the middle of a minute: the first edge comes at the next UTC second after the start, with that minute's bits. (Deepened: the start is the OK on the Flipper, WR9; until then the carrier stays off.)
  - First carrier: the first rising edge, when the carrier first comes on, 0.2-0.8 s into the first second sent. The cap counts from it (WR13).
- **WR11 (R11).** Each frame carries UTC, with the DST bits and the leap-year bit right for its UTC date (fact 3).
  - The leap-second warning is 0, and DUT1 is +0.0 (fact 5). The real station likely sends DUT1 -0.2 from about February 2027; V1 still sends +0.0.
  - The DST rule is one replaceable function. Its checks compare from 2007 only, when the US rule last changed (15 U.S.C. 260a).
  - The app sends only for UTC years 2026 to 2099.
  - (Deepened: replaces "A session never includes the last minute of 30 June or 31 December UTC" and the stops it implied.) The manager and the app both refuse a start whose session window, from the start to its latest end, contains the end of 30 June or 31 December UTC or leaves 2026-2099. So a leap second can't fall inside a session, and nothing stops mid-session for one. That refuses about 22 minutes, twice a year. The manager's text gives a duration ("Try again in N minutes"), never a clock time. The dates and the range live in `contract.h`.
- **WR12 (R12).** The edges stay locked to the hand-over's time for the whole session.
  - Each falling edge comes within 8 ms of the instant the hand-over defines on the Flipper's clock: 2 ms for the anchor, 1 ms for the tick and 5 ms for the wake (Deepened: replaces 5 ms). The diagnostics page counts lateness from the edge's instant, so it tests this bound.
  - The clock's own drift from the Mac is measured in M1d, in a run of 3 hours or more in one boot. The end check: "the clock's offset from the Mac changes by at most 25 ms in 20 minutes (about 21 ppm)" (Deepened: replaces "About 24 ms is expected"). At 20 ppm the drift reaches 24 ms only at the cap; at a typical lock 2-10 minutes in, it is 2.4-12 ms. The Flipper-side timing budget totals 42 ms.
  - The tick's drift never adds up, because the schedule moves to the RTC every second.
- **WR13 (R13).** A session lasts at most 20 minutes from its first carrier, the same for every watch (owner question 3).
  - A tone warns one minute before the end.
  - (Deepened: replaces "Back on the Flipper, short or long".) While sending, Back acts on its Press on every screen, guide pages included: the stop path, then the exit at once. The app remembers that press's sequence and ignores its later events. Back on the Flipper, or Stop in the page, ends the session within 0.2 s. OK, Up and Down act on Short only, and lone Releases do nothing. Up on the first guide page returns to the sending screen.
  - The owner stops it once the watch shows GET (transmit rule 3); the sending screen and the page both say so (WR5, WR14).
  - The Ended screen shows only after a stop the owner didn't ask for: the cap, midnight, a clock change, a stopped clock, three missed edges, a busy coil, no OK in time, or the watchdog. It closes by itself after about 15 s and ends with "ERR? Press Down for help."; Down opens that help and cancels the auto-close. After a Back, the app exits at once, so "no app open" means "carrier off".
  - Unplugging USB doesn't end it. The owner then stays at the Flipper: no remote stop reaches it, so only Back on the Flipper or one of the app's own stops ends it (A sync, step by step, step 9).
  - Every exit after a successful TIM1 start runs the same stop path. An exit before the start, or after finding the coil busy, never calls the stop (fact 57). The stop releases, in reverse order, only what a flag says is held (`tim_started`, `insomnia`, `backlight_on`, `expansion_off`, and `loop_pin_af` if W8 is built), with one `enforce_on` and one `enforce_auto` per session. A watchdog runs the same path when no keying event comes for 3 s, or when the UI thread's own tick count passes the cap plus 2 s.

**Research Insights:**

- **Implementation details**
  - WR10: `furi_hal_rfid_tim_read_start` ends by turning the outputs on (firmware targets/f7/furi_hal/furi_hal_rfid.c:182-202), so the start sets compare 0 in the same critical section, with the bus check before it and the PA2 release after. The fake's start leaves the carrier on, and any call but "carrier off" right after it is a violation.
  - WR12: The RTC counts 256 sub-second steps of 3.906 ms (firmware targets/f7/furi_hal/furi_hal_rtc.c:206-210 sets the prescalers to 127 and 255), so one read a second finds the second's start only to 3.9 ms. Six reads one tick apart catch the step to about 1 ms, which the 2 ms anchor budget needs.
  - WR13: In 1.5.1, Long comes 300 ms after Press, two counts of 150 ms (firmware applications/services/input/input.c:13-14, :43-44), and Short only at release (:146-147), so only Press meets 0.2 s. The GUI sends a key's whole sequence to the view port that got its Press (applications/services/gui/gui.c:310-315) and drops that link when the view port goes (:399-400), so the events after the exit reach nothing.
  - WR13: The manager sends Press at key down, Short and Release at key up, and six lone Releases whenever keys start (internal/device/keys.go:73-79, :111-117, :158-165). The page's Stop therefore arrives as Press, Short and Release back to back, and the app acts on the Press. The app exits on that Press, so D2 times it against 0.2 s with the probe's key-to-frame timing, to the first frame without the app.
  - WR13: `tim_read_stop` only turns TIM1's bus off (firmware targets/f7/furi_hal/furi_hal_rfid.c:212-214), and turning off a bus that is off fails a furi_check (targets/f7/furi_hal/furi_hal_bus.c:266), which reboots the Flipper. The backlight lock is a counter that no app exit resets (applications/services/notification/notification_app.c:229-248). Hence the held flags.
- **Performance**
  - WR12: A 20-minute run resolves the drift only to ±(u1 + u2)/1,200 s, where u1 and u2 are the two checks' uncertainties: about ±5 ppm at 3 ms and ±17 ppm at 10 ms (computed), too coarse to tell 20 ppm from 5 ppm. A run of 3 hours brings it under 2 ppm.
- **References**
  - WR11: The guard follows IERS: leap seconds come "at the end of the months of December or June" (Bulletin C 72, https://datacenter.iers.org/data/latestVersion/16_BULLETIN_C16.txt). Re-read Bulletin C 73 (early January 2027) and Bulletin D 148 (February 2027) before release, with Bulletin A (https://datacenter.iers.org/data/latestVersion/bulletinA.txt).
  - WR11: H.R. 139's text has no delayed start (https://www.govinfo.gov/content/pkg/BILLS-119hr139rfs/html/BILLS-119hr139rfs.htm), and bills not enacted lapse when a Congress ends (https://www.senate.gov/general/common/generic/NewCongress_faq.htm). A later law could take effect before an app update ships, hence one replaceable DST function. NIST's DST page doesn't say what bits it would send then (https://www.nist.gov/pml/time-and-frequency-division/popular-links/daylight-saving-time-dst).

**Guiding the owner**
- **WR14 (R14).** While sending, the Flipper shows:
  - the seconds to the next minute, in large digits labelled "next minute";
  - the minute being sent, in the Flipper's local time;
  - the time left, and whether the sound is muted;
  - until OK is pressed: "Press OK on the Flipper to start sending" (WR9);
  - "Start your watch's receive now" for the first 2 minutes, then, in turn, "Receiving? Touch nothing." and "GET on the watch? Press Back." (Deepened: replaces "from the first second, Start your watch's receive now".)

  The sending screens never show UTC. (Deepened: replaces the DEBUG screen.) There is one build, and its diagnostics page, the last guide page, shows UTC and never local time or D (decision 14). Each Flipper screen gives one next step. Every line passes a pixel fit test built from the fonts' measured widths.
- **WR15 (R15).** The Flipper ticks each second and sounds a distinct tone at the start of each minute.
  - There is at most one sound a second, and at second 0 the minute tone replaces the tick.
  - OK mutes or unmutes both for the session. The OK that starts sending doesn't also mute.
  - No sound turns the vibration motor on. The app plays only its own note sequences, never the stock ones, which vibrate (fact 66).
  - No tone has a harmonic within ±100 Hz of 60,000 Hz (fact 65). A core test checks each tone's real frequency, 128,000/floor(128,000/f) Hz.
  - (Deepened: replaces "If D1 shows", since D1's first slice has no sounds.) D2 adds two receives at the guide's distance, one with sound and one muted. If the sound lowers the watch's receive level, the sound starts muted (owner question 10). Muting is the first step whenever a receive ends in ERR.
- **WR16 (R16).** (Deepened: replaces "where the watch rests against the Flipper".) A placement guide gives a distance and an orientation from D1's findings: the watch standing upright beside the Flipper, or lying flat and slid to one side of the coil, always on a non-metal stand, never held. Screen-up arrangements come first where possible (owner question 9). The guide is in `docs/setup.md`, and on the Flipper as pages that Down opens.

  `docs/setup.md` runs in this order: Install; Before you start; Place the watch; Set the watch; Read the result; If the watch shows ERR; the rest. It has a table "The Flipper says | What to do", and a 7-step section "If the watch shows ERR (or N), or nothing", which is also a guide page. Its lines include:
  - "You don't need to wait for the next minute."
  - "Lay the watch in its place first. Then hold its receive button without lifting it." Where that isn't possible: "Hold the button, lay the watch down within 5 seconds, and touch nothing after that."
  - "Touch nothing, watch or Flipper, until the watch shows GET or ERR. To mute, press OK before you start the receive, or use OK on the page's live screen."
  - To restart the Flipper: "on the Flipper itself, hold Left and Back for 5 seconds".

  The checklist:
  - The home city is a reception city in the same time zone as this Mac.
  - DST is AUTO where US daylight saving time applies, otherwise OFF.
  - The charge is above the level that blocks a receive on this module, with nothing flashing, in the module's own terms (fact 14; Deepened: replaces "Level 1 or 2"). On a hands-only watch the second hand moves in one-second steps.
  - No power saving, no countdown timer, and no alarm or chime in the next 20 minutes.
  - The watch shows its time. If the display is blank, press a button or put it in light.
  - On a sensor watch, the pressure-change indicator is off, and no climb record or compass, altimeter or barometer reading runs (fact 77).
  - The watch rests still on a non-metal stand.
  - Bluetooth is off on the Flipper, and qFlipper and the phone app are closed (owner question 16).
  - The Flipper's auto-lock is off.
  - Your Mac sets its time automatically (System Settings, General, Date & Time).
  - Other radio clocks are out of the room, farther than 10 × the reach (N m), never just behind a shared wall, at every hour (Deepened: adds the distance). No radio clock has been moved near your usual spot.
  - Phones, chargers and office machines are away from the watch.
  - The first time, check that the sync spot meets transmit rule 7. After that: "Sync at your usual spot."
  - It isn't between midnight and 5 a.m.

  How to judge (Deepened: replaces the earlier quote): "When the receive ends, a digital watch shows GET with the date and time, or ERR. A hands-only watch points its second hand at Y or N for about 5 seconds. If you missed it, the check screen counts only if it shows today's date and a time inside this attempt; on a hands-only watch, [A] shows Y if the latest receive worked. GET with RCVD off means only the time was received: check the date." To compare seconds with the Mac's, turn on seconds in its menu bar clock (System Settings, Menu Bar, Clock Options, Display the time with seconds), or use the Clock app.

**Research Insights:**

- **Implementation details**
  - WR14: FontBigNumbers has 18 glyphs (the digits, space, star, plus, comma, minus, period, slash and colon), 12 px apart, at most 10 a line, so "next minute" goes beside the digits in FontSecondary (firmware applications/services/gui/canvas.c:159-166). FontSecondary is proportional (fact 67), so the fit test sums the widths that `canvas_string_width` reports on the device (SDK targets/f7/api_symbols.csv:864; firmware canvas.c:229-232), never copied font data.
  - WR15: Every tone is 128,000/k Hz: TIM16 runs from 64 MHz through a prescaler of 500, and the autoreload is truncated (firmware targets/f7/furi_hal/furi_hal_speaker.c:12-14, :65-73). So 4,000, 2,000, 1,333, 1,000, 800, 500 and 400 Hz, and the notes B6 and B7, each put a harmonic exactly on 60,000 Hz (fact 65). At full volume the 4,000 Hz tone's 15th harmonic is about 48 dB down (27.5 dB at volume 0.5 or lower), 2,000 Hz's 30th about 33.5 dB, and 1,000 Hz's 60th about 40 dB (computed).
  - WR15: sequence_success, sequence_semi_success and sequence_error turn the vibration motor on, and sequence_audiovisual_alert forces it even with vibration off in Settings (firmware applications/services/notification/notification_messages.c:508, :525, :543, :549, :559). Casio: "Minimize movement of the watch and do not perform any watch operation while a receive operation is in progress" (3495 troubleshooting, https://support.casio.com/global/en/wat/manual/3495_en/UQIDSYnfxmpkoz.html).
  - WR16: A flat watch picks up only the horizontal part of the coil's field, which is zero on the coil's axis and in its plane (fact 70), so a flat watch centred under the coil is likely a null; hence the two families. Turning the watch's bar toward a null is a free attenuator of 15-35 dB.
  - WR16: The Flipper's auto-lock fires only while no app is open (firmware applications/services/desktop/desktop.c:140-143), and only a Press restarts its timer (:172-180). While locked, the GUI draws the desktop layer and sends input there (applications/services/gui/gui.c:252-257, :302-303). Hence the checklist line and the second lock check in WR25.
- **Edge cases**
  - WR14: On the hands-only 5121, "To interrupt a receive operation and return to the Timekeeping Mode, press any button" (https://www.casio.com/content/dam/casio/global/support/manuals/watches/pdf/51/5121/qw5121_EN.pdf). The 3260 also stops on any button, and the 3159 on D, its receive button. A screen that keeps saying "Start your watch's receive now" invites a second press that ends the running receive, and no Casio step asks for a particular second.
  - WR15: The first OK starts sending; the app keeps that press's sequence (fact 81), so its Short doesn't also toggle the mute.
  - WR16: On the sensor watch 3553, reception is off while the pressure-change indicator is on (it turns itself off after 24 hours) or a climb record runs (up to 12 hours) (https://support.casio.com/global/en/wat/manual/3553_en/AHNISYghvxcsyd.html).

**Fallback emitter**
- **WR17 (R17).** (Deepened: one trigger, replaces "If the coil can't set the watch at any placement or rung".) A wire loop on GPIO pin 2 becomes a supported option only if the watch shows no level at any placement of both families (upright, and flat and offset) in a far-to-near sweep, with the release carrier, the other PA2 state and the exact 60 kHz average. Only then do W8 and D1c run, each with its own OK (owner question 8). The loop is likely weaker than the coil (fact 75), so the coil runs again with both families first.
  - The loop is about 2 cm across, from pin 2 through a series resistor to GND. Its return goes to GND, never to pin 17, which a session holds low (fact 54). Pin 2 can carry the coil's own keyed carrier (fact 24).
  - It is chosen on the app's idle screen, where the choice is stored.
  - It is connected only while the app is closed, with the owner's OK given after reading the antenna note (fact 48, owner question 8). It is removed with the app closed too.
  - Before each connection, the owner measures the resistor with a meter, and the record holds the measured value. It is never below 330 Ω, and the first is 47 kΩ.

**Research Insights:**

- **Implementation details**
  - WR17: At its 330 Ω floor the 2 cm loop likely has 21-46 dB less magnetic moment than the coil, 63-88 dB less at 47 kΩ (fact 75). Where the coil shows no level the loop very likely shows none either; its only edge is geometry, which the upright and offset coil placements already give.
  - WR17: If it is built, a series capacitor of at least 100 nF blocks the square wave's DC (1.65 V over R plus the pin's own 40 Ω or so: about 4.5 mA at 330 Ω). Two RC low-pass sections go before the loop, because in a resistive loop the harmonic currents fall only as 1/n, so the 3rd, 5th and 7th come out 9.5, 14 and 17 dB above the fundamental in the far field (computed). PA7 runs at GpioSpeedLow. At 47 kΩ the field is about 0.8 mV/m at 10 cm, a sensible weak start.
- **Edge cases**
  - WR17: 33 Ω in place of 330 Ω would draw roughly 40-50 mA, 2-3 times a pin's 20 mA absolute maximum (ST DS11929, absolute maximum ratings), hence the meter reading before each connection. Expansion modules are detected on pins 13 and 14 by default, not on pin 2.

**First device session (go/no-go)**
- **WR18 (R18).** Before the rest is built, the first slice is tried on the watch (D1). It runs under one approval, in one or more daytime sittings with at most three full receives each (owner question 6). Sitting: one daytime block, at least 2 hours from local sunrise and sunset, that ends after three full receives, 12 receive starts or a second charge recovery. Every receive start, level screens included, counts toward the watch's charge.
  - It answers whether the coil sets the watch, with which placement family, orientation and distance, and whether it overloads the watch up close. The first level likely shows at about 0.4-3 m (fact 71), so D1 sweeps from far to near, halving the distance: about 3 m, 1.5 m, 75, 40 and 20 cm, stopping at the first level.
  - Sitting 1 uses 11 of its 12 receive starts: 5 for the sweep, 4 to compare placements, the control and the proof.
  - It stops at the first option that works. Only on failure does it climb the ladder (decision 20), and every new start needs the owner's go (transmit rule 10).
  - If S0.3 finds no way to cancel a receive on the owner's module, D1 is planned again with the owner before sitting 1, because each level screen would become a full receive.
- **WR19 (R19).** D1 proves that the Flipper set the watch.
  - First the owner changes the watch's time by a few minutes by hand, which clears its RCVD mark (on a hands-only watch, [A] then shows N).
  - Then a control receive runs without the Flipper, at the proof's exact spot, until the watch ends it. Its highest level is the baseline. The proof starts within 30 minutes of the control's start; a recovery wait that pushes past that means a new control (Deepened: replaces "within 30 minutes of the next step").
  - If the control showed any level, or GET (even time only), the station reaches this spot: D1 moves to another spot, room or day, or to the tin.
  - Otherwise the receive with the Flipper runs at once, at the operating distance, after the go gate: the diagnostics page's UTC within 1 s of the Mac's, date and hour included; the DST and leap flags as expected; ARR and the compare value as chosen; no missed edge in the first minute.
  - Success: the hand-set wrong minutes became the Mac's (date, hour and minute, with the seconds flipping together), plus GET on a digital watch or Y on a hands-only one (Deepened: the hour must match too). RCVD alone is weak evidence after a success earlier that day.
  - If the control succeeds, the proof moves into a steel tin with its seam closed: bare metal at the rim and lid skirt, copper tape with conductive glue all round, continuity checked with a meter. Two tin controls come first, and each must end in ERR or N with the hand-set minutes unchanged. While the lid is closed, the owner stays at the tin: on battery, only opening it and pressing Back, or the cap, stops the Flipper. Only if the tin fails too may a wrong time be broadcast, under decision 13's limits, with its own OK.
  - Every sitting ends with the watch set right: if no proof passed, the owner sets it to the Mac's time by hand.
- **WR20 (R20).** Findings are facts: the placements, distances and settings that worked, with their margins. They hold UTC dates and durations only. They contain no clock times, no readings of the watch's time, no home city, no DST setting, no offset, no hand-over and no photos. The module number goes in only if the owner allows it (owner question 1).
  - Records also hold the build's commit and the .fap's SHA-256, and per attempt: the charge, RCVD before and after, the WWVB readability level, the keying mode and ARR, the placement family and orientation, and whether the receive started. For a check screen they say only "inside the attempt: yes/no". They never hold a whole-second lag, the probe's description lines, or sunrise and sunset times.
  - No picture of the real Flipper's screen, of its diagnostics page or of the page connected to it enters the repository. Pictures come from devfake only, besides the planned SVG drawing.

**Research Insights:**

- **Implementation details**
  - WR18: The coil's 60 kHz moment is likely about 0.02-0.35 A-turns (fact 71), and the near field falls 60 dB a decade, so 10 cm screens would sit 37-88 dB over the watch's threshold, and contact likely overloads (model). Each halving of the distance adds 18 dB, so a halving sweep crosses the threshold within a few starts.
  - WR18: NIST's monitor rates the WWVB time code's readability every 10 minutes, from 1 (Unreadable) to 4 (Excellent) (https://tf.nist.gov/tf-cgi/wwvbmonitor_e.cgi). The outage log lists only gaps over 10 minutes and is written afterwards (https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/wwvb-station-outages), and NIST's antenna log lists periods at 30 kW, 3.7 dB below the normal 70 kW. So D1 reads the monitor just before the control and just after the proof, and checks both logs later.
- **Edge cases**
  - WR18: Casio names repeated receives among the causes of charge recovery: "Wait until the recovery process is complete (about 15 minutes)" (3495 troubleshooting, https://support.casio.com/global/en/wat/manual/3495_en/UQIDSYnfxmpkoz.html). Light between receives keeps the charge up, which is a different thing from waiting out a recovery.
  - WR18: The signal "is generally easiest to receive when it is dark at both the transmitter site ... and at the site where the RCC is located" (NIST SP 960-14, 2009 edition). Daytime sittings 2 hours from sunrise and sunset keep the control and the proof on the same daytime path.
  - WR19: Casio 3159: "If the latest reception fails but a previous reception was successful during the current day, the RCVD indicator will be on the display" (guide 3159, p.2). After a successful outside control, only the hand-set wrong minutes show what the tin proof did.
  - WR19: A seamless steel tin likely shields WWVB's horizontal field by 25-45 dB, but a lacquered slip-lid seam is an open circuit at 60 kHz for the eddy currents that do the shielding (fact 72). In a small tin the watch sits 5-10 cm from the coil, 40-100 dB over the threshold, so the tin is sized from the open-air operating distance plus 2 cm at each wall, or the level is lowered by turning the watch's bar 5-10 degrees from a null (15-21 dB less).
  - WR20: The probe's description prints the Flipper's name, battery, card and app list (cmd/probe/main.go:99, :108, :113, :118-120), and the page's heading is the Flipper's name (web/src/status.ts:42), so neither may reach a record or a picture. The gate already refuses a commit whose time isn't in UTC (internal/gate/scan.go:178-180).

**Repository**
- **WR21 (R21).** Both apps keep today's strictness: test-first, full coverage, mutation tests, each with its own fakes, tests and time budget.
  - The commit checks cover every app folder and fail closed (decision 2). Each app's run must print the shared kit's pass lines: a test count above 0, coverage over `core/` and `flipper/`, "all N mistakes caught" with N above 0, and the 32-bit check.
  - (Deepened: replaces the manual rule "`make fap` builds both apps before every commit that touches `flipper-apps/`".) If S0.2 shows `make fap` under about 30 s, the gate runs it for each app with an entry point whose folder, `sdk.mk` or `kit/` changed, and refuses with "run make sdk first" when the cache isn't ready. Otherwise the commit message must carry a "make fap: passed" line, which commit-msg checks.
- **WR22 (R22).** The pinned SDK can be fetched again by `make sdk`, and is checked against the SHA-256 in `flipper-apps/sdk.mk` before use. ufbt is pinned to 0.2.6 (decision 15).
  - (Deepened: the pin also covers the toolchain and ufbt's dependencies.) The archives live in `~/Library/Application Support/flipper-manager/`, each with its SHA-256 in `sdk.mk`: the SDK zip, toolchain 39 packed into an archive, and the ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0 wheels. `make sdk` unpacks them into `~/Library/Caches/flipper-manager/`, with a fresh venv (owner question 17 names both folders).
  - `make fap` runs ufbt by its absolute path under `env -i`, with only PATH=/usr/bin:/bin:/usr/sbin:/sbin, HOME, TMPDIR, UFBT_HOME and FBT_TOOLCHAIN_PATH set, so the toolchain can be neither skipped nor downloaded again (fact 79).

**Research Insights:**

- **Implementation details**
  - WR21: Of the 7 non-merge commits that touched `flipper-app/`, only 2207e59 and a794352 say the app was built, so the manual rule wasn't kept.
  - WR21: The hook's `go run ./cmd/gate` compiles untracked .go files in cmd/gate and internal/gate, and a saved GOFLAGS reaches it unless the hook sets a non-empty one (fact 80; internal/gate/hook.sh:6-14).
  - WR22: fbtenv downloads the toolchain with curl and checks no hash (SDK scripts/toolchain/fbtenv.sh:30, :182), deletes the archive unless FBT_PRESERVE_TAR is set (:231), downloads again when the folder's VERSION is missing or different (:265-271), is skipped entirely by FBT_NOENV (:79-81, :309), and puts the toolchain's bin first on PATH (:325). The toolchain brings its own Python 3.11, SCons and gcc: 19,592 files, about 1.18 GB.
  - WR22: A copied venv keeps its #! line into the old temporary folder (9 of the 14 files in its bin name it) and fails once that folder is emptied, so `make sdk` builds a fresh one with `pip install --require-hashes --no-deps`. ufbt 0.2.6 asks for oslex >=0.1.3, which today resolves to oslex 2.0.0 and mslex 1.3.0 (https://pypi.org/pypi/ufbt/0.2.6/json).
  - WR22: Each archive is checked with `shasum -a 256 -c` on a line built from the pinned value, which refuses an empty value and a missing file. ufbt keeps its build output and SCons database in UFBT_HOME, so one lock (mkdir) goes around `make sdk` and `make fap`.

**New**
- **WR23.** No sync runs between midnight and 5 a.m. local time (decision 12). (Deepened: one rule everywhere.) The night window is [00:00, 05:00) local. A start is refused when its session window, from the start to the latest end, touches it; a start at or after 05:00 passes.
  - The manager refuses before asking anything, and the page shows the `night` message. The probe's `-watch` runs the same checks (WR25).
  - The app refuses to start, and stops at 00:00, by the Flipper's clock.
  - Most radio clocks listen in that window, but some sync more often, so the distance rule (WR9) holds at every hour.
- **WR24.** The manager never starts Set My Watch without its hand-over (fact 39).
  - No console retry after status 16.
  - (Deepened: replaces "An immediate 'not installed' for an app that isn't listed".) The page tells the owner from the app list (WR4). The manager ignores a launch whose path isn't listed, as it does today, and never answers it with app_missing.
  - A fresh close, set and start when it is already open (WR1).
  - Status 17 (another app is running) gets the launch's one retry; a second 17 gives `busy`, worded for the watch.
- **WR25.** Checks that need nothing from the Flipper come before any question, close, clock set or start, so a refusal changes nothing on the Flipper. One Go function holds checks 2-5, built in M1 and run by both the manager and the probe's `-watch`. They run in this order:
  1. The watch app is listed. The page checks this one, by the `needsTime` flag (WR4).
  2. The Mac's UTC date is in 2026-2099.
  3. The Mac's zone reads (WR3), and the session window, from now to its latest end, doesn't touch the night window (WR23). The latest end here also counts the clock step's 18 s and, when an app must close, the close's 5 s. (Deepened: replaces "The session's latest end falls before midnight, and its start after 5 a.m.")
  4. The session window contains no end of 30 June or 31 December UTC (WR11).
  5. The Flipper's firmware is 1.5.1, from the device information the manager already holds.

  After a yes to a question, checks 2-4 run again, before the close (Deepened: replaces "the night check runs again"). After the clock step, the manager asks DesktopIsLocked again before StartApp, because the auto-lock can fire while keys are paused (fact 64). If the Flipper is locked, there is no StartApp, and the page shows the `locked` message. Keys and the screen stream stay paused from the clock step through StartApp, and are restored once after it.
- **WR26.** Every change to the hand-over bumps its version tag (owner question 15). An app that gets a newer version says: "This Set My Watch doesn't match the manager. Install it again as the setup guide says." (Deepened: an app that gets an older version says instead: "This Set My Watch is newer than the manager." Next: "Build the manager again as the setup guide says, then start it again.")
  - The prefix is frozen in `contract.h`: `wwvb`, 1-3 digits without a leading zero, then a comma, so every later app can tell newer from older. Tests cover both directions, plus `wwvb01,` and `WWVB1,`.
  - (Deepened: the contract is generated.) A Go test renders `core/contract.h`, constants only, and `tests/handover_examples.h`, and fails unless both match the committed files byte for byte; `-update` rewrites them. `contract.h` holds the version prefix, the freshness window (30 s), the start bound (2 s), the OK wait (about 60 s), the cap, the bounds on D and T, the night window, the session window's guard dates, the UTC year range, the countdown rule, and the wrong-time proof's skew if it is kept. Each example row carries meaning: the Mac's UTC instant, a made-up offset of either sign, the lag, the Flipper's reading, the expected argument or refusal, and the first edge's UTC minute and second. One row crosses 00:00 UTC, and `wwvb1,0,0` is among the invalid rows. The C parser tests, the Go formatter tests and the fake app all walk the same rows.

**Research Insights:**

- **Implementation details**
  - WR23: From the check to the latest end, the worst case adds the close's 5 s wait (internal/device/launch.go:143), the clock step's 18 s, the 30 s freshness window, about 60 s for the OK, 2 s and the 20-minute cap: 21 min 55 s. So the manager refuses from about 22 minutes before midnight (computed).
  - WR24: Tab.start returns at once for a path that isn't in the app list (internal/device/tabs.go:349-356), and the protocol lets the manager ignore a launch that doesn't fit the newest state (docs/protocol.md:47). The page finds the app by its flag, as it finds the reader (web/src/lend.ts:31-33).
  - WR24: RPC's status 16 says only "Can't start app - internal error" (internal/flipperpb/flipper.pb.go:47), and a memory check could run only after the console had opened the app (internal/device/launch.go:269-294). Hence no memory text.
  - WR25: The loader refuses an app only for another API major version, another target or a missing import; its minor-version check is commented out (firmware lib/flipper_application/application_manifest.c:23-25, :37-39). An update that keeps API 88 would still start Set My Watch, so the manager's check and the app's own `version_get_version(NULL)` (SDK targets/f7/api_symbols.csv:3759) are what stop it.
  - WR25: DesktopIsLocked only reads a flag (firmware applications/services/rpc/rpc_desktop.c:14-27; applications/services/desktop/desktop.c:468-471), so the second ask costs one round trip.
- **Edge cases**
  - WR26: A second manager started while one runs only opens the running one's page (internal/manager/manager.go:54-56). So after a rebuild, "start it again" means stopping the old manager first, and the setup guide's rebuild steps say so.
  - WR26: The mutant script copies `tests/*.[ch]` (flipper-app/tests/mutant.sh:18), so the generated `tests/handover_examples.h` sits in `tests/` itself, in the flat layout.
- **References**
  - WR23: NIST: "Most clocks only decode the signal once per day, but some do it more often (for example, every 6 hours)", and those that decode once "usually do it at midnight or in the very early hours of the morning" (https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/help-wwvb-radio-controlled).

## Scope Boundaries

- **In:**
  - the watch app with the coil, as one release build with a diagnostics page, and the loop only if WR17's trigger fires and the owner says yes (Deepened: replaces "and the loop if D1 needs it");
  - the manager's clock set and check, the hand-over and the start, with the start checks it shares with the probe (WR25);
  - the page's action, status, countdown and Stop;
  - the guide and checklist;
  - the gate's per-app layout, the shared test kit, and the pins of the SDK, the toolchain and ufbt's wheels (Deepened: replaces "and the SDK pin");
  - D1 and the checklists.
- **Out, as in the brainstorm** (see origin: Scope Boundaries):
  - Bluetooth;
  - a rough mode on the Flipper alone;
  - a hands-off nightly mode;
  - other countries' stations;
  - a millisecond measuring rig;
  - permanently trimming the Flipper's clock;
  - installing the app from the page;
  - a new data channel from the app to the Mac.
- **Also out:**
  - the RTC fine shift (decision 8);
  - storing the mute setting;
  - showing clock times in the page;
  - a firmware other than 1.5.1;
  - other WWVB features: the phase-modulated code, DUT1 values other than +0.0, and leap seconds themselves.
- **Also out, after the deepening:**
  - any claim of FCC compliance or certification: the harmonics are unmeasured (fact 74, transmit rule 9);
  - scheduled, repeated or automatic starts, by the page, a script or an agent (transmit rule 10);
  - pictures of the real Flipper's screen, of its diagnostics page or of the page connected to it; pictures come from devfake only, besides the planned SVG drawing;
  - a separate DEBUG build, and a carrier field in the hand-over;
  - the N = 1,066 carrier;
  - the RTC alarm as a timer;
  - the memory check after status 16;
  - stops in mid-session for a leap second or the year range (WR11 refuses such starts instead);
  - any console argument but `wwvb1,0,0`.
- **Built only if D1 shows a need** (see origin: Scope Boundaries; the other PA2 state and MOE gating are built early, as W6's two RUNG variants, and installed only if D1 needs them):
  - the other PA2 state, a build choice that needs no hardware (Deepened: replaces "the other carrier as a release option", now out);
  - the exact 60 kHz average, from TIM1's repetition counter and an update interrupt, with no DMA;
  - keying with the outputs switched off (MOE), as a D1 comparison (Deepened: replaces "keying with the pin held low", which is now the default);
  - hardware-timed edges, never from the RTC alarm;
  - the wire loop, after a coil rerun with both placement families (WR17).
- **One watch** (radio-only, with a US home city), **one Flipper, one Mac.**

### Research Insights

- **References**
  - The RTC alarm compares the sub-second counter (RM0434 Rev 16 p.1006), so it fires only on a 3.906 ms grid: edges at 0.2 s and 0.8 s fall between steps and land up to 0.78 ms off, barely better than the 1 ms tick. Alarm A belongs to the firmware (firmware targets/f7/furi_hal/furi_hal_rtc.c:149-160), and one RTC interrupt can mask another (ES0394 Rev 18 §2.12.1 p.26).
  - N = 1,066 gives 60,037.5 Hz, twice as far from 60 kHz as 59,981 Hz (37.5 against 18.7 Hz), and no tested sender uses it.
  - A 50% duty removes only the even harmonics. The odd ones, from about 180 kHz, depend on the coil's tuning and are unmeasured (fact 74), and a 1/3 duty would put a strong 120 kHz line next to the 125 kHz tuning. So the docs claim nothing about 47 CFR 15.209's limits.

## Technical Approach

### Architecture

```mermaid
flowchart LR
  subgraph Mac
    Page["Page (web/src)<br/>Set my watch, status,<br/>countdown, Stop"]
    Manager["Manager (Go)<br/>launch, questions,<br/>watch status"]
    Probe["cmd/probe<br/>(M1d, D1, D2: -clock, -set,<br/>-watch, -stop, -status)"]
    Clock["internal/flipperclock<br/>round trips, set, bracket,<br/>start checks, formatter"]
  end
  subgraph Flipper["Flipper Zero, firmware 1.5.1"]
    RPC["RPC: Ping, Get/SetDateTime,<br/>lock status, StartApp,<br/>screen, keys"]
    RTC["RTC (LSE crystal)<br/>local time, no zone"]
    subgraph App["Set My Watch (FAP)"]
      UI["UI thread<br/>screens, keys, sounds,<br/>the one stop path"]
      Key["Keying thread<br/>edges from RTC + D"]
      Core["core/ (pure C)<br/>calendar, DST, frame, schedule,<br/>anchor, hand-over, rules"]
    end
    TIM1["TIM1 CH1N<br/>59,981 Hz, 50%"]
  end
  Watch["Radio-only G-Shock"]
  Page <-- WebSocket --> Manager
  Manager --> Clock
  Probe --> Clock
  Manager <-- USB serial --> RPC
  Probe -. USB serial .-> RPC
  RPC --> RTC
  RPC -- "StartApp wwvb1,D,T" --> App
  Key --> Core
  UI --> Core
  Key -- "read SSR/TR/DR" --> RTC
  Key -- "compare 533 / 0" --> TIM1
  TIM1 -- "PB13: 125 kHz coil<br/>(PA7: wire loop, if built)" --> Watch
```

- **The core** (`flipper-apps/set_my_watch/core/`) is pure, integer-only C. It works out the calendar, the DST bits, the frame, the edge schedule, the anchor's arithmetic (Keying the Carrier), the hand-over and the session rules. It knows no SDK and is tested at 100% on the Mac. It holds no `float`, `double` or floating literal, and no signed 64-bit division (fact 84): a source check and an object scan in `make check` refuse both.
- **The glue** (`flipper-apps/set_my_watch/flipper/`) owns the threads, TIM1, the RTC reads, the screen and the sounds. Only its UI thread runs the one stop path. Its one floating value is the `tim_read_start` request in `carrier.c`, written with `f`-suffixed constants (fact 25). Neither part calls the C library's time functions or the SDK's two local-time helpers, `furi_hal_rtc_get_timestamp` and `datetime_datetime_to_timestamp`; the object scan refuses them (decision 18). It is tested on the Mac against strict fakes of the SDK, and on the Flipper by D1 and D2.
- **The clock package** (`internal/flipperclock`, new) holds the round trips, the set, the bracket, the hand-over formatter and the start checks that need nothing from the Flipper: the zone read, the UTC date, the firmware and the session window. It reaches the Flipper through a narrow interface: Ping, GetDateTime and SetDateTime, each returning when its write began and when its reply arrived. The wall clock and the zone are inputs. The manager and the probe both call it, so what M1d and D1 measure is the code that every sync runs. (Deepened: replaces `internal/device/clock.go`, which the probe couldn't call.)
- **The manager** runs the launch, its questions and the watch status, and calls the clock package for the clock step and the hand-over. Its RPC session gains Ping, GetDateTime and SetDateTime with their stamps. It reuses the `launch` page message (decision 10).
- **The probe** (`cmd/probe`, decision 17) gets five modes for M1d, D1 and D2: `-clock`, `-set`, `-watch`, `-stop` and `-status`, exactly one per run, each in one session. They skip the measurements the probe makes today. The Manager gives their rules.
- **The kit** (`flipper-apps/kit/`: `mutant.sh`, `run.c`, `check.h`, `coverage.awk`, `kit.mk` and the other generic parts that G4 names) serves both apps through `$(abspath ...)`, with no copies and no equality test (Deepened: replaces the per-app copies of decision 2). Each app keeps its C test sources directly in `tests/`, such as `tests/decoder.c` and `tests/glue_<part>_test.c`.

#### Research Insights

**Implementation details**
- The probe runs describe, countPictures and measureSwitches before it reads any flag (cmd/probe/main.go:72-80), and it talks through its own `flipper` type (cmd/probe/main.go:162), while the launch code's methods hang off the manager's `*connection` (internal/device/launch.go:205). So the new modes need a path of their own, and only a package outside `internal/device` can serve both callers.
- `manager.Run` takes only a `usb.Host` and builds the Service itself (internal/manager/manager.go:41, :63), and devfake passes only its fake host (cmd/devfake/main.go:20). The wall clock and the zone source need a new `Run` option, through which devfake gives its made-up instant and offset.
- `mutant.sh` copies only `core/*.[ch]`, `tests/*.[ch]`, `flipper/*.[ch]` and `tests/fake_sdk` into each mutant's folder, and builds there (flipper-app/tests/mutant.sh:18-20, :30). A kit reached by a relative path, or a test source in a subfolder such as `tests/decoder/`, would be missing from every copy.
- The object scan compiles with Apple clang `-c --target=thumbv7em-none-eabi -mcpu=cortex-m4 -mfloat-abi=soft` and lists undefined symbols with `llvm-nm -u`. For Set My Watch only `__aeabi_uldivmod` and the `__aeabi_mem*` helpers may appear; the reader's own list adds `__aeabi_fcmpgt` for its USB voltage check. API 88.2 exports `__aeabi_uldivmod`, but not `__aeabi_ldivmod` or the float-to-64-bit helpers (fact 84; SDK `targets/f7/api_symbols.csv`). Whether `make fap` links libgcc statically is open: the reader's `.fap` defines `__aeabi_uldivmod` and `__udivmoddi4` itself, yet one check saw a signed division fail as an unresolved import. A G unit builds one with `make fap` and records the answer.

### A sync, step by step

```mermaid
sequenceDiagram
  participant O as Owner
  participant P as Page
  participant M as Manager
  participant F as Flipper (RPC)
  participant A as Set My Watch
  participant W as Watch
  O->>P: Set my watch
  P->>M: launch(path of the app with needsTime)
  M->>M: WR25 checks: UTC date, zone and night window, leap-second window, firmware
  M->>F: lock and open-app checks
  alt another app or Set My Watch open
    M->>P: confirm question (restart: true for Set My Watch)
    P->>M: answer yes
    M->>M: session-window check again
    M->>F: loader close, wait until closed (an old status ends)
  end
  M->>F: stop screen stream, pause keys
  M->>F: Ping x10 (round trips)
  M->>F: SetDateTime (sent so it lands on the second)
  F-->>M: OK (the set's own bracket)
  M->>F: GetDateTime back to back around the next edges
  M->>M: lag e, uncertainty u: pass, or retry (up to 4 attempts)
  M->>F: DesktopIsLocked again (auto-lock)
  M->>F: StartApp(path, "wwvb1,D,T")
  F->>A: start with the argument
  A->>A: argument, freshness, firmware, session window, TIM1 free
  F-->>M: StartApp OK (startedAt)
  M->>F: restart screen stream and keys
  M->>P: state with the watch status, then focus_remote
  opt owner question 19 is yes (the default)
    A-->>O: Press OK on the Flipper to start sending
    O->>A: OK on the Flipper itself, within about 60 s
  end
  A-->>W: 60 kHz carrier, keyed at each UTC second
  O->>W: lay it in place, then hold the receive button
  W-->>O: level, then GET (or ERR) after 2-20 min
  O->>A: Back press (Stop sending sends Back too)
  A->>A: one stop path: carrier off, pins reset, exit at once
  M->>P: 2 s check: no app open, the status ends
  P->>P: ended text, once per startedAt
```

1. **Click.** The page finds Set My Watch in the state's app list by its `needsTime` flag, as it finds the reader by `lends`, and sends `launch` with its path, `/ext/apps/Tools/set_my_watch.fap`. (Deepened: the page, not the manager, handles a missing app.)
   - The button is aria-disabled while the list loads, while the Flipper isn't ready and while the card is lent.
   - Once the list is read without the app, the page itself says "Set My Watch isn't installed", with the guide link. The manager never waits for the list, and ignores a `launch` for a path that isn't listed, as it does for every app.
2. **Checks that need nothing from the Flipper** (WR25). They come before any question, close or clock set, so a refusal changes nothing on the Flipper. Any refusal is a message only. They run in WR25's order: the UTC date, the zone with the night window, the end of June or December, then the firmware. (Deepened: replaces "the app is listed" and the manager's wait for the list, which step 1 now covers.)
   - The Mac's UTC date is in 2026-2099.
   - The zone is read. Any failure gives one fixed text.
   - The session window, from now to its latest end, doesn't touch the night window [00:00, 05:00) local, doesn't contain the end of 30 June or 31 December UTC, and stays inside 2026-2099. Its latest end adds up the close (up to 5 s), the clock step (at most about 18 s), the hand-over's freshness (30 s), the start bound (2 s), the OK wait (about 60 s, if owner question 19 is yes) and the cap (20 min).
   - The Flipper runs the tested firmware 1.5.1, as its device information said at connect. The loader itself checks only the API's major number (fact 59).
   - The night refusal is the `night` message. The refusal near the end of June or December gives a duration, "Try again in N minutes", never a clock time.
3. **Lock and open app.** The existing checks run: DesktopIsLocked, then AppLockStatus.
   - Locked: the `locked` message, worded for this action, with "quickly" kept: "Press Back three times quickly on the live screen, then click Set my watch again."
   - Another app open: the existing question.
   - Set My Watch open: its own question (WR1), a `confirm` with `restart: true`.
   - After a yes, the session-window check runs again, then the existing close with `loader close`. When the manager closes or relaunches Set My Watch, the old watch status ends at once.
   - The other way round: while a watch status is held, another launch that would close Set My Watch asks with a second flag: "Set My Watch is sending. Closing it ends the sync, and your watch's receive fails."
4. **Clock set and check.** Detailed below. Keys pause and the screen stream stops for the whole step, and both stay so through StartApp. (Deepened: replaces bringing both back before the start.)
   - Right after the step, the manager asks DesktopIsLocked again. The desktop's auto-lock can fire during the step: only a key Press restarts its timer, and keys are paused (fact 64). Locked means no StartApp: keys and stream come back, then the `locked` message.
   - After a failed step, keys and stream come back before its message.
   - The launch shows one new step, `clock`: "Setting the Flipper's clock".
5. **Start.** StartApp with the path and the hand-over. Its OK comes after the app's thread has started (fact 49), and the OK's arrival is `startedAt`. Keys and the stream come back once, after the reply.
   - Status 15 means not installed: the list is read again, then a message.
   - Status 16 gives `wrong_firmware` if the Flipper's firmware isn't 1.5.1, and `start_failed` otherwise. There is no console retry, since a console start has no argument (WR24), and no memory check. (Deepened: replaces the firmware-or-memory message.)
   - Status 17 means another app opened in between: the launch starts over once, checks and clock step included. A second 17 gives `busy`, worded for the watch.
6. **The app starts.** It checks the argument, its freshness, the firmware (1.5.1, with the RTC's prescalers at 127 and 255), that the RTC's shadow registers aren't bypassed (BYPSHAD), its session window by its own clock, and that TIM1 is free. Each refusal shows its own text and one next step, and the coil never starts.
   - If owner question 19 is yes (the default), the screen then says "Press OK on the Flipper to start sending". Only an OK from the Flipper's own button (`sequence_source` HARDWARE, fact 81) within about 60 s arms the carrier. An OK from the page's live screen is SOFTWARE and doesn't. The jump check already runs while the app waits.
   - The carrier starts at the next UTC second and is keyed every second (WR10). Expansion is off while it sends.
7. **Status.** The manager keeps a watch status in the Service, as it keeps the lent card, and copies it into every state: `watch: {startedAt, latestEndAt, withinMs}`, or null. (Deepened: replaces `{started, latest_end, match_ms, uncertainty_ms}`.)
   - The instants are whole Unix milliseconds. `latestEndAt` is the Mac's instant of T plus the freshness (30 s), the start bound (2 s), the OK wait (if owner question 19 is yes) and the cap (20 min), all from `contract.h`. `withinMs` is |e| + u, rounded up.
   - A good start sends no message, only `focus_remote` to the clicking tab, after the state. Its handler focuses "Stop sending" when the watch status has a `startedAt` this tab hasn't focused yet, and the live screen otherwise.
   - The page builds the panel from `state.watch`, with its own texts: "Clock set, within N ms of your Mac", the receive instruction, the countdown to the next minute, the time left, the live screen and "Stop sending". It never says "sending" because an app is open. It says "The Flipper's screen shows whether it is sending."
   - The time left is `startedAt` + 20 min + 1 s - now, rounded as the Flipper rounds. `latestEndAt` only hides the panel. With owner question 19, the Flipper's 20 minutes start at the first carrier after the OK, which the manager can't see, so the Flipper can send up to about 60 s past the page's time left.
8. **The owner** presses OK on the Flipper, if owner question 19 is yes. Then: "Lay the watch in its place first. Then hold its receive button without lifting it." (Deepened: replaces holding the button first, then resting the watch.) GET with today's date usually comes after 2-10 minutes (fact 12). At GET the owner stops at once: "When your watch shows GET, click Stop sending."
9. **End.**
   - The owner presses Back, or "Stop sending", which sends Back down and up. While sending, Back acts on its Press, on every screen, guide pages included: the app runs its one stop path, exits at once and ignores the rest of that press. `loader close` runs the same path. (Deepened: replaces stopping on a short or long Back.)
   - The app also stops by itself: the cap, midnight as a backstop, a clock jump or a stopped clock, three missed edges, no OK within about 60 s, or the UI's watchdog. The Ended screen then shows the reason and one next step, and closes itself after about 15 s. Back exits sooner. (Deepened: the leap-second and year stops are gone, because the start refusals in steps 2 and 6 rule them out.)
   - The status ends when a check finds no app open or answers late (over 300 ms: an app has loaded since), when the wall clock passes `latestEndAt` (checked on each 2-second pass and when a tab reads), when the manager closes or relaunches Set My Watch, or when a new start replaces it. It never ends on an unplug, the Mac's sleep, a session error, a phase change or 30 s with no tab. At a reconnect, the manager asks `loader info` once and keeps the status only if Set My Watch is the open app. A switch to another app between two checks goes unseen. (Deepened: replaces ending when another app is open.)
   - While the Flipper isn't connected and a status is held, the panel keeps the countdown and the time left, hides Stop and says: "The Flipper isn't connected. If Set My Watch is still sending, it stops by itself within N min. To stop it now, press Back on the Flipper."
   - When a shown panel goes away while the phase stays ready, the page shows its ended text once per `startedAt`: "Sending has stopped." / "If your watch showed GET with today's date, it's set. If not, see If the watch shows ERR in the setup guide." It skips the text if this tab sent Stop, if a watch launch is running (a restart), or if the phase left ready.

#### Research Insights

**Best practices**
- One small policy table per launch kind (plain, lend, watch) keeps a third set of branches out of `launch.go`: which checks run, whether the console retry may run (internal/device/launch.go:218-220), and what follows the start (the lend's hand-over at :178-180, `focus_remote` at :181).

**Implementation details**
- The socket sends an update's state before its events (internal/web/socket.go:166-178), so the `focus_remote` handler already holds the new `startedAt`. Today it always focuses the screen (web/src/main.ts:64), and `passKeyboardOn` covers only `#remote [hidden], #lend[hidden]` (web/src/main.ts:171): the panel goes inside `#remote`, or the selector grows.
- `load()` already pauses keys before StartApp and starts them after (internal/device/launch.go:206, :222), with a 15 s limit (:207), and every restart sends six lone Releases (internal/device/keys.go:73-81) that the app must ignore. Its console retry (launch.go:218-220) must never run for a `needsTime` app. A first status 17 relaunches through `l.again` (:182-184), and a second gives `msgBusy` (:185-186).
- While a launch waits, Run runs it instead of the 2-second check (internal/device/service.go:361-365), so no open-app check can end a status in the middle of a launch.
- The firmware check needs no new request: `use()` reads DeviceInfo at connect and keeps the version (internal/device/service.go:202-208), and `checkFirmware` compares it with the literal "1.5.1" (internal/device/firmware.go:22-24), which becomes the constant that M2 ties to `sdk.mk`.
- The desktop stops its auto-lock timer while an app runs and restarts it, with its full delay, when the app finishes. With no app open, only a Press restarts it (applications/services/desktop/desktop.c:124-137, :170-179, :197-203 in firmware 1.5.1). Keys sent over RPC count as presses, since they go to the same input events (rpc_gui.c:238, desktop.c:369), but paused keys send none.

**Edge cases**
- The GUI hands the rest of a key press only to the view port that took its Press, and forgets that view port when it is removed (applications/services/gui/gui.c:310-335, :399-401). So when the app exits on Back's Press, the Short and Release that follow, from the button or from Stop's release (internal/device/keys.go:150-165), never reach the next screen.
- The status-17 relaunch calls `begin` again (internal/device/launch.go:184). If the WR25 checks run before `begin`, the relaunch skips them, yet it adds a second clock step: it must run the session-window check itself.
- With owner question 19, the night refusal starts about 22 minutes before midnight: 5 s close + 18 s clock step + 30 s freshness + 2 s start bound + 60 s OK wait + 1,200 s cap = 1,315 s. Without the OK wait it is 1,255 s, about 21 minutes. The `night` text says about 22 minutes. Owner question 4 keeps its original "about 20 minutes", and its Deepened line gives the figure.

### The Time Code

The core encodes one frame per UTC minute, as 60 symbols: 0, 1 or marker (facts 1, 2).

- **Calendar** (`core/calendar.c`).
  - Days since 2000-01-01, day of year, weekday and leap year, for 2000-2099, with whole numbers only.
  - Within that range a leap year is any year divisible by 4. The century rule would never be exercised before 2100, so the code says so, and nothing transmits outside 2026-2099 (WR11).
  - The encoder's calendar counts days from the date. The test decoder walks month lengths instead (decision 3, W1), so the two can't share a mistake.
  - `make check` compares the core's date, weekday, leap year and DST bits with the decoder's month walk and Sunday count for all 36,525 days of 2000-2099 (W2). It compares the DST bits from 2007 on, when the current US rule began.
- **DST** (`core/dst.c`). One function, `wwvb_dst_bits(utc_date)`, citing 15 U.S.C. 260a and NIST's description (fact 3).
  - Bit 57 is 1 from the second Sunday of March up to, but not including, the first Sunday of November, by UTC date.
  - Bit 58 is the same, with both dates one day later.
  - A change of law means replacing this one function and its tests. H.R. 139, a permanent-DST bill, passed the House on 2026-07-14 and was blocked in the Senate on 15 December 2026. It lapses when the 119th Congress ends on 3 January 2027 (fact 78). NIST hasn't said what bits it would send under permanent DST. The 2027 dates in fact 3 stand. (Deepened: replaces "pending in the Senate".)
- **Frame** (`core/frame.c`). It takes the UTC minute plus flags (DUT1 sign and size, leap-second warning, DST, leap year) as inputs, so tests can pass NIST's own flags.
  - The release path computes the flags from the date: DST from `dst.c`, leap year from the year, leap-second warning 0, DUT1 +0.0.
  - Markers at 0, 9, 19, 29, 39, 49 and 59. Always-zero bits stay zero. BCD weights as fact 2 gives them.
- **Golden vectors**, typed from NIST's documents into the tests, with the flags each document shows:
  - SP 432 figure: 2001, day 258, 18:42 UTC, DUT1 -0.7, leap 0, warning 0, DST 00. The symbols are `M10000010M`, `000101000M`, `001000101M`, `100000010M`, `011100000M`, `000100000M`.
  - Enhanced format, Table 10: 2012-07-04 17:30 UTC, DUT1 +0.4, leap 1, warning 0, DST 11. The symbols are `M01100000M`, `000100111M`, `000101000M`, `011000101M`, `010000001M`, `001001011M`.
  - The SP 432 figure's DST bits don't follow the date (fact 4). The test passes them as given and doesn't check them against the rule.
- **Schedule** (`core/schedule.c`). From a reading of the Flipper's clock and D, it gives the current UTC second and minute, the symbol for that second, and the two edge offsets: carrier off at the second's start, on again after 200, 500 or 800 ms.
  - It handles the start in mid-minute (WR10), minute, hour, day and year rollovers, and day 365 or 366.
  - It works in whole milliseconds. D is split into whole seconds and milliseconds by floor division, so negative offsets round the same way as positive ones: D = -12,599,997 ms gives -12,600 s and +3 ms, where C's `/` and `%` would give -12,599 s and -997 ms.
  - Floor division is written with unsigned division, or with seconds and milliseconds kept apart, never as a signed 64-bit division: API 88.2 doesn't export `__aeabi_ldivmod` (fact 84). (Deepened: says how floor division is written.)
- **Session rules** (`core/session.c`). Given the session's state and the latest reading, it decides on start refusals, stop reasons and sounds.
  - Start refusals, by the Flipper's clock and D: a session window, from the start to its latest end, that touches the night window [00:00, 05:00) local (WR23), contains the end of 30 June or 31 December UTC (WR11), or leaves the UTC years 2026-2099. (Deepened: replaces the stops at the last minute of 30 June or 31 December and when the year leaves the range, which a session can no longer reach.)
  - Stop reasons: the cap (20 minutes from the first carrier); midnight local, as a backstop; a clock jump of more than 10 ms, a sub-second value above 255 included (WR8); a clock that stopped moving; three missed edges in a row; no OK within about 60 s (owner question 19); the UI's watchdog; the owner's Back; and the exit signal.
  - Sounds: the minute tone at second 0, the tick otherwise, the warning a minute before the cap, the end tone, and nothing when muted. At most one a second. A core test checks that no tone has a harmonic within ±100 Hz of 60,000 Hz (fact 65).
- **Texts** (`core/texts.c`). Every screen text, so word-for-word tests and the fit test run on the Mac.
  - The fit test counts pixels, with per-font advance tables recorded from `canvas_string_width`, since FontSecondary is proportional (fact 67). FontBigNumbers has only 18 glyphs, 12 px apart, so at most 10 fit a line. (Deepened: replaces 27 characters a line in the small font.)
  - A diagnostics check on the device draws every text once and reports any line wider than the screen.
  - Every refusal and every Ended screen gives one next step.

#### Research Insights

**Implementation details**
- C's `/` truncates toward zero (C11 6.5.5p6). A schedule test with a literal negative D that has a millisecond part, such as the one above, moves the first edge by a whole second under a mutant that uses `/` and `%`, so it catches it.
- Every speaker tone is 128,000/k Hz with k = floor(128,000/f): TIM16 runs at 64 MHz/500, and its period is truncated (targets/f7/furi_hal/furi_hal_speaker.c:14, :65-73 in firmware 1.5.1). The tone test uses that real frequency: a nominal 2,000 Hz gives k = 64, a multiple of 32, and its 30th harmonic falls exactly on 60,000 Hz.
- Measured with the firmware's own width rule (applications/services/gui/canvas.c:159-168, :229-233): "The Flipper's clock changed" is 136 px in FontPrimary and 113 px in FontSecondary, on a 128 px screen. FontKeyboard is 6 px a character, so 21 fit.

**Edge cases**
- SP 432's 18:42 frame and the 18:43 frame differ only at second 8 (the minute's units, 0010 against 0011). A test catches "the next minute's frame sent" only if it compares every symbol.

**References**
- H.R. 139 as referred in the Senate has no effective-date section (https://www.govinfo.gov/content/pkg/BILLS-119hr139rfs/html/BILLS-119hr139rfs.htm), unlike the 2022 Senate bill, which set 5 November 2023 (https://www.govinfo.gov/content/pkg/BILLS-117s623es/html/BILLS-117s623es.htm). A later bill with the same text would apply at once, before an app update ships. Unenacted bills expire with their Congress (https://www.senate.gov/general/common/generic/NewCongress_faq.htm).
- NIST: "NIST always sends this information to agree with the current DST rules" (https://www.nist.gov/pml/time-and-frequency-division/popular-links/daylight-saving-time-dst, updated 9 February 2026). Casio's module 3495 guide warns that summer time isn't applied correctly after the authorities change the rules (https://support.casio.com/global/en/wat/manual/3495_en/UQIDSYgihqqoas.html).

### The Time Hand-over

```
argument = prefix d "," t                     ; version 1
prefix   = "wwvb" version ","                 ; frozen: every version starts this way
version  = nonzero *2DIGIT                    ; V1 sends 1
d        = "0" / [ "-" ] nonzero *7DIGIT      ; ms, -43,201,000 <= d <= +50,401,000
t        = "0" / nonzero *9DIGIT              ; whole seconds since 2000-01-01 on the Flipper's clock, t <= 3,155,759,999
nonzero  = "1" / "2" / "3" / "4" / "5" / "6" / "7" / "8" / "9"
```

(Deepened: the optional carrier field is gone with the DEBUG build, and the version prefix is frozen.)

- **What the parser refuses:** no `+`, no leading zeros, no spaces, nothing after the last field. A missing argument (NULL), an empty one and anything else are refused too. The argument never begins with `RPC`, which the firmware refuses or replaces (fact 36).
  - It reads the prefix first. A well-formed prefix with another number gets the version text, whatever follows. `WWVB1,` and `wwvb01,` aren't well-formed prefixes, so they are garbled.
  - For version 1 the whole argument has at most 40 characters.
  - It is a hand-written loop over `unsigned char` with '0'-'9' comparisons: no `strto*`, `atoi`, `sscanf`, `strint` or `ctype`. T accumulates in `uint64_t`, at most 10 digits, and is refused above 3,155,759,999 before it becomes a `uint32_t`. D is an `int32_t`.
- **Freshness:** the app reads the clock once at the start. The hand-over is fresh if T is at most that reading, and the reading minus T is at most 30 s. StartApp may take up to 15 s to load an app, but that is only how long the manager waits for the reply. The latest end counts from T and the 30 s. (Deepened: the 15 s was read as a bound on the app's start.)
- **Range of D:** the Mac's zone offset lies between -12 h and +14 h, and the lag within ±1 s. So D lies between -43,201,000 and +50,401,000 ms. (Deepened: replaces the symmetric |d| ≤ 50,401,000.) T is at most 3,155,759,999, the last second of 2099.
- **What the app shows for each refusal** (WR6), as a text and one next step:
  - no argument: how to start a sync;
  - malformed: "The start command was garbled." Next: "Click Set my watch again.";
  - a newer version than the app's: the reinstall text (WR26);
  - an older version than the app's: "This Set My Watch is newer than the manager." Next: "Build the manager again as the setup guide says, then start it again." A restart alone would run the old manager;
  - stale: "The time from the Mac is too old." Next: "Click Set my watch again."

  The coil never starts in any of them.
- **One source of truth.** A Go test next to the formatter writes `core/contract.h` (constants only) and the test-only `tests/handover_examples.h` from one Go table. It fails unless both files equal its output byte for byte, and `-update` rewrites them. (Deepened: replaces a hand-written header that a Go test parses.)
  - The constants: the version prefix, the freshness (30 s), the start bound (2 s), the OK wait (about 60 s, if owner question 19 is yes), the cap, the bounds on D and T, the night window, the session window's guard dates, the UTC year range, the countdown rule (60 minus the UTC second, so 60 at second 0), and the wrong-time proof's skew, if it is kept (decision 13). The carrier set leaves the contract.
  - Each example row carries its meaning: the Mac's UTC instant, a made-up offset (both signs: +05:45, -03:30, -09:45, +14:00, -12:00 and 0), the lag e, the Flipper's reading at the start, the expected argument or the refusal and its reason, and the UTC minute and second of the first edge, which W1's decoder must read back. One row crosses 00:00 UTC, some rows are random, and `wwvb1,0,0` is an invalid row.
  - Boundary rows: D at each bound and one past it; T at 2,147,483,647 and 2,147,483,648, at 3,155,759,999 and 3,155,760,000, at 4,294,967,295 and 4,294,967,296, and a fresh T plus 2^32. A mutant that accumulates T in `uint32_t` must fail.
  - The C parser's tests, the Go formatter's tests and the fake app all walk the same rows. (Deepened: the second Go test, for the carrier field, goes with the field.)
- **Privacy.** The manager never logs the argument. The app never logs D, T, the argument, a clock reading or the local minute, in any build: its fake `FURI_LOG` keeps every line, and teardown fails if one holds such a value. No test or fixture holds a US whole-hour offset (decision 18).
  - The only argument ever typed in the console is `wwvb1,0,0`. T = 0 is never fresh and D = 0 says nothing, so it checks the refusal on the device. (Deepened: replaces a stale argument typed in the console.)
  - A gate pattern refuses a hand-over string whose D is one of this Mac's two offsets.
  - The privacy tests search the logs and Message.Detail for every form of each made-up offset, for -03:30: -0330, -03:30, -3h30m0s, -12600 and -12600000. They also search for the argument, D, T and the scenario's local HH:MM.

#### Research Insights

**Implementation details**
- Library parsers accept what the grammar refuses. `strtol` skips leading spaces, takes a `+` and, with base 0, octal and hex (C11 7.22.1, the numeric conversion functions), and `long` has 32 bits on the Flipper, too few for T. The firmware's `strint_to_uint32` also skips leading spaces, takes a sign and stops at the first non-digit (lib/toolbox/strint.h:38-42). `isdigit` is undefined for a negative `char`, and plain `char` is signed on the Mac but unsigned on the Flipper: Apple clang defines `__CHAR_UNSIGNED__`, and `__SIZEOF_LONG__` as 4, only for `--target=thumbv7em-none-eabi`. A loop over `unsigned char` behaves the same on both.
- The parser's random test can use POSIX `regcomp` with `REG_EXTENDED` on the Mac as a second judge of the syntax: `^wwvb1,(0|-?[1-9][0-9]{0,7}),(0|[1-9][0-9]{0,9})$`, with the bounds checked apart. Valid rows come from random D and T, and each invalid row from one named corruption. A mutant that reports a stale hand-over as garbled must fail.
- The firmware logs an app's name, path and load time when it starts it, and StartApp's command id and result, never the argument (applications/services/loader/loader.c:421, :513, :535; applications/services/rpc/rpc_app.c:132, :178). The argument can leak only through the app's own logs or the manager's.

**Edge cases**
- A signed 32-bit T would overflow at 2068-01-19T03:14:08Z, 2^31 s after 2000-01-01 and inside 2026-2099. A T accumulated in `uint32_t` wraps instead: a fresh T plus 2^32, 5,145,877,696, becomes 850,910,400, noon on 2026-12-18, and would pass as fresh.
- The longest valid version-1 argument, `wwvb1,-43201000,3155759999`, has 26 characters, so the 40-character cap never cuts a valid one.

### Setting and Checking the Clock

This lives in `internal/flipperclock`, shared by the manager and the probe. (Deepened: replaces `internal/device/clock.go`.) It reaches the Flipper through a narrow interface: Ping, GetDateTime and SetDateTime, each returning when its write began and when its reply arrived. The RPC calls stay in `internal/session/requests.go`. The wall clock and the zone are inputs. It runs while keys are paused and the screen stream is stopped (fact 38), from the step's start through StartApp. M1 builds the bracket, a single set with its field checks, the formatter and the start checks. M2 builds the retrying set and check after M1d, with only the branch that M1d finds.

1. **One reading.** The attempt reads the Mac's wall clock, its monotonic clock and the zone once.
   - The wall clock comes through `Service.wallClock`, which tests replace with `SetWallClock`. If wall time and monotonic time disagree by more than 5 ms at the end of the attempt, the Mac's clock was stepped, and the attempt doesn't count. The check compares `wallClock()` deltas with `time.Now()` deltas, as `checkAwake` does. If M1d shows that macOS slews its clock, the bound becomes a rate.
   - The zone comes from the bytes of `/etc/localtime`, read at each attempt and loaded with `time.LoadLocationFromTZData` under a fixed neutral name. Only the offset at that instant is kept. The manager never uses `readlink`, `time.Local` or `LoadLocation(name)`: Go falls back to UTC without a word, and `TZ` would override the Mac's setting (fact 61, owner question 14).
   - Any failure of the zone read gives one fixed text before anything changes on the Flipper (a WR25 check), and no error text from the read reaches the page. Under `testing.Testing()` the default reader returns an error.
2. **Round trips.** Ten Ping requests give the shortest round trip and the spread. If the shortest is over about 12 ms, the step ends at once as "USB too slow". (Deepened: was 20 ms.)
   - With back-to-back polls, u is about 1.0 × the shortest round trip after one edge and about 0.75 × after three, and never below half of it. So u ≤ 10 ms needs a round trip of about 12 ms or less. This relation sits next to WR2, and M1d moves both numbers together.
3. **Set.** The target is the next local second at least 100 ms away. (Deepened: was 300 ms.) The manager sends SetDateTime so that it arrives at that second: at the target minus half the shortest round trip.
   - The fields are checked first: year 2000-2099, and the weekday with Monday as 1 and Sunday as 7. Go's Sunday is 0 (fact 35).
   - A Go test proves that no field can overflow its protobuf type.
   - The set's own bracket, from just before its write to its OK, holds the new second's start. The firmware writes the RTC before it sends the OK, and the set waits for RSF, so the next GetDateTime already reads the new time (fact 27). A stamp taken after the write may steer the next attempt, but never bounds e.
4. **Check.** The manager polls GetDateTime around the next three second edges, back to back, with one clock request in flight. Each reply gives a whole second, read at some moment between the request's write and its reply.
   - Each poll's lower stamp is taken right before its write, after it has taken the write turn. Its upper stamp is taken when its reply is decoded. (Deepened: replaces stamps taken after the write returns.)
   - Two replies that straddle an edge bracket it. The brackets of several edges and the set's own bracket, shifted by whole seconds, are intersected. If the set's bracket overlaps none of the others, the set kept the old phase.
   - A single edge narrows the bracket to about two round trips, and three edges to about one and a half, so u, half its width, is about 1.0 × and 0.75 × the shortest round trip (step 2). (Deepened: replaces polls spaced so that their phase differs each time.) If the phase is unknown (the set kept it, or the probe's option B measures without a set), the polls run once every 50 ms until the first edge, then back to back around the next ones.
   - The result is the lag e (the Flipper's edge minus the Mac's) and its uncertainty u, half the bracket's width.
5. **Decide.** Pass when |e| ≤ 20 ms and u ≤ 10 ms. The attempt ends as soon as both hold, usually after the first edge, in about 1.3-2.5 s. Otherwise retry, moving the send time by -e, up to four attempts in all. An attempt that needs all three edges takes about 3.3-4.5 s, so four take about 13-18 s (WR2). The session-window check (A sync, step by step, step 2; WR25) counts 18 s. (Deepened: was about 3 s an attempt and 12 s at most.)
   - If the set kept the old phase (step 4), decision 8 applies at once, with no second attempt: the manager keeps the nearest second and passes e on. (Deepened: replaces waiting until e stays the same over two attempts.)
   - M2 builds only the branch that M1d finds. In a build without decision 8's branch, a kept phase ends in `clock_unconfirmed`, and nothing is sent.
6. **Hand-over.** D is the zone offset minus e, rounded to a millisecond. T is the Flipper's clock reading now: the value it was set to, plus the time since, minus e. T is floored to whole seconds, with the reading's local fields counted as seconds since 2000-01-01 as if they were UTC. The formatter refuses a D or a T outside the contract's bounds, so the manager can't send what the app would refuse as garbled.
7. **Restore.** Keys and the screen stream stay paused through StartApp and come back once, after its reply. After a failed step they come back before its message. (Deepened: replaces bringing both back before the start.)

**How M1d measures the set** (fact 27, decision 8). The probe's `-set` runs it, with the owner's OK for setting the clock (decision 16):

- It reads the old phase p0, modulo 1 s, with its u.
- An off-phase set aims about 500 ms from p0. If the phase lands within u of the aim, a set realigns the second. If it stays at p0, a set keeps the old phase. An offset under 3.9 ms means only one prescaler reloaded.
- An aligned set must then land within u, and leaves the clock right.
- Read-only checks follow at +20 min, and after 3 h or more in the same boot. The drift is the phase change over the time between, ±(u0 + u1) over that time. At 3 h that resolves it to within 2 ppm, where 20 minutes resolve only about ±5-17 ppm.
- The probe prints the phase modulo 1 s with u, the verdict and the drift, never the whole-second lag, which equals the zone offset. It also prints the round trips with the screen stream on and off, each attempt's wall-minus-monotonic difference, the Flipper's log level, and one measurement right after another app closes.

The fake Flipper gets a fake RTC (`internal/fakeflipper/rtc.go`). It needs no goroutine of its own: delayed replies use `time.AfterFunc`, which runs on the bubble's clock, as the fake's `after` already does. (Deepened: corrects "no goroutines"; AfterFunc is safe in synctest.)

- It keeps an offset from the bubble's clock, +2 s 437 ms by default, and stores SetDateTime's fields unchecked, as the firmware does.
- GetDateTime returns whole seconds.
- By default a set restarts the second's phase, inside the set's request-to-reply window, as on the Flipper. A switch keeps the old phase instead (decision 8).
- It handles one request at a time, as the firmware does, and sends no frame after StopScreen's OK.
- It takes lists of delays for each request and reply: unequal and jittery. It can hold a reply behind a screen frame, stall the port for 10 ms during the set, or jump the clock during the check. It can also deliver a reply before Write returns, hold the writing goroutine 2 ms after Write, and turn the desktop lock on during the step.
- Tests move the wall clock only through `SetWallClock` shifts, for the years 1999, 2026 and 2100. They never move the bubble after the Service starts: a bubble starts at 2000-01-01 and only moves forward (fact 62).
- Its defaults are marked "likely" until M1d replaces them with measurements.

#### Research Insights

**Implementation details**
- `Session.send` takes the write turn, registers `waiting[id]` and then calls `stream.Write` (internal/session/session.go:210-232), which can loop and sleep 10 ms while the port is full (internal/usb/stream.go:190-213). The Flipper reads its clock right after it decodes GetDateTime (applications/services/rpc/rpc_system.c:124-130 in firmware 1.5.1). So a reply can be decoded before `Write` returns, and the lower stamp belongs between the turn and `stream.Write`.
- StopScreen joins the frame thread before it sends its OK (applications/services/rpc/rpc_gui.c:168-194, join at :185), so after that OK no frame shares the send path with a clock reply.
- GetDateTime and SetDateTime each log a Debug line before their work (rpc_system.c:124, :153). At log level Debug that busy-waits about 1.4 ms at 230,400 baud and 33-36 ms at 9,600 (fact 82). The read stays inside its bracket, but the round trip grows. The probe reads `system.log.level` through DeviceInfo, and troubleshooting names both settings, Log Level and the baud rate.
- The bench already shifts the wall clock by a counter (internal/device/bench_test.go:61). The same pattern gives a stepped Mac clock and the years 1999, 2026 and 2100: inside a bubble, only such shifts make wall and monotonic time differ (fact 62).
- `time.Local` is a plain package variable (`go doc time.Local`), so tests set it only in `TestMain`. A write in a test or at package level races with every reader.

**Performance**
- A simulation with back-to-back polls (the read anywhere between write and reply, with exponential jitter) gives u ≤ 10 ms from one edge in 93-100% of attempts at a 2 ms shortest round trip. With four attempts, about 80-99% of syncs pass at 12 ms and 27-54% at 16 ms. With an unknown phase, back-to-back polls from the start need a median of about 190 polls at 2 ms; one poll every 50 ms until the first edge needs 26, for a u about 11% wider. M1d's measurements replace the model.

**Edge cases**
- A Bluetooth RPC session takes the same busy mutex as USB (fact 50), so a connected phone app lengthens the round trips and can push a sync over the 12 ms cut-off. M1d, D1 and D2 run with Bluetooth off.

### Keying the Carrier

**Start** (glue, `flipper/carrier.c`). The order is fixed, and the fake TIM1 refuses any other. Before step 1, the app's start checks pass: the firmware is 1.5.1 (`version_get_version(NULL)`, fact 59), the RTC's prescalers are 127 and 255 (the LL getters), BYPSHAD is 0 (fact 29), and the hand-over, its freshness, the night window and the session window are valid. Each refusal shows its text and makes no TIM1 or RFID pin call. (Deepened: the leap-second guard and the year range moved here from the stop paths: a start whose session window [start, latest end] contains the end of 30 June or 31 December UTC, or leaves 2026-2099, is refused.)

1. If TIM1's bus is already enabled, another program is using it: another app, or a console RFID, IR or NFC command. (Deepened: replaces "another app or service". No firmware service uses TIM1 on an idle Flipper, where its bus stays off from boot.) The app shows "The 125 kHz coil is busy" and sends nothing (fact 23). This exit touches nothing, neither the stop nor `pins_reset`, because `tim_read_stop` would turn off the other user's bus clock (fact 57).
2. Step 1's check and three calls run inside one FURI_CRITICAL section, where nothing blocks: `furi_hal_rfid_tim_read_start(59981.0f, 0.5f)`, then `furi_hal_rfid_set_read_pulse(0)`, which turns the carrier off, then `furi_hal_rfid_pin_pull_release()`, which sets PA2 high as the firmware's own writers do (fact 54). Then `furi_hal_rfid_set_read_period(arr)` with arr = N - 1 = 1,066, and a read-back of ARR 1,066, compare value 0 and MOE on, through the LL TIM getters (decision 4). Any other value runs the stop path before the first carrier. (Deepened: replaces "then at once `furi_hal_rfid_tim_read_pause`": `tim_read_start` returns with the carrier on, so the compare value turns it off microseconds later, and MOE stays on.) The `tim_read_start` call is the only floating-point code in `flipper/`. The app also enters insomnia itself. A flag records each acquisition (`tim_started`, `insomnia`).
3. The keying thread gets priority High before it starts, since `furi_thread_set_priority` works only on a thread that hasn't started. It anchors at once, runs the jump check and posts an event each second, so the UI watchdog's 3 s rule holds during the wait, but keys nothing until the carrier is armed. Under owner question 19 (default yes), the screen says "Press OK on the Flipper to start sending", and only an OK from the Flipper's own button (`sequence_source` HARDWARE, fact 81), within the arming bound in contract.h (about 60 s), arms it. Main records the OK in an atomic `armed` value that the keying thread reads before each second's edges; it isn't a thread flag. The carrier comes on (compare value 533) at the first on-edge of the next UTC second, 0.2-0.8 s into it (WR10). No OK in time runs the stop, and the Ended screen says "Nothing was sent." (Deepened: replaces "switches the carrier on (`tim_read_continue`) only at the first scheduled edge". This order also reports a busy coil before the owner presses OK.)
4. At the first carrier, the app sends the backlight's enforce_on once and calls `expansion_disable`, each recorded by a flag (`backlight_on`, `expansion_off`). The 20-minute cap counts from this first carrier (WR13).

**The keying thread** (`flipper/keying.c`, priority High; decision 9):

- **Anchor.** (Deepened: replaces the cycle counter and the vernier. The cycle counter stops while the core sleeps between ticks unless the Flipper's Debug setting is on, and wraps every 67.1 s, fact 56.)
  - Each second, after the last on-edge at 800 ms, the thread takes six RTC reads one tick apart near 900 ms. Each reads the sub-second, time and date registers in that order, inside one critical section (fact 29), and is stamped there with `furi_get_tick()` and SysTick->VAL. If SCB->ICSR shows the SysTick interrupt pending, the stamp gets one more tick.
  - The first sub-second step in the burst gives the moment the RTC's second began, in tick time, to within about 1 ms (budget 2 ms). The same burst runs before the first edge.
  - The math is pure integer code in `core/anchor.c`, tested on the Mac over ppm, phase and tick wrap, with mutants. The missed-edge rule sits in `core/session.c`.
  - It never waits inside a critical section (fact 32).
- **Jump check** (WR8). The new anchor must be the last one plus one second, within ±10 ms, and the clock's reading must have moved by exactly one second. Otherwise it stops with "The Flipper's clock changed". (Deepened: replaces "within 50 ms". Anchor noise is about 2.6-5.6 ms at the worst tick-to-RTC rate gap of 550 ppm, and a foreign set that restarts the fraction within 50 ms of the old phase would pass unseen.)
  - A sub-second value above 255 counts as a change.
  - A clock that stops moving gets its own text: "The Flipper's clock stopped." The next step is to restart the Flipper and sync again, with no promise that the restart fixes it.
  - Tests run at 550 ppm. A foreign shift of 20-30 ms must stop the session, and a mutant that widens the window to 50 ms must fail.
- **Edges.** The core turns the anchor, D and the clock's reading into the next two edges. The thread waits for each edge with `furi_thread_flags_wait` on the stop flag, so a stop wakes it at once. (Deepened: the timeout is relative and the call returns error codes, fact 53, so the loop is spelled out.)
  - It reads the tick once: `left = (int32_t)(deadline - furi_get_tick())`. If left > 1, it waits with a timeout of left - 1. A result with bit 31 set (FuriFlagError) is a timeout or an error, never a flag, and any return other than STOP reads the tick again. The last tick goes by `furi_delay_until_tick(deadline)`, so a stop waits at most 1 ms. It never passes 0, a negative value or more than about 1,100 ticks as a timeout.
  - If -L ≤ left ≤ 0, with L the 5 ms wake budget, it keys at once and records the lateness. If left < -L, the edge is missed. (Deepened: replaces "a deadline that has already passed counts as a missed edge".) The diagnostics page shows missed edges. A missed edge is never made up late, and three in a row stop the session.
  - The tick is 32 bits and wraps after about 49.7 days. All tick arithmetic is wrap-safe, and the tests start near the wrap (fact 31). A mutant writes the deadline test as now >= deadline.
  - Only STOP is ever set on the keying thread.
  - The fake counts the timeout from its clock at the call, and a hook can move the tick between the read and the wait. A timeout of 0 returns ErrorResource. FuriWaitForever blocks until a flag and fails the test if none comes. A timeout of 2^31 or more is a violation. `furi_delay_until_tick` with a passed deadline returns its error status.
- **Keying** is by compare value: 533 on, 0 off, with MOE left on. (Deepened: replaces MOE off and on, pause and continue. With MOE off the pin floats, proven by RM0434's output-control table, and WWVB's lows last 200-800 ms, far longer than the 144-240 µs gaps of the firmware's T5577 writer, fact 22.) A compare value of 0 holds the coil pin low, the firmware's own idle "pulldown" state (facts 54, 55). Off takes effect at once; on waits at most 534 counts (8.3 µs). The counter keeps running, so the carrier's phase continues across each gap (fact 22). No code writes OSSI or BDTR, and fake rule 4 accepts only the compare values 0 and 533.
  - MOE gating is only a D1 comparison. The diagnostics page then shows the battery current (`furi_hal_power_get_battery_current`): on battery, compare the carrier stopped, running and paused for 5 s; a rise while paused means a half-on driver. The other PA2 state is a no-hardware rung, built as a build choice. (Deepened: replaces the OSSI rung of decision 20. Ringing isn't the risk; a driver input left floating for up to 0.8 s each second is.)
  - The carrier is keyed fully off. That is a deeper drop than WWVB's 17 dB, and AM receivers detect it all the same (likely, checked in D1).
- **Its rules.** The keying thread takes no mutex. It calls no FURI_LOG, printf, snprintf or FuriString, keeps no local array over 64 B, and uses no float.
- **Events to the UI thread**, through a message queue that never blocks the keying thread: each second's symbol, the stop reason and the worst lateness. Each post uses a timeout of 0 and is best effort. The keying thread also stores the stop reason in a variable that the main thread reads on every wake, so a full queue can't lose it.

**Stop** (`flipper/carrier.c`, one function). (Deepened: replaces "called exactly once on every exit". Only the main (UI) thread runs it, once per successful start. A path that never started TIM1, or found its bus busy, never calls it: `tim_read_stop` only turns TIM1's bus clock off, and turning off a bus that is off reboots the Flipper, fact 57.)

- Main sets STOP, joins the keying thread, runs the stop, frees the thread and returns. Its own waits use a timeout of 1 s or less and check the sticky stop request each time.
- The keying thread decides the stop reasons it sees, sets the carrier off as its last keying action, stores the reason, posts it, and returns. It never calls the stop.
- The stop releases, in reverse order, only what a flag says is held: `expansion_enable`, the backlight back to auto, the loop pin (PA7) back to analog, the carrier off, `furi_hal_rfid_tim_read_stop` once, `furi_hal_rfid_pins_reset`, and the insomnia exit. If W9 is built, its update interrupt goes off and its ISR is cleared before the carrier goes off.
- The paths that call it: Back's Press on any screen, the page's Stop (Back), the exit signal from `loader close` (a signal callback set with `furi_thread_set_signal_callback`; facts 37 and 51), the stored reasons (the cap, midnight, a clock jump, a stopped clock, three missed edges), the UI watchdog (no keying event for 3 s, or its own tick count past the cap + 2 s, each with a mutant), no OK in time, and any error after the start. (Deepened: Back acts on its Press, not on Short or Long. The leap-second guard and the year range are start refusals now.)
- **Callbacks** only ask for a stop. The signal callback is set from the app thread first thing and cleared to NULL as the first teardown step. It sets a sticky atomic stop request, posts a wake-up with a timeout of 0, and returns true for `FuriSignalExit`. The input callback sets the same request or posts with a timeout of 0 (fact 52). Draw reads the model under the model's own mutex, never calls `view_port_update` while holding it, and does no heavy formatting.
- The fake TIM1 fails a test that doesn't end with exactly one stop and one pins reset per successful start, or that stops on a path that never started or found the bus busy. (Deepened: replaces "exits without exactly one stop and one pins reset", which fake rule 4 now says this way.) After "busy", any TIM1 or RFID pin call is a violation. At exit, the backlight's enforce_auto count must equal its enforce_on count (fact 58). A keying thread still alive when the entry point returns is a violation, and so is a stop from the keying thread or a callback. The fakes deliver signal, input and draw from separate threads, and any TIM1 call, notification, wait or join there is a violation. So is a blocking put in the input callback, a notification sequence outside static storage, or any mutex taken by the keying thread. A flag set on an ended thread that isn't freed yet is allowed.

#### Research Insights

**Best practices**
- The flag wait's error codes, 0xFFFFFFFE for a timeout and 0xFFFFFFFD for a timeout of 0, each have every bit set but one, so a bare `& STOP` test reads them as a stop; the FuriFlagError check must come first (`furi/core/base.h:21-24`; `furi/core/thread.c:592, :601, :617, :619`). An unsigned `deadline - now` one tick late is 0xFFFFFFFF, which is FuriWaitForever (`base.h:13`), so the wait would end only on a flag, and the cap and midnight checks would stop running.

**Implementation details**
- `tim_read_start` calls pins_read, which drives PA2 low and puts PB13 on AF1 (`targets/f7/furi_hal/furi_hal_rfid.c:141-151, :185`), and it ends with `LL_TIM_EnableCounter`, then `tim_read_continue` (`:199-201`). Its output-compare setup enables only CH1N, with default polarity (`:192-197`). `set_read_period` is `LL_TIM_SetAutoReload` (`:422-424`), and `set_read_pulse` writes CCR1 (`:426-428`).
- The read-back uses header inlines that need no import: `LL_TIM_GetAutoReload`, `LL_TIM_OC_GetCompareCH1` and `LL_TIM_IsEnabledAllOutputs` (`lib/stm32wb_hal/Inc/stm32wbxx_ll_tim.h:1786, :2666, :3753`). The fakes give them shadow definitions in `tests/fake_sdk`, as they do for the LL RTC inlines.
- SysTick's reload value is 63,999 (`targets/f7/furi_hal/furi_hal_clock.c:191`), so SysTick->VAL counts 64 MHz cycles down within each 1 ms tick, and it keeps counting while the core sleeps (RM0434 Rev 16 p.146).
- If W9 is built, it needs no DMA. TIM1's repetition counter, with ARR preload on (RM0434 Rev 16 p.706) and RCR = 99, gives an update every 100 carrier periods (1.67 ms). An ISR set with `furi_hal_interrupt_set_isr` writes the next ARR from `{1066, 1066, 1065}`; its vector `FuriHalInterruptIdTim1UpTim16` is shared with TIM16, so it checks TIM1's own update flag. Model: phase wander at most 0.39 rad, the main line 0.06 dB down, first sidebands at ±200 Hz about 22 dB down. The fake refuses a second `set_isr` and an enabled update interrupt with no ISR. The RTC alarm is no rung: its grid is 3.906 ms, and alarm A belongs to the firmware.
- If W8 is built, PB13 can leave the timer (`furi_hal_gpio_init` as a push-pull output, then written low) while TIM1 keeps driving PA7 on AF1, which carries TIM1_CH1N (`targets/f7/furi_hal/furi_hal_pwm.c:22-45`). pins_read holds header pin 17 (PB14) open-drain low (`furi_hal_rfid.c:136-139`; `targets/f7/furi_hal/furi_hal_resources.c:139-143`), so the loop's return goes to GND, never to pin 17.

**Edge cases**
- The loader joins only the app's main thread, then ends insomnia and frees the FAP image (`applications/services/loader/loader.c:754-767`). A keying thread still running then would run from freed memory.
- The exit signal callback runs on the loader's own thread, with no lock, inside the loop that also answers `loader info`, AppLockStatus and StartApp (`loader.c:791-797, :884-887`; `furi/core/thread.c:381-391`). `loader close` prints "was closed" as soon as it returns true (`applications/services/loader/loader_cli.c:95-107`), and `loader signal` sends any number (`:109-128`). A put with a timeout of 0 into a full queue returns ErrorResource and drops the event (`furi/core/message_queue.c:83-87`), so only a sticky request can't be lost.
- After a shift, the sub-second value can exceed PREDIV_S (255), and the time and date then read one second ahead (RM0434 Rev 16 p.997). RTC_CR survives a system reset (p.987), so a BYPSHAD bit left by another program stays set.
- OK (PH3) and Back (PC13) disturb the LSE when they toggle, with no workaround (ES0394 Rev 18 §2.2.15 p.12, §2.2.6 p.10). On an LSE failure the RTC stops being fed until a backup-domain reset (RM0434 Rev 16 p.201), while 1.5.1 only logs "LSE CSS fired: but LSE is alive" (`targets/f7/furi_hal/furi_hal_interrupt.c:270-280`). D2 presses OK 20 times in a minute and compares the tick-vs-RTC rate with a quiet minute.

**Performance**
- The worst tick-to-RTC rate gap is 550 ppm: the LSE's ±500 ppm (DS11929 Rev 18 Table 57 p.120) plus the HSE's 50 ppm (Table 54 p.118), or 0.55 ms per second between anchors.
- Bluetooth's event thread also runs at High (17), with time slicing (`furi/core/thread.h:39`), so Bluetooth traffic can delay a keying wake by a tick. Bluetooth off is a precondition of D1's timing.
- After each off edge the tuned coil rings down with a time constant of Q/(π × 125 kHz), 25-127 µs at Q 10-50, so it falls to 1% within 0.12-0.59 ms (model), far too short for a receiver filter of a few hertz to see. Full on/off keying lowers a minute's mean amplitude to 0.620 against WWVB's 0.674 (0.72 dB), and the drop is seen 0-23 ms sooner than a 17 dB drop (model, fitted to the T4225B's drop delay of 45-80 ms).

**References**
- RM0434 Rev 16 Table 177 p.784 (MOE 0 with OSSI 0 gives Hi-Z; with only CCxNE set, OCxN follows OCxREF), p.733 (a compare value of 0 holds OCxREF at 0), p.740, and p.792 (OSSI 0 hands the pin to the GPIO logic); ES0394 Rev 18 §2.10.2 p.23 (the timer output works as expected outside toggle mode); `furi/core/kernel.c:141-167` (`furi_delay_until_tick` is absolute and returns at once for a passed deadline).

### The App: Screens, Keys and Sounds

- **Idle**, with no valid hand-over, the menu start included:
  - "Start a sync from the Mac: click Set my watch in the manager page." Or the refusal text (WR6), each with one next step: a stale or garbled hand-over gets "Click Set my watch again."; another version gets WR26's reinstall text; an app newer than the manager gets "Build the manager again as the setup guide says, then start it again." The firmware, prescaler and BYPSHAD refusals get plain texts too.
  - Down opens the guide. Back exits.
  - In a build with the wire loop, the emitter choice sits here, never on the sending screen.
- **Ready to send** (owner question 19, default yes). TIM1 has started with the carrier off. The screen says "Press OK on the Flipper to start sending". Only an OK whose `sequence_source` is HARDWARE arms the carrier, within about 60 s (the bound is in contract.h). An OK from the page or the probe is SOFTWARE and never arms. No OK in time ends with "Nothing was sent." and "Click Set my watch again." If the owner answers no to question 19, this screen goes, and transmit rule 10 adds its reverse: no script or agent ever sends a launch of Set My Watch. Limit: the console's `input send` leaves the source unset, but the console needs the serial port, which the manager holds while it runs. A W6 test checks that a software OK never arms, and a mutant that skips the source check must fail.
- **Sending:**
  - the seconds to the next minute in large digits, labelled "next minute" in the small font, with contract.h's digit rule (60 at second 0, the same as the page);
  - the minute being sent, in the Flipper's local time;
  - the minutes left, the mute state, and "Start your watch's receive now" for the first 2 minutes, then "Receiving? Touch nothing." and "GET on the watch? Press Back." in turn (Deepened: replaces the receive instruction shown for the whole session, since on some modules a second press ends the receive already running);
  - the backlight kept on, with one enforce_on per session.

  Back stops. OK mutes or unmutes. Down shows the guide while the carrier keeps going. The Keys item below says which event of each press counts.
- **Keys.** While sending, Back acts on its Press on every screen, guide pages included: the stop path runs and the app exits at once. The app remembers that press's sequence (source and counter) and ignores its later events. OK, Up and Down act on Short only: OK mutes, Down opens the guide, and Up on the first guide page returns to the sending screen. Release, and Releases with no Press before them, do nothing. (Deepened: replaces "Back (short or long)". Long comes 300 ms after Press and Short only at release, so only Press meets WR13's 0.2 s, fact 81.)
  - Tests: Back's Press alone stops; the page's Press, Short and Release back to back end with one stop and the app gone; a long Back stops before Long arrives; Back on a guide page stops; six lone Releases after OK and Down change nothing.
  - Mutants: Back only closes the guide; mute toggles on Release.
- **Ended:**
  - the reason, in plain words, each with one next step (drafts): 20 minutes up, "No GET? Click Set my watch again."; midnight, "Try again from 5 a.m."; the clock changed, "Close qFlipper and the phone app, turn Bluetooth off, then try again."; the clock stopped, "Restart the Flipper, then sync again."; three missed edges or the watchdog, "Turn Bluetooth off, restart the Flipper, then try again."; the coil busy, "Restart the Flipper, then try again."; no OK in time, "Nothing was sent. Click Set my watch again." (Deepened: replaces "the owner's stop". The Ended screen shows only after stops the owner didn't ask for; after the owner's Back or the page's Stop the app exits at once.)
  - "If your watch shows GET with today's date, it is set." Back exits. The screen ends with "ERR? Press Down for help.", and Down cancels the auto-close.
  - It closes itself after about 15 s, and a new Back press exits sooner. So "no app open" means "carrier off" within a bounded time, for the page, the probe and scripts.
- **Guide:** pages of text on the same ViewPort, turned with Up and Down, with no text box or widget, so no extra fakes are needed. Every page passes the fit test.
  - Pages include "If the watch shows ERR (or N), or nothing", in seven steps, and "You don't need to wait for the next minute."
  - One line says: "Touch nothing, watch or Flipper, until the watch shows GET or ERR. To mute, press OK before you start the receive, or use OK on the page's live screen."
  - The last page is the diagnostics page.
- **Fit test.** It counts pixels with per-font advance tables that record what `canvas_string_width` returns, a behaviour of the API, not copied font data (decision 3). Each line's width must be at most 128 px minus its x. FontBigNumbers has 18 glyphs (space * + , - . / 0-9 :), 12 px apart, so at most 10 fit a line. A diagnostics check on the device draws every text once and reports any that is too wide. (Deepened: replaces counting characters: FontSecondary is proportional, and 27 characters take 134-215 px, fact 67.)
- **Sounds:** a short click each second and a higher, longer tone at second 0. A two-tone warning a minute before the cap, and a falling tone at the end.
  - They follow the Flipper's volume and silent mode (fact 34). They come only from the UI thread, at most one a second.
  - The app plays only its own note sequences, kept in static storage. None turns the vibration motor on (fact 66): the fake counts `message_vibro_on` and `message_force_vibro_setting_on` as violations, and a mutant that plays `sequence_success` must fail.
  - No tone has a harmonic within ±100 Hz of 60,000 Hz. A core test computes each tone's real frequency as 128,000/floor(128,000/f). That rules out 4,000, 2,000, 1,333, 1,000, 800, 500 and 400 Hz, and the notes B6 and B7 (fact 65).
  - Mute lasts for the session only (owner question 10). (Deepened: the sound check moves from D1, whose first slice has no sounds, to D2: two receives at the guide's distance, one with sound and one muted. "Mute" is the first step after an ERR, and WR15 and owner question 10 point at D2.)
- **Diagnostics page** (the guide's last page, in the one release build). (Deepened: replaces the DEBUG build, `make fap DEBUG=1`, and its carrier field. D1, D2 and D3 all use the release build, and the carrier field went with the N = 1,066 carrier.) It shows:
  - the state, the stop reason and the time left;
  - the sent UTC year, day of year and hh:mm:ss, and the DST and leap flags;
  - the worst lateness, counted from the edge's instant, and the missed edges since the start;
  - the worst anchor spread, the tick-vs-RTC rate, and the RTC's calibration register, read once;
  - ARR, the compare value, the keying mode, and whether TIM1 is on;
  - the free heap at the app's peak, and both threads' lowest free stack;
  - the battery current, when MOE gating is tried.

  It shows no local time and no D, so UTC and local time never share a screen (decision 14). Its numbers are read and noted; no picture of it is kept. The app never logs D, T, the argument, a clock reading or the local minute, in any build: the fake FURI_LOG keeps its lines, and teardown fails if one holds those values. D1's variants (the other PA2 state, MOE gating, the exact 60 kHz average) are build choices, `make fap RUNG=...`, refused by #error outside the closed set and built into their own folder. `make install` names the variant it installs.

#### Research Insights

**Best practices**
- The input service publishes Long when its 150-tick timer fires a second time, 300 ms after Press, from the timer task at priority 2, and Short only at release (`applications/services/input/input.c:13-14, :43-44, :140, :146-147`; `targets/f7/inc/FreeRTOSConfig.h:66`). The GUI keeps every event of a press with the ViewPort that got its Press (`applications/services/gui/gui.c:310-315`), so the press that stopped a session still sends its Short and Release to the app's one ViewPort.
- The manager sends six lone Releases whenever it starts sending keys (`internal/device/keys.go:70-81`), which is why lone Releases must do nothing.

**Implementation details**
- The key's source is in the public header (`applications/services/input/input.h:15-16, :30-41`). RPC keys are marked SOFTWARE (`applications/services/rpc/rpc_gui.c:223`), the Flipper's buttons HARDWARE (`input.c:39, :133`), and the console's `input send` leaves the field unset (`applications/services/input/input_cli.c:53, :94`).
- FontPrimary is helvB08, FontSecondary haxrcorp4089, FontKeyboard profont11 (6 px monospace, so 21 characters fill 126 px) and FontBigNumbers profont22_tn (`applications/services/gui/canvas.c:159-166`). The screen is 128 px wide (`applications/services/gui/gui_i.h:20`), and `canvas_string_width` is exported (`targets/f7/api_symbols.csv:864`). "The Flipper's clock changed" takes 136 px in FontPrimary and 113 px in FontSecondary; "12:34" takes 58 px in FontBigNumbers.
- The speaker runs TIM16 at 128 kHz (prescaler 500), truncates the autoreload, and sets the duty to volume³/2 (`targets/f7/furi_hal/furi_hal_speaker.c`); B7 sits at `notification_messages_notes.c:510-513`. Computed levels at 60 kHz: the 4,000 Hz tone's 15th harmonic is about 48 dB down at full volume and 27.5 dB at volume 0.5 or lower, the 2,000 Hz tone's 30th about 33.5 dB, and the 1,000 Hz tone's 60th about 40 dB. How strong the speaker's field is at 60 kHz is a guess.
- `notification_message` queues only a pointer, and the app's wrapper waits for the queue at exit (`lib/flipper_application/flipper_application.c:243-245`), so a sequence built on the stack would be read after it is gone. `view_port_update` waits at most 2 ticks, then logs "ViewPort lockup" (`applications/services/gui/view_port.c:187-188`).

**Edge cases**
- A button press can end a receive already running: "To interrupt a receive operation and return to the Timekeeping Mode, press any button" (Casio guide 5121, https://www.casio.com/content/dam/casio/global/support/manuals/watches/pdf/51/5121/qw5121_EN.pdf). Guide 3495's troubleshooting asks to minimize movement during a receive (https://support.casio.com/global/en/wat/manual/3495_en/UQIDSYnfxmpkoz.html).

### The Manager

- **Known app.** `internal/device/apps.go` gets `"Tools/set_my_watch.fap": {Name: "Set My Watch", NeedsTime: true}` (owner question 2), with the JSON name `needsTime`, like `lends`. The page finds the app by this flag, as `web/src/lend.ts:31-35` finds the reader.
  - A Go test in `internal/device/apps_test.go`, beside `TestSDCardReaderIsKnown`, reads `flipper-apps/*/application.fam`. It checks each app's appid and category exactly against the known app's path, and its name exactly against Name. (Deepened: replaces "the comparison ignores case": the known-app lookup is exact, `apps.go:46`, and only the open-app check ignores case, `apps.go:85-89`.) One Go reader with a fixed line grammar reads both `application.fam` and `sdk.mk`, and fails on any unknown line.
- **Launch** (`internal/device/launch.go`) for a `NeedsTime` app:
  - the WR25 checks before `begin`, in `internal/flipperclock`, which the probe's `-watch` shares: the Mac's date in 2026-2099; the zone, read from the bytes of `/etc/localtime`, with one fixed text on any failure and no error text from the zone read in the message's Detail, since that text names the zone (fact 61); the night window [00:00, 05:00) local against the session window [start, latest end]; the session-window guard; and last, the firmware is 1.5.1, a constant tied to `sdk.mk` that replaces the literal at `internal/device/firmware.go:23`. (Deepened: adds the firmware and zone checks; "listed" moves to the page, see Unlisted app.)
  - the new question for itself (WR1): Confirm gets `restart: true` ("Set My Watch is already open on the Flipper. Start a new sync? If it's sending now, it stops, and your watch's receive must start again."), and a second flag for another launch while a status is held ("Set My Watch is sending. Closing it ends the sync, and your watch's receive fails.");
  - one new step, `clock` ("Setting the Flipper's clock"), between closing and starting, and the page's progress() gets an exhaustive Record of step texts, so a missing text fails tsc (Deepened: replaces the two steps `setting_clock` and `checking_clock`);
  - DesktopIsLocked again after the clock step, before StartApp, because auto-lock can fire while keys are paused (fact 64): a locked Flipper gets `locked` and no StartApp;
  - StartApp with the hand-over. Keys and the screen stream stay paused from the clock step through StartApp, and come back once after it;
  - for status 16, `wrong_firmware` if the firmware isn't 1.5.1, else `start_failed`, never `loadInConsole` (Deepened: replaces the memory check, since status 16 carries no reason);
  - for status 17, one restart of the whole launch through the existing `l.again`; a second 17 gives `busy` with watch wording.

  The status ends at once when the manager itself closes or relaunches Set My Watch.
- **Unlisted app.** (Deepened: replaces "`launch` with a path that isn't in the list gives `app_missing` at once".) `Tab.Launch`, `Tab.start` and `docs/protocol.md:47` stay as they are, so the manager still ignores a launch for a path it doesn't list (fact 39). The page keeps the button aria-disabled while the list loads. Once the list is read without Set My Watch, the page shows "Set My Watch isn't installed" with the setup guide's link (WR4). Status 15 still goes through findMissing. Outside phase ready the list is empty (`internal/device/service.go:142-145`), so no false message appears.
- **Watch status** as a Service field, like `s.lent` and `s.usbApp`. (Deepened: replaces a field kept only in `State`, which every start, connection end and no-tab reset rebuilds whole.) The Service copies it into every `State` it builds: in use(), after(), end(), connect and obstacle, and Run's no-tab reset. So it survives a page reload, a second tab, a reconnect, an unplug, a Mac sleep, 30 s with no tab and a session error. `clone()` copies the new field.
  - JSON `watch: {startedAt, latestEndAt, withinMs}`, camelCase like every key in State. (Deepened: replaces `{started, latest_end, match_ms, uncertainty_ms}` with UTC instants as text.) The instants are whole Unix milliseconds (UnixMilli). `startedAt` is null until StartApp's OK arrives. `withinMs` is rounded up from |e| + u. `watch` is always present, as an object or null, like `launch` and `card`. If decision 8's keep-phase branch is ever built, the object gets a kind tag and the panel a second sentence.
  - `latestEndAt` is the Mac instant of T plus the freshness bound (30 s), the arming bound (about 60 s, owner question 19), the start bound (2 s) and the cap (20 min), all from contract.h, with times read through `s.wallClock()`. (Deepened: replaces "StartApp's send time + 15 s + 20 min + 1 s": the app accepts a hand-over up to 30 s old, so the manager's 15 s wait for StartApp's reply doesn't bound the app's start.) It only hides the panel, so the page never shows the end before the app's own.
  - The time left shown is startedAt + 20 min + 1 s - now, rounded as the Flipper rounds, and shown only once startedAt is known. Under owner question 19 it runs ahead of the Flipper's own count by the time the owner takes to press OK, so it never promises more time than there is.
  - WR25's night check adds the longest clock step, 18 s, and, when an app must close, the close's 5 s, to this latest end.
  - The status ends only when (Deepened: replaces "when another app is open": AppLockStatus answers only yes or no, and any key clears the app's name):
    - `wallClock()` passes latestEndAt, checked on each 2-second pass and whenever a tab reads;
    - a check while connected finds no app open;
    - an open-app answer comes late (over 300 ms: an app has loaded since, so Set My Watch is gone);
    - the manager itself closes or relaunches Set My Watch;
    - a new start replaces it.

    It never ends on a connection end, a phase change or zero tabs. At a reconnect while a status is held, use() already opens a console first: it asks `loader info` once, and keeps the status only if Set My Watch is the open app. The limit: a switch to another app between two checks goes unseen.
  - A connect while Set My Watch runs leaves it alone: no close, no restart.
  - While the phase isn't ready, or the manager has stopped, the page keeps the countdown and the time left, hides Stop, and says: "The Flipper isn't connected. If Set My Watch is still sending, it stops by itself within N min. To stop it now, press Back on the Flipper." It shows no ended text on that change. When the page's connection stops (lost or stopping), stop() keeps the last `watch` and adds the same sentence.
  - The panel never claims "sending" from "app open". It says: "The Flipper's screen shows whether it is sending."
  - M2's tests: unplug and replug mid-session; 30 s with no tab, then a tab; errAsleep with the wall clock jumping; a session error; a restart that ends the old status at the close; and a clone() test by reflection that nothing is shared, which fails today on Card, so Card is copied too. TestRandomUse gets watch launches, and its must-come-up list gets the new codes.
- **Messages** (`internal/device/messages.go`, with word-for-word tests). The texts are drafts, each split into Text and Next like every existing message, with codes named by situation. M2 and M3 settle them.

| Code | When | Text / Next (drafts) |
|---|---|---|
| `app_missing` (watch wording) | status 15 only (Deepened: an unlisted app is now the page's own text, see Unlisted app) | "Set My Watch isn't installed on the Flipper." / "Install it as the setup guide says, then click Set my watch again." |
| `wrong_firmware` (Deepened: replaces `watch_firmware`) | WR25, before any question or clock set, or status 16, when the Flipper's firmware isn't 1.5.1 | "Set My Watch is built for firmware 1.5.1, and this Flipper has {version}." / "It can't start until the project supports {version}." msgReaderMismatch gets the same "built for firmware 1.5.1, and this Flipper has" wording. |
| `no_memory` (watch wording) | (Deepened: dropped. Status 16 carries no reason, so a memory check can't tell, and `start_failed` already says to restart.) | none |
| `start_failed` (watch wording) | status 16 on firmware 1.5.1 | "The Flipper couldn't start Set My Watch." / "Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then click Set my watch again. If it repeats, install the app again." |
| `clock_unconfirmed` | four attempts without a pass, or at once when the shortest of ten round trips is above about 12 ms ("USB too slow"); also a keep-phase result on a build without decision 8's branch | "The Flipper's clock couldn't be matched to your Mac's closely enough. Nothing was sent." / "Try again in a minute." |
| `night` | WR23: the session window touches [00:00, 05:00) local | "Most radio clocks listen for the real time signal from midnight to 5 a.m., so Set my watch is off from about 22 minutes before midnight until 5 a.m." / "Try again from 5 a.m." |
| `bad_date` | the Mac's date is outside 2026-2099 | "Your Mac's date looks wrong." / "Check it in System Settings, then try again." |
| `locked` (watch wording) | a locked Flipper, before the question or right after the clock step | "The Flipper is locked." / "Press Back three times quickly on the live screen, then click Set my watch again." |
| `launch_interrupted` (two watch variants) | the connection drops before StartApp, or after it | Before: "The connection was lost while opening Set My Watch. Nothing was sent." / "Click Set my watch again once this page shows the Flipper." After: "The connection was lost while opening Set My Watch." / "Look at the Flipper itself. If it says to start your watch's receive, start it, and press Back there after GET. If not, click Set my watch again once this page shows the Flipper." The second goes when `state.watch` turns null. |
| `busy` (watch wording, new) | a second status 17 | "The Flipper is busy and can't open Set My Watch now." / "Wait a moment, then click Set my watch again." |
| a new code for the leap-second window | the session window contains the end of 30 June or 31 December UTC | "Set my watch is off for about 22 minutes twice a year, before the moment a leap second can come." / "Try again in {N} minutes." Never a clock time. |
| a new code for the zone read | `/etc/localtime` can't be read or parsed | One fixed text: "The manager couldn't read your Mac's time zone." / "Check Date & Time in System Settings, then try again." |
| `watch_ended` | (Deepened: dropped. The page owns the ended text.) The panel goes away while the phase stays ready, once per startedAt, unless this tab sent Stop, a watch launch is running, or the phase left ready | Page text: "Sending has stopped." / "If your watch showed GET with today's date, it's set. If not, see If the watch shows ERR in the setup guide." |
| (start event) | (Deepened: dropped. A good start ends with `focus_remote` only, and the page builds the panel from `state.watch`.) | Panel: "Clock set, within {withinMs} ms of your Mac." / "When the Flipper's screen says to start, start your watch's receive as the guide shows, then touch nothing. When your watch shows GET, click Stop sending." |

- **Page** (`web/src/watch.ts`, new).
  - The "Set my watch" button sits beside "Show SD card in Finder". (Deepened: replaces "disabled while a launch runs".) It is marked with aria-disabled or aria-busy, as `web/src/lend.ts` marks its button, never with the disabled attribute, and showWatch runs in waitNoLonger(). Not ready or lent: aria-disabled. Ready with no launch: enabled. Another app launching: aria-disabled. Its own launch: aria-busy, with the progress. A status held: enabled, which leads to the restart question.
  - The status panel shows the match, the receive instruction, the countdown to the next minute (60 minus the seconds of `Date.now()`, 60 at second 0, the same in every zone, since all zone offsets are whole minutes, and the same rule as the Flipper's), the time left, and "Stop sending". One line says: "When your watch shows GET, click Stop sending."
  - The countdown uses one setTimeout aimed at the next whole second (1000 - Date.now() % 1000, plus a few ms). Each render computes from `Date.now()` and the state's instants, never by counting. It renders at once on visibilitychange, and the timer is cleared when the status goes or the end passes.
  - The countdown and the time left are role=timer elements labelled "Seconds to the next minute" and "Time left", outside any role=status, with tabular figures. Only the start and the end are announced, once each.
  - "Stop sending" sends Back down, then up, behind the same live check as `web/src/keys.ts`. It is aria-disabled unless the phase is ready and the screen live, with the hint "Press Back on the Flipper to stop". After a click it shows "Stopping", sets aria-busy and ignores further clicks. If the status is still there 4 s later, it says: "The Flipper hasn't stopped yet. Press Back on the Flipper." The focus_remote handler decides the focus: Stop for a new startedAt, the screen otherwise. The panel sits inside #remote, or passKeyboardOn's selector grows to include it. (Deepened: replaces "takes the focus".)
  - (Deepened: replaces "the texts for each code are in `web/src/messages.ts`".) Every message text stays in `internal/device/messages.go`, with Text and Next and word-for-word Go tests, and the page's per-code work stays in `main.ts` (untrue, pressBackThere). Only the panel's sentences are the page's own, in `watch.ts`. If D1 yields a placement drawing, it is an `img` whose src comes from an imported SVG file, which Vite emits under a hashed name (assetsInlineLimit is 0, since a data: URL would break img-src 'self'). Its alt text describes the placement. (Deepened: corrects the reason: `web/src/icon.svg` is a favicon link, and inline SVG isn't blocked as such, but innerHTML and style attributes are.)
- **Probe** (`cmd/probe`, decision 17). It prints only round trips, bracket widths, durations, the phase modulo 1 s with its u, the verdict, the drift, the wall-minus-monotonic difference and the log level; never D, a clock reading, a whole-second lag or the argument. (Deepened: three flags become five modes, exactly one per run.)
  - `-clock`: read-only. Round trips with the stream on and off, and the next edges bracketed. In M1d it prints the phase mod 1 s with u, never the whole-second lag, which equals the zone offset.
  - `-watch`: option B. It runs the shared WR25 checks, measures D without a set, starts Set My Watch with RPC StartApp, and prints how to stop. It stays attached until the app ends, a `-for` limit (at most 20 minutes) passes, or it is interrupted, then stops the app. With `-stream`, it keeps the screen stream on in its own session, for D1's timing step. A background stop job that runs `probe -stop` at the limit backs it, and the probe handles SIGTERM.
  - `-set`: sets the clock: aligned, or about 500 ms off the old phase (M1d), or by a whole number of seconds, printing only "jump +N s" (D2). Its aligned set is also decision 16's row-2 rollback. Every run needs row 2's OK.
  - `-stop`: with the port free, `loader close`, then a poll of `loader info`; with the manager holding the port, it joins /ws as one more tab and sends Back down and up, as "Stop sending" does. It retries once, tries the other route, and exits non-zero if an app is still open after about 10 s. Stopping never needs an OK.
  - `-status`: read-only, printing durations only. It is itself a tab and turns the screen stream on, so it never runs during the screen-off half of a timing step.
  - `-set` and `-watch` take `-approved=<UTC date of the owner's OK>` and refuse any other date, so an old command from the shell's history does nothing. The modes skip the probe's describe, picture count and switch timing. Each uses one session and at most one DTR reset, and a test checks every output line against a list of allowed lines.
  - The wrong-time proof (decision 13), unless the owner rules it out (owner question 7): one `-watch` option with a fixed +3 min skew from contract.h, which the manager's formatter refuses. It prints nothing of D, needs its own OK, and is always followed by a correct `-watch` run.
- **devfake** (`cmd/devfake`). (Deepened: the fake Set My Watch moves to M2, beside the fake RTC.) It records its argument, and tests check it against the rows of `tests/handover_examples.h`; a switch makes it refuse. devfake's command `watch on|off|refuse|jump` drives it, and `received` lists the start argument. `manager.Run` gets an option for the wall clock and the zone source: devfake sets a made-up offset and a made-up daytime instant, with a control to move it, never the Mac's own (decision 18). Browser tests install `page.clock` at the same instant, then fast-forward. (Deepened: the test of devfake's zone under another TZ is dropped.)

#### Research Insights

**Best practices**
- `State` is rebuilt whole at each start (`internal/device/service.go:219`), at each connection end (`:551`) and with no tab (`:25`), and the connection ends 30 s after the last tab (`:336-345, :378-379`) and on a Mac sleep (`:388-398`). The lent card already lives in a Service field that after() puts back (`service.go:159-160`; `internal/device/lend.go:118, :168`), the pattern the watch status follows.
- The lend already branches in nine places (`internal/device/launch.go:46, :75, :178, :193, :332`; `service.go:558`; `tabs.go:69, :79, :192`). One small table of launch kinds (plain, lend, watch) keeps the watch from adding a third set of branches.

**Implementation details**
- AppLockStatus answers one bool (`internal/session/requests.go:66-81`). A late answer clears AppName (`service.go:413-418`), and so does any key going down (`tabs.go:325-329`), so an end tied to AppName would end the status when the owner mutes from the page.
- `clone()` copies the pointer fields one by one (`tabs.go:437-447`) and shares Card today, so the reflection test fails until Card is copied too.
- Go's `json.Marshal` writes a time.Time as RFC 3339 text with its own numeric offset, and the zero time as year 1, which `Date.parse` accepts as valid; a time.Duration goes out in nanoseconds, and `Duration.Milliseconds()` truncates toward zero (go doc time.Time.MarshalJSON; go doc time.Duration.Milliseconds). Whole Unix milliseconds from UnixMilli, with `withinMs` rounded up by hand, avoid all three.
- The 1.5.1 loader compares only the API major, and the minor test sits inside a comment (`lib/flipper_application/application_manifest.c:23-25, :37-39`), so a newer firmware with API 88 loads the app. Hence the manager's firmware refusal and the app's own `version_get_version(NULL)` check.

**Edge cases**
- A click on Stop can be lost without a word: the page drops a press unless the screen is live (`web/src/keys.ts:35-36`), `Keys.Down` does nothing while keys are paused (`internal/device/keys.go:114`), and keys pause during a late open-app answer (`service.go:426-446`) and around StartApp (`launch.go:205-224`). The 4 s check and its hint cover these windows.

**Performance**
- Chrome checks a hidden tab's timers once a second, and once a minute for a page hidden more than 5 minutes whose timer chain count is 5 or more (https://developer.chrome.com/blog/timer-throttling-in-chrome-88), so a countdown that counts ticks would drift by minutes.

**References**
- WAI-ARIA 1.2's timer role is a live region whose implicit aria-live value is off, so a role=timer countdown isn't read out every second (https://www.w3.org/TR/wai-aria-1.2/#timer).

### Transmit Rules

These follow from Part 15 (facts 46-48). Each is a requirement or a decision above, and each is in `docs/setup.md`:

1. Send only on demand, in a session that the owner started and attends (WR9). Attended means the owner stays with the Flipper until GET, ERR or the cap, and stops at GET. Under owner question 19, the carrier starts only after OK is pressed on the Flipper itself.
2. Never between midnight and 5 a.m. local (WR23): a start is refused when its session window touches [00:00, 05:00), and the app stops at 00:00 if it is still sending. Most radio clocks listen then. Some listen more often, for example every 6 hours, so rule 7 applies at every hour.
3. At most 20 minutes, and stop once the watch shows GET (WR13). The firmer basis for stopping at GET is 47 CFR 15.5(b): no harmful interference. (Deepened: names 15.5(b) as the basis; 15.15(c), cited by fact 46, only encourages the least field.) The sending screen and the page's panel ask for the stop at GET, and D3 checks that the owner stops right after GET.
4. The least field that works. For the coil, whose level is fixed (decision 6), that means time and distance: short attended sessions (rules 1 and 3), the night rule (rule 2), and other clocks beyond 10 x reach (rule 7). The guide's placement is chosen for reliability, 2 GETs in 2 receives, in the middle of the working range (about 0.5-0.7 x d_level where the control fails and S0.5 is no, about 0.3 x d_level where the station is heard), never at its edge. The loop keeps its largest working resistor (decision 6). (Deepened: replaces "the farthest reliable placement", which would sit at the edge of the working range.) Two more levers: unplugging USB after the start, if D1 shows a shorter reach without it, and the closed tin as an outward shield, as D1's tin controls measure it.
5. The correct time only. A wrong time only in D1, under decision 13, through the probe's fixed-skew option (+3 min, from contract.h) with its own OK, and always followed at once by a correct `probe -watch` run.
6. Only the closed set of carriers, at 50% duty (decision 4): N = 1,067, and the exact 60 kHz average if W9 is built, keyed with the compare values 533 and 0; MOE gating only as D1's comparison build (decision 4). (Deepened: the N = 1,066 carrier is dropped.)
7. Other radio clocks out of the room, and farther than ten times the reach measured in D1. (Deepened: reach is defined, and the interim distance doubles.) Reach is the larger d_max of the USB-on and USB-off runs with the carrier that ships. It is measured only where the control fails, as the distance where the level rises above the control's baseline, and measured again after any carrier change. The guide and WR16 say "10 x reach (N m), out of the room, never just behind a shared wall", for every hour. Until reach is known, other radio clocks stay at least 10 m away (was 5 m); where it can't be measured, the guide says "reach unknown" (owner question 13). The owner picks a one-time sync spot that meets this rule, and the checklist adds "No radio clock has been moved near your usual spot."
8. On any report that another clock was affected, stop, and don't send again until the cause is found. The guide has a section "If another clock was affected".
9. The docs say: personal use; an unlicensed transmitter under Part 15, coupling by induction; never measured. They make no claim of compliance or certification. They also say that the harmonics are unmeasured: the 50% duty removes only the even ones, and the odd ones, from about 180 kHz, are set by the coil's tuning (fact 74). Nothing in the docs suggests they are low. (Deepened: corrects the reading that the duty keeps the harmonics low.)
10. No new transmission starts without the owner's go. Nothing starts one on a schedule, by repetition or automatically: not the page, a script or an agent. After a stop, an ERR or the cap, only the owner's explicit go starts again, rung switches included. The manager's single relaunch after status 17 comes before any carrier, so it stays allowed. No tool starts the app with an argument a caller supplies. Under owner question 19, the OK on the Flipper enforces this rule on the device.

#### Research Insights

**Best practices**
- 47 CFR 15.5(b) makes Part 15 operation conditional on causing no harmful interference, and 15.5(c) requires stopping on notice from the Commission; 15.15(c) only encourages the least field strength and more attenuation of unwanted emissions (https://www.ecfr.gov/current/title-47/chapter-I/subchapter-A/part-15).
- NIST: "Most clocks only decode the signal once per day, but some do it more often (for example, every 6 hours)" (https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/help-wwvb-radio-controlled).

**Edge cases**
- Harmonic model (a guess, unmeasured): with series tuning near 125 kHz, the 3rd harmonic's coil current is 0.72 of the fundamental's (-2.9 dB), the 5th -15.8 dB and the 7th -22.5 dB; at the 300 m distance of 47 CFR 15.209(a) the 3rd likely comes out only about 1 dB below the fundamental, and farther out above it. A parallel tank fed through a resistor puts the 3rd 12-19 dB down. A 1/3 duty would add a strong 120 kHz line, and a 0.3% edge asymmetry already gives one 15-19 dB down, so software can't fix the harmonics.
- The exact 60 kHz average removes the 12-24 dB filter loss of fact 7. With the near field falling as 1/d³ (60 dB per decade, fact 71), reach grows 1.58-2.51 times, which is why rule 7's reach is measured again after any carrier change.
- A USB cable is a weak radiator at 60 kHz, about 0.5 µA common mode and about 0.3 mV/m at 10 cm (a guess, from a model), so a reach difference with and without USB more likely shows the Mac's own noise near the watch. D1 measures the USB-on reach along the cable's route too.

### Budgets

| Timing (Flipper side, per edge) | Bound | How it is known |
|---|---|---|
| Clock check uncertainty at the start | ≤ 10 ms | measured at every sync (WR2); it needs the shortest round trip at or below about 12 ms |
| RTC drift from the Mac over 20 minutes | ≤ 24 ms at 20 ppm, reached only at the cap; 2.4-12 ms at a typical lock 2-10 minutes in | M1d's run of 3 hours or more in one boot; a 20-minute run resolves only ±(u1 + u2)/1,200 s, about ±5 ppm at u = 3 ms and ±17 ppm at u = 10 ms |
| Anchor of the RTC's second in tick time | ≤ 2 ms | `core/anchor.c`'s tests over ppm, phase and tick wrap; D2 reads the worst anchor spread on the diagnostics page |
| Tick resolution | ≤ 1 ms | by design |
| Lateness of the wake-up | ≤ 5 ms (aim ≤ 3) | the diagnostics page in D1, and in D2 over a full 20-minute session with sounds on |
| Keying by compare value | off at once; on within 534 counts (8.3 µs); the coil's ring-down ≤ 0.6 ms (0.12-0.59 ms at Q 10-50) | RM0434 (a compare value of 0 holds the output low); model |
| Per edge (WR12) | ≤ 8 ms: anchor 2 + tick 1 + wake 5 | the diagnostics page's lateness, counted from the edge's instant |
| **Total** | **≤ 42 ms** (Deepened: was "about 40": 10 + 24 + 2 + 1 + 5) | Acceptance Criteria |
| The watch's own receiver delay | 20-100 ms (fact 8) | the same as with the real station; judged by eye |
| Watch side: the fully-off drop | seen 0-23 ms earlier than a 17 dB drop | model, from the T4225B datasheet's drop delay of 45-80 ms |

The Acceptance Criteria's end check: the clock's offset from the Mac changes by at most 25 ms in 20 minutes (about 21 ppm). The RTC's 0.12 ms restart after a set is part of e, not an extra row.

| Memory | Budget |
|---|---|
| Code and data, as loaded (the FAP image on the heap, .bss included; fact 68) | likely 10-20 KB; `make fap` checks a size limit with llvm-size (text + rodata + data + bss) |
| Main thread stack (manifest) | 2 KB |
| Keying thread stack | 1 KB, kept only if D2 finds at least 256 B free after a full session, once with heap tracing set to Tree; else 2 KB |
| Frame, schedule and session state | under 1 KB |
| ViewPort, queue and texts | under 2 KB (the texts are rodata, so they count in the image's line) |
| **Total** | **under 8 KB, plus the image**. D2 compares the free heap before and after in the same state, as below |

- The total counts the image now. (Deepened: replaces a total without it; the reader's image alone is 26,532 B as loaded, more than three times the old total.)
- D2 reboots the Flipper first, because the lowest-free-heap figure counts from boot and no app can reset it. An earlier app can only make the 20,000 B floor fail, never pass.
- D2 does one warm-up run, then needs equal free heap before and after over the next runs.
- D2 shows the free heap at the app's peak on the diagnostics page, and reads the after value only once `loader info` says no app is running, since `loader close` answers before the app has ended (fact 51).
- Both threads' lowest free stack (`furi_thread_get_stack_space`) shows on the diagnostics page. Stack overflow checking is off (fact 69), so these numbers are the only check.

#### Research Insights

**Implementation details**
- A thread's context save takes 68 B, or 204 B once the thread has used the FPU (FreeRTOS ARM_CM4F `port.c:456-458`). The keying thread's no-float rule keeps it at 68 B.
- The firmware only logs a watermark under 256 B when a thread exits (`furi/core/thread.c:119-131`), and the MPU guard at each stack's bottom is 32 B (`targets/f7/furi_hal/furi_hal_mpu.c:10, :63-71`). With heap tracing set to Tree, that exit path runs a 33 ms delay and a log format on the thread's own stack (`thread.c:133-141`), which is why D2 tests once with Tree.
- The ELF loader allocates every section with aligned_malloc (`lib/flipper_application/elf/elf_file.c:488`). The minimum-free-heap figure is FreeRTOS's minimum ever (`furi/core/memmgr.c:58-60`), and its reset isn't exported (`furi/core/memmgr_heap.c:542-544`). The loader logs "Application stopped. Free heap" (`applications/services/loader/loader.c:777`), and `loader info` prints "No application is running" (`applications/services/loader/loader_cli.c:34-41`).

**Edge cases**
- Plan 003 measured 280 B held once by the firmware after the reader's first run, with no growth after (`docs/plans/2026-12-17-003-feat-sd-card-in-finder-plan.md:628-630`). Set My Watch uses other services, such as notifications and RFID, so its one-time amount may differ; hence the warm-up run, not a 300 B allowance.

**References**
- The reader's image, by llvm-size on its built .fap: text 18,920 + rodata 2,236 + data 36 + bss 5,340 = 26,532 B.

### Layout, Gate and SDK Pin

```
flipper-apps/
  README.md             the folder's rules: app folders and allowed entries
  sdk.mk                firmware 1.5.1, API 88.2, URLs and SHA-256s, ufbt 0.2.6; the sdk rule, the checker and its self-test
  kit/                  the shared harness (G4): mutant.sh, run.c, check.h, coverage.awk, kit.mk, the self-test and its samples, the sanitizer probes, the arm stand-ins
  sd_card_reader/       moved from flipper-app/ with git mv (G2); core/ and flipper/ unchanged, its Makefile, README and tests/ changed in G2-G4
  set_my_watch/
    application.fam     appid set_my_watch, name "Set My Watch", category Tools
    Makefile            check, fap (RUNG=...), install, property, mutants
    README.md           state, tests, build, "What only the Flipper can show"
    core/               anchor, calendar, dst, frame, schedule, handover, session, texts, contract.h (generated)
    flipper/            app, carrier, guide, keying, rtc_read, screens, sounds; emitter only if W8 is built
    tests/              decoder.c, decoder.h, decoder_test.c, <part>_test.c for each core part, glue_<part>_test.c, glue_world.c,
                        handover_examples.h (generated), fake_sdk/, mutants/
```

(Deepened: `kit/` replaces the harness copied into each app and the Go test that compared the copies; each Makefile reaches it through `$(abspath ...)`, and G4 moves the reader's generic parts there. `tests/` is flat, like the reader's, with no `decoder/` folder. `core/` gains `anchor`, and a Go test generates contract.h and `tests/handover_examples.h`. `flipper/` gains `guide`. `make property` is now only the long run of the random-session driver.)

- **What sits in `flipper-apps/`:** each entry is an app folder or one of the allowed entries (`README.md`, `sdk.mk`, `kit/`).
  - An app folder's name matches `^[a-z0-9_]+$` and equals the appid in its `application.fam`, which the gate finds without regard to case. It holds a `Makefile`.
  - The gate refuses symlinks, submodules, other names, and folders whose names differ only in case. It finds symlinks as mode 120000 at any depth in `git ls-tree -r` of the staged tree, because `names()` uses `--name-only`, which hides modes (`internal/gate/gate.go:178-188`). It also refuses any path under the old `flipper-app/`.
  - Every message names the folder.
- **The move.** `git diff --cached -M --name-status` must show only 100% renames for `application.fam`, `core/` and `flipper/`. (Deepened: replaces comparing the `.fap`'s SHA-256, which changes with the build folder through `.gnu_debuglink`, fact 60.) A hash after `objcopy --remove-section .gnu_debuglink` is optional.
- **The gate's own code** (G1 and G2, now one commit). The gate refuses a commit while `git status --porcelain --untracked-files=all -- cmd/gate internal/gate go.mod go.sum` isn't empty, run through g.git, since the hook's `go run` compiles untracked files too (fact 80). `hook.sh` runs `GOFLAGS=-mod=readonly GOWORK=off go run ./cmd/gate`, with an explicit non-empty GOFLAGS. Installed hooks go stale when `hook.sh` changes, so `gate install` runs again after G2 and G4. Tests cover both `git commit -a` and `git commit <path>`.
- **The gate's runs:** `make check` in each app folder in turn, each with a 5-minute limit. A timeout kills make's whole process group.
  - Every program the gate runs (make, go, node) starts with Setpgid and a Cancel that sends SIGKILL to its whole group, keeping WaitDelay. The gate's main runs under `signal.NotifyContext` for SIGINT, SIGTERM and SIGHUP, and its error words come from `context.Cause`. Tests: a timed-out script's background child is gone (a pid file, and kill(pid, 0) gives ESRCH), and SIGINT leaves no process and no temporary folder.
  - Each app's run must print the kit's pass lines: N tests with N > 0, the coverage over `core/` and `flipper/`, "mutants: all N mistakes caught in X s" with N > 0, and the 32-bit check.
  - The gate prints each app's duration. The 2.5-minute aim is judged on a whole `TZ=UTC go run ./cmd/gate pre-commit` with a docs-only change staged, and the G and M units are verified the same way, not with -race.
  - `make fap` runs in the gate only if S0.2 shows it under about 30 s, for each app with an entry point whose folder, `sdk.mk` or `kit/` changed. Otherwise the commit message carries a "make fap: passed" line.
  - Mutant speed (G4): objects are built once, and each mutant recompiles only its patched .c file and links. A fail-fast switch in run.c serves mutant runs only, -P follows the core count, mutants that only the alarm caught are reported, and self-test samples get their own 1-2 s limit. The target is the reader's mutants in about 30 s, and the kit prints "all N mistakes caught in X s". Missing the 2.5-minute aim means a note in `docs/development.md`; the hard limit stays 5 minutes per app.
  - A signed check (intmax_t) joins check.h before W2. The teardown hook needs a stub in the reader's 'selftest' and 'empty' builds of run.c.
- **Floats and helpers.** No float, double or floating literal in `core/`; in `flipper/`, only the `tim_read_start` call in carrier.c, with f-suffixed constants.
  - `make check` compiles with Apple clang (`-c --target=thumbv7em-none-eabi -mcpu=cortex-m4 -mfloat-abi=soft`) and reads `llvm-nm -u`. Set My Watch may import only `__aeabi_uldivmod` and `__aeabi_mem*`, since API 88.2 exports no `__aeabi_ldivmod` and no float-to-64-bit conversion (fact 84). The reader keeps its own list, which includes `__aeabi_fcmpgt` (`flipper/worker.c:166`).
  - The same scan refuses the C library's time functions (localtime, gmtime, mktime, tzset, strftime, time, ctime, gettimeofday) and the two exported local-time helpers, `furi_hal_rtc_get_timestamp` and `datetime_datetime_to_timestamp`.
  - Signed floor division of millisecond values uses unsigned division, or splits seconds and milliseconds. `make fap` repeats the scan with the toolchain's nm on the real objects.
  - Open: whether `make fap` links libgcc statically. A G unit builds one signed 64-bit division with `make fap` once and records the answer; the rule holds either way.
- **SDK.** (Deepened: replaces one cache folder for everything.) The archives are kept in `~/Library/Application Support/flipper-manager/`, which Time Machine includes: the SDK zip, toolchain 39 packed into an archive with a recorded SHA-256, and the wheels of ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0. `sdk.mk` pins each SHA-256. The deployed `UFBT_HOME`, the toolchain and a fresh venv go in `~/Library/Caches/flipper-manager/`, which Time Machine leaves out, and `make sdk` rebuilds them. Owner question 17 names both folders.
  - `make sdk` (both Makefiles include `../sdk.mk`) downloads with `curl --fail` to a mktemp name in the cache. It checks the SHA-256 with `shasum -a 256 -c` on a line built from the pinned value, which refuses an empty value and a missing file.
  - On a match it renames the file. Otherwise it deletes the file and stops with "The file differs from the pinned SDK. Don't change the hash."
  - It unpacks the toolchain and points FBT_TOOLCHAIN_PATH there, so fbtenv finds VERSION 39 and never downloads (fact 79). The venv comes from `python3 -m venv` and `pip install --require-hashes --no-deps` on the three wheels.
  - It deploys with `ufbt update --hw-target f7 --local <zip>` into `UFBT_HOME` in the cache, and writes a stamp that holds a tree hash of `current/`. One mkdir lock covers `make sdk` and `make fap`.
  - `make fap` checks the stamp, recomputes the tree hash, and checks the SDK's `components.json` (1.5.1, f7) and the API line before it builds. It runs ufbt by absolute path under `env -i` with only `PATH=/usr/bin:/bin:/usr/sbin:/sbin`, HOME, TMPDIR, UFBT_HOME and FBT_TOOLCHAIN_PATH.
  - `make check` never needs the SDK, ufbt or the network. Its self-test runs the real recipe offline, with a file:// URL and a fake ufbt on PATH that logs its calls, for the cases match, mismatch and failed download. Its known hash is SHA-256("abc") from FIPS 180-2, written as a literal. (Deepened: replaces a checker with its own sample hash, which can't catch a misspelled variable in the real recipe.)
  - S0.1 copies only the hash-checked zip, and packs the toolchain 39 folder into an archive with a recorded SHA-256. Before any old folder is removed, it is moved aside, and `make fap` must still build. (Work: S0.1 downloaded both archives from Flipper's server instead, and pinned the toolchain's SHA-256.)
- **Install:** `make install` builds, then copies and starts the app with no argument through the pinned ufbt, with the manager stopped. The start shows the refusal screen, a free check of WR6, and the diagnostics page shows TIM1 off.
  - It runs only with no app open and the card not lent. After the copy, `storage md5` must equal the build's MD5, and the size and SHA-256 are recorded.
  - The only console argument ever typed is `wwvb1,0,0`: T = 0 is never fresh and D = 0 says nothing, so it checks the refusal on the device.
  - `docs/setup.md`'s install step becomes `make -C flipper-apps/sd_card_reader install`, never a bare ufbt. A docs test in `internal/gate` refuses a bare `ufbt launch` or `ufbt update` there.
- **Privacy.** The gate refuses a hand-over string whose D equals one of this Mac's two zone offsets. In S0 the owner puts the zone's two abbreviations and the watch's home-city code into `.git/info/private-terms`.

#### Research Insights

**Best practices**
- `exec.CommandContext`'s default Cancel kills only the started process (go doc os/exec.Cmd), and `/usr/bin/make` (GNU Make 3.81) execs Xcode's make in place. In a scratch run of the gate's pattern, xargs, its shells and four test processes outlived the timeout until Setpgid and a group kill were added. `node --run test` runs `/bin/sh -c`, so node needs the same.
- With make in its own process group, the terminal's Ctrl-C reaches only git, the hook and the gate, so make and its tests would run on. `signal.NotifyContext` relays the signal, and since Go 1.26 the context's cause names the signal (Go 1.26 release notes, os/signal; go doc context.Cause).

**Implementation details**
- fbtenv downloads the toolchain with `curl -SL` and no hash (`scripts/toolchain/fbtenv.sh:30`), deletes the archive unless FBT_PRESERVE_TAR is set (`:231`), downloads again when the folder or VERSION is missing (`:265-271`), and puts the toolchain's bin first on PATH (`:325`). ufbt sets FBT_TOOLCHAIN_PATH only when it is missing (`ufbt/__init__.py:75`), and runs `python3 -m SCons` after sourcing fbtenv (`:102`). Toolchain 39 holds 19,592 files, about 1.18 GB, with its own Python 3.11, SCons 4.7.0 and gcc 12.3.1.
- `tmutil isexcluded` reports `~/Library/Caches` as excluded from Time Machine and `~/Library/Application Support` as included.
- The old venv's `bin/ufbt` starts the old venv's Python by absolute path, so a copied venv breaks once the old temporary folder goes; hence a fresh venv. ufbt 0.2.6 asks for oslex 0.1.3 or later, which today resolves to oslex 2.0.0 and mslex 1.3.0.
- GNU Make 3.81 expands a misspelled variable to nothing, and in a scratch run a recipe that compared a missing tool's output with a misspelled variable accepted a wrong file and exited 0; `shasum -a 256 -c` exits 1 for an empty hash and for a missing file.
- Apple clang rejects `-fsingle-precision-constant` under -Werror, and GCC 12.3.1 folds `(unsigned)16777217.0` to 16,777,216 with that flag, so the float rule uses f suffixes and a scan, not a compiler flag.
- `flipper-app/tests/check.h:50-53` prints a negative value as unsigned: -12,600,000 shows as 18,446,744,073,696,951,616.

**Performance**
- One run of 481 of the reader's 485 mutants (67 of them glue) took 131.8 s, about 202 s of building and 307 s of running summed over parallel jobs. 476 of its 485 patches change one .c file, and building the objects once cut 21 samples from 17.9 s to 4.1 s (`flipper-app/tests/mutant.sh:18-21` copies the folder; `flipper-app/Makefile:54, :66` use wildcards).

**References**
- PyPI's SHA-256 values for the wheels (https://pypi.org/pypi/ufbt/0.2.6/json, and the same pages for oslex 2.0.0 and mslex 1.3.0): ufbt-0.2.6-py3-none-any.whl ee3b5788b4034694aea594fd44777eab4049968d94c5f39ad93df8b05d8c8849; oslex-2.0.0-py3-none-any.whl f1c2944072aafcb06b6ee8a6c018d9ebb8a7f43d7cf0b6630b4f5d7be45f6ae4; mslex-1.3.0-py3-none-any.whl c7074b347201b3466fc077c5692fbce9b5f62a63a51f537a53fbbd02eff2eea4.

### System-Wide Impact

- **Interaction graph.**
  - Page click → `launch` → device.Tab → connection.launch → WR25 checks (date, zone read and night window, session window, firmware 1.5.1) → lock and open-app checks → question (with the restart flag when Set My Watch is open) → WR25's checks 2-4 again → close (console) → clock step (RPC session, with keys paused and the screen stream stopped through StartApp) → DesktopIsLocked again → StartApp (RPC) → the loader starts the FAP, and only then StartApp's OK comes (fact 49) → keys and stream back once, while the app runs its checks → TIM1 start with the carrier off → OK on the Flipper (owner question 19) → the keying thread → TIM1 → coil. (Deepened: adds the firmware and zone checks, the second night and lock checks, the arming OK, and the carrier-off start.)
  - In parallel, the manager's 2-second open-app check keeps the watch status alive, and ends it on no app open or a late answer. The screen stream mirrors the Flipper's screen into the page.
- **Error propagation.**
  - RPC errors in the clock step end the attempt, and after four attempts the launch ends with `clock_unconfirmed`. ERROR_DECODE closes the session (fact 35), which the session layer reports as lost. The fields are checked first, so it can't happen.
  - A failed zone read ends the launch with one fixed text before anything changes on the Flipper. No error text from the zone read reaches the message's Detail, since it names the zone (fact 61).
  - StartApp statuses 15, 16 and 17 map to the messages above.
  - In the app, every failure after the TIM1 start goes through the one stop path. Before the start, failures only show text and touch no TIM1 call. After it, a failure is a stored reason or a sticky stop request, and main joins the keying thread and runs the stop, which releases only what its flags hold. The UI watchdog catches a keying thread that stops posting.
- **State lifecycle.**
  - The Flipper's clock is changed by the set, and stays changed, deliberately, after a failed check too. The next attempt sets it again.
  - The watch status lives only in the manager's memory, as a Service field. It survives an unplug, a Mac sleep, no tab and session errors. A manager restart loses it, while the app keeps sending until the cap. The page then shows only the live screen.
  - TIM1, the backlight's enforce count, expansion and insomnia are released on every exit path that acquired them, by flags, and the fakes prove it (fact 58).
  - No file is written on the Flipper in V1. The loop's emitter choice, if built, is the only stored setting.
- **API surface parity.**
  - Every start of Set My Watch from the page, by the button or from the app list, takes the same `NeedsTime` path.
  - Starts from the Flipper's menu get no hand-over and send nothing (WR6). (Deepened: corrects "or the console". `loader open` passes the text after the app's name as the argument, fact 39, so a console start with a valid, fresh argument does send. The only console argument ever typed is `wwvb1,0,0`, which is never fresh.)
  - qFlipper, the phone app and the console's `date` can set the Flipper's clock during a session (fact 33). The app's ±10 ms jump check stops the session (WR8), and the checklist asks for them to be closed (WR16).
  - Every start path, whether it can send, and what stops a wrong or unattended send:

| Start path | Can it send? | What stops a wrong or unattended send |
|---|---|---|
| The page's button | yes | the `NeedsTime` path and its checks; the OK on the Flipper (owner question 19); transmit rule 10 |
| The page's app list | yes | the same path as the button |
| Any /ws client, such as a script or an agent | yes | /ws admits any client whose Host and Origin equal the manager's own address (`internal/web/server.go:101-113`, `internal/web/socket.go:38-41`), and that client can answer its own question (`internal/device/tabs.go:389-409`). The OK on the Flipper blocks it; if the owner answers no to question 19, the rule that no script or agent sends a launch |
| `probe -watch` | yes, in D1 and its rungs | the `-approved` date, the owner's OK for the step, the OK on the Flipper (owner question 19), the `-for` limit and `probe -stop` |
| The console's `loader open` with an argument | yes, if the argument is valid and fresh | only `wwvb1,0,0` is ever typed; the manager holds the serial port while it runs; the OK on the Flipper, though `input send` leaves the source unset, so this route is closed only partly |
| The Flipper's menu | no | no argument |
| `make install` | no | no argument |
| Another app, or RPC over Bluetooth or expansion | possible | nothing authenticates the argument; the OK on the Flipper (owner question 19); expansion is disabled while sending; Bluetooth off is a checklist line (owner question 16) |

- **Integration scenarios** (each a test, not only unit tests):
  1. Fake Flipper with RTC delays and a fake watch app. A click with NFC open → question → yes → WR25's checks 2-4 again → close → clock step → DesktopIsLocked again → start. The argument parses in the C parser's example table, the fake app checks it against the rows of `tests/handover_examples.h`, and the page shows the countdown from the instants.
  2. The click at 23:45 local in a made-up zone, with NFC open: the night message, no question, no `loader close`, no SetDateTime.
  3. A firmware other than 1.5.1: `wrong_firmware` from WR25, before any question or clock set. Status 16 on 1.5.1: `start_failed`. The console sees no `loader open` in either. (Deepened: replaces "status 16 with another firmware: the firmware message".)
  4. Set My Watch already open, then the page reloads mid-session: the question with the restart flag, the restart, the old status ended at the close, and after the reload the same status and countdown. An unplug and replug, and 30 s with no tab, keep the status.
  5. In the C glue's fakes, one stop cause per test: a 20-minute session at a 550 ppm tick-to-RTC difference that ends by the cap, a clock jump, Back's Press, the exit signal, or three missed edges. Each test asserts the stop reason, the last edge's time, no edge after the stop, every edge within one tick plus one anchor error of its instant, and the decoded minutes against a literal list. A seeded random-session driver varies D, the start phase, ppm, the tick near its wrap, jumps, Back, OK, lone Releases, the exit signal and missed deadlines, with 200 seeds in `make check`, SEEDS=n in `make property`, and the seed printed on a failure. Every run ends with exactly one stop and one pins reset per successful start, and no carrier before the OK or after the stop. (Deepened: replaces one session at 500 ppm with a jump at minute 7 and Back at a random tick, where whichever stop came first hid the other.)

#### Research Insights

**Best practices**
- Plan 003's random driver of whole lends found 2,578 bad endings in 20,000 runs after the example tests and reviews had passed (`docs/plans/2026-12-17-003-feat-sd-card-in-finder-plan.md:898`), which is why scenario 5 gets a seeded driver and not one fixed session.

**Edge cases**
- Desktop auto-lock fires only while no app runs, and only a Press restarts its timer (`applications/services/desktop/desktop.c:140-143, :172-180`). A lock sets the RTC's Lock flag and, with a PIN set, turns off the USB console too (`:390-410`). Under lockdown the GUI draws only the lock screen and sends every key to it (`applications/services/gui/gui.c:252-257, :302-303`), while the loader starts apps without looking at the desktop (`applications/services/loader/loader.c:604-683`). A lock during the paused clock step would let StartApp start an app that sends unseen, out of Back's reach.
- Closing an RPC session notifies only an app that registered RPC callbacks (`applications/services/rpc/rpc_app.c:561-585`), so a dropped USB session never stops Set My Watch (WR13).
- `loader open` hands the rest of the line to `loader_start` as the argument (`applications/services/loader/loader_cli.c:46-79`), and `loader_start` is exported with its arguments (`targets/f7/api_symbols.csv:2357`), so any app or console session can start Set My Watch with an argument: nothing authenticates it.

## Implementation Units

Every unit is test-first: write the test, watch it fail, then write the code, and log each red-green cycle. Each fake rule is written, and seen to refuse its misuse, before the glue it judges. The prerequisites are G1-G4, and G1 and G2 land as one commit. The watch app's units are W1-W9, and the manager's M1-M4. W6 and M1 work in ordered steps, (a)-(e) and (1)-(5), and name the first failing test of steps (b), (d) and (2); the steps are not new units. The device steps are M1d and D1-D3, run only by the coordinating session, each with the owner's OK for its kind of step (decision 16). Stopping Set My Watch never needs an OK. W8, W9, D1b and D1c are built or run only if D1 shows a need.

### Phase 0: before building (no new code)

**S0. Facts and safety copies.** S0.1-S0.5 under Before Building. S0.1 comes first, because a restart may empty the temporary folder that holds the only local copies of the SDK zip and of toolchain 39.
- S0.1 keeps only the hash-checked zip, and an archive packed from the toolchain 39 folder with its SHA-256 recorded, in `~/Library/Application Support/flipper-manager/`. The old venv and the toolchain's `current` link point into the old temporary folder, so they stay behind; G3 builds a fresh venv from saved wheels. Owner question 17 names both folders. (Work: the toolchain archive is Flipper's own, downloaded and pinned.)
- S0.2 also times one whole `TZ=UTC go run ./cmd/gate pre-commit` with a docs-only change staged, and `make fap` on its own. It no longer records the `.fap`'s SHA-256 for G2 to match (fact 60).
- The owner adds the zone's two abbreviations and the watch's home-city code to the gate's private word list (`info/private-terms` in the shared Git folder, made by `go run ./cmd/gate install`). The gate learns the zone's name by itself, but not these.

**Research Insights:**
- **Edge cases**
  - In the old temporary folder, 9 of the 14 files in the venv's `bin`, the toolchain's `current` link and 58 lines of the old home's `.sconsign.dblite` name that folder. The toolchain's `arm64-darwin` tree names none and holds no absolute link, so it alone packs safely (checked on 2026-12-18).
- **References**
  - `tmutil isexcluded` on this Mac reports `~/Library/Caches` as excluded from Time Machine and `~/Library/Application Support` as included.

### Phase 1: room for a second app (no device)

**G1. The gate fails closed (one commit with G2)**
- Goal: no app folder can be skipped by the commit checks, on any branch that has this commit (decision 2). G1 and G2 land as one commit, test-first. (Deepened: replaces commit A; the hook runs the work folder's gate code anyway.)
- Files: `internal/gate/code.go`, `internal/gate/gate.go`, `internal/gate/hook.sh`, `internal/gate/app_test.go`, `cmd/gate/gate_test.go`. (Deepened: replaces `internal/gate/code_test.go`, which doesn't exist, and `cmd/gate/main_test.go`, which holds only `TestMainPassesTheExitCodeOn`.)
- Test scenarios:
  - Any staged `application.fam` outside `flipper-apps/<appid>/`, matched without regard to case, is refused, and the message names the folder. (Deepened: replaces the rule that kept `flipper-app/` as the checked folder; G2 retires that folder in the same commit.)
  - A tree with no `application.fam` still runs no make (`TestCheckCodeLeavesOutATreeWithoutTheApp` stays).
  - Changes under `cmd/gate`, `internal/gate`, `go.mod` or `go.sum` that aren't staged refuse the commit, untracked files included. The hook runs the gate's source from the work folder (fact 43), so an unstaged edit would check the commit with code that isn't committed. The gate asks `git status --porcelain --untracked-files=all -- cmd/gate internal/gate go.mod go.sum` through `g.git`, because `go run` compiles untracked `.go` files too (fact 80). The test runs both `git commit -a` and `git commit <path>`, which runs the hook on a temporary index. (Deepened: replaces "unstaged changes under `internal/gate/` or `cmd/gate/`".)
  - `hook.sh` runs `GOFLAGS=-mod=readonly GOWORK=off go run ./cmd/gate`. GOFLAGS must not be empty: an empty value falls back to the saved `go env -w` file (fact 80).
- Verification: `TZ=UTC go run ./cmd/gate pre-commit` on the staged commit, which also holds every package at 98% or more. The gate's own packages stay out of `-race` on purpose. (Deepened: replaces `go test -race ./internal/gate ./cmd/gate`.) After the merge, `go run ./cmd/gate install`, because the installed hooks are compared byte for byte with the changed `hook.sh`. Then `go test -count=1 -run TestTheChecksAreOnInThisCopy ./internal/gate` from the main work folder.

**Research Insights:**
- **Edge cases**
  - With `git commit <path>`, Git runs the hook with `GIT_INDEX_FILE` set to a temporary `next-index-<pid>.lock`, and with `git commit -a` set to `index.lock` (checked with git 2.47.0). `g.git` passes the hook's environment on, but swaps in the gate's own index when it has one (`internal/gate/gate.go:382-389`), so the status check must run with the index Git gave the hook.

**G2. One folder per app, and the reader moves (the same commit as G1)**
- Goal: the gate checks every `flipper-apps/<appid>/`, and the SD reader moves there in the same commit, its code unchanged.
- Files:
  - `internal/gate/code.go`, `internal/gate/gate.go`, `internal/gate/app_test.go`, `cmd/gate/gate_test.go` (Deepened: replaces `cmd/gate/main_test.go`);
  - `git mv flipper-app flipper-apps/sd_card_reader`;
  - `flipper-apps/README.md`, `.gitignore` (`/flipper-apps/*/build/`);
  - the reader's README: its links (`../../docs/...`), and its line that the app hasn't run on a Flipper, out of date since the reader plan's U6 ran;
  - the reader's Makefile comment that calls 20 s "well within the commit checks' minute";
  - `README.md`, `docs/setup.md`, `docs/development.md`: paths, the anchor `#the-flipper-apps-c-code`, the 5-minute limit where it still says a minute, the coverage lines that name only `flipper-app/core` (the glue in `flipper/` is covered too), and the per-app order.
- Test scenarios, one per rule:
  - an app folder's name and its appid must match. The gate reads `application.fam` with one Go reader that has a fixed line grammar and refuses any line it doesn't know; later tests read `application.fam` and `sdk.mk` with the same reader;
  - each app folder needs a `Makefile`, and the existing `GNUmakefile` and `makefile` rules apply per app;
  - symlinks at any depth, submodules, other names and case twins under `flipper-apps/` are refused. The allowed entries are `README.md` and `sdk.mk` (G3 adds the file), and G4 adds `kit/`, and `TestPreCommitAcceptsNamesThatDifferOnlyInCase` still holds for other folders. A symlink shows as mode 120000 in `git ls-tree -r` of the staged tree; `names()` uses `--name-only`, which hides modes;
  - any path under `flipper-app/` is refused;
  - two apps run in name order, each with its own limit, and the gate prints each app's duration;
  - a timeout kills make's process group. `command()` gives every program it starts (make, go, node) its own group with `Setpgid`, and a `Cancel` that sends SIGKILL to the whole group; `WaitDelay` stays. The test: a script that outlives its limit leaves no background child (its pid file, then `kill(pid, 0)` gives ESRCH);
  - the gate's main runs under `signal.NotifyContext` for SIGINT, SIGTERM and SIGHUP, and its error words come from `context.Cause`. The test: SIGINT during make leaves no process and no temporary folder;
  - every message names the folder.
- Verification:
  - `make -C flipper-apps/sd_card_reader check`: all 485 mistakes caught, 100% coverage. Timed three times against S0.2. One whole `TZ=UTC go run ./cmd/gate pre-commit` with a docs-only change staged is timed against S0.2's too, and the 2.5-minute aim is judged on that run.
  - `git diff --cached -M --name-status` shows only 100% renames for `application.fam`, `core/` and `flipper/`, and `make fap` still builds. (Deepened: replaces the `.fap` SHA-256 comparison: the `.fap`'s `.gnu_debuglink` changes with the build folder, fact 60. A hash taken after `objcopy --remove-section .gnu_debuglink` may still be compared.) The reader's code is unchanged, so it isn't reinstalled. (Deepened: replaces the reinstall after a changed hash.)
  - A fresh clone passes `make check` without the SDK.
  - A grep of the tracked docs outside `docs/plans/` finds no old `flipper-app/` path and no old anchor. (Deepened: replaces M4's Markdown link checker.)
  - G1's install and `TestTheChecksAreOnInThisCopy` steps run once, after this commit's merge.

**Research Insights:**
- **Implementation details**
  - `exec.CommandContext`'s default `Cancel` kills only the direct child, and `WaitDelay` then only closes the pipes (go doc os/exec.Cmd; `internal/gate/gate.go:402-421`). With the gate's pattern, a 1.5 s limit and the reader's `xargs -P 4` (`Makefile:168-170`), Wait returned after 3.5 s and xargs, its shells and four tests were still running. With `Setpgid` and a group kill, it returned after 1.5 s and nothing was left.
  - Go 1.26's `signal.NotifyContext` cancels with a cause that names the signal (Go 1.26 release notes, os/signal). Today `internal/gate/gate.go:414-416` reports any cancel as "took longer than".
- **Edge cases**
  - A group of its own takes make out of the terminal's foreground group. Without the signal context, Ctrl-C during a commit would end git, the hook and the gate, and leave make's mutants running for up to about 2 minutes. Today one shared group stops them all.

**G3. The SDK pin**
- Goal: the SDK, the toolchain and ufbt come from archives checked against their SHA-256, and one target deploys them outside temporary folders (decision 15, WR22).
- Files:
  - `flipper-apps/sdk.mk`: the pins, the `sdk` rule, the checker and its self-test, once for both apps (Deepened: replaces `flipper-apps/sd_card_reader/tests/sdk_selftest.sh`);
  - the reader's `Makefile`: `include ../sdk.mk`, and only its own differences for `fap` and `install`. Its hints "pipx install ufbt" and `ufbt update` become "Run make sdk";
  - `docs/development.md`: make sdk, the pinned ufbt, offline use, how to pin a new release, and never a bare `ufbt`;
  - `docs/setup.md`, in the same commit: the reader's install steps become `make -C flipper-apps/sd_card_reader install`, and the advice to rebuild for a new firmware goes;
  - a small docs test in `internal/gate`; and the `make fap` rule under Rules, in `internal/gate/code.go` and `gate.go` with tests: either the gate's run for each changed app or commit-msg's check for a "make fap: passed" line, as S0.2 decided.
- Where things live:
  - Archives in `~/Library/Application Support/flipper-manager/`, which Time Machine backs up: the SDK zip, the toolchain 39 archive from S0.1, and the ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0 wheels. Each SHA-256 is pinned in `sdk.mk`.
  - The deployed tree in `~/Library/Caches/flipper-manager/`, which Time Machine skips and `make sdk` rebuilds from the archives: `UFBT_HOME`; the toolchain, unpacked there with `FBT_TOOLCHAIN_PATH` pointing to it, so fbtenv finds VERSION 39 and never downloads (fact 79); and a fresh venv (`pip install --require-hashes --no-deps`).
  - (Deepened: replaces one cache folder for everything; owner question 17 names both folders.)
- Rules:
  - Each hash is checked with `shasum -a 256 -c` on a line built from the pinned value, which refuses an empty value and a missing file. A download goes to a `mktemp` name.
  - One lock (`mkdir`) covers `sdk` and `fap`: both apps share one `UFBT_HOME`, with its SCons database and build folder.
  - The stamp holds a tree hash of `current/`, recomputed before each build.
  - `make fap` runs ufbt by absolute path under `env -i`, with only `PATH=/usr/bin:/bin:/usr/sbin:/sbin`, `HOME`, `TMPDIR`, `UFBT_HOME` and `FBT_TOOLCHAIN_PATH`, so fbtenv can neither skip the toolchain nor download one.
  - If S0.2 showed `make fap` under about 30 s, the gate runs it for each app with an entry point whose folder, `sdk.mk` or `kit/` changed, and refuses with "run make sdk first" when the cache isn't ready. Otherwise commit-msg asks for a "make fap: passed" line. (Deepened: replaces a rule kept by hand; only 2 of the 7 commits that touched `flipper-app/` say the app was built.)
- Test scenarios (without network; the docs test runs with the gate's Go tests, the rest in `make check`):
  - the self-test runs the real `sdk` rule offline, with a `file://` URL and a fake `ufbt` on `PATH` that logs its calls. A match is renamed, deployed once with `--local` and stamped. A mismatch is deleted, ufbt is never called, and the run fails with the message. A failed download leaves no file. (Deepened: replaces a test of the checker alone, which a recipe that deploys before it checks would still pass.)
  - the sample's known hash is the FIPS 180-2 test vector, SHA-256 of "abc", written as a literal;
  - each pinned value is 64 lowercase hex digits;
  - `make fap` stops when the stamp, the tree hash, `components.json` or the API line doesn't match;
  - the docs test refuses a bare `ufbt launch` or `ufbt update` in `docs/setup.md`, and checks that the make limit `docs/development.md` states equals the gate's.

  The hash variable's name avoids the words key, token and secret.
- Verification:
  - `make -C flipper-apps/sd_card_reader sdk fap`, once with the network on, which also saves the three wheels beside S0.1's archives, then once with the network off, from those archives alone.
  - No file or link in the cache names the old temporary folder. With the old folder moved aside, `make fap` still builds. Only then may it go, with the owner's OK (owner questions 17, 18). (Work: the old folder is already gone, so only the first check is left.)
  - `make fap` builds one signed 64-bit division once, and `docs/development.md` records whether it links (fact 84).
  - The ufbt and Python versions and the archives' hashes are recorded in `docs/development.md`, together with the Xcode and LLVM versions.

**Research Insights:**
- **Edge cases**
  - Besides `FBT_TOOLCHAIN_PATH`, fbtenv reads two switches: `FBT_NOENV` skips it, and an exported prompt containing `[fbt]` skips its PATH setup, so whatever compiler is on PATH builds the app (SDK `scripts/toolchain/fbtenv.sh:79-81`, `:107-110`). `env -i` closes both.
  - ufbt 0.2.6 deploys again whenever `current/` is missing (`ufbt/__init__.py:85`), and always for an SDK marked local or unknown (`ufbt/bootstrap.py:77`). So `make fap` checks the stamp and the tree hash before it calls ufbt.
  - macOS make 3.81 expands a misspelled variable to nothing, without a warning. In a scratch recipe, that empty value met a hash tool that printed nothing, and a wrong file passed. `shasum -a 256 -c` exits 1 on an empty value and on a missing file (checked on 2026-12-18).
- **Performance**
  - The deployed SDK is 629 files and 45 MB, so its tree hash costs little per build. The toolchain is 19,592 files and about 1.18 GB, about 5 s to hash, so it is checked as an archive when `make sdk` unpacks it.
- **References**
  - HEAD requests on 2026-12-18: the 1.5.1 zip answers with 19,604,363 B, the cached zip's size; the toolchain 39 arm64-darwin tarball with 303,427,796 B. fbtenv checks no hash when it downloads (fact 79), so nothing pins the server's tarball. `make sdk` never downloads it: it unpacks the archive that S0.1 packs from the unpacked folder, and S0.1's recorded SHA-256 pins that archive. (Work: replaced. S0.1 saved the server's own tarball and pinned its SHA-256, so `make sdk` downloads it when it's missing and checks it like the zip.)
  - ufbt 0.2.6 requires `oslex>=0.1.3`, and oslex 2.0.0 requires `mslex<2,>=1.3.0` (`https://pypi.org/pypi/ufbt/0.2.6/json`, `https://pypi.org/pypi/oslex/2.0.0/json`).
  - curl 8.7.1 with `--fail` reads a `file://` URL (exit 0) and fails on a missing one (exit 37), so the self-test needs no network.

**G4. One harness kit, shared by both apps**
- Goal: the generic parts of the reader's harness live once in `flipper-apps/kit/`, and each app's `Makefile` includes `kit.mk` through `$(abspath ...)`, so mutant copies still find it (decision 2). (Deepened: replaces `tests/kit/` and `tests/kit.mk` copied byte for byte into each app, and the Go test that compared the copies.)
  - The generic parts: `check.h`, `run.c`, the self-test, the probes, `coverage.awk`, `mutant.sh`, the arm stand-ins, the object scan and the generic rules.
  - Each app keeps a flat `tests/`: every test source sits directly in it, never in a subfolder such as `tests/decoder/`, because the reader's wildcards and `mutant.sh`'s copy take only `tests/*.[ch]` and `tests/fake_sdk`. Its only folders are `fake_sdk/` and `mutants/`.
- Files: `flipper-apps/kit/` (`check.h`, `run.c`, `coverage.awk`, `mutant.sh`, `kit.mk`, the self-test and its samples, the sanitizer probes and the arm stand-ins); the reader's `Makefile` and `tests/`; `flipper-apps/README.md`; `internal/gate/code.go` and `app_test.go`, where `kit/` joins the allowed entries (`README.md`, `sdk.mk`, `kit/`) and the gate checks each app's pass lines; `docs/development.md` and the reader's README, which say what `make check` runs. (Deepened: replaces `internal/gate/kit_test.go`.)
- What the kit adds:
  - a signed check (`intmax_t`) in `check.h`, before W4 and W5 need a negative D;
  - a teardown hook that checks for zero violations after every test. It is a symbol every test program must define, so a missing one fails to link. The reader's `selftest` and `empty` builds of `run.c` get a stub;
  - pass lines that the gate requires from each app's run: the runner's "N tests, M checks, all passed" with N above 0; coverage of files in `core/` and `flipper/`; "mutants: all N mistakes caught in X s" with N above 0; and a pass line for the 32-bit check;
  - the object scan: Apple clang `-c --target=thumbv7em-none-eabi -mcpu=cortex-m4 -mfloat-abi=soft`, then `llvm-nm -u`, against each app's allowlist of `__aeabi_` helpers. The reader's list keeps what its glue uses today, `__aeabi_fcmpgt` from `flipper/worker.c:166` included. The scan also refuses the C library's time functions and the two exported local-time helpers, `furi_hal_rtc_get_timestamp` and `datetime_datetime_to_timestamp`. `make fap` repeats the scan with the toolchain's `nm` on the real objects;
  - a float source rule that an app turns on for the folders it names: no `float`, `double` or floating literal;
  - faster mutants: objects built once, only the patched `.c` file compiled and linked (all of them when a patch touches a header), a fail-fast switch in `run.c` for mutant runs only, and `-P` from the core count. Mutants that only the alarm caught are reported by name. The self-test samples get their own limit of 1-2 s.
- Test scenarios:
  - the gate refuses an app whose `make check` exits 0 without the kit's pass lines, for example a `check` that only touches a file. (Deepened: replaces the Go test that read the Makefiles and compared kit copies; it also covers the old rule that `check` must not be hand-written outside the kit.)
  - the mutant runner first proves that an unpatched copy passes;
  - a hung mutant stops at its limit, and the report names it;
  - a test that leaves a violation fails the run;
  - the signed check prints a D of -12,600,000 as that number;
  - a patch to a header rebuilds every object;
  - the self-test's samples for single-precision math, `(double)n` in a call and a folded literal are each refused, by the object scan or by the source rule.
- Verification: the reader's 485 mistakes are still caught, and its coverage is unchanged. Its mutants take about 30 s, as the kit's own "in X s" shows; the last full run, of 481, took 131.8 s. Missing the 2.5-minute aim in the whole gate run only adds a note to `docs/development.md`; the hard limit stays 5 minutes per app. After the merge, `go run ./cmd/gate install` again, as in G1. (Deepened: replaces "the `.fap` hash still matches", fact 60.)

**Research Insights:**
- **Performance**
  - Measured on this Mac (4 performance and 6 efficiency cores): the tests, coverage and the arm check take about 10 s together. A core mutant rebuilds every file in about 0.3-0.5 s and runs every test in about 0.5-0.7 s, while one file plus the link takes 0.05 s. Kept objects and fail-fast ran 21 sampled core mutants in 4.1 s instead of 17.9 s.
  - Of the reader's 485 patches, 476 change one `.c` file, 1 changes two and 8 change a header, so only 8 need the full rebuild.
  - Give the fakes' step budget a limit in milliseconds, so a spinning glue mutant fails at once instead of waiting out the 20 s alarm (the reader's `Makefile:38-39`).
- **Edge cases**
  - Today's `CHECK_EQ` compares unsigned numbers and prints `%ju` (the reader's `tests/check.h:50-53`, `tests/run.c:50-57`): a D of -12,600,000 prints as 18,446,744,073,696,951,616.
  - The SDK builds hard-float (SDK `sdk.opts`: `-mfloat-abi=hard -mfpu=fpv4-sp-d16`), where single-precision math becomes FPU instructions and leaves no helper symbol; the scan's soft-float build turns it into `__aeabi_f*` calls it can see. With the SDK's `-fsingle-precision-constant`, toolchain 39's gcc 12.3.1 folds `(unsigned)16777217.0` to 16,777,216, where the Mac gets 16,777,217. No symbol shows that; only the source rule does.
  - gcc 12.3.1 inlines 64-bit multiply and shifts, and clang calls `__aeabi_memcpy` for struct copies; hence `__aeabi_mem*` on the allowlist.
- **Implementation details**
  - Three of the four pass lines exist in the reader: `tests/run.c:107`, `tests/coverage.awk:36`, and the Makefile's "mutants: all ... mistakes caught" at `:184`. Its arm rule (`Makefile:153-156`) prints nothing yet.

### Phase 2: the first slice (no device)

**W1. The test decoder, written separately**
- Goal: a decoder that can catch the encoder's mistakes (decision 3).
  - A different helper session writes it, test-first, from NIST SP 432, SP 250-67 and the Enhanced format only. That session never reads `core/`.
  - It walks month lengths and counts Sundays, where the encoder counts days. `decoder.h` exposes the month walk and the Sunday count, which W2 compares with the core.
- Files: `flipper-apps/set_my_watch/tests/decoder.c`, `tests/decoder.h`, `tests/decoder_test.c`, flat in `tests/`. (Deepened: replaces `tests/decoder/`, which the kit's wildcards and mutant copies don't see.) This unit also starts the app folder: `application.fam`, `README.md`, and a `Makefile` that includes the shared kit (G4), names the folders its coverage line counts so far (none in W1, `core/` from W2 and `flipper/` from W6: the kit's `coverage.awk`, from the reader's lines 29-31, fails a report without a file in each), and has no `make fap` until W6 adds the entry point (so the `make fap` rule applies to Set My Watch from W6 on), sets the object scan's allowlist to `__aeabi_uldivmod` and `__aeabi_mem*` (fact 84), and turns on the float source rule for `core/` and `flipper/` (W6 names its one exception).
- Test scenarios:
  - NIST's two worked frames decode to their stated minute and flags.
  - Refused: a moved marker; a non-zero always-zero bit; a BCD digit above 9; a minute of 60; an hour of 24 or more; a day of 0 or past the year's end; a DUT1 sign other than 101 or 010; a leap-year bit that doesn't fit the year; DST bits that don't fit the date, checked from 2007, when the US rule changed.
  - Low pulses are classed as 0.2, 0.5 and 0.8 s within ±2 ms of the timeline.
  - A start in mid-minute is decoded from the next full frame.
  - Two frames in a row must differ by exactly one minute, 31 December to 1 January included.
- Mutants, caught by `decoder_test.c`: the DST check always off; the always-zero bits unchecked; the one-minute step skipped at 31 December; the leap-year bit unchecked. (Deepened: the decoder gets mutants of its own. It gets no coverage, since only `core/` and `flipper/` count.)
- Verification: the decoder and its tests build and pass with no `core/` source on the command line, so any use of the core fails to link. (Deepened: replaces the grep for `core/` headers, which a hand-written prototype of a core function passes.)

**Research Insights:**
- **Edge cases**
  - With every digit at 9 or less, fact 2's field widths still let a minute reach 79, an hour 39 and a day 399, so each range needs its own refusal. A two-digit year, by contrast, always falls in 2000-2099.
  - SP 432's worked frame is from 2001, and its DST bits don't follow that year's rule (fact 4). With DST checked only from 2007, it decodes with no switch.

**W2. Calendar and DST**
- Goal: whole-number calendar for 2000-2099 and the DST rule in one function (The Time Code).
- Files: `core/calendar.c`, `calendar.h`, `core/dst.c`, `dst.h`, and their tests.
- Test scenarios:
  - Known weekdays: 2000-01-01 was a Saturday and 2026-12-18 is a Friday.
  - The DST anchors 2026 8 March and 1 November; 2027 14 March and 7 November; 2028 12 March and 5 November; 2099 8 March and 1 November.
  - Day 366 in leap years. The year-4 rule, with a comment on why there is no century rule.
  - In `make check`, every one of the 36,525 days of 2000-2099: the core's date, weekday, leap year and DST bits equal those from the decoder's month walk and Sunday count, with DST compared from 2007. (Deepened: replaces the boundary frames, which need W3's encoder and move there.)
  - (Deepened: replaces `make property`'s run of all 52,596,000 frames before calendar and DST commits, with its commit-message rule and run times in the README. The day-by-day comparison and W3's round trips run in `make check`. `make property` keeps only the optional long run of W6's random-session driver.)
- Mutants: a wrong day count in a month; the Sunday search off by one week; bit 58 without its extra day; bits 57 and 58 swapped; leap year from the wrong year.

**Research Insights:**
- **References**
  - The US dates since 2007, the second Sunday of March and the first Sunday of November, come from the Energy Policy Act of 2005, section 110 (15 U.S.C. 260a). Earlier years used other dates, hence the 2007 start.
  - H.R. 139 (permanent DST) was blocked in the Senate on 15 December 2026, and unenacted bills lapse when the 119th Congress ends on 3 January 2027 (fact 78). The 2027 anchors stand.

**W3. The frame encoder**
- Goal: the 60 symbols of a UTC minute, flags as inputs (The Time Code).
- Files: `core/frame.c`, `frame.h`, `tests/frame_test.c`.
- Test scenarios:
  - Both NIST vectors, symbol for symbol, with their own flags.
  - Every marker and every always-zero bit, for every minute of a sample day.
  - The release flags from the date.
  - A round trip through W1's decoder, in `make check`: every minute of a few days, and each day's 00:00 and 23:59 UTC frames from 2000 to 2099 (73,050 frames). These include every change of bits 57 and 58, 28 February to 1 March of every leap year, and 31 December to 1 January. (Deepened: replaces "the boundary frames", which move here from W2.)
- Mutants: a wrong BCD weight; a moved marker; a zero bit set; the DUT1 sign swapped; bit 55 from the wrong year; bit 56 set. (Deepened: "a wrong minute after second 59" moves to W5 as "the next minute's frame sent", since `frame.c` takes the minute as an input.)

**Research Insights:**
- **Implementation details**
  - A frame's day, year and leap-year bit come from its UTC date alone, and its minute and hour from the time of day (fact 2's field list). Bit 57 changes at 00:00 UTC and bit 58 24 hours later, also at 00:00 UTC (fact 3). So a few whole days plus each day's 00:00 and 23:59 frames reach every value each field takes.

**W4. The hand-over parser and the contract**
- Goal: the strict parser, `core/contract.h` with the shared constants, and the shared examples (The Time Hand-over). The grammar is exactly `wwvb1,<D>,<T>`. (Deepened: the optional carrier field is dropped with the DEBUG build.)
- Files: `core/handover.c`, `handover.h`, `tests/handover_test.c`; `core/contract.h` (constants only) and the test-only `tests/handover_examples.h`. A Go test, `contract_test.go` in `internal/flipperclock` (the package M1 fills out), renders both from one Go table, kept in a non-test file of that package so that the fake app's tests in `internal/fakeflipper` can walk the same rows; it fails unless both files match byte for byte, and `-update` rewrites them. (Deepened: replaces a header that the Go side parses.)
- The parser is a hand-written loop over `unsigned char` with '0'-'9' comparisons; no `strto*`, `atoi`, `sscanf`, `strint` or `ctype`.
  - T accumulates in `uint64_t`, at most 10 digits, is refused above 3,155,759,999 (the last second of 2099), and then becomes `uint32_t`. T is the floor of the Flipper's reading, its local fields counted as seconds since 2000-01-01 as if they were UTC.
  - D is `int32_t`, from -43,201,000 to +50,401,000 ms.
- `contract.h` holds the version prefix, the freshness window (30 s), the start bound (2 s), the OK wait (about 60 s, which the latest end adds), the cap, the bounds on D and T, the night window, the session window's guard dates, the UTC year range, the countdown rule, and the wrong-time proof's skew if it is kept.
- Each row carries its meaning: the Mac's UTC instant, a made-up offset of either sign, the lag e, the Flipper's reading at the start, the expected argument or refusal reason, and the UTC minute and second of the first edge. One row crosses 00:00 UTC; others are random, from a fixed seed. The C parser, W5's schedule with W1's decoder, M1's formatter and M2's fake app all walk the same rows. (Deepened: replaces a table of argument strings alone, against which both sides could flip D's sign together.)
- Test scenarios:
  - Every example row, valid and invalid. Each invalid row names its reason: missing, malformed, version or stale.
  - NULL and empty arguments.
  - Each grammar rule on its own: `+`, a leading zero, a space, a trailing comma, an extra field (the old carrier field among them).
  - The `RPC` prefix.
  - D at its bounds and one past them.
  - T at 2,147,483,647 and 2,147,483,648; at 3,155,759,999 and 3,155,760,000; at 4,294,967,295 and 4,294,967,296; and a fresh T plus 2^32, refused.
  - Freshness at -1, 0, 30 and 31 s: fresh means T ≤ reading and reading - T ≤ 30.
  - `wwvb1,0,0`, the only argument ever typed in the console, is refused as stale.
  - The version prefix is 'wwvb', 1-3 digits without a leading zero, and ','. A newer number gives the reinstall text; an older one gives "Build the manager again as the setup guide says, then start it again". 'wwvb01,' and 'WWVB1,' are refused as malformed.
  - Random strings, with known answers: valid ones built from random D and T, invalid ones from one named corruption each. A second judge is the POSIX ERE `^wwvb1,(0|-?[1-9][0-9]{0,7}),(0|[1-9][0-9]{0,9})$` through `regcomp`, plus the D bound and the length cap. (Deepened: replaces "never accepted unless the grammar allows them", which named no judge.)
  - (Deepened: the carrier field's tests are dropped with the field.)
  - The gate refuses a staged hand-over string whose D is one of this Mac's two zone offsets (`internal/gate/patterns.go`, with a test that injects made-up offsets as the Mac's), and every example row passes it.
- Mutants: a leading zero accepted; `+` accepted; freshness one second off; a malformed or stale hand-over accepted; T accumulated in `uint32_t`; a stale hand-over reported as malformed. (Deepened: `c1067` accepted and the carrier field in the release build are dropped with the field.)

**Research Insights:**
- **Edge cases**
  - `long` is 8 bytes on the Mac and 4 for thumbv7em, and `char` is signed on the Mac but unsigned for thumbv7em (clang -dM for both targets). So `strtol` would saturate after 2068 on the Flipper only, and `strint` accepts leading spaces and a sign (SDK `lib/toolbox/strint.h:38-42`).
  - Under `make check`'s sanitizers a `uint32_t` digit loop wraps with no report (5,114,967,296 became 820,000,000), while an `int32_t` overflow is reported. Only the rows at 2^32 catch the `uint32_t` mutant: 5,145,877,696 wraps to 850,910,400, noon of 2026-12-18.
- **Implementation details**
  - The longest valid argument, `wwvb1,-43201000,3155759999`, is 26 characters, well inside the 40-character cap.

**W5. Schedule and session rules**
- Goal: from a clock reading and D, the edges, the anchor, the stop reasons and the sounds (The Time Code). (Deepened: the anchor's integer math and the missed-edge rule move into the core, where the Mac tests them.)
- Files: `core/schedule.c`, `schedule.h`, `core/anchor.c`, `anchor.h`, `core/session.c` (with the missed-edge rule), `session.h`, `core/texts.c`, `texts.h`, and their tests.
- Test scenarios:
  - The first edge after a start in mid-minute.
  - Literal readings and D, with literal UTC minutes and symbols as the expected answers. One D is negative with a millisecond part: D = -12,599,997 ms is -12,600 s and +3 ms by floor division, where C's `/` and `%` give -12,599 s and -997 ms. Floor division of signed milliseconds uses unsigned division, or seconds and milliseconds split (fact 84). Positive D too. (Deepened: replaces "Negative and positive D, with millisecond parts", which named no expected values.)
  - Every valid row of `tests/handover_examples.h` goes through the schedule, and W1's decoder reads back the row's UTC minute and the second of its first edge.
  - Minute, hour, day and year rollovers.
  - The cap at exactly 20 minutes from the first carrier, and the warning at 19.
  - The night window [00:00, 05:00) by the Flipper's clock: a start is refused when its session window, from the start to its latest end, touches it, and a session still sending stops at 00:00. (Deepened: replaces "the refusal to start from 00:00 to 05:00"; one rule everywhere.)
  - The session-window guard: a start is refused when its session window contains the end of 30 June or 31 December UTC, or leaves 2026-2099. (Deepened: replaces the leap-second guard and the year range as stops during a session.)
  - The anchor from six reads one tick apart near 900 ms of the second, each with its tick count and SysTick phase, over ppm, phase and the tick near its wrap.
  - The jump check at ±10 ms, unaffected at 550 ppm. A foreign shift of 20-30 ms stops the session, a sub-second value above 255 counts as a clock change, and a clock that stops moving stops it with its own reason. (Deepened: replaces ±50 ms at 500 ppm.)
  - The missed-edge rule: an edge up to L (the 5 ms wake budget) late is keyed at once and its lateness recorded; one later than that is missed, never made up late, and three in a row stop the session.
  - At most one sound a second, the minute tone instead of the tick at second 0, and none when muted. No tone has a harmonic within ±100 Hz of 60,000 Hz (fact 65).
  - Every text fits its line in pixels: per-font advance tables, summed the way `canvas_string_width` sums, against 128 px minus the text's x. Large-digit strings use only FontBigNumbers' 18 glyphs, at most 10 a line. The tables record `canvas_string_width` results, never copied font data (decision 3). (Deepened: replaces "27 characters in the small font"; FontSecondary is proportional, fact 67.)
- Mutants: the start in mid-minute one second off; the cap one second off; the jump window widened to 50 ms (Deepened: replaces "the jump limit doubled"); the tick and the minute tone in the same second; midnight by UTC instead of the Flipper's clock; D's sign flipped; `/` and `%` instead of the floor helpers; the next minute's frame sent (from W3); a stopped clock that doesn't stop the session; a third missed edge in a row that doesn't stop it.

**Research Insights:**
- **Edge cases**
  - RM0434 Rev 16 p.997: SS can exceed PREDIV_S only after a shift, and then the true time is one second less than TR and DR show. So a sub-second value above 255 means another program shifted the clock.
  - A foreign clock set lands at a random phase: a ±10 ms window misses about 2% of them, the old ±50 ms window about 10%. The noise the window must allow, between anchors one second apart, is about 2.6-5.6 ms: the two anchors' own spread, up to 0.55 ms at 550 ppm (LSE ±500 ppm, DS11929 Rev 18 Table 57; HSE 50 ppm, Table 54) and 1 ms for a lost tick.
  - `canvas_string_width` sums every advance but the last, then adds the last glyph's own width (firmware `applications/services/gui/canvas.c:229-232`), so the fit test sums the same way.

**W6. The glue, first slice**
- Goal: the smallest app that can set the watch: the hand-over, the start checks, OK on the Flipper, keying from the RTC, the refusal screens, the diagnostics page, Back, the exit signal and the cap (decision 17). (Deepened: the diagnostics page replaces the DEBUG screen; one build serves D1, D2 and D3.)
  - Before any glue code, the README's section "What only the Flipper can show" is written. It lists what the fakes can't prove, and which device step checks each item.
  - The work runs in five steps inside this unit. Each fake rule is written, and seen to refuse a deliberate misuse, before the glue it judges:
    - (a) the scheduler and the clock, RTC, tick and TIM1 fakes. The scheduler runs the app's threads as pthreads that pass one baton: the earliest wake runs next, with a fixed order for ties. Or each thread runs alone against a scripted other side, plus one scheduled integration test.
    - (b) the carrier's start and stop. First test: "a start while TIM1's bus is enabled shows busy and never calls read_start".
    - (c) the RTC read.
    - (d) keying. First test: "the first falling edge comes at the next UTC second for a literal reading and D".
    - (e) the app and the scenarios.
- Files: `flipper/app.c`, `carrier.c`, `keying.c`, `rtc_read.c`, `screens.c`; `tests/fake_sdk/` (`furi`, `furi_hal_rfid`, `furi_hal_rtc`, `furi_hal_bus`, `furi_hal_power`, `gui`, `notification`, `input`, `version`, `expansion`, the LL RTC inlines, and shadow headers for the LL TIM getters of ARR, CCR1 and MOE and for the SysTick and SCB registers); and one `tests/glue_<part>_test.c` per glue file. (Deepened: replaces `tests/glue_test.c`; `tests/` stays flat, G4.)
- How the glue works (Keying the Carrier):
  - Refusals before the start, each with its own text: missing, malformed, other version, stale, night, year, the session-window guard, the firmware (`version_get_version(NULL)` must be "1.5.1", fact 59, and the RTC prescalers 127 and 255), TIM1 busy, and BYPSHAD set (fact 29). Bluetooth on joins them only if owner question 16's answer changes.
  - After the start below, with TIM1 running and the carrier off: "Press OK on the Flipper to start sending". Only an OK whose `sequence_source` is HARDWARE, within about 60 s, arms the carrier (owner question 19, fact 81). The jump check already runs while it waits.
  - In one `FURI_CRITICAL` section: the bus check, `tim_read_start`, the compare value 0 (carrier off) and `furi_hal_rfid_pin_pull_release` (fact 54). Then the read-back of ARR, the compare value and MOE. The app enters insomnia with the TIM1 start and calls `expansion_disable` at the first carrier; the stop undoes both.
  - Keying writes the compare value: 533 on, 0 off, with MOE left on (fact 55). (Deepened: replaces MOE pause and continue, which becomes a D1 comparison.)
  - Each RTC read (sub-second, time and date, in one critical section) is stamped there with `furi_get_tick()` and `SysTick->VAL`, plus one tick if `SCB->ICSR` shows PENDSTSET. The cycle counter is never used (fact 56).
  - The stop has one owner. Flags record what is held: `tim_started` once `read_start` returns, `backlight_on` once the session's one `enforce_on` is sent, and the expansion and insomnia likewise. The stop releases, in reverse order, only what a flag holds. The keying thread decides the reasons it sees, turns the carrier off as its last keying action, stores the reason, posts it best-effort and returns; it never calls the stop. The main (UI) thread sets STOP, joins the keying thread, runs the stop, frees and returns. It waits 1 s or less at a time and reads the stored reason on every wake.
  - The signal and input callbacks only set a sticky atomic flag and post a wake with timeout 0. The signal callback returns `signal == FuriSignalExit`; the app thread sets it first thing, and teardown clears it first.
  - A UI watchdog runs the one stop path when no keying event comes for 3 s, or when its own tick count passes the cap plus 2 s.
  - Edge waits: `left = (int32_t)(deadline - furi_get_tick())`, from one tick read; `furi_thread_flags_wait` only while `left` is above 1, with a timeout of `left - 1`, never 0 or less; a return with bit 31 set is a timeout or an error, never a flag (fact 53); the last tick by `furi_delay_until_tick`. A timeout above about 1,100 ticks is refused, and nothing sets a flag on the keying thread but STOP.
  - The keying thread uses no FURI_LOG, printf, snprintf or FuriString, no local array over 64 B, no float and no mutex. The app never logs D, T, the argument, a clock reading or the local minute.
  - Keys: while sending, Back acts on its Press: the stop path, then exit at once, ignoring that press's later events. OK and Down act on Short only. A Release alone does nothing; the manager sends six of them on every key start. (Deepened: replaces Back bound to Short and Long.)
  - The diagnostics page (Down opens it in this slice; W7 makes it the guide's last page): the state and stop reason, the sent UTC year, day of year and time of day, the DST and leap flags, the worst lateness and anchor spread, the tick-vs-RTC rate, the RTC's calibration register, missed edges, ARR and the compare value, the keying mode, TIM1 on or off, the free heap, both threads' lowest free stack, and the battery current. Never local time or D.
- The fakes refuse every misuse (Test and Coverage Strategy). Among them:
  - one clock in microseconds, with the tick and the RTC apart by a ppm value that isn't zero by default;
  - the sub-second, time and date read rules, and the BYPSHAD bit;
  - waits inside a critical section. `furi_thread_flags_wait` returns the firmware's codes, counts its timeout from the fake clock at the call, and fails on a timeout of 2^31 or more; a hook can move the tick between the app's read and its wait. `furi_delay_until_tick` past its deadline returns its error status;
  - TIM1 started twice, stopped twice, or started while busy, and any `furi_hal_pwm` call. The fake start leaves the carrier on, as the device does, so anything but "carrier off" right after it is a violation. It computes ARR and CCR as the device does: 59981.0f gives ARR 1,066 and CCR 533, and 59981.3f gives ARR 1,065. A compare value other than 0 or 533 is a violation;
  - one stop and one pins reset per successful start, and none on a path that never started or found the bus busy; after "busy", any TIM1 or RFID pin call; at exit, as many `enforce_auto` as `enforce_on` (fact 58), and the same for expansion and insomnia (Deepened: replaces "an exit without exactly one stop and one pins reset");
  - notifications from the keying thread, a full queue, a sequence outside static storage, or a vibration message;
  - signal, input and draw arrive from their own fake threads, where any TIM1 call, notification, wait or join is a violation, as is a blocking put in the input callback. Also: `set_priority` after the start; `set_signal_callback` from another thread; `view_port_update` while the model mutex is held; any mutex or blocking call on the keying thread; a keying thread still alive when the entry point returns;
  - the fake FURI_LOG keeps every line, and teardown fails a test whose log holds its D, T, argument or clock fields.
- Test scenarios:
  - One test per refusal before the start, each asserting that `read_start` never appears and that the reason's own text shows. (Deepened: "TIM1 busy" and "A NULL argument sends nothing" become two of these.)
  - A software OK never arms the carrier, and an OK after the wait doesn't either: the app ends without sending.
  - Integration scenario 5 (System-Wide Impact), and every stop path, as one seeded test per stop cause: Back, the cap, midnight, a clock jump, a stopped clock, three missed edges, the exit signal and the watchdog. Each asserts the reason, the last edge's time, no edge after the stop, and decoded minutes equal to a literal list.
  - A seeded random-session driver varies D, the start phase, ppm, the tick near its wrap, clock jumps, Back, OK, lone Releases, the exit signal and missed deadlines. Every run checks: each edge within its bound; at most one sound a second; one stop and one pins reset; no carrier before the first edge or after the stop. 200 seeds run in `make check`, and `SEEDS=n` in `make property`; a failure prints its seed.
  - The start order and the read-back.
  - `loader close` reaches the signal callback.
  - Back's Press alone stops. The page's Press, Short and Release, back to back, end with one stop and the app gone. A long Back stops before its Long arrives. Six lone Releases after OK change nothing. (Deepened: replaces Back as Press, Short, Release and as Press, Long, Repeat, Release.)
  - The tick near its wrap.
- Mutants, named `glue-*` so the runner builds the glue; each fake rule gets one that only it catches:
  - no TIM1 busy check; a second start; no pins reset; the carrier's on and off swapped (Deepened: replaces "pause and continue swapped");
  - the sub-second register read alone, or outside the critical section; no re-anchor to the RTC;
  - a missed edge made up late; the deadline test written as `now >= deadline`; Back on Short instead of Press (Deepened: replaces "Long Back unbound"); no signal callback; an OK wait with no time limit;
  - a notification from the keying thread; a transmission with a NULL argument; a stale hand-over transmits; the start checks only for a missing argument; a software OK arms; no watchdog for a silent keying thread; no watchdog past the cap;
  - a mutex taken on the keying thread; a log line that holds D; `expansion_enable` left out of the stop (rules 10-12).
- Verification:
  - `make check`: 100%, all mistakes caught, the 32-bit check, and the object scan (G4) with this app's allowlist, `__aeabi_uldivmod` and `__aeabi_mem*` only. No `float`, `double` or floating literal in `core/`; in `flipper/` only the one `tim_read_start` call in `carrier.c`, with constant f-suffixed arguments. It builds with `-Wredundant-decls`. (Deepened: replaces the check for `__aeabi_f*` and `__aeabi_d*`, which the syntax-only 32-bit check can't see.)
  - `make fap` for both apps, with a size limit on text, rodata, data and bss, all of which the loader puts on the heap (fact 68). (Deepened: replaces `make fap DEBUG=1`.) `make fap RUNG=...` builds the two variants that D1 may compare without new hardware: the other PA2 state and MOE gating. Any other value stops at `#error`, and each variant builds into its own folder.

**Research Insights:**
- **Implementation details**
  - `tim_read_start` is GPIO and register writes, in critical sections of its own that nest, and it ends by starting the counter and calling `tim_read_continue` (firmware `targets/f7/furi_hal/furi_hal_rfid.c:182-202`). Nothing in it waits, so it fits inside the one `FURI_CRITICAL` section.
  - The LL TIM getters are static inline register reads (SDK `lib/stm32wb_hal/Inc/stm32wbxx_ll_tim.h:1786-1789` for ARR, `:2666-2669` for CCR1), and MOE is a set or clear of one BDTR bit (`:3725-3728`, `:3740-3743`). They need no exported symbol, and shadow headers in `tests/fake_sdk` answer them, as they do the LL RTC inlines.
  - `notification_message` queues only a pointer, which the notification thread reads later, and the FAP wrapper waits for that queue at exit (firmware `lib/flipper_application/flipper_application.c:243-245`). A sequence on the stack is read after it is gone.
  - The loader joins only the app's main thread, then ends insomnia and frees the FAP image (firmware `applications/services/loader/loader.c:754`, `:762-767`). A keying thread still alive then runs freed code.
- **Edge cases**
  - A reconnect or a late check answer sends six lone Releases: `Keys.Start` releases all six keys (`internal/device/keys.go:70-81`, called from `internal/device/service.go:292` and `:429-444`). The firmware accepts every Release and hands it to the view port that got the last Press.
  - Once the app removes its ViewPort on Back's Press, the Short and Release of that press go nowhere (firmware `applications/services/gui/gui.c:310-315`, `:399-400`).
  - The console's `input send` leaves `sequence_source` unset (firmware `applications/services/input/input_cli.c:53`, `:94`), and HARDWARE is 0, so a console OK may pass as a button press. Only a program that holds the serial port can send one.
  - A context save takes 68 B, or 204 B once a thread has run any FPU instruction (FreeRTOS `portable/GCC/ARM_CM4F/port.c:456-458`). No float in the keying thread keeps its saves at 68 B, and overflow checking is off (fact 69).
- **References**
  - In the SD reader, a random driver of whole lends found 2,578 of 20,000 that ended with the card in but unmounted, and the property test, run on the same code, 634 of 20,000 (`docs/plans/2026-12-17-003-feat-sd-card-in-finder-plan.md:898`). After the fix, commit 271096b, 20,000 lends break none of its 11 rules.

**M1. The manager's clock, hand-over and probe**
- Goal: Ping, GetDateTime and SetDateTime in the session; what the probe needs from Setting and Checking the Clock, namely the round trips, the bracket and a single set with its field checks; the hand-over formatter tied to `contract.h`; the shared start checks; and the probe's modes (decision 17). (Deepened: the retrying set-and-check moves to M2, after M1d, and M2 builds only the branch M1d finds. On a one-branch build, a set that kept the old phase ends in `clock_unconfirmed` and sends nothing.)
  - The work runs in five steps inside this unit, in this order; step 2 names its first failing test:
    1. the fake RTC, with its own tests. By default its clock is off by +2 s 437 ms, on top of the injected zone. It handles one request at a time, sends no frame after StopScreen's OK, restarts the phase inside the set's request-to-reply window, and has a switch that keeps the old phase;
    2. the requests; first test: "Sunday goes out as 7";
    3. the formatter and the contract;
    4. the bracket;
    5. the probe.
- Files:
  - `internal/session/requests.go`, `requests_test.go`;
  - `internal/flipperclock/`: the round trips, the set, the bracket, the formatter, the shared start checks and the default zone reader, over a narrow interface. Ping, GetDateTime and SetDateTime each return when the write began and when the reply arrived. The wall clock and the zone are inputs, and the manager and the probe both call it. Its tests include W4's `contract_test.go`. (Deepened: replaces `internal/device/clock.go`, `handover.go` and their tests: the probe can't use `internal/device`, whose helpers are methods on an unexported type.)
  - `internal/device/`: passes `Service.wallClock` (`SetWallClock` in tests) and the zone reader in;
  - `internal/fakeflipper/rtc.go`, `rtc_test.go`, wired into `session.go`;
  - `cmd/probe/main.go`, `main_test.go`.
- Test scenarios:
  - **The set:** Sunday is sent as 7. The year stays within 2000-2099. No field can overflow.
  - **Stamps:** a poll's lower stamp is taken just before the write, after taking the write turn, and its upper stamp when the reply is decoded. The set may keep an after-write stamp, for steering only. One clock request is in flight at a time. Fake cases: the reply arrives before Write returns, and the goroutine is held 2 ms after Write. (Deepened: replaces "Timestamps are taken after the write returns", which isn't a lower bound.)
  - **Stream and keys:** the stream is stopped during timing, except where `-clock` measures with it on. (Deepened: in the manager, keys and the stream stay paused from the clock step through StartApp and come back once after it; that wiring is M2's.)
  - **Brackets:** asymmetric and jittery delays give the right lag within the reported uncertainty. For each delay profile, u stays at or below a bound worked out by hand, and a case where a wrong stamp would leave the bracket too narrow to hold the true edge fails. The tests name these mistakes: the first bracket instead of the intersection; e's sign flipped; a reply stamp taken before the reply; whole seconds dropped. The set's own bracket, from just before its write to its OK, is intersected with the poll brackets shifted by whole seconds; no overlap means the set kept the old phase.
  - **USB too slow:** the shortest of ten round trips above about 12 ms refuses at once, since u is about 1.0 × RTT_min after one edge and about 0.75 × after three. An attempt ends as soon as u ≤ 10 ms and |e| ≤ 20 ms, usually after the first edge, in about 1.3-2.5 s. One that needs all three edges takes about 3.3-4.5 s. (Deepened: replaces the 20 ms cut-off.)
  - **Retries:** (Deepened: four attempts, then `clock_unconfirmed`, move to M2 with the retrying set-and-check. Four attempts take about 13-18 s, the figure for WR25's night margin.)
  - **Other cases:**
    - a Mac clock step voids an attempt: deltas of the injected wall clock are compared with `time.Now()` deltas (raw values keep the monotonic reading), within 5 ms, as `checkAwake` does. The test changes the wall clock's shift during an attempt;
    - in the fake's keep-phase mode, the set's bracket and the polls don't overlap, and the result says the set kept the old phase (Deepened: replaces passing on the nearest second; decision 8's branch is M2's, built only if M1d finds it);
    - a reply held behind a screen frame;
    - a 10 ms port stall during the set;
    - a lag over 1 s at +14:00 puts |D| past its bound: the formatter refuses cleanly and says why.
  - **Zones:** they are injected. `TestMain` sets `time.Local` to a made-up zone, and nothing else writes it. The offsets are +05:45, -03:30, -09:45, +14:00, -12:00 and 0, crossing 00:00 UTC. The years 1999, 2026 and 2100 come from shifts of the injected wall clock, set before the Service starts; the bubble never moves after that (fact 62). (Deepened: replaces moving the bubble to a made-up instant before each scenario.)
    - The zone reader reads the bytes of `/etc/localtime` on each attempt, loads them with `time.LoadLocationFromTZData` under a fixed neutral name, and keeps only the offset at the instant, never the abbreviation. It never uses `readlink`, `time.Local` or `LoadLocation(name)` (fact 61).
    - Any failure refuses with one fixed text, before anything changes, and no `err.Error()` from the zone read reaches `Message.Detail`. Under `testing.Testing()` the default reader returns an error.
  - **Privacy:** after every scenario, the states, events, messages, errors and logs hold no form of any made-up offset (for the offset -03:30, the forms -0330, -03:30, -3h30m0s, -12600 and -12600000), and not the argument, D, T or the scenario's local HH:MM.
  - **The formatter** gives exactly the valid rows of `tests/handover_examples.h` and none of the invalid ones. (Deepened: "never writes the carrier field" goes with the field.)
  - **Shared start checks:** the night window, the session-window guard, the UTC year, firmware 1.5.1 and the zone read, as plain functions of the wall clock, the zone and DeviceInfo. `-watch` runs them now, and M2's launch later.
  - **The probe** (Deepened: replaces "three flags"):
    - modes `-clock`, `-watch`, `-set`, `-stop` and `-status`, exactly one per run. They skip the default steps that describe the Flipper, count pictures and switch the console. They open one session and cause at most one DTR reset;
    - each mode's output matches a list of allowed lines: no Flipper name, app path, battery or card figures, no clock field, D or argument, and never a whole-second lag;
    - no SetDateTime without `-set`, and no StartApp without `-watch`. Both take `-approved=<UTC date of the owner's OK>` and refuse any other date;
    - `-clock` prints the phase modulo 1 s with its u, the verdict, and, given an earlier reading, the drift. It also prints Ping round trips with the stream on and off, the wall-minus-monotonic difference per attempt, and the log level, read as `system.log.level` through DeviceInfo;
    - `-set` sets the clock aligned, or about 500 ms off the old phase (M1d), or by a whole number of seconds, printing only "jump +N s" (D2). A test checks that a jump prints no clock field;
    - `-watch` runs the shared start checks, prints how to stop, starts Set My Watch with RPC StartApp, and stays attached until the app ends, a `-for` limit of at most 20 minutes passes, or SIGINT or SIGTERM comes. Then it stops the app. With `-stream` it keeps the screen stream on in its own session, for D1's timing step;
    - `-stop`: with the port free, `loader close`, then `loader info` until no app is open. With the manager holding the port, it joins `/ws` as a tab and sends Back down and up, and prints the time from that Back to the first frame without the app, the key-to-frame time that D2 checks (the existing `-menu` timing refuses while an app is open). It retries once, tries the other route, and exits non-zero if an app is still open after about 10 s. Stopping never needs an OK;
    - `-status` is read-only and prints durations only, never UTC instants. Through `/ws` it counts as a tab, so it is never used in the half of D1's timing that runs with the screen stream off;
    - `-skew`, only with `-watch`: a fixed +3 min from `contract.h`, which the manager's formatter refuses (a Go test). It prints nothing of D, needs its own OK, and is always followed by a correct `-watch` run, unless the owner rules it out (owner question 7);
    - the top comment says what `-set`, `-watch` and `-stop` change.
- Verification: `TZ=UTC go run ./cmd/gate pre-commit`, with 98% or more per package. (Deepened: replaces `go test -race ./...`.) The clock code waits on timers and never spins on `time.Now()`.

**Research Insights:**
- **Implementation details**
  - The session registers the reply handler before `stream.Write`, and Write loops, sleeping 10 ms whenever the port is full (`internal/session/session.go:229-232`, `internal/usb/stream.go:190-213`). So a reply can be handled before Write returns.
  - SetDateTime writes the RTC (firmware `applications/services/rpc/rpc_system.c:172`) before it sends its OK (`:174`). If a set restarts the fraction of a second (fact 27), the new phase starts inside the set's own request-to-reply window, about 122 µs after init mode ends.
  - `describe()` also opens the probe's RPC session (`cmd/probe/main.go:59-87`), so the new modes need their own opening. `console.Open` drops and raises DTR (`internal/console/console.go:53-59`), and a busy or PIN-locked Flipper queues every change of DTR and restarts when that queue fills (`docs/plans/2026-12-17-001-feat-flipper-live-remote-plan.md:149`).
  - `-stop` can reuse `console.CloseApp` (`internal/console/console.go:165-212`) and the probe's key clicks (`cmd/probe/menu.go:54-60`). The manager holds the port while any tab is open, and for 30 s after the last one closes (`internal/device/service.go:336-345`). The probe ends today only on an interrupt (`cmd/probe/main.go:35`), so SIGTERM is new.
- **Performance**
  - Each reply bounds the Flipper's read only to [send, reply], so u never falls below RTT_min/2, and only the last poll before an edge and the first after it count.
  - When the phase is unknown (`-clock` and `-watch` never set the clock), one poll every 50 ms until the first edge, then polls back to back, needs a median of 26 polls (at most 46) instead of about 190 at a 2 ms round trip, with u about 11% wider (simulated).
- **Edge cases**
  - macOS slews its clock by "a fraction of one percent" (man 2 adjtime): 0.5% over an attempt of 1.3-4.5 s is about 7-23 ms, against the 5 ms bound. M1d's wall-minus-monotonic column shows whether the system slews; if so, the step check becomes a rate.
  - Go's monotonic clock on macOS is `mach_absolute_time`, which stops while the Mac sleeps (`runtime/sys_darwin_arm64.s:144-147` in Go 1.26), so a sleep mid-attempt counts as a step and voids it.
  - The gate learns the Flipper's name from `ls /dev` (`internal/gate/terms.go:42`), so only while it is plugged in. The allowed-lines test is what keeps the name out of M1d's and D1's records.

### Phase 3: on the device, first time (each kind of step needs the owner's OK)

Decision 16's rows name the OK that each kind of step needs. Stopping Set My Watch never needs one, from anyone, at any time. M1d's preconditions hold for D1 and D2 too. (Deepened: new.)

**M1d. Measure the Flipper's clock**
- Needs: the OK to set the Flipper's clock (decision 16, row 2), and a fresh backup. The manager is stopped.
  - Preconditions, also for D1 and D2 (Deepened: new): Bluetooth off on the Flipper, its old state noted; qFlipper and the phone app closed; no app open (`loader info`); auto-lock off; the Flipper on USB; no tool that can set the clock running.
  - `-set` takes `-approved=<UTC date of the OK>` and refuses any other date.
- Steps:
  1. `go run ./cmd/probe -clock`: 50 Ping round trips with the screen stream on and 50 with it off, then the edge's bracket width. It also takes the old phase φ0 (the second's start, modulo 1 s) with its uncertainty u0, each attempt's wall-minus-monotonic difference, and the Flipper's log level.
  2. With the OK, an off-phase `-set`, aimed about 500 ms from φ0, then `-clock`. The set realigned the second if the phase lands within u of the aim. It kept the old phase if the phase stays at φ0. An offset under 3.9 ms means only one prescaler reloaded. That answers fact 27. Then an aligned set, which must land within u and leaves the clock right. (Deepened: replaces "does the edge land on the target second"; a set that keeps the old phase looks like a realign whenever φ0 already sits near the target.)
  3. After 20 minutes, `-clock` again, read-only, and again after 3 hours or more in the same boot, with `uptime` before and after. A restart voids the run. The drift is Δphase / T ± (u0 + u1) / T, and the ± part is under 2 ppm at 3 hours. The 20-minute change is judged against that drift. (Deepened: a 20-minute run alone resolves only about ±5 ppm at u = 3 ms and ±17 ppm at u = 10 ms.)
  4. The clock is left correct: an aligned `-set`, after which `-clock` finds |e| ≤ 20 ms. The console's `date` is checked in the transcript only (the date, the hour and the weekday), never recorded. Bluetooth goes back to its old state.
  5. One more `-clock` right after another app is closed, the state a real sync starts from. (Deepened: new.)
- Output: the probe prints the phase modulo 1 s with its u, the verdict and the drift (Deepened: replaces "only round trips and bracket widths"). It never prints the whole-second lag, which equals the zone offset, and never a clock reading.
- Records: round trips (shortest, median, longest) with and without the stream; bracket widths; the verdict (realigned, kept, or one prescaler); the drift in ppm, with its bound and the run's length; the spread of the wall-minus-monotonic differences; the log level; the commit measured. No clock values.
- Updates: the fake RTC's defaults; WR2's bounds together with the "USB too slow" limit of about 12 ms, since the two move together (Setting and Checking the Clock); and which branch of decision 8 applies. M2 builds only that branch: on a one-branch build, a keep-phase result ends in `clock_unconfirmed` and sends nothing. If the long run shows more than 21 ppm, the End check and the Risks row are restated from it.

**Research Insights:**
- **Implementation details**
  - The firmware writes the RTC before it encodes the OK (firmware 1.5.1 applications/services/rpc/rpc_system.c:149-175), so the set's own bracket, from just before its write to its OK, holds the new second's start. When it is intersected with the poll brackets shifted by whole seconds, no overlap means the set kept the old phase.
  - The set waits for RSF inside its critical section (firmware furi_hal_rtc.c:77-80 and :226-231), so the next GetDateTime already reads the new time, and the counters start from the new value when INIT is reset (RM0434 Rev 16 p.991). No settle time is needed.
  - The probe reads the log level through DeviceInfo as `system.log.level`. At Debug, each request's log line busy-waits on the serial port: about 1.4 ms at 230,400 baud and 33-36 ms at 9,600 (fact 82; firmware log.c:110-114, furi_hal_serial_control.c:57-59). The baud rate isn't reported there, so the troubleshooting row names both settings.
- **Edge cases**
  - macOS slews its clock with a skew of "a fraction of one percent" (adjtime(2)). At 0.5% that is about 7-23 ms over an attempt of 1.3-4.5 s, against the clock step's 5 ms rule, so the recorded wall-minus-monotonic spread decides whether the rule becomes a rate.
  - A restart moves the RTC's second by up to 1 s (fact 28), which reads as up to 833 ppm over 20 minutes; hence `uptime` before and after each drift run.
  - Today's probe runs `describe()` first, which prints the Flipper's name (cmd/probe/main.go:91-99), and each console open toggles DTR (internal/console/console.go:53-59). The new modes skip `describe()`, keep one session, and are tested against a list of allowed output lines.
- **References**
  - The only earlier timing is press-to-picture: 95% of 60 presses within 31 ms (docs/plans/2026-12-17-001-feat-flipper-live-remote-plan.md:278; cmd/probe/menu.go:37-95), not measured again since commit 78c6194. It is an upper reference, not a round trip.

**D1. Go/no-go with the watch**
- Needs:
  - OKs for installing the app and for transmitting with the coil and in the tin (decision 16, rows 1, 3 and 4; rows 5 and 7 each get their own OK when D1 reaches them). The app is the first slice's one build, with its diagnostics page, plus W6's RUNG builds for the other PA2 state and for MOE gating (Deepened: replaces the DEBUG build);
  - a fresh backup;
  - S0.3-S0.5 done; W1-W6, M1 and M1d done. S0.3 also reads from the module's guide: the cancel step; whether a level shows, and after how long; how to show the last result; the antenna side; the charge level that blocks a receive; and the sensor states that block it. If the guide gives no cancel step, it is tested once without the Flipper: start a receive, press the receive button once, then the mode button once, and note which ends it. If nothing cancels, D1 stops and is replanned with the owner before sitting 1, because every level screen would become a full receive;
  - M1d's preconditions;
  - other radio clocks out of the room and at least 10 m away, never just behind a shared wall, until the reach is known (Deepened: was 5 m; the level likely starts 0.4-3 m from the coil, fact 71);
  - NIST's WWVB readability monitor read just before each control and just after each proof, and the outage and antenna logs read again afterwards. A control counts only if the station was on and at full power (Deepened: replaces the status page checked that day; the outage log is written after the fact);
  - the test spot 1-2 m from the Mac's display and from chargers, or the Flipper unplugged after the hand-over. The display and USB state stay the same for the control and the proof;
  - props: a tape measure to 3 m; non-metal stands and spacers, such as books and boxes, for heights from 2 cm to 1.5 m; tape to mark spots; a bright lamp or a window; a meter for the tin's seam and the loop's resistor. The tin is chosen after the sweep;
  - seconds shown on the Mac: System Settings, Menu Bar, Clock Options, Display the time with seconds; or the Clock app;
  - the install check: with the manager stopped, no app open and the card not lent, `storage md5` on the Flipper equals the build's MD5, and the size and SHA-256 are recorded. Then the start without an argument shows the refusal, with the diagnostics page showing TIM1 off; Back. Then the console's `loader open` with `wwvb1,0,0`, the only argument ever typed, shows the stale refusal.
- **Sittings** (owner question 6): a sitting is one daytime block. It ends after three full receives, or at a second charge recovery. Every sitting is at least 2 hours from local sunrise and sunset, and neither time is recorded. A sitting has at most 12 receive starts; sitting 1 uses at most 11 (5 sweep screens, 4 placement screens, the control and the proof). The watch stays in light between receives, for its charge (Deepened: replaces "10 minutes of light after each"; waiting out a charge recovery is a separate rule, step 1). Sitting 1 is steps 1-8 (Deepened: was "the level screens, then the proof"). Step 9 fits in any sitting, since it uses no receive. Later sittings: the tin if needed (step 10), then reach and overload (step 11). Every sitting ends with the rollback.
- **Attended** (owner question 12): the owner stays with the Flipper until GET, ERR or the cap, and stops it at GET. `-watch` takes `-approved=<UTC date of the OK>` and stays attached with a `-for` limit of at most 20 minutes, set per run, and a background job runs `probe -stop` at that limit; the probe handles SIGTERM (Deepened: replaces the stop after 5 minutes without an answer, since an agent session wakes only on a message or a job's end).
  - The stop ladder, in order: Back on the Flipper; an interrupt to an attached `-watch`, which stops the app as it exits and frees the port; the page's Stop; `probe -stop`; with the manager stopped, `loader close`, after which `loader info` must say "No application is running" within 1 s; `power reboot`; the cap last. Every rung but `power reboot` and the cap is tried once with the carrier off before the first transmission: the interrupt on a `-watch` run before OK is pressed on the Flipper, the others on the refusal screen.
  - With USB off or in the tin, the owner stays at the Flipper, and only Back (with the lid open) or the cap stops it.
  - While the app runs and no `-watch` holds the port, the console takes only `loader info`, `loader close`, `free` and `power reboot`.
  - No new transmission starts without the owner's go, rung switches included (transmit rule 10). The owner presses OK on the Flipper to arm each run (owner question 19).
- **Placements**, in two families, screen-up first where possible (owner question 9). Each record says which side faced up and whether a key could be pressed. (Deepened: U0, U90, F12 and F3 replace P1-P4. A flat watch centred under the coil, or flat beside it in the coil's plane, is likely a null, fact 70, which a turn about the vertical axis can't reveal.)
  - U0 and U90: the watch upright on its edge beside the Flipper, turned 0 and 90 degrees in its own plane. 0 degrees is defined against one fixed Flipper edge.
  - F12 and F3: the watch flat, slid sideways about half its distance below the coil, toward its 12 o'clock and toward its 3 o'clock. The offset is recorded.

  The old P1, P3 and P4 get one recorded check at most, never the basis for "no level". (Deepened: replaces "each at 0° and at 90°".) Every placement is on a non-metal stand, never held by hand. Each record also says: whether the receive button can be held without moving the watch; whether the display can be read in place; the strap open or closed; what holds the watch; which watch edge points where; and the antenna side, near or far (about 7 dB at 10 cm and 2.5 dB at 30 cm, small next to orientation nulls of 15-35 dB). Placements that reach both the button and the display come first. The start text: "Lay the watch in its place first. Then hold its receive button without lifting it." Where that isn't possible: "Hold the button, lay the watch down within 5 seconds, and touch nothing after that."
- **Steps** (Deepened: reordered and renumbered. The sweep now starts far away, because 10 cm screens are likely 37-88 dB over the level's threshold, and the clear and the control now come right before the proof. Old 1, the clear, is now 4; old 2, the control, 6; old 3, the level screens, 3; old 4, the sweep, 2; old 5, the proof, 8; old 6, timing, 9; old 7, the tin, 10; old 8, later sittings, 11):
  1. **Checks before every receive:** nothing flashes on the charge display (hands-only: the second hand moves in one-second steps); the charge is above the module's blocking level (fact 14); RCVD off where the step needs it; home city and DST as in S0.3; alarms, the hourly chime and timers off; Timekeeping mode, showing the time with no sensor reading, and on a sensor watch the pressure-change indicator off and no climb record running (facts 14, 77); Bluetooth off. If H, M and L flash, wait until they stop, about 15 minutes, in bright light. A second recovery ends the sitting. Each record says whether the receive started: RCVD flashing, or the second hand at R or W.
  2. **The sweep:** at one upright placement, far to near: about 3 m, 1.5 m, 75 cm, 40 cm and 20 cm. It stops at the first level, the provisional `d_level`. The probe's `-watch` starts the app with the release carrier, N = 1,067, and the owner presses OK on the Flipper. The level is read after the module's delay (S0.3), then the receive is cancelled the module's way. Hands-only: "the second hand stays on W for 30 s" counts as a level (a guess).
  3. **The placements compared:** U0, U90, F12 and F3 at about `d_level`, one screen each.
  4. **The clear:** the owner sets the watch a few minutes wrong by hand, which clears RCVD (hands-only: [A] shows N).
  5. **The checks again** (step 1).
  6. **The control:** a receive at the proof's exact spot, with the Flipper not sending, run to the watch's own end. Its highest level is the baseline.
  7. **Whether the station reaches the spot:** if the control showed any level, or GET (even with the time only), the real station reaches this spot, and `d_level` measured here is void. The proof moves to another spot, room or day, or to the tin (step 10).
  8. **The proof:** otherwise at once, at the operating distance: the start, the go gate, then the receive. It starts within 30 minutes of the control's start; a recovery wait that pushes past that means the control is repeated.
  9. **Timing**, in a session of its own with no receive: the diagnostics page's worst lateness and missed edges after 5 minutes with the screen stream on, and after 5 minutes with it off, both in `-watch`'s own session through its `-stream` switch. While `-watch` is attached it holds the port, so neither the page nor `-status` reaches the Flipper. The page also shows the tick-vs-RTC rate and the worst anchor spread. In the MOE build only: the battery current, on battery, with the carrier stopped, running, and paused for 5 s; a rise while paused means a half-on driver. The numbers are read off the page, and no picture of it is kept.
  10. **The tin**, when step 7 sends the proof there (decision 13):
      - Size: from the open-air operating distance, the Flipper, the distance and the watch, plus 2 cm at each wall. Or the level is lowered inside: the watch's bar turned 5-10 degrees from a null (15-21 dB less), or foil over the coil (4-20 dB, a guess).
      - Seam: bare metal at the rim and the lid skirt, with the lacquer sanded off there; copper tape with conductive glue all round, over bare metal; lid-to-body continuity checked at several points with a meter.
      - The watch at the bottom, far from the seam, on a non-metal spacer at least 2 cm from the walls.
      - (a) The watch is cleared again: a few minutes wrong by hand, RCVD off.
      - (b) Two tin controls. In each, the watch is alone in its final spot, and its receive starts there. The lid is closed gently within the first minute, kept shut for the module's longest receive plus 2 minutes, then opened. Both must end in ERR or N, with the hand-set minutes unchanged.
      - (c) The proof: the app starts over USB with the probe; OK on the Flipper; the diagnostics page shows it sending; the cable is unplugged at the Flipper; both are placed; the receive starts; the lid closes within the first minute and opens after the longest receive plus 2 minutes; Back as soon as the lid opens. It is void if the watch is still receiving when the lid opens.
      - The two tin controls and the proof are three full receives, the sitting's cap. The 30 minutes count from the second tin control's start. The owner stays at the tin.
  11. **Later sittings:** reach with USB on and with USB off: `d_max`, the farthest distance where the level rises above the control's baseline, measured only where the control fails. The USB-on reach is also measured along the cable's route. USB-off runs are level screens, ended with Back within minutes. Then the overload check: screens nearer than the operating distance. If the real station is too strong to measure the reach, owner question 13 applies: "reach unknown".
- **Operating distance and reach** (Deepened: new; a margin replaces WR9's "the farthest placement that D1 found reliable"):
  - about 0.5-0.7 × `d_level` (9-18 dB over the threshold) where the control fails and S0.5 is no;
  - about 0.3 × `d_level` (at least 31 dB) where the station is heard. That needs a `d_level` from a failed control, in another room or on another day; otherwise "reach unknown" (owner question 13);
  - the guide's placement is chosen for reliability, 2 GETs in 2 receives, in the middle of the working range, never at its edge;
  - the reach is the larger `d_max` of the USB-on and USB-off runs with the carrier that ships. It is measured again after any carrier change, before transmit rule 7 uses it.
- **Go gate** (Deepened: new), before the first receive of every start, in D1, D1b and D1c:
  - the diagnostics page's UTC is within 1 s of the Mac's UTC, date and hour included;
  - the DST and leap flags are as expected for that UTC date;
  - ARR and the compare value are as chosen;
  - no missed edge in the first minute.

  On a mismatch: Back, no receive, and no new start until the cause is found. For a wrong-time broadcast (decision 13), the gate expects exactly the skew, and so does the judging: there, success is GET with the Mac's date and time plus exactly 3 minutes, and only another time is a wrong GET under "Stop at once" and the decision table.
- **Success** (Deepened: replaces "RCVD and GET with today's date", and "the hour matches if the home city shares the Mac's zone"):
  - the hand-set wrong minutes became the Mac's: the watch's date, hour and minute equal the Mac's local time, and its seconds flip with the Mac's. The hour must match too, since S0.3 requires a home city in the Mac's zone;
  - plus GET (digital) or Y (hands-only). RCVD alone is weak evidence after a success earlier that day;
  - and the control failed, or both tin controls failed.

  Judging: when the receive ends, a digital watch shows GET with the date and time, or ERR, and a hands-only watch points its second hand at Y or N for about 5 s. If that was missed, the check screen counts only if it shows today's date and a time inside this attempt; on hands-only, [A] shows the latest result. GET with RCVD off means only the time was received: check the date. Records say only "inside the attempt: yes or no", never the time.
- **Stop at once on:** a crash or restart, after which the card is compared with the manifest; a stop path that fails; GET with a wrong date, hour or minute (Deepened: was "the watch showing a wrong time"); a go-gate mismatch; another clock affected; the owner unavailable.
- **Decision table** (decision 20). The first row that fits applies:

| Result | Next |
|---|---|
| The proof passes | Record the margins, then the later sittings. W7 and M2-M4 start |
| The receive didn't start, the watch was recovering, or the receive was blocked or cancelled | Fix the watch and repeat. Climb no rung |
| GET with a wrong date, hour or minute | Stop. Find the cause before any new start |
| Levels, but ERR | Farther away, toward 0.5-0.7 × `d_level`; then USB unplugged, as a noise test; then the other PA2 state; then D1b's exact 60 kHz average. MOE gating only as a comparison. Before blaming overload, suspect the geometry, the real station or the sounds |
| No level at any placement of both families, in a far-to-near sweep, with the release carrier, the other PA2 state and the exact 60 kHz average | Only then the wire loop: W8, then D1c, with their own OK (owner question 8) |
| Edges late: the worst lateness over WR12's 8 ms, or missed edges | W9's hardware timing, then D1b |
| The control succeeds, and the tin's two controls don't block it | A wrong-time broadcast, with its own OK, under decision 13: the probe's one fixed skew of +3 minutes with `-watch`, then at once a correct `-watch` run |

(Deepened: the rows for a receive that didn't start and for a wrong GET are new. The ERR row drops N = 1,066, since 60,037.5 Hz is worse than 59,981 Hz on every count, and the held-low rung, which is now the default keying. The no-level row needs both placement families and the cheap rungs before the loop. "More than 5 ms late" becomes WR12's 8 ms, counted from the edge's instant.)

- **Records** (WR20), per attempt (Deepened: more fields):
  - the UTC date, the sitting, the attempt, and its kind (screen, control, proof, tin control or tin proof);
  - the placement code, the side up, the rotation, the offset, the distance and the antenna side;
  - the carrier (ARR), the keying mode and the PA2 state; USB on or off; the display's state;
  - the charge before; RCVD before and after; whether the receive started; the level; the result (GET, ERR, Y, N, cancelled, blocked or not seen); the minutes to the result; "inside the attempt: yes or no" when judged from the check screen;
  - the control's result and baseline, the WWVB readability and antenna state, and the tin;
  - the worst lateness, the missed edges, the anchor spread, the tick-vs-RTC rate, and the battery currents (MOE build).

  Per sitting: the build's commit, the `.fap`'s SHA-256 and size, and whether the sitting was at least 2 hours from sunrise and sunset.

  No clock times, watch readings, whole-second lags, probe description lines, the Flipper's name, home city, DST setting, hand-over, the diagnostics page's UTC values, screenshots or photos. Pictures come only from devfake. The module number only if the owner allows it (owner question 1).
- **Rollback**, at the end of every sitting (Deepened: new):
  - if no proof passed, the owner sets the watch to the Mac's time by hand;
  - alarms, the chime and timers go back as they were, and Bluetooth to its old state;
  - after any crash or restart, the card is compared with the manifest; a difference is restored with `storage write_chunk` and an MD5 check, as plan 003 did, and a format only with the owner's OK;
  - every clock on S0.4's list is checked against the Mac; any change means transmit rule 8;
  - if any build sent after a menu start or a refusal, the app is removed with the manager stopped: `storage remove /ext/apps/Tools/set_my_watch.fap`, then the card is compared with the backup's manifest (decision 16, row 1);
  - if a RUNG build ran, the card is compared with the manifest, and the release build is installed again with the MD5 check (decision 16, row 7).

**Research Insights:**
- **Best practices**
  - NIST asks for a radio clock 1-2 m from computer monitors, because "raising the noise level is just as harmful as reducing the signal level" (NIST, Help with WWVB Radio Controlled Clocks, https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/help-wwvb-radio-controlled).
  - NIST's readability monitor updates every 10 minutes on a scale from 1, unreadable, to 4, excellent (https://tf.nist.gov/tf-cgi/wwvbmonitor_e.cgi). The outage log lists only gaps of more than 10 minutes and is written weeks later, and the antenna log's 30 kW periods are 3.7 dB below the normal 70 kW (NIST's WWVB station outages and antenna configuration pages).
- **Implementation details**
  - The level likely shows how well bits decode, not the field: "The bit strength indication is only influenced by the quality of the received bit and not of the field strength" (CME8000 datasheet, section 10). Casio's 3495 guide says reception takes "about 10 seconds" to settle (support.casio.com, 3495, page UQIDSYztjnbvjr). So `d_level` is where the watch first decodes, read after the module's delay.
  - `make install` uploads only when the MD5 on the Flipper differs and checks nothing afterwards; then it sends `loader close` up to 10 times and `loader open` with no argument (SDK scripts/runfap.py:66 and :74-91; scripts/flipper/storage.py:436-452). The install check's MD5 is the only proof of what runs.
  - `loader close` prints "was closed" as soon as the exit signal is accepted, before the app's stop path has run (firmware applications/services/loader/loader_cli.c:95-104), so the ladder waits for `loader info`'s "No application is running" (:34-41).
  - The MOE build's open question is a driver input left floating for up to 0.8 s each second. The firmware's T5577 writer floats it only for gaps of 144-240 µs (lib/lfrfid/tools/t5577.c:5-7 and :28-32), so it is no precedent. Ringing near 125 kHz lasts tens of µs, and no 60 kHz receiver sees it.
- **Edge cases**
  - A manual time set clears RCVD (Casio 3495, page UQIDSYzxmxtxlo), and Casio 3159 keeps RCVD lit after a failed receive that follows a success the same day (Casio guide 3159). Hence the clear before each proof, and the second tin control.
  - Receives, alarms, the hourly signal and the light used close together cause about 15 minutes of charge recovery, and an alarm stops a receive (Casio 3495, troubleshooting page UQIDSYnfxmpkoz). A blocked receive looks like "no level" or ERR, so it must never climb a rung.
  - Casio's 3495 and 3553 guides give no cancel step, and hands-only 5121 shows no level, only R and W (fact 76; Casio guide 5121).
- **Performance**
  - Under the near field's 1/d³ law, each halving of the distance adds 18 dB, so the sweep spans about 70 dB, and a 20 dB error in the coil model moves `d_level` only 2.2 times (model; fact 71).
  - A flat watch picks up most at a sideways offset of about half its height below the coil, 7.3 dB under the on-axis field, and a bar 5 or 10 degrees from a null still loses 21 or 15 dB (dipole model; fact 70).
  - A lacquered slip-lid overlap is about 0.2-3.3 nF, 0.8-12 kΩ at 60 kHz, while the shield's currents need a path of far less than 1 Ω (model; fact 72). Hence the copper tape over bare metal.
  - The exact 60 kHz average removes fact 7's filter loss of 12-24 dB and grows the reach 1.6-2.5 times. The offset doesn't move the drop that the watch times, only the rise (single-pole model).

**D1b and D1c (only if needed).** D1b tries the rungs that need W9: the exact 60 kHz average, and hardware timing (Deepened: the held-low rung is gone, since held-low keying is now the default). Each rung needs its own OK, a fresh backup, and a card compare afterwards, then the release build installed again (decision 16, row 7). Each RUNG build replaces the installed one under row 1, with the MD5 check. After any carrier change, `d_max` is measured again before transmit rule 7 uses it. D1c connects the loop after W8, with its own OK (decision 16, row 6; owner question 8), and only after the coil rerun that the decision table's no-level row demands (Deepened: new gate; the loop likely has 21-46 dB less magnetic moment than the coil, fact 75). The resistor starts at 47 kΩ and steps down to a 330 Ω floor. Each resistor is measured with a meter before it is connected, and the value is recorded. The wiring: pin 2, a series capacitor of at least 100 nF, the filter, the resistor, the loop, then a GND pin, never pin 17. The loop is connected and removed only while the app is closed, and removed at the end of each sitting. Both follow D1's checks, go gate, records, stop ladder and rollback.

**Research Insights:**
- **Edge cases**
  - 33 Ω would draw about 40-50 mA from the pin, 2-3 times its 20 mA absolute maximum (ST DS11929: 20 mA per pin in the absolute maximum ratings, and an output high level that may drop 1.3 V at 20 mA). The 330 Ω floor keeps it at 10 mA or less.
  - Pin 17 is the iButton line (firmware furi_hal_resources.c:139-143), which the RFID start drives open-drain low (furi_hal_rfid.c:136-139). A GND pin is a return that doesn't depend on the app's state.

### Phase 4: the rest (W7 and M2-M4 after a pass in D1; W8 and W9 only after the failures that call for them, in D1b and D1c)

(Deepened: the heading said "after a pass in D1" for every unit; W8 and W9 follow D1's failures instead.)

**W7. The full app**
- Goal: the release app. It adds the screens, keys, sounds, guide pages and texts of The App: Screens, Keys and Sounds, with the guide built from D1's findings. It stays one build, and the diagnostics page is the guide's last page (Deepened: replaces the DEBUG build).
- Keys while sending (Deepened: new; Long comes 300 ms after Press, and Short only at release, fact 81):
  - Back acts on its Press on every screen, guide pages included: the stop path, then exit at once. The rest of that press, known by its sequence, is ignored.
  - OK, Up and Down act on Short only. Releases, lone Releases included, do nothing; the manager sends six lone Releases on every key start.
  - The first OK pressed on the Flipper itself arms the carrier (owner question 19). Later OK presses toggle mute.
  - Up on the first guide page returns to the sending screen.
- The Ended screen shows only after stops the owner didn't ask for: the cap, midnight, a clock change, a stopped clock, three missed edges, the coil busy, no OK in time ("Nothing was sent."), and the watchdog. It closes by itself after about 15 s, and Back exits sooner. It ends with "ERR? Press Down for help.", and Down cancels the auto-close. (Deepened: replaces the owner's stop as an Ended reason.)
- Texts, with one next step on each screen:
  - The sending screen: "Start your watch's receive now" for the first 2 minutes, then "Receiving? Touch nothing." and "GET on the watch? Press Back." in turn. The big digits are labelled "next minute". Until OK is pressed: "Press OK on the Flipper to start sending".
  - One next step per refusal and per Ended reason: stale or garbled, "Click Set my watch again."; the coil busy, "Restart the Flipper, then try again."; a clock change, "Close qFlipper and the phone app, turn Bluetooth off, then try again."; a stopped clock, "The Flipper's clock stopped.", then restart the Flipper and sync again, with no promise that the restart fixes it; 20 minutes up, "No GET? Click Set my watch again."; midnight, "Try again from 5 a.m."; three missed edges or the watchdog, "Turn Bluetooth off, restart the Flipper, then try again."; no OK in time, "Nothing was sent. Click Set my watch again."
  - Guide pages: "You don't need to wait for the next minute."; "Touch nothing, watch or Flipper, until the watch shows GET or ERR. To mute, press OK before you start the receive, or use OK on the page's live screen."; and the seven steps of "If the watch shows ERR (or N), or nothing", mute first.
- Sounds: only the app's own note sequences. No tone has a harmonic within ±100 Hz of 60,000 Hz (fact 65), and no sound turns the vibration motor on (fact 66).
- Files: `flipper/screens.c`, `sounds.c`, `guide.c`, `core/texts.c`, the tone table in `core/session.c`, beside W5's sounds, which computes each tone's real frequency as 128,000 / floor(128,000 / f), and their tests.
- Test scenarios:
  - Every text word for word, and every page passes the fit test. The fit test counts pixels, not characters: per-font advance tables that record what canvas_string_width returns, never data copied from the fonts (decision 3); a width of at most 128 - x; large digits only from FontBigNumbers' 18 glyphs, at most 10 a line. A check on the device draws every text once and reports any line too wide. (Deepened: replaces the 27-character rule, fact 67.)
  - OK toggles mute. Down and Up turn the guide pages while the carrier keeps going.
  - Keys: a Back Press alone stops; the page's Press, Short and Release, back to back, end with one stop; a long Back stops before the Long arrives; Back on a guide page stops; six lone Releases after OK and Down change nothing; the Ended screen is drawn only after the stop returns; the auto-close; the start text changes at 2 minutes.
  - The warning and end tones. The harmonic rule is a core test, and any vibration message is a fake violation.
  - No screen shows UTC and local time together: only the diagnostics page shows UTC, and it shows no local time and no D (Deepened: replaces "the release screen never shows UTC, and the DEBUG screen never shows local time").
  - The backlight is on while sending and back to auto on every exit: one enforce_on when the carrier starts, and one enforce_auto in the stop, only if on was sent. The fake checks the counter at exit (fact 58).
  - Over a fake 20-minute session, no second has two sounds, and every sound comes from the UI thread.
  - The app never logs D, T, the argument, a clock reading or the local minute. The fake log keeps its lines, and the teardown fails on those values.
- Mutants: a sound from the keying thread; a mute that doesn't stop the minute tone; the backlight not restored; Back only closes the guide; mute toggles on Release; sequence_success for the minute tone; a tone with a harmonic at 60 kHz.

**Research Insights:**
- **Implementation details**
  - Long comes when a 150 ms timer, started at Press, fires the second time; Short is published only at release, before Release (firmware applications/services/input/input.c:13-14, 43-44 and 146-147). Only a stop on Press meets WR13's 0.2 s for a held key.
  - Every event of a press goes to the ViewPort that got its Press, and a removed ViewPort drops the rest (firmware gui.c:310-315 and :399-400). RPC keys arrive as software events with per-key sequence counters (rpc_gui.c:222-235), and the manager releases all six keys on every key start (internal/device/keys.go:70-81).
  - The backlight lock is a uint8_t that only notification_app.c touches: enforce_on adds one, enforce_auto subtracts one only above 0, and nothing resets it when an app exits (firmware notification_app.c:229-248).
  - The stock sequences vibrate: sequence_success, sequence_semi_success and sequence_error turn the motor on, and sequence_audiovisual_alert forces it even when vibration is off in Settings (firmware notification_messages.c:508, 525, 543, 549 and 559).
  - The speaker runs on TIM16 at 128 kHz with a truncated autoreload (firmware furi_hal_speaker.c), so every tone is 128,000 / k Hz. At full volume the 4,000 Hz tone's 15th harmonic is about 48 dB down (27.5 dB at volume 0.5 or lower), the 2,000 Hz tone's 30th about 33.5 dB, and the 1,000 Hz tone's 60th about 40 dB (computed). The notes B6 and B7 land on 2,000 and 4,000 Hz.
- **Edge cases**
  - In FontPrimary, "The Flipper's clock changed" is 136 px. FontKeyboard is a fixed 6 px, so 21 characters fit. FontBigNumbers has no letters, so no "s" or "min" can follow large digits (firmware canvas.c:159-166 names the four fonts). The reader's fake already keeps a FontSecondary width table and refuses a line past 128 px (flipper-app/tests/fake_sdk/fake_sdk.c:953 and :964-980).
  - Casio 5121 ends a receive on any button, and 3159 on D, its own receive button (Casio guides 5121 and 3159). A second press "to be sure" can end the receive just started, hence the start text for 2 minutes only.
  - OK (PH3) and Back (PC13) disturb the 32.768 kHz crystal when they toggle (ES0394 Rev 18 §2.2.15 and §2.2.6; firmware furi_hal_resources.c:31-32). D2 measures how much (fact 83).

**W8. The wire loop (only if the coil rerun shows no level, and the owner says yes to question 8)**
- Trigger (Deepened: replaces "only if D1 shows no level"): the decision table's no-level row, met only after a far-to-near sweep at both placement families, with the release carrier, the other PA2 state and the exact 60 kHz average. If the coil shows no level anywhere, the loop very likely shows none either (fact 75). It stays the owner's chosen last fallback.
- Goal: PA7 carries TIM1's CH1N through the loop, with the coil off, chosen on the idle screen and stored in `APP_DATA_PATH` (WR17).
  - The coil off: after the start, PB13 leaves the timer with furi_hal_gpio_init(&gpio_rfid_carrier_out, GpioModeOutputPushPull, GpioPullNo, GpioSpeedLow) and a low write. TIM1 keeps running for PA7 on AF1. This answers the technical question.
  - PA7 runs at GpioSpeedLow. The loop's return goes to a GND pin, never pin 17, which the start holds open-drain low (fact 54). The guide says so.
  - The loop's parts: a series capacitor of at least 100 nF against the DC, and two RC low-pass sections before the loop. Without the filter, the guide must say that the loop's harmonics exceed its fundamental. 47 kΩ is the start.
  - The stop puts PA7 back to analog only if the `loop_pin_af` flag says it was set, in the reverse order of the start.
- Files: `flipper/emitter.c`, a storage fake, and their tests.
- Test scenarios:
  - `init_ex` only after the start, and PA7 back to analog on every exit.
  - The choice can't change while sending.
  - A stored value that isn't in the closed set falls back to the coil.
  - The coil pin is held low while the loop sends: the fake records PB13's mode and flags AF while the loop sends.
  - Mutants: PB13 left on AF1; PA7 not released on an exit; the loop chosen while sending.

**Research Insights:**
- **Implementation details**
  - pins_read puts PB13 on AF1 and makes the iButton pin (PB14, header pin 17) open-drain low. pins_reset sets PB13 push-pull low, the firmware's "pulldown rfid antenna" (firmware furi_hal_rfid.c:98-113, :136-139 and :145-151). furi_hal_gpio_init and gpio_rfid_carrier_out are exported (SDK api_symbols.csv:1424 and :3926), and furi_hal_gpio_write is a header inline (furi_hal_gpio.h:232).
  - PA7 on AF1 carries TIM1's CH1N, as the firmware's PWM driver sets it up (furi_hal_pwm.c:22-45). The app sets the pin itself and never calls furi_hal_pwm, which would be a second TIM1 user.
  - Expansion detection listens on USART pins 13 and 14 by default, not on pin 2 (firmware expansion_settings.c:24-27; furi_hal_serial_types.h:8-13).
- **Edge cases**
  - In a resistive loop the harmonic currents fall only as 1/n, so the far field rises as n: the 3rd about 9.5 dB, the 5th 14 dB and the 7th 17 dB over the fundamental. A 0-3.3 V square through the resistor to GND also carries about 4.5 mA of DC at 330 Ω (model).
  - At 47 kΩ the loop gives about 0.8 mV/m at 10 cm on its axis, the low end of the watch's likely threshold of 0.8-16 mV/m (model), so the first connections may show nothing at all.

**W9. Ladder rungs (only if D1 needs them)**
- Goal: the exact 60 kHz average and hardware-timed edges, each test-first against the fake TIM1 (decision 20). (Deepened: keying with the pin held low through OSSI is gone; compare-value keying already holds the pin low and is the default, fact 55. No OSSI or BDTR write anywhere.)
  - The average uses TIM1's repetition counter, not DMA (Deepened: replaces the circular DMA table and the free-channel question). ARR preload is on and RCR = 99, so an update comes every 100 carrier periods, about 1.67 ms. A small update ISR writes the next ARR from 1,066, 1,066 and 1,065 in turn. It is set with furi_hal_interrupt_set_isr on FuriHalInterruptIdTim1UpTim16, a vector that TIM16 shares, so the ISR checks TIM1's own update flag.
  - Start: preload on, RCR, the ISR set, the update interrupt on. Stop: the update interrupt off, the ISR cleared, the carrier off, then the stop.
  - The fake refuses a second set_isr, and an update interrupt enabled with no ISR.
  - The app's README gives the likely spectrum: the phase wanders at most 0.39 rad; the main line is 0.06 dB down; the first sidebands sit at ±200 Hz, about 22 dB down before the watch's filter (model; Deepened: replaces "±20 kHz"). "Exact" means exact to the 32 MHz crystal: ±50 ppm, about ±3 Hz.
  - Hardware timing goes through a timer, never the RTC alarm. If DMA is ever used, its traps apply: no bus call for DMA1, DMA2 or DMAMUX1; ARR preload turned on after the start; the DMAMUX request id put back to 0; and field detection already routes TIM1_UP to DMA2 channels 1 and 2.
  - Each rung is a RUNG build in its own folder, refused by #error outside the closed set, and `make install` names the variant.
- Verification: as W6, plus D1b.

**Research Insights:**
- **Implementation details**
  - furi_hal_interrupt_set_isr is exported (SDK api_symbols.csv:1489), and FuriHalInterruptIdTim1UpTim16 is one shared vector (furi_hal_interrupt.h:16). set_isr fails a furi_check if an ISR is already set, and so does an interrupt with no ISR (firmware furi_hal_interrupt.c). The speaker's TIM16 uses no interrupt there.
  - read_start zeroes its init struct, so ARR preload is off after every start (firmware furi_hal_rfid.c:187-190), and TIM1 leaves reset at every start, so RCR is 0 (furi_hal_bus.c:76-78 and :200-201). Both are set after the start, every time. With preload on, a read of ARR returns the preload value (RM0434 Rev 16 p.706).
  - LL_TIM_EnableARRPreload and LL_TIM_SetRepetitionCounter are header inlines (stm32wbxx_ll_tim.h:1631 and :1801), and RCR has 16 bits (stm32wb55xx.h:11679). The fake answers them through its shadow headers.
- **Edge cases**
  - The crystal's tolerance is 50 ppm for Bluetooth Low Energy (DS11929 Rev 18 Table 54), and every unit gets the same trim (firmware furi_hal_clock.c:35).
  - With RCR = 49, the first sidebands move to ±400 Hz, about 28 dB down (model): a fallback if ±200 Hz troubles the watch.
  - The RTC alarm can't time the edges: alarm A belongs to the firmware, and its grid is 3.906 ms (128 / 32,768 Hz).

**M2. Launch with the hand-over**
- Goal: the `NeedsTime` path in The Manager, closing every trap of fact 39 (WR1, WR4, WR24, WR25).
  - `App.NeedsTime` gets the JSON name `needsTime`, the way lends are marked, and the page finds the app by the flag. The manager adds no wait for the list, and gives no `app_missing` for an unlisted path; `Tab.start` and `docs/protocol.md:47` stay as they are (Deepened: replaces the unlisted-app rule).
  - The clock step is one step, `clock` ("Setting the Flipper's clock"). M2 builds the retrying set and check, and only the decision 8 branch that M1d found. It reuses M1's start checks: the night window, the session-window guard, the UTC year, the firmware and the zone read.
  - Status 16 never retries in the console, since the app would have no argument there. The firmware is compared with the pinned one, giving `wrong_firmware`, else `start_failed`. There is no memory check (Deepened: replaces `watch_firmware` and `no_memory`). Status 17 reuses `l.again`; a second 17 gives `busy`, in watch wording.
  - WR25 also refuses a `NeedsTime` launch unless the firmware is 1.5.1. The literal "1.5.1" in `checkFirmware` becomes the constant tied to `sdk.mk`.
  - Confirm gets `restart: true` for Set My Watch itself, and a second flag for another launch while a status is held. Message texts are split into Text and Next. `locked` keeps "quickly", and `msgReaderMismatch` gets the same "built for firmware 1.5.1, and this Flipper has X" wording.
  - The desktop can auto-lock while keys are paused for the clock step (fact 64), so DesktopIsLocked is asked again right after it, before StartApp. Keys and the stream stay paused from the clock step through StartApp, and are restored once after it.
  - The status is a Service field, like the lent card, copied into every State that `use()`, `after()`, `end()`, `connect()` and Run's no-tab reset build. Its JSON is `watch: {startedAt, latestEndAt, withinMs}`, an object or null, never left out. Instants are whole Unix milliseconds, and `withinMs` is |e| + u, rounded up. `latestEndAt` is the Mac instant of T, plus the 30 s freshness, 2 s, the 20-minute cap and owner question 19's arming wait, all from `contract.h` (Deepened: replaces `latest_end` = the send time + 15 s + 20 min + 1 s; the app takes a hand-over up to 30 s old).
  - The status ends only when the wall clock passes `latestEndAt`, a check while connected finds no app open, the manager itself closes or restarts Set My Watch, a new start replaces it, or an open-app answer comes later than 300 ms (an app has loaded since). Never on a connection end, a phase change or zero tabs. At a reconnect, `loader info` is asked once, and the status stays only if Set My Watch is the open app. A switch to another app between two checks goes unseen (Deepened: replaces "when another app is open").
  - The night check adds 18 s for four clock attempts, plus the close's 5 s when an app must close. It works in durations, never clock times.
  - The zone comes from the bytes of `/etc/localtime`, read at every attempt and loaded under a fixed neutral name. Any failure gives one fixed text, and no error from the zone read reaches `Message.Detail` (owner question 14).
  - The wall clock is read through `Service.wallClock` (`SetWallClock` in tests). A synctest bubble is never moved after the Service starts. Go's local zone is set only in `TestMain`, never at package level or inside a test, where it would be a data race.
  - The fake Set My Watch app moves here from M4, next to the fake RTC. It records its argument, walks the rows of `tests/handover_examples.h`, and a switch makes it refuse.
- Files: `internal/device/apps.go`, `firmware.go`, `launch.go`, `messages.go`, `state.go`, `service.go`, `tabs.go`, and their tests, with `bench_test.go` and `random_test.go`; the clock package from M1; `internal/fakeflipper/`; `docs/protocol.md`. The manifest test goes in `apps_test.go`, beside `TestSDCardReaderIsKnown`, and compares exactly (Deepened: replaces `internal/device/fam_test.go` and its "ignore case").
- Test scenarios:
  - **The checks before anything else:**
    - Integration scenario 2.
    - While the list loads, the page's button is aria-disabled (M3), and the manager adds no wait (Deepened: replaces "a click while the list loads waits for it").
    - A Mac date outside 2026-2099 is refused, and so is a session window that holds the end of 30 June or 31 December UTC, with "Try again in N minutes" and never a clock time.
    - After a yes, WR25's checks 2-4 run again: the date, the zone with the night window, and the end of June or December.
    - Firmware other than 1.5.1, and a zone read that fails, are refused before anything changes.
  - **When something is open:**
    - The Flipper is locked, or locks itself during the clock step; then no StartApp follows.
    - Another app is open, and the answer is yes, or no.
    - Set My Watch is open, and is closed and started fresh.
    - The close times out (`cannot_close`).
  - **The start:**
    - Status 15, then the list is read again.
    - Status 16 with another firmware (`wrong_firmware`), or on 1.5.1 from any cause (`start_failed`, scenario 3). In every case the console sees no `loader open`. (Deepened: the low-memory case is gone.)
    - Status 17 starts over once, clock step included; a second 17 gives `busy`.
    - The connection drops before StartApp, or after it.
  - **The status:**
    - It survives a reload, a second tab, an unplug and replug mid-session, 30 s with no tab and then a tab, `errAsleep` with the wall clock jumping, and a session error.
    - `clone()` copies it, and a reflection test proves that the copy shares nothing; it fails today on `Card`, so `Card` is copied too.
    - A restart of Set My Watch ends the old status at the close.
    - It ends at `latestEndAt`, when no app is open, or on a late open-app answer.
    - A connect while the app runs leaves it alone.
    - `latestEndAt` never comes before the fake app's own stop, for loads up to 30 s (Deepened: replaces "1 s after").
    - The JSON keys are exactly `startedAt`, `latestEndAt` and `withinMs`, and `withinMs` rounds up (11.2 ms gives 12).
  - **Privacy:** no output, `Message.Detail` included, holds any form of a made-up offset (for -03:30: -0330, -03:30, -3h30m0s, -12600 and -12600000; the same for every other made-up offset), the argument, D, T or the scenario's local HH:MM.
  - **Random use:** `TestRandomUse` gets Set My Watch launches, and its must-come-up list gets the new codes.
  - **Tied to the files:** the `application.fam` test (each appid, category and name), and `sdk.mk`'s version equals the Go constant for the pinned firmware.
- Verification: `TZ=UTC go run ./cmd/gate pre-commit`, with 98% or more per package (the gate runs these packages with the race detector).

**Research Insights:**
- **Implementation details**
  - Five places build State from scratch (internal/device/service.go:25, 52, 67, 219 and 551), so a status kept only in State would vanish. The lent card shows the Service-field pattern (internal/device/lend.go:118 and :168).
  - `clone()` copies every pointer field but `Card` today (internal/device/tabs.go:437-447).
  - The open-app check is AppLockStatus, a yes or no (internal/session/requests.go:66-81), so only `loader info` names the open app.
  - Status 16 today retries in the console for any app the console can type (internal/device/launch.go:205-224); the `NeedsTime` path must skip that branch.
  - `SetWallClock` exists only in a test file (internal/device/export_test.go:5-7), so devfake needs `Run`'s new option (M4).
  - Errors reach `Message.Detail` through `detail()` (internal/device/messages.go:350), and LoadLocation's error names the zone (fact 61); hence the fixed text.
- **Edge cases**
  - The desktop's auto-lock fires only while no app is open, and only a key Press restarts its timer (firmware desktop.c:140-143 and :172-180).
  - A synctest bubble starts at 2000-01-01 UTC and only moves forward (fact 62). Moving it to 2026 with 2-s checks would take about 4.1 × 10^8 wake-ups, far past the test timeout that the gate sets (internal/gate/code.go:105).
- **Best practices**
  - One small launch policy table per kind (plain, lend, watch) could replace a third set of branches in `launch.go`.

**M3. The page**
- Goal: the button, the status panel, the countdown, "Stop sending" and the texts (The Manager, WR5).
  - Message texts stay in `internal/device/messages.go`, with Text and Next tested word for word in Go. The panel's sentences are the page's own, in `watch.ts`, built from `state.watch`: the match, the receive instruction, the countdown, the time left and Stop. There is no start event and no `watch_ended` message: a good start ends with `focus_remote` only (Deepened: replaces both).
  - The ended text, "Sending has stopped." / "If your watch showed GET with today's date, it's set. If not, see If the watch shows ERR in the setup guide.", shows once per `startedAt`, when a shown panel goes away while the phase stays ready. It doesn't show if this tab sent Stop for it, a watch launch is running, or the phase left ready.
  - While the Flipper isn't connected and a status is held, the countdown and the time left stay, Stop hides, and the panel says: "The Flipper isn't connected. If Set My Watch is still sending, it stops by itself within N min. To stop it now, press Back on the Flipper." The panel never infers "sending" from "app open": "The Flipper's screen shows whether it is sending." `untrue()` drops the "may be sending" variant of `launch_interrupted` once `state.watch` is null.
  - Stop sends Back down and then up, behind the same live check as `keys.ts`. It is aria-disabled unless the phase is ready and the screen live, with the hint "Press Back on the Flipper to stop". After a click it says "Stopping", is aria-busy, and ignores more clicks. If the status is still there 4 s later: "The Flipper hasn't stopped yet. Press Back on the Flipper."
  - Focus: in the `focus_remote` handler, Stop takes the focus if `latest.watch` has a `startedAt` this tab hasn't focused yet; otherwise the screen does, as today. The panel sits inside `#remote`.
  - The button uses `mark()` with aria-disabled or aria-busy, never the disabled attribute. It is aria-disabled while not ready, lent, or another app is launching, and while the list loads; aria-busy, with progress, during its own launch; and enabled while a status is held, which leads to the restart question. Once the list is read without Set My Watch, the page itself says "Set My Watch isn't installed", with the guide's link.
  - The countdown: one setTimeout per page, aimed at the next whole second. It renders from `Date.now()` and the state's instants, never by counting, and again at once on `visibilitychange`. Seconds = 60 - (floor(now / 1000) mod 60), so 60 at second 0, the same rule as on the Flipper and as `contract.h`'s countdown rule. Time left = `startedAt` + 20 min + 1 s - now, shown only once `startedAt` is known; `latestEndAt` only hides the panel.
  - Accessibility: role=timer elements labelled "Seconds to the next minute" and "Time left", outside every role=status ancestor. Only the start and the end are announced. Digits use tabular-nums.
  - The new step's text in `progress()` comes from an exhaustive Record over the step union, so a missing text fails tsc.
  - A placement drawing, if D1 yields one, is an img whose src is an imported SVG: Vite emits a hashed file, and a data: URL would break img-src 'self'. Its alt text describes the placement. (Deepened: corrects the reason; `icon.svg` is a favicon link.)
- Files: `web/index.html`, `main.ts`, `testing.ts`, `apps.ts`, `dialog.ts`, `page.test.ts`, `protocol.ts`, `style.css` and `watch.ts`, with their tests, and `web/browser/manager.ts` (Deepened: replaces `page.ts` and `messages.ts`). The page's tests pin the tz database's fixed +14:00 zone: `web/vite.config.ts` writes `process.env['TZ']` at its top and sets pool 'forks' explicitly, and a setup file asserts that new Date(0).getTimezoneOffset() is -840. Never a POSIX or offset-only TZ string, which Node ignores in favour of the Mac's own zone (fact 63). (Deepened: replaces `'UTC'` and its reason; under UTC a stray local read passes, and forks does pass `test.env` on.)
- Test scenarios:
  - **The countdown:**
    - With fake timers, it runs from the state's instants, with no state update. `openPage` takes a made-up instant as `now` for vi.useFakeTimers, and the seconds to the next minute and the minutes left are pure functions of epoch ms, tested from tables.
    - Its text is the same under made-up zones: panel tests make getHours, getMinutes, getSeconds, getTimezoneOffset, the toLocale methods and Intl.DateTimeFormat throw.
    - The spoken text doesn't change over 3 s of advanced time.
  - **Ending:**
    - The panel ends at `latestEndAt`, or when the status goes. The ended text shows once, and not after this tab's own Stop, a restart or a phase change.
    - While the Flipper isn't connected, the panel keeps the time left and shows that text.
  - **Stop sending:**
    - It sends Back down and up, which the manager sends as Press, Short and Release.
    - It takes the focus once per `startedAt`.
    - It is aria-disabled while the screen isn't live; "Stopping" ignores more clicks; the hint after 4 s.
  - **Texts:**
    - Every new message code has its text, word for word: in Go for the codes (M2), and in `watch.test.ts` for the panel's own sentences.
    - No text shows a clock time.
  - **The button:**
    - It is disabled during a launch: aria-busy for its own, aria-disabled for another's and while the list loads.
    - Once the list lacks Set My Watch, the page shows its own "isn't installed" text.
- Verification: the page's 98% thresholds, through the gate's `node --run test`.

**Research Insights:**
- **Implementation details**
  - Keys already check the live picture before they send (web/src/keys.ts:35-36), and `mark()` sets aria-disabled or aria-busy because the disabled attribute would take the keyboard away (web/src/page.ts:25-31).
  - The CSP allows only img-src 'self' (internal/web/server.go:134), so the drawing is a served file.
  - `process.env.TZ` fails tsc with TS4111 under noPropertyAccessFromIndexSignature (web/tsconfig.json:11); the bracket form passes.
- **Edge cases**
  - Vitest's default pool is forks, and each fork's environment merges process.env with the config's env; a zone set inside a test takes effect only in forks and vmForks (https://vitest.dev/guide/common-errors).
  - Chrome throttles chained timers in hidden tabs, down to once a minute after 5 minutes hidden (https://developer.chrome.com/blog/timer-throttling-in-chrome-88), hence the render on `visibilitychange`.
  - The timer role's implicit aria-live is off, and the status role's is polite (WAI-ARIA 1.2, https://www.w3.org/TR/wai-aria-1.2/#timer). Keeping the timers outside status regions keeps the countdown from being read out every second.

**M4. devfake, browser tests and docs**
- Goal: the whole flow in the browser, and the docs for the owner and for development.
- Files:
  - `cmd/devfake/main.go`, `control.go`, and their tests: a `watch on|off|refuse|jump` command (`refuse` alone belongs to the lend), `received` listing the start argument, and a control that sets devfake's made-up offset and instant;
  - `internal/manager/manager.go`: `Run` gets an option for the wall clock and the zone source;
  - (Deepened: the fake Set My Watch in `internal/fakeflipper/` moved to M2);
  - `web/browser/watch.test.ts`, `playwright.config.ts` (a top-level `timezoneId` of the same fixed +14:00 zone as the page's unit tests, with devfake spawned under that `TZ` too; Deepened: replaces `'UTC'`);
  - `docs/setup.md`, `README.md`, `docs/development.md`, `docs/protocol.md`;
  - `flipper-apps/set_my_watch/README.md`;
  - (Deepened: `internal/docs_test.go` and its general link checker are dropped. G2's verification greps the moved links, and G3's small docs test in `internal/gate` checks the install lines.)
- Test scenarios:
  - **devfake's zone and clock** (Deepened: replaces "run with another `TZ`"; the production zone source ignores `TZ`): devfake builds the argument from its made-up offset and instant, never the Mac's, and its control moves the instant to a made-up 23:45 local for the night message.
  - **Browser:** the button, the question, the status, "Stop sending", the reload, the page's ended text (Deepened: replaces `watch_ended`) and the night message. Each test installs page.clock at devfake's instant before goto, then uses fastForward. Also: the plug pulled and put back mid-session; 'load 10s' with Stop clicked during it; Stop from a second page; the fake app's 'exit'; the panel hidden once past `latestEndAt`.
  - **The drawing:** checked by its naturalWidth, never by a screenshot.
  - **The docs' links:** (Deepened: dropped with the link checker; see Files.)
- Docs:
  - **`docs/setup.md`**, a new section "Set your watch", in this order (Deepened: the checklist and the placement now come before setting the watch):
    - Install: `make -C flipper-apps/set_my_watch install`. Install Set My Watch again after each update of the project.
    - Before you start: the checklist (WR16), worded as below; all but the last item are already in WR16's list: on sensor watches, the pressure-change indicator off and no climb record, compass, altimeter or barometer reading running; "The watch shows its time. If the display is blank, press a button or put it in light."; "Your Mac sets its time automatically (System Settings, General, Date & Time)."; "No radio clock has been moved near your usual spot."; the Flipper's auto-lock off; phones, chargers and office machines away; other radio clocks beyond ten times the reach (N m), out of the room, never just behind a shared wall; seconds on in the Mac's menu bar clock.
    - Place the watch: D1's placement and distance.
    - Set the watch.
    - Read the result: GET or ERR on digital watches, Y or N for about 5 s on hands-only ones. The check screen counts only if it shows today's date and a time inside this attempt.
    - If the watch shows ERR (or N), or nothing: seven steps, mute first.
    - The rest: the transmit rules (the harmonics are unmeasured, and no claim of compliance); "If another clock was affected"; Good to know, with "If IERS has announced a leap second, don't sync in the 22 minutes before it."; and two tables, "The page says | What to do" and "The Flipper says | What to do".
    - Each page message gets its own row, plus "GET, but the hour is off: check the home city, and the DST setting", with a third cause: a change in US DST law that the app doesn't have yet (fact 78).
    - The `clock_unconfirmed` row names both Flipper settings: Log Level and baud rate.
    - The firmware warning goes in "What you need", where it replaces setup.md:8's "Newer firmware should work", and in "Update the Flipper's firmware", next to the reader's note at setup.md:69: "Set My Watch runs only on firmware 1.5.1. Don't update the Flipper's firmware, in qFlipper or the phone app, until this project supports the new version. Flipper may no longer offer 1.5.1."
    - An app newer than the manager: "Build the manager again as the setup guide says, then start it again."
  - **`docs/protocol.md`:**
    - The watch status, `watch: {startedAt, latestEndAt, withinMs}`, with UTC instants as whole Unix milliseconds and durations in milliseconds; `needsTime` on apps.
    - The new step (`clock`) and codes, and Confirm's two flags.
    - That only the manager builds the start argument, with its grammar.
  - **`docs/development.md`:** the RUNG builds, `probe -stop`, and that stopping never needs an OK.
- Verification: the gate's three runs pass. The browser tests run by hand before the merge, as today.

**Research Insights:**
- **Implementation details**
  - devfake's manager runs on the real clock, with no clock option (cmd/devfake/main.go:17-21; internal/manager/manager.go:63). With a fixed made-up offset, the night refusal would cover a fixed band of about 5 h 20 min of real time, 22% of a day, inside which the flow tests fail and outside which the night test can't pass.
  - `refuse` is already the lend's devfake command (cmd/devfake/control.go:44), hence `watch refuse`.
  - Playwright's clock belongs to the browser context and is installed before navigating (https://playwright.dev/docs/clock). `timezoneId` changes only the browser context (https://playwright.dev/docs/api/class-testoptions), and web/browser/manager.ts:36 spawns devfake with the worker's own environment.
- **Edge cases**
  - On Casio 3495 the home city and summer time are separate settings: hold A until the city shows, B and D change it, then C and D change summer time, and the city comes before the time (Casio 3495, time setting page UQIDSYijlwyzpm). The "hour is off" row points there.
  - Flipper's directory.json lists only the current release, while older SDK zips still download (fact 45); hence "Flipper may no longer offer 1.5.1".
- **References**
  - IERS Bulletin C 73, due in early January 2027, says whether a leap second comes at the end of June 2027; Bulletin A predicts UT1-UTC of about -0.305 s then, so one is unlikely (fact 5).

### Phase 5: together on the device

**D2. The coordinator's device checklist (release build)**
- Needs (Deepened: replaces "the OKs from D1"): decision 16's rows 1 (the release build, installed with the MD5 check), 2 (clock sets, the jump included), 3 and 8 (an unplug, a restart and `power reboot` mid-session); a fresh backup; M1d's preconditions; and a Flipper restart just before the session, because the lowest free heap counts from boot and no app can reset it (fact 68).
- Actors: the owner clicks, reloads and presses the Flipper's keys; the coordinator runs the tested probe modes (`-stop`, the jump, the sets and `-clock`), restarts the manager, and, with the manager stopped, uses only the console commands D1 allows (`loader close`, `loader info`, `free` and `power reboot`) and the one `wwvb1,0,0` start. So in the checks below, the owner does Back, OK, the page's Stop, the reloads, the unplug and the receives; the coordinator does the rest; the cap needs no one.
- Checks:
  - **Stop paths:** every stop path on the device: Back short and long, both acting on the Press; the page's Stop, also with a guide page open; the cap after a full 20 minutes; `loader close`, then `loader info` within 1 s; `probe -stop` by both routes, the port free and the manager holding it. An unplug must not end the session: the page shows its disconnected text, and Back on the Flipper ends it (Deepened: replaces "an unplug" as a stop path; WR13 says unplugging doesn't end a session).
  - **The clock:** a clock jump made through the probe, in whole seconds, which prints only "jump +N s" (Deepened: replaces the console's `date`, which takes and prints local fields). A restart mid-session. Each is followed by a set and `-clock`. OK pressed 20 times in a minute, against a quiet minute, for the tick-vs-RTC rate (fact 83). A stopped clock shows its own text.
  - **Starting:** the menu start sends nothing, with the diagnostics page showing TIM1 off, and neither does `wwvb1,0,0` from the console.
  - **Memory** (Deepened: replaces "before and after, in the same state"): one warm-up run, then no growth over three runs. The lowest free heap stays above 20,000 B. The after value is read only once `loader info` shows no app, from the loader's "Application stopped. Free heap" line. The diagnostics page shows the free heap at the app's peak, and both threads keep at least 256 B of stack free, checked once with heap tracing set to Tree; if not, the keying thread's stack grows to 2 KB. Code and data as loaded come from llvm-size.
  - **Timing:** Back takes no more than 0.2 s, by the probe's key-to-frame time, from its Back to the first frame without the app. The app exits on that Press, so no screen can show its ticks. Over a full 20-minute session with the sound on, the worst lateness stays within WR12's 8 ms; the worst anchor spread is read too.
  - **Sound:** two receives at the guide's distance, one with the sound on and one muted (owner question 10).
  - **On the page:** the status stays after a page reload and after an unplug and replug; after a manager restart it is lost, and the page shows only the live screen.
- Records: as in D1, plus each path's result. Rollback as in D1.

**Research Insights:**
- **Implementation details**
  - The loader puts every section of a FAP, .bss included, on the heap (fact 68): the reader's image is 26,532 B as loaded (text 18,920, rodata 2,236, data 36 and bss 5,340, from llvm-size). The lowest free heap counts from boot, so an earlier app can only make the 20,000 B check fail, never pass.
  - Plan 003 measured 280 B held once by the firmware after an app's first run, with no growth after (docs/plans/2026-12-17-003-feat-sd-card-in-finder-plan.md:628-632); hence the warm-up run.
  - Stack overflow checking is off (firmware FreeRTOSConfig.h:46), the only guard is a 32 B read-only region at each stack's bottom (furi_hal_mpu.c:10), and the firmware warns only under 256 B, at thread exit (thread.c:27 and :121-131). A context switch stores 68 B, or 204 B with the FPU's registers (computed).
- **Edge cases**
  - With heap tracing set to Tree, a thread's exit path runs furi_delay_ms(33) and a log format on its own stack (firmware thread.c), so the Tree run is the worst case for the 256 B check.
  - On an LSE failure the RTC stops getting its clock (RM0434 Rev 16 p.201), and only a backup-domain reset clears the failure flag; a restart may not bring the clock back (firmware furi_hal_clock.c:57-61). Hence a stopped-clock text that promises nothing.
  - Closing the RPC session reaches only an app with RPC callbacks (firmware rpc_app.c:561-585), so an unplug never stops Set My Watch; only Back or the cap ends it then.

**D3. The owner's checklist**
- Needs (Deepened: new): D2 passed; the release build installed from the guide, with the MD5 check; a fresh backup; the owner's standing OK for routine syncs (decision 16, rows 1, 2, 3 and 8); seconds shown in the Mac's menu bar clock.
- The routine end to end, from the guide alone: the checklist, one click, OK on the Flipper (owner question 19), the watch's receive, GET with today's date, then the watch side by side with the Mac (Acceptance Criteria). One sync with the Flipper on USB, and one with the cable pulled before the watch's receive starts, or at the Mac's end (Deepened: replaces "mid-session"). With the cable pulled, the owner stays at the Flipper.
- The owner stops right after GET. D3 records the minutes from GET to the stop, and how it stopped.
- The owner says whether the guide and the texts were clear. Changes go into W7, M3 and M4 before the plan is marked done.
- Records (WR20): D1's fields that apply; no clock times and no pictures. Rollback as in D1.

**Research Insights:**
- **Best practices**
  - Casio asks owners to "minimize movement of the watch and do not perform any watch operation while a receive operation is in progress" (Casio 3495, troubleshooting page UQIDSYnfxmpkoz), hence the cable pulled before the receive starts, not during it.
  - Stopping at GET rests on 47 CFR 15.5(b), no harmful interference; 15.15(c) only encourages the least field. Left to the cap, a session sends for 10-18 more minutes after a typical 2-10 minute receive (fact 12).

## Test and Coverage Strategy

**Manager (Go and the page)**
- The existing gate: tests first, at least 98% per package and for the page, and the race detector.
  - (Deepened) The gate runs its own packages without `-race` on purpose. So G and M units are verified with `TZ=UTC go run ./cmd/gate pre-commit`, never with `go test -race` on those packages. `TZ=UTC` is needed because the gate refuses a commit identity whose offset isn't +0000.
- The fake Flipper gets the fake RTC and a fake Set My Watch (M1, M2; Deepened: the fake app moves from M4 to M2, next to the fake RTC, because M2's tests need it).
  - The fake RTC answers as the firmware does: fields unchecked, whole seconds, delays that differ per request and reply, and a switch that keeps the old phase.
    - (Deepened) Its default error is +2 s 437 ms on top of the injected zone. So a `-watch` run without a set shows that D carries the whole seconds and that T is the fake's own reading. Two delay cases pin the stamps: a reply delivered before `Write` returns, and the writing goroutine held 2 ms after `Write`.
    - (Deepened) M1 builds it first, with its own tests. Then come the requests (first failing test: "Sunday goes out as 7"), the formatter and contract, the bracket and the probe. Bracket tests assert u against a hand-worked bound for each delay profile, and a bracket that is too narrow fails. Go code gets no mutants, so these bounds are what catch a bracket that never narrows.
  - The fake app takes the argument and shows a sending screen. (Deepened: replaces "refuses what the C parser refuses", which would be a third copy of the grammar.) It records its argument, tests check that argument against the rows of `tests/handover_examples.h`, and a switch makes it refuse. devfake's command for it is `watch on|off|refuse|jump`, since `refuse` alone belongs to the lend, and `received` lists the start argument.
- **Zones** (decision 18):
  - Every zone is injected, and every test zone is made up.
  - `TestMain` sets `time.Local` to a made-up zone that no test expects, so any use of the local zone fails. (Deepened) `time.Local` is written only there, before `m.Run`: never at package level, and never in a test, where the write races with every `time.Now`.
  - (Deepened) The production zone source reads the bytes of `/etc/localtime` on each attempt, loads them with `LoadLocationFromTZData` under a fixed neutral name, and keeps only the offset at that instant (fact 61; owner question 14). Its default reader returns an error under `testing.Testing()`. Any failure gives one fixed text. No zone-read error reaches `Message.Detail`, because `LoadLocation`'s error names the zone.
  - Expected times are never written in Go's default format, which prints an offset after the clock time and is refused by the privacy gate. (Deepened: the rule covers C, Go and page tests, `contract.h` and the docs.) Instants are written in UTC with Z, and offsets as separate numbers. Refused examples are built from parts, because the gate refuses a time with seconds followed by any non-zero offset, made-up ones included. Local-time fields are named like `localMs`.
  - No local `time.Time` goes into `State`.
  - (Deepened) The wall clock is read through `Service.wallClock` and moved with `SetWallClock`. A synctest bubble starts at 2000-01-01 UTC and only moves forward (fact 62), so no test moves the bubble after the Service starts. 1999, 2026 and 2100 come from `SetWallClock` shifts. A Mac clock step is made by changing the shift during an attempt, since `time.Now` in a bubble has no monotonic reading.
  - (Deepened: replaces "the page's `TZ` pinned to UTC", under which local and UTC reads agree and a wrong one passes) The page's tests run in the tz database's fixed +14:00 zone, in its Etc area. A setup file asserts that `new Date(0).getTimezoneOffset()` is -840. `pool: 'forks'` is set explicitly, and `process.env['TZ']` is written at the top of `web/vite.config.ts`. Panel tests stub `getHours`, `getMinutes`, `getSeconds`, `getTimezoneOffset`, the `toLocale*` methods and `Intl.DateTimeFormat` to throw. No test uses a POSIX or offset-only zone string, which Node and WebKit ignore in favour of the Mac's own zone (fact 63).
  - (Deepened) Page unit tests: `openPage` takes an optional made-up instant, passed as `now` to `vi.useFakeTimers`. Seconds to the next minute and minutes left are pure functions of epoch milliseconds, tested from tables. The time left is asserted from the state's instants under the +14:00 zone. The seconds countdown is the same in every zone, so a zone test of it alone can't fail.
- **Privacy tests:** after every watch scenario, all states, events, messages, errors and logs are searched for the made-up offset and the argument.
  - (Deepened) The search includes `Message.Detail` and every form of each made-up offset. For -03:30 those are -0330, -03:30, -3h30m0s, -12600 and -12600000. It also covers the argument, D alone, T alone and the scenario's local HH:MM.
  - (Deepened) The probe's output is compared with a list of allowed lines: no Flipper name, battery, card or app path. Its fake sees at most one DTR reset.
- **Browser tests** run the whole program with `cmd/devfake` in Chromium and WebKit. (Deepened: replaces "Playwright's zone is UTC".) Playwright's top-level `timezoneId` is the same fixed +14:00 zone, and devfake is spawned with that `TZ`. devfake's offset is made up.
  - (Deepened) `manager.Run` gets options for the wall clock and the zone source, so devfake runs at a made-up daytime instant, with a control to move it for the night test. Each test installs `page.clock` at devfake's instant before `goto`, then uses `fastForward`.
  - (Deepened) The drawing is tested with `naturalWidth > 0`, never with a screenshot.
- (Deepened) M2's `TestRandomUse` gets Set My Watch launches, and its must-come-up list gets the new codes. A reflection test proves that `clone()` shares nothing with the State it copies.

**Watch app (C), from its first commit, as strict as the SD reader**
- Test-first, with each red-green cycle logged. (Deepened) W6 names the first failing test of steps (b) and (d), and M1 that of step 2. Each fake rule is written, with its own failing test, before the glue it judges. W6 runs as steps inside the unit:
  - (a) the scheduler and the fakes;
  - (b) carrier start and stop, with the first test "a start while TIM1's bus is enabled shows busy and never calls read_start";
  - (c) the RTC read;
  - (d) keying, with the first test "the first falling edge comes at the next UTC second for a literal reading and D";
  - (e) the app and the scenarios.
- `core/` and `flipper/` keep 100% of lines, functions, regions and branches (llvm-cov). Code that can't be reached is removed or reshaped, not excused.
- The host tests run with AddressSanitizer and UndefinedBehaviorSanitizer, then again for coverage. The compiler choice is the reader's, because Xcode 17's sanitizer runtime hangs on macOS 26.
- The 32-bit check compiles the core and the glue for the Flipper's processor. It fails on float helper calls. (Deepened: replaces the reader's `-fsyntax-only` form, which can't see a helper call.)
  - **Source rule:** no `float`, `double` or floating literal in `core/`. In `flipper/`, only the one `tim_read_start` call in `carrier.c`, with constant `f`-suffixed arguments.
  - **Object scan** in `make check`: Apple clang `-c --target=thumbv7em-none-eabi -mcpu=cortex-m4 -mfloat-abi=soft`, then `llvm-nm -u`.
    - Set My Watch may import only `__aeabi_uldivmod` and `__aeabi_mem*`. So `__aeabi_ldivmod`, `__aeabi_f2lz`, `__aeabi_f2ulz`, `__aeabi_l2f` and every float or double helper fail (fact 84). The reader keeps its own list.
    - Self-test samples: single-precision math, `(double)n` in a call, and a folded literal.
    - The same scan refuses the C library's time functions and the two exported local-time helpers, `furi_hal_rtc_get_timestamp` and `datetime_datetime_to_timestamp`.
    - Floor division of signed milliseconds is written with unsigned division, or with seconds and milliseconds split.
  - `make fap` repeats the scan with the toolchain's `nm` on the real objects. The check prints a pass line.
- Mutants per unit (W1-W7, and W8 and W9 if they are built; Deepened: W1's decoder gets mutants too), each caught by a test. A mutant that builds and survives fails the check. So does a patch that no longer applies.
  - (Deepened) Every fake rule has one glue mutant that only it catches.
  - (Deepened) Every stop cause has its own mutant, including the UI watchdog's two triggers: no keying event for 3 s, and its own tick count past the cap plus 2 s.
  - (Deepened) The kit prints "all N mistakes caught in X s".
- **The fakes refuse what the firmware would punish or hide.** Each rule is written test-first, with a test that the fake refuses the misuse. (Deepened: rules 1-9 keep their numbers, and 10-12 are new.)
  1. **One clock** in microseconds. The tick and the RTC run at a settable ppm difference, non-zero by default.
     - (Deepened) The same clock answers `SysTick->VAL` and the pending-tick bit, which the anchor's stamps read. The cycle counter isn't faked, because the app never uses it (fact 56).
  2. **RTC reads.** The sub-second register counts down at 256 Hz. Reading the sub-second or time register freezes time and date until the date is read. A read outside one critical section, or a sub-second read without the date, is a violation. A test hook sets the clock as another tool would.
     - (Deepened) The fake has the BYPSHAD bit, and a start with it set is refused.
     - (Deepened) A set waits for RSF, so the next read sees the new time and the fake keeps no stale state. A sub-second value above 255, as after a shift, counts as a clock change.
     - (Deepened) Jump tests run at 550 ppm. A foreign shift of 20-30 ms must stop the session. A mutant that widens the ±10 ms window to 50 ms must fail.
  3. **The tick** is 32 bits, and tests start near its wrap. (Deepened: replaces "a wait for a deadline that has passed returns at once", which fits only an absolute wait.)
     - `furi_thread_flags_wait` counts its timeout in ticks from the fake clock at the call. It returns the firmware's codes: 0xFFFFFFFE on timeout, and 0xFFFFFFFD at once for a timeout of 0 (fact 53).
     - 0xFFFFFFFF waits until a flag comes, and fails the test if none does.
     - A timeout above about 1,100 ticks, or of 2^31 or more, is a violation.
     - `furi_delay_until_tick` returns at once for a deadline that has passed.
     - A hook can move the tick between the app's tick read and its wait.
     - A wait inside a critical section is a violation. A step budget stops a busy loop.
  4. **TIM1.** (Deepened) The fake computes ARR and the compare value from the float request as the device does. `59981.0f` gives ARR 1,066 and compare value 533, and `59981.3f` gives ARR 1,065 (60,037.5 Hz). LL TIM getters for ARR, CCR1 and MOE come through shadow headers in `tests/fake_sdk`, as the LL RTC inlines do. The fake records PA2: the start drives it low, `pin_pull_release` releases it, and `pins_reset` leaves it high. Violations:
     - a second start; a stop twice; a stop or pause without a start;
     - a start while the bus is enabled, and (Deepened) after "busy", any TIM1 or RFID pin call;
     - any `furi_hal_pwm` call;
     - an exit without exactly one stop and one pins reset after a successful start, or with either on a path that never started (Deepened: replaces "an exit without exactly one stop and one pins reset", because a stop without a start reboots the Flipper, fact 57);
     - a carrier outside the closed set, or a duty other than 50%: an ARR other than 1,066 (with W9, other than 1,066, 1,066 and 1,065 in turn), or a compare value other than 533 for on and 0 for off (Deepened: compare keying, fact 55);
     - (Deepened) anything but "carrier off" right after the start, because the fake start leaves the carrier on, as the firmware's does (fact 54);
     - (Deepened) with W9, a second `furi_hal_interrupt_set_isr`, or an update interrupt enabled with no ISR set.
  5. **Notifications** use a queue of eight. A put that would block, a call from the keying thread, or two sounds in one second is a violation.
     - (Deepened) So is a sequence outside static storage, or any sequence that turns the vibration motor on (fact 66).
     - (Deepened) So is an exit with the backlight counter changed. The app sends one `enforce_on` per session and one `enforce_auto` in the stop (fact 58).
  6. **Input:** Back short and long, and Back as the page sends it.
     - (Deepened) Each event carries its source and sequence (fact 81).
     - (Deepened) While sending, Back acts on its Press, on every screen, and the rest of that press is ignored. OK, Up and Down act on Short only. Six lone Releases change nothing.
     - (Deepened) With owner question 19's default, only an OK from the Flipper's own keys arms the carrier.
  7. **Exit:** `loader close` sends the exit signal from another context. An app that ignores it fails.
     - (Deepened) The signal, input and draw callbacks each come from their own fake thread. Any TIM1 call, notification, wait or join there is a violation, and so is a blocking put in the input callback (facts 51, 52).
     - (Deepened) `set_signal_callback` is refused except from the thread itself or on a stopped thread. `set_priority` is refused except before the start.
  8. **PA7**, if W8 is built: `init_ex` after the start, and analog on every exit. (Deepened) PB13 is then a push-pull output, written low until the stop.
  9. **No test can forget the checks.** The harness checks for zero violations after every test, through a teardown hook in `run.c`.
     - (Deepened) The hook is a symbol every test program must define. It comes with the shared kit in G4, with stubs in the reader's `selftest` and `empty` builds of `run.c`.
     - (Deepened) A self-test proves that a test leaving a violation fails the run.
  10. (Deepened: new) **Threads.** A deterministic scheduler runs the fake threads: pthreads with a baton, where the earliest wake runs next and ties go in a fixed order. The keying thread takes no mutex, and it blocks only in its deadline waits: `furi_thread_flags_wait` on the stop flag, then `furi_delay_until_tick` for the last tick. `view_port_update` while the model mutex is held is a violation. So is a keying thread still alive when the main thread returns, since the loader then frees the app's image.
  11. (Deepened: new) **Logs.** The fake `FURI_LOG` keeps its lines, and teardown fails if one holds D, T, the argument, a clock reading or the local minute. Any log, `printf`, `snprintf` or `FuriString` call from the keying thread is a violation.
  12. (Deepened: new) **Pairs.** Two pairs must each run at most once per session, both halves or neither: `expansion_disable` at the first carrier with `expansion_enable` in the stop, and the app's insomnia enter with its exit. An exit with either count changed is a violation.
- (Deepened) One glue test per refusal before the start:
  - The refusals: missing, malformed, other version, stale, night, year, session window, TIM1 busy, BYPSHAD, a firmware other than 1.5.1, and RTC prescalers other than 127 and 255. Bluetooth on is one too, if owner question 16 takes the stricter option.
  - Each test asserts that `read_start` never appears, and checks that reason's text.
  - Mutants: "a stale hand-over transmits", and "the start checks only for a missing argument".
- (Deepened) A seeded random-session driver in W6 varies D, the start phase, the ppm, the tick near its wrap, clock jumps, Back, OK, lone Releases, the exit signal and missed deadlines.
  - It checks the invariants on every run.
  - `make check` runs 200 seeds, and `make property SEEDS=n` runs as many as asked. A failure prints its seed.
  - Scenario 5 is split into one stop cause per test. Each asserts the reason, the last edge's time, no edge after the stop, and decoded minutes equal to a literal list.
- (Deepened) The fit test counts pixels with per-font advance tables, not 27 characters. The tables record `canvas_string_width`'s results. FontSecondary is proportional, so 27 characters take 134-215 px on the 128 px screen (fact 67). A diagnostics check on the device draws every text once and reports any line too wide.
- (Deepened) A core test computes each tone's real frequency, 128,000/floor(128,000/f) Hz, and refuses any harmonic within ±100 Hz of 60,000 Hz (fact 65).
- The decoder is independent (W1). (Deepened: replaces `tests/decoder/` and `make test`'s grep, which can't catch a hand-written prototype.) It is `tests/decoder.c`, in the kit's flat `tests/` layout. Its independence is proven by building it and its tests with no `core/` source, so any call into the core fails to link.
  - (Deepened) It also refuses an hour of 24 or more, a leap bit that contradicts the year, and DST bits that contradict the date. The DST check is a named W1 test, and the round trips in `make check` run with it on from 2007.
  - (Deepened) Its own mutants: the DST check always off, the always-zero bits unchecked, the one-minute succession skipped at 31 December, and the leap bit unchecked.
- (Deepened: replaces "`make property` runs every minute of 2000-2099 before every calendar or DST commit, stated in the message")
  - `make check` compares the core's date, weekday, leap year and DST bits with the decoder's month walk and Sunday count for all 36,525 days of 2000-2099, with DST checked from 2007. By fact 2, date fields depend only on the date, and time fields only on the minute of the day.
  - W3 round-trips every minute of a few days, plus the 00:00 and 23:59 frames of each day.
  - `make property` is only the optional long run of the random-session driver, with no commit-message rule.
- No C code calls the C library's time-zone functions. The core takes every instant as numbers. (Deepened) The symbol scan enforces it.
- **Before commits and merges:**
  - `make fap` runs for each app with an entry point whose folder, `sdk.mk` or `kit/` changed, before the commit. (Deepened: replaces the commit message's word as the only guard.) If S0.2 shows `make fap` under about 30 s, the gate runs it for each app with an entry point whose folder, `sdk.mk` or `kit/` changed. It refuses with "run make sdk first" when the cache isn't ready. Otherwise the commit-msg hook asks for a "make fap: passed" line.
  - A clean merge runs no pre-commit hook. So before a merge is pushed, the coordinator runs `TZ=UTC go run ./cmd/gate pre-commit` on the merged tree (Deepened: replaces a hand-run `make check`, `go test -race ./...` and page tests).
    - It exports the index and runs everything the hook runs, including every app's `make check` and the page's tests.
    - The gate's own packages run without `-race`, as the gate intends.
    - The browser tests run by hand, as today.

**Ways the gate could pass while the feature is broken**

| Path | What closes it | Unit |
|---|---|---|
| A test reads the process's time zone | Injected zones, a `TestMain` that sets a made-up `time.Local`, the page's `TZ` pinned, devfake's made-up offset. (Deepened) The page and Playwright pinned to the fixed +14:00 zone, with a setup assertion of -840; local reads stubbed to throw; the production zone reader refusing under `testing.Testing()` | M1-M4 |
| A C fake kinder than the firmware | The strict fakes above, with a test that each refuses its misuse. (Deepened) The deterministic scheduler, one glue mutant per rule, and the required teardown hook | W6 |
| A kind fake Flipper (instant replies, no RTC) | The fake RTC with delays, stalls and the keep-phase switch. (Deepened) A default error of +2 s 437 ms, and replies that arrive before `Write` returns | M1 |
| The Go formatter and the C parser drift apart | (Deepened: replaces `contract.h` read by a Go test.) The Go test renders `contract.h` and `tests/handover_examples.h` and fails unless both are byte-identical. Each valid row carries its meaning and runs through W5's schedule and W1's decoder, so a sign flipped on both sides fails | W4, M1 |
| The console retry, an unlisted app, or the app already open | M2's tests, including no `loader open` in the console log, and M3's test of the page's own "isn't installed" text | M2, M3 |
| A mutant copy that fails for another reason | The unpatched copy must pass first | G4 |
| A trivial `check` target, or kit files that drift | The gate requires each app's pass lines, and one shared kit leaves nothing to drift (Deepened: replaces the kit test, which read Makefiles) | G4 |
| A symlinked or case-twin app folder | G2's folder rules. (Deepened) Mode 120000 is refused at any depth, from `git ls-tree -r` of the staged tree | G2 |
| An app folder that the gate doesn't know | Fail closed | G1 |
| `make fap` not in the gate | In the gate if S0.2 shows it under about 30 s; otherwise run before each commit that changes an app's folder, `sdk.mk` or `kit/`, and stated in its message (Deepened) | all W units |
| `make property` not in the gate | The day-by-day comparison and the round trips run in `make check`, and `make property` is only the optional long random run (Deepened: replaces the run before calendar and DST commits) | W2, W3, W6 |
| Browser tests not in the gate | Run by hand before the merge | M4 |
| The manifest's name differs from the manager's | The `application.fam` test. (Deepened) One Go reader with a fixed line grammar for `application.fam` and `sdk.mk`, failing on any unknown line | M2 |
| A decoder that shares the encoder's mistakes | Another author, NIST only, another calendar method, the link test (Deepened: replaces the grep), and W1's own mutants | W1 |
| Device-only facts taken from fakes | The fakes' defaults are marked likely until M1d and D1 measure them; the README lists what only the Flipper can show | W6, M1d, D1 |
| The owner's offset in a fixture, a log or a screenshot | Made-up offsets only; the privacy tests; screens recorded only from a made-up clock. (Deepened) Every form of each offset is searched; pictures come from devfake only; a gate pattern for a hand-over string, and the private terms | all |
| (Deepened) Gate code that isn't committed: an untracked `.go` file, or a saved `GOFLAGS` (fact 80) | The gate refuses untracked or changed files under `cmd/gate`, `internal/gate`, `go.mod` and `go.sum`; `hook.sh` sets a non-empty `GOFLAGS`; `gate install` runs again after G2 and G4 | G1 |
| (Deepened) A float or 64-bit helper that only the Flipper would see | The object scan in `make check`, repeated by `make fap` | W2-W6 |
| (Deepened) Verification that runs the gate's packages with `-race`, which the gate doesn't | `TZ=UTC go run ./cmd/gate pre-commit` for G and M units, and for merged trees | G1-G4, M1-M4 |
| (Deepened) A bracket that never narrows, since Go code gets no mutants | u asserted against a hand-worked bound per delay profile, and a bracket that is too narrow fails | M1 |
| (Deepened) A random scenario that only ever reaches the first stop | One stop cause per test, decoded minutes against a literal list, and the seeded random-session driver | W6 |
| (Deepened) An SDK self-test that checks the checker on a sample while the real recipe deploys first | The self-test drives the real `make sdk` recipe offline: a `file://` URL, a fake `ufbt` on `PATH`, a match, a mismatch and a failed download | G3 |
| (Deepened) Docs that give a bare `ufbt` step, or another make limit than the gate's | A small docs test in `internal/gate` | G3 |
| (Deepened) A status that `clone()` shares between States | A reflection test that `clone()` shares nothing | M2 |

### Research Insights

**Best practices**
- Vitest 5.1.2 runs the page's tests in the `forks` pool by default, and each forked worker gets `test.env` merged into its environment. So the original plan's reason for setting `TZ` in the config ("doesn't reach the worker threads") was wrong, though setting `process.env['TZ']` at its top works in every pool. The bracket form avoids TS4111, which would fail `tsc` before any test runs. `unstubEnvs` defaults to false, and the config sets only `unstubGlobals` (https://vitest.dev/guide/common-errors; `web/vite.config.ts`).
- Node accepts a zone only as a real tz database id. The fixed +14:00 and -12:00 ids give `getTimezoneOffset()` values of -840 and 720. An abbreviation with an offset, or a POSIX string, silently gives the Mac's own offset, so offsets such as +05:45 can't be page test zones (re-run on Node 22).
- Playwright 1.65.0's `timezoneId` changes only the browser context. `web/browser/manager.ts:36` spawns devfake with the worker's own environment, and `Date.now()` isn't moved. So devfake needs its own clock options, and the page clock is installed at devfake's instant (https://playwright.dev/docs/api/class-testoptions; https://playwright.dev/docs/api/class-clock).
- A synctest bubble's "initial time is midnight UTC 2000-01-01", and its time only moves forward. 26 years of 2-second checks would be about 410 million wake-ups, past the gate's 4-minute `go test` limit under `-race`, so tests shift the Service's wall clock instead (https://pkg.go.dev/testing/synctest).
- Package-level values are built before `TestMain` runs, so `var z = time.Local` would keep the Mac's real zone. `cmd/probe` and `cmd/devfake` have no `TestMain` yet: their `main_test.go` files hold only ordinary tests, and names such as `TestMainPassesTheExitCodeOn` only begin with `TestMain`. So they, `internal/device`, `internal/fakeflipper` and the new `internal/flipperclock` each need one (https://pkg.go.dev/testing).

**Implementation details**
- The reader's fake runs its worker only inside `furi_thread_join`, and refuses blocking calls only from interrupts or inside critical sections (`flipper-app/tests/fake_sdk/fake_sdk.c:191-229`). So the scheduler and the cross-thread rules are new code. The reader checks violations by hand in 33 places across 5 files, and `run.c`'s `main` runs no hook (`flipper-app/tests/run.c:87-109`).
- The pass lines already exist: `run.c:107` prints "%d tests, %d checks, all passed", `coverage.awk:36` the coverage line, and `Makefile:184` "mutants: all ... mistakes caught". The 32-bit rule at `flipper-app/Makefile:149-156` uses `-fsyntax-only` and prints nothing. `internal/gate/app_test.go:14-25` shows that a `check` that only touches a file passes today.
- For thumbv7em, Apple clang assumes the FPU unless `-mfloat-abi=soft` is given, so single-precision math shows no helper. With the flag, the reader's glue already imports `__aeabi_fcmpgt`, from its USB-voltage comparison at `flipper-app/flipper/worker.c:166`, which is why the allowed list stays per app. GCC 12.3.1 at `-Os` emits `__aeabi_ldivmod` for a signed 64-bit division. Of the helpers, API 88.2 exports only `__aeabi_f2d` and `__aeabi_uldivmod` (SDK `targets/f7/api_symbols.csv`).
- One continuous mutant run did 481 mutants (67 glue) in 131.8 s, with about 202 s of slot time building and 306.7 s running. 476 of the 485 patches change one `.c` file. So building the objects once and recompiling only the patched file measured 4.3 times faster on 21 samples (`flipper-app/tests/mutant.sh:18-20,30`). The copy step takes only `core/`, `flipper/`, `tests/*.[ch]` and `tests/fake_sdk`, so a `tests/decoder/` folder would be missing from every copy.

**Edge cases**
- D = -12,599,997 ms needs floor division: it gives -12,600 s and +3 ms, where C's `/` and `%` give -12,599 s and -997 ms. A flipped sign at +05:45 lands 11 h 30 min off. Minute 42's units digit is 0010 and minute 43's is 0011, so a frame one minute off first differs at second 8 (computed from fact 2).
- A uint32 digit loop wraps without a sanitizer report: 5,145,877,696 becomes 850,910,400, which reads as noon on 2026-12-18, a fresh-looking T. The rows at 4,294,967,295 and 4,294,967,296, and "a fresh T plus 2^32", catch the mutant that accumulates T in 32 bits (computed; rebuilt with `make check`'s flags).
- At the +14:00 offset, a lag over 1 s pushes D past +50,401,000 ms. At 20 ppm the Flipper's clock drifts 1.728 s a day, so a `-watch` run days after the last set can reach it. The manager's formatter must then refuse cleanly and say why, so the app never gets that D (computed from `contract.h`'s D bound).
- The parser's random test can use `^wwvb1,(0|-?[1-9][0-9]{0,7}),(0|[1-9][0-9]{0,9})$` through POSIX `regcomp` as a second judge. The longest release argument is 26 characters, so the 40-character cap is no longer the limit that binds (computed from `contract.h`'s bounds).

**References**
- Under the page's policy, WebKit in Playwright 1.65.0 logs "Refused to apply a stylesheet" as a console error on any screenshot. The fixture at `web/browser/manager.ts:85-95` turns that into a failure. So a drawing test checks `naturalWidth > 0`, or reads pixels through a canvas.
- The SDK self-test can stay offline and exact:
  - SHA-256("abc") is ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad (FIPS 180-2);
  - `shasum -a 256 -c` exits 1 for an empty hash or a missing file;
  - `curl --fail` exits 37 on a missing `file://` source.

## Acceptance Criteria

### Functional (see origin: Success Criteria)

- [ ] With the Flipper on USB and the watch in the guide's placement, one click on "Set my watch" and a manual receive set the watch. The receive ends with GET, or Y on hands-only models, and today's date. The result at the end of that receive counts first (fact 17). (Deepened: replaces "only the result at the end of that receive counts".)
  - (Deepened: judging follows D1's rule.) The watch's date, hour and minute equal the Mac's. If the end result was missed, a digital watch's check screen counts only when it shows today's date and a time inside this attempt. On a hands-only watch, [A] must show Y.
  - (Deepened) GET with RCVD off means only the time was received, so the date is checked too. With owner question 19's default, OK is pressed on the Flipper itself before the receive.
- [ ] Side by side afterwards, the watch's seconds change together with the Mac's clock, with no visible lag, judged by eye. A slow-motion video may help, and is not kept in the repository.
  - (Deepened) The page shows no clock times. The Mac shows seconds in its menu bar clock (System Settings, Menu Bar, Clock Options, Display the time with seconds), or in the Clock app.
- [ ] D1's proof shows that the Flipper set the watch: the control receive failed, or the proof ran in the steel tin.
  - (Deepened) The tin counts only with its seam closed: bare metal, copper tape with conductive glue, and continuity checked with a meter. It also needs two tin controls that both ended in ERR or N with the hand-set minutes unchanged.
  - (Deepened) Success means the hand-set wrong minutes became the Mac's minutes, with GET or Y.
- [ ] The core's tests pass NIST's two worked frames, and every minute of a few days in `make check`, decoded by the separate decoder. (Deepened: replaces "`make property` passes every minute of 2000-2099".) `make check` also compares all 36,525 days of 2000-2099 with the decoder, with DST checked from 2007, and round-trips the 00:00 and 23:59 frames of each day.
- [ ] Opened without the Mac, from the menu or with a missing, malformed, stale or wrong-version argument, the app never transmits (W6 tests, D2).
  - (Deepened) Nor does it transmit on a firmware other than 1.5.1, with BYPSHAD set, or with TIM1's bus already on. With owner question 19's default, it also waits for an OK from the Flipper's own keys within about 60 s.
- [ ] After a sync, the Flipper's own clock shows the correct local time. That means within 20 ms, or within half a second if decision 8 applies.
- [ ] The commit checks pass for both apps at today's strictness, and G1-G4's rules hold. (Deepened) Each app's run prints the kit's pass lines.

#### Research Insights

**Best practices**
- Casio's 3495 guide says the check screen "displays the date and time of the last successful receive operation" (https://support.casio.com/global/en/wat/manual/3495_en/UQIDSYzxmxtxlo.html). A daytime time inside this attempt can't be an earlier success, so it counts then. A hands-only 5121 shows Y or N for only about five seconds (Casio operation guide 5121), which is why the fallback exists at all.

**Edge cases**
- The charge level that blocks a receive differs by module. The hands-only 5121 blocks at Level 2, and the digital 3495 only at Level 3 (operation guides 5121 and 3495). So a receive that never started is first a charge check, never a failed proof.
- On macOS 26 the pane that holds "Display the time with seconds" is named Menu Bar, not Control Center (checked on the Mac). That seconds are off by default is likely, not checked.

### Timing: the 0.1 s bar, split into what can be measured

- [ ] **Start:** the clock check's uncertainty is 10 ms or less. The page shows the match.
- [ ] **Edges:** (Deepened: replaces "the DEBUG screen's worst lateness stays at or under 5 ms", which counted only the wake.) The diagnostics page's worst lateness, counted from each edge's instant, stays at or under 8 ms: anchor 2, tick 1 and wake 5 (WR12). There are no missed edges.
  - D1 reads it after 5 minutes with the screen stream on, and after 5 with it off, in `-watch`'s own session.
  - D2 reads it over a full 20-minute session with the sounds on.
- [ ] **End:** the probe's read-only check after 20 minutes finds that the clock's offset from the Mac changed by at most 25 ms, about 21 ppm (M1d). (Deepened: replaces "within 25 ms of where its drift should take it".)
  - (Deepened) A 20-minute run resolves only about ±5 ppm at u = 3 ms, and ±17 ppm at u = 10 ms. So M1d also runs a read-only check after 3 hours or more in the same boot.
- [ ] **Stop:** Back or "Stop sending" turns the carrier off within 0.2 s.
  - (Deepened) Back acts on its Press. The app exits at once on it, so no screen shows its timing. D2 times the press with the probe's key-to-frame timing, to the first frame without the app.
- [ ] **The watch side:** the watch's own receiver adds 20-100 ms, as it does with the real station (fact 8). It is judged by eye, as above.
- The bar is relative to the Mac's clock, so the Mac's own small error from true time doesn't count against it (see origin: Dependencies).
- (Deepened: replaces "about 40 ms") The Flipper side adds up to 42 ms: 10 + 24 + 2 + 1 + 5 (Budgets).

#### Research Insights

**Performance**
- With one clock request in flight and back-to-back polls, u is about 1.0 × RTT_min after one edge and 0.75 × after three. So "USB too slow" sits at about 12 ms, and M1d moves both numbers together.
  - At 12 ms a sync passes within four attempts 99% of the time with 0.3 ms of jitter, or 80% with 2 ms.
  - At 16 ms it passes 54% (27%), and at 20 ms 9% (6%).
  - An attempt that needs all three edges takes about 3.3-4.5 s, so four take 13-18 s; most attempts end after the first edge, in about 1.3-2.5 s (simulation over Setting and Checking the Clock's polling).
- Compare keying turns the carrier off at once and on within 534 counts (8.3 µs), and the coil rings down in 0.12-0.59 ms at a Q of 10-50. The RTC restarts 0.12 ms after INIT, which is inside e, so the clock check measures it. At 20 ppm the drift is only 2.4-12 ms at a typical lock 2-10 minutes in (computed; RM0434 Rev 16 p.733).
- The watch likely sees the full-off drop 0-23 ms earlier than the station's 17 dB drop. The model is fitted to the T4225B's drop delay of 45-80 ms. That is well inside fact 8's 20-100 ms and the 0.1 s bar (T4225B datasheet; model).
- At log level Debug, each RPC request's log line busy-waits on the serial port: about 1.4 ms at 230,400 baud, and 33-36 ms at 9,600. That alone can push RTT_min past the 12 ms cut-off (firmware `applications/services/rpc/rpc_system.c:21,124,153`; `furi/core/log.c:9,110-114`).

### Safety and privacy

- [ ] A sync can't start or run between midnight and 5 a.m. (WR23). It never runs longer than 20 minutes (WR13), and it stops on a clock jump (WR8).
  - (Deepened: one rule everywhere) The night window is [00:00, 05:00) local. A start is refused when its session window, from the start to the latest end, touches it. The app stops at 00:00 local if it is still sending. A start at or after 05:00 is allowed.
  - (Deepened: replaces ±50 ms) The jump window is ±10 ms, tested at 550 ppm.
  - (Deepened) Both sides refuse a start whose session window holds the end of 30 June or 31 December UTC, or leaves 2026-2099 (WR11).
- [ ] Only the closed set of carriers, at 50% duty, can be sent (decision 4). (Deepened) That means N = 1,067 (ARR 1,066, compare value 533 on and 0 off), and with W9 the average of ARR 1,066, 1,066 and 1,065 in turn. The 1,066 rung and the carrier field are dropped.
- [ ] (Deepened: new) Sending stops at GET. The page says "When your watch shows GET, click Stop sending", and D3 checks that the owner stops right after GET (Transmit rule 3). 15.5(b), no harmful interference, is the firmer basis for it.
- [ ] (Deepened: new) No new transmission starts without the owner's go: no scheduled, repeated or automatic start by the page, a script or an agent (Transmit rule 10). The manager's single relaunch after status 17 comes before any carrier, and stays allowed.
- [ ] The repository holds no time zone, offset, clock time of a session, hand-over value, home city, DST setting, or module number without the owner's OK (WR20, decision 14, owner question 1).
  - (Deepened) No capture of the real Flipper's screen, or of the page connected to it, enters the repository. Pictures come from devfake only.
  - (Deepened) The app never logs D, T, the argument, a clock reading or the local minute, in any build.
- [ ] After one warm-up run, free memory after the app exits equals free memory before, in the same state, and the lowest stays above 20,000 B (D2).
  - (Deepened) The Flipper restarts before the session. The lowest-free figure counts from boot, so an earlier app can only make the check fail, never pass.
  - (Deepened) After one warm-up run, later runs show no growth. The after reading waits until `loader info` says no app is running.
  - (Deepened) Both threads keep at least 256 B of stack free after a full 20-minute session.

#### Research Insights

**Implementation details**
- The loader puts every section of a FAP on the heap, `.bss` included. The reader takes 26,532 B as loaded: .text 18,920 + .rodata 2,236 + .data 36 + .bss 5,340 (firmware `lib/flipper_application/elf/elf_file.c:488`; `furi/core/memmgr.c:58-60`). So the memory table needs an "as loaded" line, and `make fap` a size limit.
- Plan 003 measured 112,528 B free before a first run and 112,248 B after, with the manager stopped: about 280 B held once, and not growing ([plan 003](2026-12-17-003-feat-sd-card-in-finder-plan.md), lines 628-630). So exact equality holds only after a warm-up run.
- Stack overflow checking is off (`targets/f7/inc/FreeRTOSConfig.h:46`), and the only guard is a 32 B region at each stack's bottom. The firmware logs a watermark only when it is under 256 B at a thread's exit (`furi/core/thread.c:27`). `furi_thread_get_stack_space` is exported, so the diagnostics page can show both threads' lowest free stack.
- Nothing resets the backlight enforce counter when an app exits, and a furi_check fires at 255 (`applications/services/notification/notification_app.c:229-247`).

**References**
- 47 CFR 15.5(b), on harmful interference, backs the stop at GET, while 15.15(c) only encourages the least field (https://www.ecfr.gov/current/title-47/section-15.5).

### Quality gates

- [ ] Every unit test-first, with its cycles logged. (Deepened) W6 names the first failing test of steps (b) and (d), and M1 that of step 2.
- [ ] 100% for the watch app's `core/` and `flipper/`, all its mutants caught. At least 98% for each Go package and for the page. (Deepened) W1's decoder has its own mutants, and every fake rule has a glue mutant that only it catches.
- [ ] `make fap` for each app with an entry point whose folder, `sdk.mk` or `kit/` changed, before the commit. (Deepened: replaces "the `make property` runs are recorded", since `make property` no longer guards commits.) `make fap` runs in the gate if S0.2 shows it under about 30 s. Otherwise each such commit message carries a "make fap: passed" line.
- [ ] The docs change in the same commit as the behaviour (M4, G2, G3).
- [ ] (Deepened: new) Each app's run prints the kit's pass lines, and the gate refuses a run without them:
  - N tests, with N > 0;
  - full coverage over `core/` and `flipper/`;
  - "mutants: all N mistakes caught in X s", with N > 0;
  - the 32-bit check's line.
- [ ] (Deepened: new) G and M units, and every merged tree before a push, pass `TZ=UTC go run ./cmd/gate pre-commit`.

#### Research Insights

**References**
- Only 2 of the 7 commits that touched the reader's folder said that `make fap` ran (2207e59 and a794352), though plan 003 asked for it every time (`git log -- flipper-app/`). A line that the gate or the commit-msg hook checks replaces that habit.

## Risks

| Risk | Response |
|---|---|
| The coil can't set the watch: the carrier is 18.7 or 37.5 Hz off a narrow filter, the coupling is too weak, or the watch decodes only WWVB's phase code (facts 6, 7, 10) | D1 first, before anything else is built. The ladder (decision 20), then the wire loop (owner question 8). (Deepened: only 18.7 Hz remains, since the 1,066 rung is dropped; the likely filter loss is 12-24 dB, up to about 28 dB, fact 7.) The ladder now runs: farther away, USB unplugged, the other PA2 state, then D1b's exact 60 kHz average from TIM1's repetition counter. The loop comes only after both placement families fail in a far-to-near sweep with the release carrier, the other PA2 state and the exact 60 kHz average, because it is likely 21-46 dB weaker than the coil (fact 75) |
| The coil overloads the watch up close (fact 9) | D1's distance sweep. (Deepened: replaces "the guide uses the farthest reliable placement".) The sweep runs far to near from about 3 m, because the first level likely shows at 0.4-3 m (fact 71). The guide's placement is chosen for reliability, 2 GETs in 2 receives, at about 0.5-0.7 × d_level where the control fails and S0.5 is no, or about 0.3 × d_level where the station is heard: in the middle of the working range, never at its edge. ERR up close is more likely geometry, the real station or the sounds than overload |
| A wrong time sets the watch, the worst outcome (see origin: Key Decisions) | The strict hand-over with its version tag and freshness check. The contract shared between Go and C. Refusal screens. The jump stop. Correct time only, and the tin before any wrong-time broadcast. (Deepened) The contract rows carry their meaning through W5 and W1, and T is parsed in 64 bits. The go gate before every receive checks the diagnostics page's UTC within 1 s of the Mac's, date and hour included, the DST and leap flags, and ARR. The tin counts only after two tin controls with the seam closed. Any GET with a wrong date, hour or minute stops D1 until the cause is found |
| Other radio clocks pick up the Flipper, which is interference (fact 46) | The night rule, the cap, attended sessions, the least field, other clocks out of the room and beyond ten times the reach, and a stop on any report. Reach measured with and without USB. (Deepened) Until the reach is known, other clocks stay at least 10 m away (was 5 m), never just behind a shared wall. Reach is measured only where the control fails, and again after any carrier change. The owner stops at GET, and no start comes without the owner's go (Transmit rule 10) |
| A clock set doesn't restart the fraction of a second (fact 27) | M1d measures it before anything depends on it. Then decision 8 passes the phase. (Deepened) M1d's off-phase set, aimed about 500 ms from the old phase, answers it. M2 builds only the branch M1d finds. A keep-phase result on a one-branch build ends in `clock_unconfirmed` and sends nothing |
| USB round trips are too slow or noisy for 20 ms (fact 38) | M1d measures with the stream off and on. The bounds follow the measurement. Four attempts, then a clear message. (Deepened) "USB too slow" refuses when the shortest round trip is above about 12 ms, since u is about 0.75-1.0 × RTT_min. Four attempts take about 13-18 s, and the night check uses 18 s. A connected phone app shares the same busy mutex (facts 33, 50) |
| The RTC drifts more than about 21 ppm (Deepened: was 20 ppm here and 25 ppm below; 25 ms in 20 minutes is about 21 ppm) | M1d measures it, in a run of 3 hours or more in one boot, because a 20-minute run resolves only about ±5-17 ppm. If it drifts more, the end bound is restated from the measurement and the Changes say so. Casio promises a received time within 1 s, and NIST asks for ±0.5 s (fact 18) |
| Edges come late: another thread, a full screen update, a long critical section | High priority, waits that never sit in a critical section, the UI thread kept apart. D1 measures it. Hardware timing is a rung. (Deepened) The wait reads the tick once, waits on STOP until one tick before the edge, then calls `furi_delay_until_tick`. Bluetooth is off in M1d, D1 and D2 (see the Bluetooth row). D2 measures a full session with the sounds on |
| TIM1 misuse crashes the Flipper (fact 23) | The bus check, one stop path, no `furi_hal_pwm` calls, and fakes that refuse each misuse. (Deepened) The stop runs only after a successful start, because a stop without one reboots the Flipper (fact 57). Each release is paired with its acquisition by a flag. The bus check, `tim_read_start`, "carrier off" and `pin_pull_release` run in one critical section |
| Another tool sets the Flipper's clock during a session (fact 33) | The jump check stops the session (WR8). The checklist closes qFlipper and the phone app, and asks for Bluetooth off. (Deepened) The jump window is ±10 ms, and the tests stop a foreign shift of 20-30 ms |
| A loop on the GPIO header breaks the antenna rule (fact 48) | Only with the owner's informed OK (owner question 8), as a home-built device under 15.23, at the largest resistor that works. (Deepened) The resistor is measured with a meter before each connection, and is never below 330 Ω: 33 Ω would draw roughly 40-50 mA, 2-3 times the pin's 20 mA absolute maximum. The loop is connected and removed only with the app closed, and its return goes to GND, never pin 17 |
| A law changes the DST bits. A permanent-DST bill passed the House on 2026-07-14 | One replaceable function with its own tests. NIST's announcement decides the new bits. (Deepened) H.R. 139 was blocked in the Senate on 15 December 2026. The 119th Congress ends on 3 January 2027, unenacted bills lapse, and the text had no delayed start (fact 78). The 2027 dates stand. The setup guide's row "GET, but the hour is off" names a third cause: a change in US DST law that the app doesn't have yet |
| A leap second falls inside a session | The guard on 30 June and 31 December (WR11), now a refusal at the start (Deepened: replaces the stops during a session). Both sides refuse a start whose session window holds the end of either day, about 22 minutes twice a year, and the refusal gives a duration, never a clock time. IERS announces each one months ahead (fact 5). setup.md: "If IERS has announced a leap second, don't sync in the 22 minutes before it." |
| The SD reader breaks in the move | `git mv` with its paths unchanged inside. All 485 mutants and its coverage are checked (G2, G4). (Deepened: replaces the `.fap` hash check, which can't hold, because the `.fap`'s `.gnu_debuglink` holds the CRC32 of a debug file that names the build folder, fact 60.) The move is proven by `git diff --cached -M --name-status` showing only 100% renames for `application.fam`, `core/` and `flipper/` |
| The only local copies of the SDK and its tools disappear | S0.1 copies it first. `make sdk` fetches and checks it from then on. (Deepened) The archives live in `~/Library/Application Support/flipper-manager/`, which Time Machine backs up: the SDK zip, toolchain 39 packed with a recorded SHA-256, and the ufbt, oslex and mslex wheels. The deployed tree lives in `~/Library/Caches/flipper-manager/`, which it doesn't. `make fap` points `FBT_TOOLCHAIN_PATH` at the cache, so fbtenv never downloads a toolchain it can't check (fact 79) |
| Two apps make the commit checks slow | A limit per app, a 2.5-minute aim each, and the faster mutant runner (G4). S0.2 measures the starting point. (Deepened) The runner's target is the reader's mutants in about 30 s, timed by the kit, and the gate prints each app's time. Missing the 2.5-minute aim means only a note in `docs/development.md`. The hard limit stays 5 minutes per app |
| The owner's zone leaks into the repository through a fixture, a log or a screenshot | Decisions 14 and 18, the privacy tests, and the privacy gate. (Deepened) The privacy tests search every form of each made-up offset. A gate pattern refuses a hand-over string whose D is one of this Mac's two offsets. The owner puts the zone's two abbreviations and the watch's home-city code into `.git/info/private-terms` (S0). Pictures come from devfake only |
| The watch's module behaves unlike the guides that were read | S0.3 reads the module number. The guide marks module-specific steps until then. (Deepened) S0.3 also reads the cancel step, the level display, the antenna side, the blocking charge level and the sensor states. With no cancel step in the guide, it is tested once without the Flipper. If none works, D1 is replanned with the owner before sitting 1 |
| The manager restarts mid-session and forgets the status | The app keeps sending until the cap or Back. The page shows the live screen. The cap ends it anyway. (Deepened) The status is a Service field, copied into every new State, so it also survives an unplug, Mac sleep and 30 s without a tab. While the Flipper is unplugged, the panel says it may still be sending, and to press Back on the Flipper |
| Static electricity can set a wrong time (fact 19) | The guide: rest the watch on a non-metal surface, keep it still, and touch nothing during the receive. (Deepened) Every placement uses a non-metal stand, never a hand. The guide says: "Touch nothing, watch or Flipper, until the watch shows GET or ERR." |
| A firmware update stops both apps | The firmware stays pinned. The manager names the mismatch (WR4). `docs/development.md` describes how to pin a new release. (Deepened: the row overstated it.) The 1.5.1 loader refuses an app only for another API major version, another target or a missing import (fact 59). So Set My Watch checks that `version_get_version` gives "1.5.1" before TIM1 starts, and the manager refuses a `NeedsTime` launch on other firmware. The reader stops only on an API major change or a missing import. setup.md says not to update the Flipper's firmware until this project supports the new version, and that Flipper may no longer offer 1.5.1 |
| A flat watch centred under the coil, or flat in the coil's plane, sits in a null (fact 70), so the coil looks too weak | Two placement families: the watch upright on its edge, and the watch flat and offset sideways. A null placement gets one recorded check at most. "No level" holds only after both families fail in a far-to-near sweep (D1) |
| A lacquered slip-lid seam lets the station into the tin (fact 72), so the proof is void | Bare metal at the rim and the lid skirt, copper tape with conductive glue all round, and continuity from lid to body checked with a meter at several points. The tin counts only after two tin controls both end in ERR or N with the hand-set minutes unchanged |
| A speaker tone puts a harmonic on 60 kHz (fact 65): every tone is 128,000/k Hz, and any k that is a multiple of 32 lands exactly on 60,000 Hz | A core test refuses any tone with a harmonic within ±100 Hz of 60,000 Hz. D2 adds two receives at the guide's distance, sound on and muted. "Mute" is the first step when a receive ends in ERR |
| Bluetooth: the BLE event thread shares the keying thread's priority 17, with time slicing (fact 32), and a Bluetooth RPC session takes the same busy mutex as USB and can set the clock (facts 33, 50) | Bluetooth off is a precondition of M1d, D1 and D2, and a checklist line for every sync (owner question 16, whose stricter option refuses to send while `furi_hal_bt_is_active`). The jump check stops a session whose clock is set |
| The argument isn't authenticated: RPC over USB, Bluetooth or the expansion port, the console's `loader open` and any app can start Set My Watch with a fresh argument. Anyone who can do that could also install their own transmitter | Stated, not solved. With owner question 19's default, only an OK pressed on the Flipper itself arms the carrier (fact 81). Expansion is disabled while sending. The jump check and Bluetooth off cover the clock |
| The desktop auto-lock fires during the paused clock step, so StartApp finds the Flipper locked (fact 64: only a key Press restarts its timer, and keys are paused) | The manager asks `DesktopIsLocked` again right after the clock step. Locked means no StartApp and the `locked` message (an M2 test). WR16's checklist and the preconditions of M1d, D1 and D2 add "auto-lock off" |
| Pressing OK or Back disturbs the RTC's 32.768 kHz crystal (fact 83; the size is unknown) | D2 presses OK 20 times in a minute and compares the rate of the tick against the RTC with a quiet minute. A clock that stops moving ends the session with "The Flipper's clock stopped." The next step is to restart the Flipper and sync again, with no promise that the restart fixes it |
| A signed 64-bit division builds on the Mac but can't load on the Flipper (fact 84: API 88.2 doesn't export `__aeabi_ldivmod`, and whether `make fap` links libgcc statically is open) | No signed 64-bit division in the source. The object scan in `make check` allows only `__aeabi_uldivmod` and `__aeabi_mem*`. A G-unit build of one signed division with `make fap` records the libgcc answer once |
| The coil's odd harmonics are strong: the 3rd, about 180 kHz, may be within about 3 dB of the fundamental (fact 74, a guess), and the duty can't change that | No compliance claim (Transmit rule 9), and the docs don't suggest that harmonics are low. Short attended sessions, the night rule, the cap and the stop at GET limit the time on the air |
| The Flipper's log level at Debug adds about 1.4 ms to each RPC request at 230,400 baud, and 33-36 ms at 9,600 (fact 82) | The probe reads `system.log.level` through DeviceInfo, and M1d records it. The troubleshooting table names both settings, Log Level and the baud rate |
| A thread overflows its stack, or the app's image leaves too little heap: overflow checking is off, with only a 32 B guard (fact 69), and the whole FAP, `.bss` included, sits on the heap (fact 68) | The keying thread has no `FURI_LOG`, `printf`, `snprintf` or `FuriString`, no local array over 64 B and no float. The diagnostics page shows both threads' lowest free stack, and D2 requires at least 256 B free after a full session. `make fap` gets a size limit for text, rodata, data and bss |
| Where the station is heard, the Flipper's carrier, 18.7 Hz off, beats with it (fact 73) | The Flipper stays 10-20 dB above the station after the watch's filter: about 0.3 × d_level where the station is heard, with d_level measured only where the control fails. Otherwise the reach is "reach unknown" (owner question 13) |

### Research Insights

**References**
- NIST's WWVB pages bound D1's control. The readability monitor updates every 10 minutes, on a scale of 1-4 (https://tf.nist.gov/tf-cgi/wwvbmonitor_e.cgi). The outage log lists only gaps over 10 minutes, and is written afterwards (https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/wwvb-station-outages). Running at 30 kW puts the station 3.7 dB below its 70 kW (NIST's antenna configuration log). So a control is void on a day the station was off or reduced.
- IERS Bulletin A Vol. XXXIX No. 051 (2026-12-17) puts UT1-UTC at -0.108 s on 18 December 2026, and about -0.305 s on 30 June 2027 (https://datacenter.iers.org/data/latestVersion/bulletinA.txt). So a June 2027 leap second is unlikely, and DUT1 likely becomes -0.2 from about February 2027 (Bulletin D 148). A positive leap second could come around 2028-2030 if the rate holds.
- ES0394 Rev 18 §2.2.15 (PH3) and §2.2.6 (PC13) list transitions on the OK and Back lines as disturbing the LSE, with no workaround. On an LSE failure the RTC stops and LSECSSD is set, and only a backup-domain reset clears it (RM0434 Rev 16 p.201). So the stop text promises no fix by restart.
- RM0434 Rev 16 Table 177 (p.784): with only CH1N enabled and MOE off, the output isn't driven. A compare value of 0 holds OC1REF low (p.733). That is why compare keying holds the pin low with MOE left on.
- The speaker runs on TIM16 at a 128 kHz count, with a prescaler of 500 (firmware `targets/f7/furi_hal/furi_hal_speaker.c`). At full volume the 4,000 Hz tone's 15th harmonic is about 48 dB down, or about 27.5 dB at volume 0.5 or lower. The 2,000 Hz tone's 30th is about 33.5 dB down, and the 1,000 Hz tone's 60th about 40 dB (computed).
- No grant row for the Flipper lists 125 kHz or 60 kHz. fccid.io's frequency summary shows 0.125 MHz from the 2022 filing, and nothing at 60 kHz (https://fccid.io/2A2V6-FZ).

## Open Questions

### For the owner (a default applies if there is no answer)

1. May the repository name your watch's module number? Default: no. It records only what follows from it: the receive button, the longest receive time and how the result shows.
2. Is "Set My Watch", in the Flipper's Tools menu, the right name and place? Default: yes.
3. One cap of 20 minutes for every watch, from the first carrier, with a warning a minute before the end? If your module can take up to 20 minutes (fact 12), the screen tells you to start the receive at once. Default: yes.
   - Deepened: with question 19's default, the latest end adds the wait for OK, about 60 s. The cap still counts from the first carrier.
4. No sync between midnight and 5 a.m.? The page refuses from about 20 minutes before midnight, and the app stops at midnight. Default: yes.
   - Deepened: one rule everywhere. The night window is [00:00, 05:00) local, and a start is refused when its session window, from the start to the latest end, touches it. A start at or after 05:00 is allowed. With question 19's OK wait, the refusal starts about 22 minutes before midnight (1,315 s), or about 21 minutes without it (1,255 s).
5. Should the page show only the time left ("18 min left") instead of clock times? Default: only the time left, plus the seconds to the next minute.
6. May D1 take several daytime sittings under one approval, with at most three full receives each? Default: yes. Sitting 1 covers the level screens and the proof. Later sittings cover the tin if needed, overload, and reach with and without USB.
   - Deepened: sitting 1 now runs, in order: the checks; a halving sweep, far to near, at one upright placement (about 3 m, 1.5 m, 75, 40 and 20 cm) up to the first level; the placement comparison at about that distance; RCVD cleared by hand; the control at the proof's spot; and the proof at once if the control failed. That is 11 of at most 12 receive starts. Every sitting is at least 2 hours from local sunrise and sunset, and ends with the watch set by hand if no proof passed.
7. The proof: a steel tin first, and a broadcast of a wrong time only if the tin fails, with its own OK? Default: yes.
   - Deepened: the tin gets stricter rules: two tin controls, and a closed seam. The wrong-time broadcast stays a last resort. It now has one probe option, a fixed skew of +3 min from `contract.h` that the manager's formatter refuses, and its own OK.
8. The wire loop. FCC rules allow a transmitter to be used only with the antenna it came with (15.203, 15.204), and a loop on the GPIO header isn't one. A home-built transmitter for personal use needs no authorization, but must meet the technical rules as far as it can (15.23). Build the loop if the coil fails? Default: yes, only if D1 shows the coil can't set the watch, and with a separate OK before it is connected.
   - Deepened: the RF model says the loop is likely 21-46 dB weaker than the coil (fact 75). So W8 waits for a coil rerun with both placement families in a far-to-near sweep.
9. If the watch sets only with the Flipper face down, is it fine that its screen and keys are hidden during a sync? Default: screen-up arrangements first. Face down only on a frame that keeps the keys free, with USB in so the page shows the screen and Stop, and with the sound on.
   - Deepened: placements are now two families: the watch upright on its edge beside the Flipper, and the watch flat and offset sideways from the coil. Screen-up still comes first where possible.
10. Ticks on by default, with mute for the session only? Default: yes. If D1 shows that the ticks lower the watch's level, the sound starts off.
    - Deepened: the sound check moves to D2, because D1's first slice has no sounds: two receives at the guide's distance, sound on and muted. No tone puts a harmonic within ±100 Hz of 60 kHz (fact 65).
11. If setting the Flipper's clock doesn't restart its fraction of a second, is a Flipper clock up to half a second off the Mac's acceptable? The watch is still set exactly. Default: yes. A fine shift of the Flipper's clock isn't built in V1.
    - Deepened: M2 builds only the branch M1d finds. If a set keeps the old phase on a build without decision 8's branch, the sync ends with `clock_unconfirmed` and sends nothing.
12. During every transmission, will you stay within reach of the Flipper? If you don't answer the coordinator for 5 minutes, the coordinator stops the app. Default: yes.
    - Deepened: the "5 minutes silent" rule becomes the probe's attached `-watch` with a `-for` limit of at most 20 minutes, backed by a background stop timer, a job that runs `probe -stop` at that limit. An agent session wakes only on a message or a job's end.
13. If the real station is so strong at home that the coil's reach can't be measured, may the coil still be accepted? Default: yes. Record "reach unknown", keep other radio clocks out of the room and at least 5 m away, and try to measure again in another room.
    - Deepened: reach is measured only where the control fails, else it is "reach unknown". Until it is known, other radio clocks stay at least 10 m away, not 5 m.
14. Should the manager take the time zone from your Mac's Date & Time settings, even if its own environment sets `TZ`? Default: yes.
    - Deepened: the default holds. The mechanism is reading `/etc/localtime`'s bytes on each attempt, because Go would silently fall back to UTC. A failed read refuses the sync.
15. Should the manager check the installed app's version before it sets the clock? Default: no. Every change bumps the version tag, the app's refusal says to reinstall it, and the guide says to reinstall after each update.
    - Deepened: the version prefix is frozen in `contract.h`, so the app tells the two cases apart. An older app says to install it again. A newer app says to build the manager again as the setup guide says, then start it again, because a restart alone runs the old binary.
16. During a sync: Bluetooth off on the Flipper, and qFlipper and the phone app closed, since both can set the Flipper's clock? Default: yes, as a checklist line.
    - Deepened: the app can tell when Bluetooth is active (`furi_hal_bt_is_active`, true whenever connected or advertising), so a stricter option exists: refuse to send while Bluetooth is on. That turns the checklist line into a hard rule for every sync. The default stays a checklist line. M1d, D1 and D2 need Bluetooth off regardless.
17. May the SDK cache live in `~/Library/Caches/flipper-manager/`, and may S0.1 copy the SDK there now? Default: yes.
    - Deepened: two folders. The archives go in `~/Library/Application Support/flipper-manager/`, which Time Machine backs up. The deployed SDK, the toolchain and a fresh virtual environment go in `~/Library/Caches/flipper-manager/`, rebuilt by `make sdk`. S0.1 copies the hash-checked zip into the archive folder, and packs the toolchain 39 folder into an archive beside it, with a recorded SHA-256.
18. After S0.1, may the coordinator remove the eight old work trees of earlier sessions? Each is checked for unmerged work first. Default: yes.
    - Deepened: before any old folder is removed, it is moved aside, and `make fap` is shown to still build from the cache.
    - Work: a restart had already removed the eight folders. All eight branches are merged; Git's entries for them were pruned on 2026-12-25.
19. (Deepened: new) Should the carrier start only after you press OK on the Flipper itself, within about 60 s of the start? The screen says "Press OK on the Flipper to start sending". Keys sent over RPC, from the page or the phone app, don't count, because each key event carries its source (fact 81). The latest end adds that wait. Default: yes. If no, the reverse rule is written instead: no script or agent ever sends a launch of Set My Watch.
    - Limit: the console's `input send` leaves the source unset. But the console needs the serial port, which the manager holds while it runs.

#### Research Insights

**References**
- Question 19: `InputEvent.sequence_source` is in a public header (SDK `applications/services/input/input.h:15-16,30-41`). RPC keys are marked SOFTWARE (firmware `applications/services/rpc/rpc_gui.c:223`), and the Flipper's own buttons HARDWARE (`applications/services/input/input.c:39,133`). The console's `input send` leaves the field unset (`input_cli.c:53,94`). Long comes 300 ms after Press, and Short only at release.
- Question 16: `furi_hal_bt_is_active` and `expansion_disable` and `expansion_enable` are exported in API 88.2 (SDK `targets/f7/api_symbols.csv`).

### Settled during planning

The flow analysis looked at the plan from the owner's side, the device's and the repository's, and the three sometimes disagreed. This plan chose:

| Question | Choice |
|---|---|
| The cap | One cap, 20 minutes, from the first carrier (WR13). A cap per module would put the module class into the code |
| How D1 starts the app | The probe, measuring without a set (option B), with RPC StartApp. No hand-made argument and no clock set in D1 (decision 17). (Deepened) `-watch` takes `-approved=` with the UTC date of the owner's OK and refuses any other date. With owner question 19's default, OK on the Flipper arms the carrier |
| A set that keeps the old phase | Pass the measured phase; don't refuse every sync (decision 8). (Deepened) M2 builds only the branch M1d finds |
| Test offsets | Made-up, never US whole hours. Negative offsets that cross 00:00 UTC cover the DST cases, since the bits follow the UTC date (decision 18). (Deepened) One list everywhere: +05:45, -03:30, -09:45, +14:00, -12:00 and 0, and never an offset west of -12:00, because D's bound runs from -43,201,000 to +50,401,000 ms. Page and browser tests use the fixed +14:00 zone, which Node and WebKit accept as a real zone id |
| Set My Watch already open | Always ask, because after a manager restart nobody knows whether it is sending (WR1) |
| Mute | For the session only. Storage comes only with the loop (W8) |
| UTC on the Flipper's screen | (Deepened: replaces the split by build) One build. Only its diagnostics page shows UTC, never together with local time or D (decision 14) |
| The Flipper's orientation | Screen-up arrangements first, and each record says which side faced up (D1). (Deepened) Within two placement families, upright, and flat and offset |
| D1's size | Several sittings, three full receives each, for the watch's charge (fact 14). (Deepened) At most 12 receive starts a sitting, and every start counts toward the charge |
| The carrier in the argument | (Deepened: replaces "only the DEBUG build accepts it") Dropped, with the DEBUG build and the 1,066 rung. The grammar is exactly `wwvb1,<D>,<T>`. D1's variants are build-time choices, refused by `#error` outside the closed set |
| Advice after status 16 | (Deepened: replaces "firmware or memory") `wrong_firmware` when the firmware isn't the pinned 1.5.1, else `start_failed`, with no memory check. Never "rebuild for other firmware" (WR4) |
| The text after a restart or unplug | (Deepened: replaces "Set My Watch isn't running any more", which is false while the coil still sends) Page-owned. While the Flipper is unplugged, the panel says it may still be sending, and to press Back on the Flipper |
| A drawing on the page | An SVG file shown with `img`, because the gate accepts binary pictures only under `docs/images/`. (Deepened: corrects the reason) Its `src` comes from an imported SVG, which Vite emits as a hashed file, since `assetsInlineLimit` is 0. Inline SVG isn't blocked as such: inline markup would lose its `style=` attributes, and `innerHTML` is blocked by Trusted Types |
| The guide on the Flipper | Pages of canvas text on the ViewPort, with no text box or widget (W7) |
| Judging success | (Deepened: replaces "never the check screen") The result at the end of the receive first. The check screen counts only when its last-success time falls inside this attempt and its date is today's (WR16, fact 17) |
| A DST hint on the page | The docs only. Working it out would use the zone outside the sync (WR3) |
| A test with the phone app connected | Out of scope. The checklist line and the jump stop cover it |
| Measuring the RTC after every sync | No. It is a developer-only, read-only run of the probe |
| The time limit of the clock step | (Deepened: replaces "about 12 s at most") Four attempts, which take about 13-18 s. The night margin uses 18 s (WR2) |
| The first start after an install | `make install` starts the app with no argument, which checks WR6 for free. (Deepened) The diagnostics page then shows TIM1 off |
| Stopping in D1 | (Deepened: replaces the page's Back or `loader close` alone) The stop ladder: Back on the Flipper; an interrupt to an attached `-watch`, which stops the app as it exits and frees the port; the page's Stop; `probe -stop`; with the manager stopped, `loader close`, after which `loader info` must say no app runs within 1 s; `power reboot`; the cap last. Stopping never needs an OK |
| (Deepened) The only console argument | `wwvb1,0,0`. T = 0 is never fresh and D = 0 says nothing, so it shows the refusal on the device. No other argument is ever typed (decision 17) |
| (Deepened) A leap second or the end of 2099 inside a session | Refused at the start, never stopped during the session (WR11) |
| (Deepened) The zone source | The bytes of `/etc/localtime` on each attempt; never `TZ`, `time.Local` or a zone name |
| (Deepened) `make fap` in the gate | Only if S0.2 shows it under about 30 s. Otherwise a "make fap: passed" line in the commit message |
| (Deepened) The harness kit | One shared `flipper-apps/kit/`, with no copies (Alternatives Considered). The owner may still choose copies, or no G4 |

### Technical, to settle during the work

- Does a clock set restart the RTC's fraction of a second? (M1d; fact 27) (Deepened) M1d records the old phase, then sets the clock aimed about 500 ms from it, then makes an aligned set. An offset under 3.9 ms means only one prescaler reloaded.
- What are the shortest RPC round trip and its spread, with the screen stream on and off? Do the writer's 10 ms sleeps occur? (M1d) (Deepened) Also the log level, and a measurement right after another app closes. Only a plain request and reply, such as Ping, was never measured (fact 38).
- How far does the RTC drift from the Mac over 20 minutes? (M1d) (Deepened) And over 3 hours or more in one boot, with `uptime` read before and after.
- Which carrier does the watch accept, and at what distance does it overload? (D1) (Deepened) Only N = 1,067 is tried as a plain carrier. D1 finds d_level and d_max where the control fails, and suspects overload only after geometry, the station and the sounds.
- Does the coil's pin float while MOE is off, and does the coil ring at the gaps? (D1; W9's held-low keying if it does) (Deepened: answered.) It floats (proven, RM0434 Rev 16 Table 177). Ringing isn't the risk: a burst near 125 kHz that dies away within about 0.6 ms, which a 10 Hz filter can't see. Compare keying, 533 on and 0 off with MOE left set, is the default, and MOE gating is only a D1 comparison.
- Are `furi_hal_bus_is_enabled`, `furi_thread_set_signal_callback` and the cycle counter's access usable from an app in API 88.2? (W6 reads `api_symbols.csv` before any glue) (Deepened: answered.) All are exported, as are `furi_delay_until_tick`, `tim_read_pause` and `tim_read_continue`, `pins_reset`, `furi_hal_rfid_pin_pull_release`, `furi_thread_get_stack_space`, `furi_hal_bt_is_active`, `expansion_disable` and `expansion_enable`, and the insomnia calls. `InputEvent` has `sequence_source`. The cycle counter isn't used (fact 56).
- Does the start request give N = 1,067 on the device? The read-back answers it. (W6, D1) (Deepened) By the firmware's float truncation, `59981.0f` gives ARR 1,066 and compare value 533, and `59981.3f` gives ARR 1,065. The fake computes the same, and the read-back confirms it on the device.
- How late do edges come at High priority, with the screen stream on and off, and with the screen redrawn every second? (D1) (Deepened) With Bluetooth off. D2 adds a full session with the sounds on.
- Can the coil's pin be held low while PA7 drives the loop, without upsetting the RFID driver? (W8) (Deepened: answered in principle.) After `read_start`, PB13 can be set as a push-pull output written low, while TIM1 keeps running for PA7, whose alternate function 1 is TIM1_CH1N. D1c checks it.
- Does `loader close` reach the signal callback of an app started over RPC? (W6 reads the loader, D2 checks) (Deepened: answered.) Yes, for any running FAP however it started (fact 51). An RPC AppExitRequest reaches only an app with RPC callbacks. D2 still checks.
- (Deepened: replaces "Does a stale argument typed in the console show the refusal?", against decision 17) The only console argument is `wwvb1,0,0`, typed in D1's install check, and again in D2, to see the refusal on the device.
- Does status 16 come back for low memory, and does the manager's memory check tell it apart? (M2) (Deepened: closed.) There is no memory check. Status 16 gives `wrong_firmware` or `start_failed`.
- Does the firmware leave DMA1 channel 3 and DMA2 channel 4 free? (W9, only if needed) (Deepened: closed.) The exact 60 kHz average uses TIM1's repetition counter and an update ISR, with no DMA.
- Does Playwright's zone or the bubble's start instant change devfake's behaviour? (M4) (Deepened: answered.) Neither does, because devfake runs the real manager on the real clock. `manager.Run`'s wall-clock and zone options, with `page.clock` at devfake's instant, replace both.
- (Deepened: new) Does `make fap` link libgcc statically? The reader's `.fap` defines `__aeabi_uldivmod` and `__udivmoddi4` itself, while a signed division may fail as an unresolved import (fact 84). A G-unit build of one signed 64-bit division answers it once. The source rule holds either way.
- (Deepened: new) Which PA2 state suits a 60 kHz beacon better? `pin_pull_release`, which leaves PA2 high as the firmware's writers do, is the default. The other state is a D1 rung with no new hardware.
- (Deepened: new) Does a compare value of 0 hold the coil pin low at the pin itself (likely, RM0434 Rev 16 p.733)? D1's first receive shows whether compare keying works. MOE gating, with the battery current shown on the diagnostics page, is the comparison.
- (Deepened: new) How large is the crystal disturbance from OK and Back (fact 83)? D2 measures it.
- (Deepened: new) Does macOS slew its wall clock? M1d records the wall-minus-monotonic difference for each attempt. The step check uses a 5 ms bound, or a rate if it slews.
- (Deepened: new) Do the per-glyph advance tables match `canvas_string_width` on the device? The diagnostics check draws every text once and reports any line too wide.
- (Deepened: new) How strong is the speaker's 60 kHz field (a guess)? D2's two receives, sound on and muted, answer it.
- (Deepened: new) Does `make fap` take under about 30 s (S0.2), so that the gate can run it?
- (Deepened: new) Which log level and baud rate does this Flipper use? The probe reads `system.log.level` through DeviceInfo (fact 82).

#### Research Insights

**Implementation details**
- SysTick keeps counting while the app sleeps between ticks, because every FAP starts with insomnia and the idle hook then only calls WFI (firmware `targets/f7/furi_hal/furi_hal_os.c:169-172`; `applications/services/loader/loader.c:400-406`). The cycle counter stops there unless the Debug setting sets DBG_SLEEP (RM0434 Rev 16 pp.1393, 1417). This is why the anchor stamps reads with SysTick's counter.
- On this Mac, Go's monotonic clock and its timers stop while the Mac sleeps, so the wall-against-monotonic check also sees sleep. The check uses `checkAwake`'s pattern, wall-clock deltas against `time.Now` deltas, which can't tell a step from a sleep, so either one voids the attempt (https://pkg.go.dev/time).

## Alternatives Considered

- **A 20 kHz square wave, whose third harmonic is exactly 60 kHz.** Dropped. It puts a strong 100 kHz line into the restricted 90-110 kHz band, and 140 kHz near the coil's tuning (fact 47).
- **Level control through the duty.** Dropped for the same reason: any duty other than 50% raises the 120 kHz harmonic near 125 kHz (fact 47).
- **A drop of 17 dB instead of fully off.** A square wave's fundamental is proportional to sin(π × duty), so a 17 dB drop needs a duty under 5%. That breaks the 50% rule. Fully off it is, and D1 checks it.
- **A phone app or computer audio whose harmonic reaches 60 kHz, or a dedicated WWVB transmitter board.** Not the Flipper app the owner asked for. They are not read, either (decision 3).
- **Waiting for the real station at night.** The watch already does that, between midnight and 5 a.m. S0.5 tells whether it works at home. This plan is for setting the watch on demand.
- **Bluetooth from the phone.** Out of scope in V1 (see origin: Scope Boundaries).
- **A zone stored on the Flipper.** Option C.
- **Hardware-timed edges from the start.** Option D. (Deepened) Option D no longer includes the RTC alarm: its grid is 3.906 ms, and alarm A belongs to the firmware.
- **A new page message for the watch.** The `launch` message already carries a path (decision 10).
- (Deepened: replaces W9's DMA table) **An exact 60 kHz average from a circular DMA table.** Replaced by TIM1's repetition counter: ARR preload on, RCR = 99 for an update every 100 carrier periods (1.67 ms), and a small update ISR that writes the next ARR from 1,066, 1,066 and 1,065. No DMA channel, DMAMUX request or DMA bus call is needed. The sidebands sit at ±200 Hz, about 22 dB down before the watch's filter (model), not at ±20 kHz.
- (Deepened: replaces MOE keying as the default, and OSSI as a rung) **Keying by MOE, or MOE with its off state driven.** Compare keying is the default: 533 on and 0 off, with MOE left set, so the timer itself holds the pin low and nothing writes BDTR. With MOE off the pin floats (fact 22), leaving the driver's input floating for up to 0.8 s each second. MOE gating stays a D1 comparison, with the battery current shown.
- (Deepened: replaces decision 2's copies) **Kit copies per app, checked equal by a Go test.** Replaced by one shared `flipper-apps/kit/`, referenced through `$(abspath ...)`. There is nothing to keep equal, and the gate requires the kit's pass lines instead of reading Makefiles. Dropping G4, as the simplicity review suggested, was also weighed. The owner may still choose either.
- (Deepened) **N = 1,066 as a rung.** Dropped. 60,037.5 Hz is 37.5 Hz off, twice 1,067's 18.7 Hz, and worse on every count. No tested sender would send it.
- (Deepened) **A DEBUG build beside the release build.** Replaced by one build with a diagnostics page, used in D1-D3. D1's variants, such as the PA2 state, MOE keying and the exact 60 kHz average, are build-time choices refused by `#error` outside the closed set.
- (Deepened) **The cycle counter as a vernier for the anchor.** Dropped. It stops while the core sleeps between ticks unless the Debug setting is on, and wraps every 67.1 s (fact 56). Six RTC reads, each stamped with the tick and SysTick's counter, give the anchor.
- (Deepened) **Stopping a session at a leap minute, or when the year leaves 2026-2099.** Replaced by refusing such a start, so no session reaches one.
- (Deepened) **The 52,596,000-frame `make property` run before calendar commits.** Replaced by the 36,525-day comparison inside `make check`, plus the round trips, for the reason fact 2 gives: date fields depend only on the date.
- (Deepened) **The zone through `time.Local`, `LoadLocation` of a name, or `readlink`.** Dropped. Go falls back to UTC silently, `TZ` overrides it, `time.Local` loads once, and `LoadLocation`'s error names the zone (fact 61).
- (Deepened) **Comparing the moved reader's `.fap` hash.** Dropped, because `.gnu_debuglink` ties the hash to the build folder (fact 60). 100% renames prove the move.
- (Deepened) **A refusal to send while Bluetooth is on, as the default.** Kept as the stricter option of owner question 16. `furi_hal_bt_is_active` is true whenever Bluetooth is connected or advertising, so it would turn a checklist line into a hard rule for every sync.
- (Deepened) **Stopping on Back's Short or Long.** Dropped. Long comes 300 ms after Press and Short only at release, so a held key would miss the 0.2 s stop (fact 81). Back acts on its Press.

### Research Insights

**Implementation details**
- `furi_hal_interrupt_set_isr` is exported (SDK `targets/f7/api_symbols.csv:1489`). The update vector `FuriHalInterruptIdTim1UpTim16` is shared with TIM16 (SDK `targets/f7/furi_hal/furi_hal_interrupt.h:16`), which drives the speaker. So the ISR checks TIM1's own update flag, and the speaker's TIM16 uses no interrupt there.
- TIM1 leaves reset at every start, so RCR is 0 and ARR preload is off after each `read_start` (firmware `targets/f7/furi_hal/furi_hal_bus.c:200-201`; `furi_hal_rfid.c:187-190`). The repetition counter is set again after every start. The firmware's RFID field detection routes TIM1's update to DMA2 channels 1 and 2, one more reason to keep DMA out.

**Edge cases**
- Full on/off keying likely suits AM receivers. An average-following AGC sees a minute of on and off only about 0.7 dB lower than WWVB's 17 dB code, and clipping in an overloaded front end can't fill a true gap (model, against fact 1's 17 dB drop).

## Future Considerations

- **Bluetooth.** A sync from the phone, or a nightly mode, once D1 tells how far the signal reaches and whether the watch hears WWVB at home (see origin: Scope Boundaries).
- **Other stations.** MSF at 60 kHz, DCF77 at 77.5 kHz and JJY at 40 or 60 kHz would each need their own frame module, carrier and rules check. The core keeps WWVB's code in its own module for that reason.
- **Installing from the page,** as the SD reader's plan foresees (SR14).

### Research Insights

**Implementation details**
- JJY's 40 kHz is exactly 64 MHz/1,600, so it needs no average. JJY's and MSF's 60 kHz need the same repetition-counter average as WWVB. DCF77's 77.5 kHz is nearest at N = 826, which gives 77,481.84 Hz, about 18.2 Hz off (computed from fact 20's 64 MHz/N).
- A Bluetooth sync would run its RPC session under the same busy mutex as USB and Bluetooth's event thread at the keying thread's priority 17 (facts 32, 50). So it would need its own round-trip and lateness measurements before WR2 and WR12 could hold.
- A fine shift for owner question 11 could be made only by the app, since no RPC writes RTC_SHIFTR. It moves the clock in 1/256 s steps without init mode, a write is ignored while a shift is pending, and a sub-second value above 255 afterwards reads one second ahead (RM0434 Rev 16 pp.977, 997-998; AN4759 Rev 12 pp.22-23).
- Installing from the page would reuse the install check of the device units: `storage md5` against the build's MD5, with no app open and the card not lent.

## Sources

- **Origin:** [docs/brainstorms/2026-12-18-wwvb-watch-sync-requirements.md](../brainstorms/2026-12-18-wwvb-watch-sync-requirements.md). Key decisions carried forward:
  - Mac only;
  - "exact" means flipping with the Mac within about 0.1 s;
  - the Flipper's clock is set on the second, in local time;
  - refuse rather than guess;
  - device first;
  - the wire loop as a fallback;
  - one folder per app.

  Ideation: [docs/ideation/2026-12-18-wwvb-watch-sync-ideation.md](../ideation/2026-12-18-wwvb-watch-sync-ideation.md). The conventions follow [plan 003](2026-12-17-003-feat-sd-card-in-finder-plan.md).
- **The time code. The core is written from these only (decision 3):**
  - NIST SP 432, "NIST Time and Frequency Services" (2009 edition)
  - NIST SP 250-67, "NIST Time and Frequency Radio Stations: WWV, WWVH, and WWVB" (2009): https://nvlpubs.nist.gov/nistpubs/Legacy/SP/nistspecialpublication250-67.pdf
  - NIST, "Enhanced WWVB Broadcast Format", revision 1.01 (2013): https://www.nist.gov/document/nist-enhanced-wwvb-broadcast-format-101-2013-11-06pdf
  - NIST SP 960-14, "Recommended Practices for Manufacturers and Users of Radio Controlled Clocks" (2009): https://nvlpubs.nist.gov/nistpubs/Legacy/SP/nistspecialpublication960-14.pdf
  - 15 U.S.C. 260a (daylight saving time): https://www.govinfo.gov/content/pkg/USCODE-2024-title15/html/USCODE-2024-title15-chap6-subchapIX-sec260a.htm
  - IERS Bulletin C 72 (2026-07-06) and Bulletin D 147 (2026-10-12): https://datacenter.iers.org/data/latestVersion/16_BULLETIN_C16.txt and https://datacenter.iers.org/data/latestVersion/bulletinD.txt. (Deepened) Bulletin C 73, due early January 2027, and D 148, likely around February 2027, are read again before release.
  - NIST's WWVB readability monitor, outage log and antenna log, for D1's days (listed below; they replace the status page)
- (Deepened: new) **The station's state and the law, for facts 5 and 78 and D1's checks:**
  - IERS Bulletin A Vol. XXXIX No. 051 (2026-12-17): https://datacenter.iers.org/data/latestVersion/bulletinA.txt
  - NIST, WWVB station outages: https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/wwvb-station-outages
  - NIST, WWVB antenna configuration log: https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/wwvb-antenna-configuration-and
  - NIST, WWVB readability monitor: https://tf.nist.gov/tf-cgi/wwvbmonitor_e.cgi
  - NIST, help with WWVB radio controlled clocks: https://www.nist.gov/pml/time-and-frequency-division/time-distribution/radio-station-wwvb/help-wwvb-radio-controlled
  - NIST, daylight saving time: https://www.nist.gov/pml/time-and-frequency-division/popular-links/daylight-saving-time-dst
  - H.R. 139 of the 119th Congress, as referred in the Senate: https://www.govinfo.gov/content/pkg/BILLS-119hr139rfs/html/BILLS-119hr139rfs.htm; and the 2022 Senate bill S. 623 as passed by the Senate, which set an effective date: https://www.govinfo.gov/content/pkg/BILLS-117s623es/html/BILLS-117s623es.htm
  - the Senate's page on a new Congress, on bills that lapse: https://www.senate.gov/general/common/generic/NewCongress_faq.htm
  - a senator's floor-speech page on the objection to unanimous consent, dated 16 December 2026, and a news report that dates the objection to 15 December 2026
- **Receivers and crystals, for behaviour only:** the CME6005, MAS6180D and T4225B receiver datasheets, the Everset ES100 datasheet, and the Epson FC-135 crystal datasheet. (Deepened) Also the MAS6181C datasheet (https://www.mas-oy.com/wp-content/uploads/2025/07/DA6181C_003.pdf) and the CME8000 datasheet (https://static.datasheets.com/doc/6621986-c-max-cme8000-tlsh-ds.pdf). The MAS6180D's is at https://www.mas-oy.com/wp-content/uploads/2025/07/DA6180D_003.pdf.
- **The Flipper and its chip, for how the API behaves:**
  - the SDK of firmware 1.5.1, target f7 (API 88.2): its headers, `sdk.opts` and `targets/f7/api_symbols.csv`; Flipper's `update.flipperzero.one/firmware/directory.json`, which lists the zip with its SHA-256; ufbt 0.2.6's `bootstrap.py` and `ufbt/__init__.py`; and PyPI's JSON pages for ufbt 0.2.6, oslex 2.0.0 and mslex 1.3.0 (https://pypi.org/pypi/ufbt/0.2.6/json, and the same for the other two)
  - the firmware's source at tag `1.5.1`, read only to learn behaviour, at the paths in the facts table. (Deepened) Also, for the deepening:
    - `furi/core/thread.c`, `kernel.c`, `base.h`, `memmgr.c` and `log.c`, and `targets/f7/inc/FreeRTOSConfig.h`;
    - `targets/f7/furi_hal/furi_hal_rfid.c`, `furi_hal_bus.c`, `furi_hal_dma.c`, `furi_hal_speaker.c` and `furi_hal_os.c`, and the SDK's `furi_hal_interrupt.h`;
    - `applications/services/loader/loader.c` and `loader_cli.c`, `gui/gui.c`, `notification/notification_app.c`, `desktop/desktop.c`, `rpc/rpc_desktop.c`, `rpc/rpc_gui.c` and `rpc/rpc_system.c`, `input/input.h`, `input.c` and `input_cli.c`, and `storage/storage_cli.c`, `power/power_cli.c` and `expansion/expansion_settings.c`;
    - `lib/flipper_application/application_manifest.c` and `elf/elf_file.c`, `lib/datetime/datetime.c`, and FreeRTOS's `portable/GCC/ARM_CM4F/port.c`;
    - the SDK's `scripts/toolchain/fbtenv.sh`, `scripts/runfap.py` and `scripts/flipper/storage.py`.
  - ST RM0434 Rev 16, the STM32WB55 reference manual (RTC and TIM1): https://www.st.com/resource/en/reference_manual/rm0434-multiprotocol-wireless-32bit-mcu-armbased-cortexm4-with-fpu-bluetooth-lowenergy-and-802154-radio-solution-stmicroelectronics.pdf. (Deepened) Also pp.146, 201, 387, 706, 733, 740, 784 (Table 177), 792, 972, 974, 976-977, 987, 991, 997-998, 1006, 1393 and 1417.
  - ST AN4759 Rev 12, on the RTC: https://www.st.com/resource/en/application_note/an4759-using-the-hardware-realtime-clock-rtc-and-the-tamper-management-unit-tamp-with-stm32-microcontrollers-stmicroelectronics.pdf
  - ST's LL headers in the SDK
  - a report on ST's community forum about the sub-second register after a set on an STM32L4R5, as evidence only
  - (Deepened: new) ST ES0394 Rev 18, the STM32WB55 errata sheet, §2.2.6 (PC13), §2.2.15 (PH3), §2.10.2 (timer outputs) and §2.12.1 (RTC interrupts): https://www.st.com/resource/en/errata_sheet/es0394-stm32wb55xx-stm32wb35xx-device-errata-stmicroelectronics.pdf
  - (Deepened: new) ST DS11929 Rev 18, the STM32WB55 datasheet, Table 54 (±50 ppm, behind "exact to ±3 Hz"), Table 57 (the 32.768 kHz crystal's ±500 ppm) and the pin ratings (20 mA absolute maximum): https://www.st.com/resource/en/datasheet/stm32wb55rg.pdf
- **Rules:** 47 CFR 2.1 and 2.106 (footnote 5.56); 47 CFR Part 15: 15.5, 15.15, 15.23, 15.31, 15.203, 15.204, 15.205 and 15.209; 47 U.S.C. 333; and fccid.io's grant list for the Flipper. (Deepened) The eCFR sections are at https://www.ecfr.gov/current/title-47/section-15.209, and the same address ends in section-15.5, section-2.1 or section-2.106 for the others. Part 15 as a whole is at https://www.ecfr.gov/current/title-47/chapter-I/subchapter-A/part-15. fccid.io's grant list is at https://fccid.io/2A2V6-FZ, and its 59-61 kHz search at https://fccid.io/frequency-explorer?lower=0.059&upper=0.061.
- **The watch:** Casio's operation guides for modules 3061, 3159, 3179, 3193, 3195, 3260, 3405, 3410, 3495, 3537, 3547, 3553, 5121, 5444, 5463 and 5678, from Casio's support site. (Deepened) Also modules 2406 and 5423. Their addresses:
  - HTML guides: 3495 at https://support.casio.com/global/en/wat/manual/3495_en/index.html (pages UQIDSYzxmxtxlo, UQIDSYvxzldrfv, UQIDSYztjnbvjr, UQIDSYnfxmpkoz, UQIDSYgihqqoas and UQIDSYijlwyzpm); 3537 at https://support.casio.com/global/en/wat/manual/3537_en/AHNISYawyodxtx.html; 3547 under https://support.casio.com/global/en/wat/manual/3547_en/; 3553 at https://support.casio.com/global/en/wat/manual/3553_en/AHNISYmptdylsm.html (also pages AHNISYdjhozemp and AHNISYghvxcsyd); 5678 at https://support.casio.com/global/en/wat/manual/5678_en/KPNDSYiuczfgho.html.
  - PDFs on casio.com for 5121, 5423 and 2406: `https://www.casio.com/content/dam/casio/global/support/manuals/watches/pdf/NN/MODULE/qwMODULE_EN.pdf`, where NN is the module's first two digits.
  - Archived copies at the Internet Archive: `https://web.archive.org/web/STAMP/https://support.casio.com/storage/en/manual/pdf/EN/009/qwMODULE.pdf`, with the stamps 20240217124233 (3061), 20230511024735 (3159), 20240713175439 (3260), 20241003101436 (3410), 20201119021307 (5444) and 20240615210338 (5463). For 3179 (20151010191846), 3193 (20151123153914), 3195 (20150412235904) and 3405 (20180516221222), the archived address is `http://support.casio.com:80/storage/en/manual/pdf/EN/009/qwMODULE.pdf`.
  - Casio's G-Shock page on radio reception: https://gshock.casio.com/us/technology/radio/
- (Deepened: new) **Tools, for how the tests behave:**
  - Vitest 5.1.2: https://vitest.dev/guide/common-errors, and its released `dist/chunks/index.6pLw0FLK.js`
  - Playwright 1.65.0: https://playwright.dev/docs/api/class-testoptions and https://playwright.dev/docs/api/class-clock, and https://playwright.dev/docs/clock
  - Go 1.26.12: its released sources `src/time/zoneinfo_unix.go`, `zoneinfo.go` and `zoneinfo_read.go`, `src/runtime/time.go` and `src/runtime/sys_darwin_arm64.s`; `go help environment`; the Go 1.26 release notes; and https://pkg.go.dev/time, https://pkg.go.dev/testing/synctest, https://pkg.go.dev/os/exec, https://pkg.go.dev/os/signal, https://pkg.go.dev/context and https://pkg.go.dev/testing
  - WAI-ARIA 1.2, the timer role: https://www.w3.org/TR/wai-aria-1.2/#timer; and Chrome's note on timers in hidden tabs: https://developer.chrome.com/blog/timer-throttling-in-chrome-88
  - FIPS 180-2, for the SHA-256 test vector; and the C11 standard (6.5.5 and 7.22.1), for C's division and number parsing
- **This repository:** the code paths cited in facts 38-44 and under The Manager. (Deepened) Also:
  - `flipper-app/Makefile`, `flipper-app/flipper/worker.c`, and `flipper-app/tests/run.c`, `mutant.sh`, `coverage.awk`, `check.h` and `fake_sdk/fake_sdk.c`;
  - `internal/gate/code.go`, `gate.go`, `patterns.go`, `scan.go` and `app_test.go`;
  - `internal/device/messages.go`, `keys.go`, `state.go`, `bench_test.go` and `export_test.go`, `internal/web/server.go`, `internal/console/console.go`, `internal/manager/manager.go` and `internal/flipperpb/flipper.pb.go`;
  - `web/index.html`, `web/tsconfig.json`, `web/vite.config.ts`, `web/browser/manager.ts` and `web/browser/playwright.config.ts`, and `web/src/status.ts`, `dialog.ts`, `main.ts` and `page.ts`;
  - plan 003's device results, lines 628-630, and its random driver's results, line 898.

## Changes

### 2026-12-18: first version

- Written from the brainstorm of the same day.
- Research: eight reports on WWVB, the FCC rules, the SDK and firmware 1.5.1, the RTC and receivers, Casio's guides, the manager and page, the app and gate, and the repository's docs. Three independent checks of those reports confirmed most claims and corrected 40.
- A flow analysis from the owner's, the device's and the repository's side, then a completeness check, found about 150 gaps. They are folded into the requirements, the units and the questions above.
- What research changed is listed under Problem Frame. The analyses' disagreements and their resolutions are under Settled during planning.

### 2026-12-18: deepened

- Reviewed through 24 lenses. 14 verifiers checked 251 of the 305 findings against the firmware, the datasheets and the repository: 181 confirmed, 60 corrected, 10 duplicates, none refuted. The other 54, suggestions and questions, were weighed by hand.
- Corrected or extended in place, with a "(Deepened: ...)" note where a point is replaced: facts 5, 7, 14, 17, 19, 20, 22, 27, 29, 30, 33, 38, 39 and 42-48; the keying (compare value, not MOE); the carriers (59,981 Hz, plus W9's exact average); the jump window (±10 ms); the anchor (six stamped reads); the clock step's limits (about 12 ms, 13-18 s); the night rule ([00:00, 05:00) and the session window); D1's distances, placements, order and judging; the kit (shared, not copied); G1 and G2 as one commit; the SDK's two folders.
- Added: facts 49-84, owner question 19, transmit rule 10, decision 16's table with a rollback for each kind of step, Research Insights under each section from Problem Frame to Future Considerations, and new risks, alternatives and sources.
- Dropped, each with a note where it stood: the DEBUG build and the carrier field; the 60,037.5 Hz rung; the RTC alarm; OSSI keying; the DMA table; the .fap SHA-256 comparison; `make property`'s 52,596,000-frame run; the kit-copy test; the general Markdown link checker; `no_memory`, `watch_ended` and the start event.
- Four consistency rounds over the merged sections, the second through five topic lenses, the third by region and the fourth along end-to-end threads and fact citations, found 36, then 95, then 49, then 55 disagreements, all fixed. Among them: D1's stop ladder now has an interrupt to the attached `-watch`, which holds the port, and the probe gains a `-stream` switch for D1's timing step.

### 2026-12-25: work started

Notes from the work are marked "(Work: ...)" where they change the text.

- The branch is `feat/set-my-watch`, from `main`.
- S0.1: a restart on 2026-12-20 emptied the folder with the only local copies of the SDK and the toolchain, before S0.1 ran. Both archives were downloaded again from Flipper's server, checked and saved outside temporary folders. The toolchain's pin is now of Flipper's own archive, so `make sdk` can fetch it on any Mac.
- S0.2: `make fap` takes 11 s at most, so it joins the gate in G3.
