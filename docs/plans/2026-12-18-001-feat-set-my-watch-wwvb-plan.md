---
title: "feat: Set My Watch: the Flipper sends WWVB so a radio-only G-Shock sets itself from the Mac's time"
type: feat
status: active
date: 2026-12-18
origin: docs/brainstorms/2026-12-18-wwvb-watch-sync-requirements.md
---

# feat: Set My Watch

## Overview

The owner has a radio-only Casio G-Shock that sets itself from WWVB, the US time signal from Colorado. The owner wants to set it on demand: the Mac supplies the exact time over USB, and the Flipper Zero sends it as a WWVB signal, so the watch sets itself the normal way (see origin: `docs/brainstorms/2026-12-18-wwvb-watch-sync-requirements.md`, Problem Frame). V1 proves the Flipper can do this and makes it a one-click routine from the manager page.

The work has two parts, in this repository:

- **A second Flipper app, "Set My Watch", written from scratch in `flipper-apps/set_my_watch/`.** It turns the Flipper's 125 kHz coil into a weak 60 kHz WWVB beacon. It sends the time code minute after minute, from the moment it starts, with each second's edge locked to the Flipper's clock. It sends only with a fresh hand-over from the Mac: opened from the Flipper's menu, it shows how to start a sync and sends nothing.
- **A "Set my watch" action in the manager.** It sets the Flipper's clock to the Mac's local time on the second and measures how close it landed. Then it starts the app with the difference between that clock and UTC. Meanwhile the page shows what was done, the seconds to the next minute, the time left and the live screen.

The order is device first, as the owner decided (see origin: Key Decisions). Three small prerequisites come before anything else. The gate learns one folder per app, the SD Card Reader moves into `flipper-apps/sd_card_reader/`, and the SDK pin gets a checksum. Without them the new app's folder would skip every commit check. Then comes the smallest slice that can set the watch: the time code, a keyed coil and a tested way to start it with a correct hand-over. It is tried on the watch in the first device session, D1. Only after that are the rest of the app, the page and the final checklists built.

Research changed several things the brainstorm assumed. The details are under What Research Changed. The largest:

- The Flipper's timer can't make exactly 60 kHz. The nearest settings are 18.7 Hz below and 37.5 Hz above, and watch receivers filter to within about ±5-10 Hz.
- The coil has one level, because FCC rules keep the duty at 50%.
- Nobody documents that setting the Flipper's clock restarts its fraction of a second.
- Good receivers can hear the real WWVB by day, so R19's proof uses a closed steel tin first.
- Midnight to 5 a.m. is every radio clock's listening window, so no sync runs then.

What to expect:

- Unknowns:
  - Whether the coil can set the watch at all: D1 answers this first.
  - At what distance the watch overloads.
  - Which of the two near-60 kHz carriers the watch accepts.
- If the coil works, a sync takes one click, a held button on the watch and typically 2-10 minutes until the watch shows GET.
- The Flipper keeps its edges within about 40 ms of the Mac's clock. The watch adds its own receiver delay of tens of ms, as it does with the real station.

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
  - How far the coil's 60 kHz field reaches, and whether it overloads a watch held against it, is unknown (facts 7, 9).
- **The Flipper's clock.**
  - It holds local time with no zone.
  - Over RPC it can be set and read only in whole seconds (fact 35).
  - Whether a set restarts its fraction of a second is unproven (fact 27).
  - It drifts against the processor's tick (fact 30).
  - Other programs can set it at any moment (fact 33).
- **The rules.**
  - Part 15 allows a weak unlicensed transmitter only if it causes no harmful interference, and a time signal that sets someone else's clock wrong is interference (fact 46).
  - The coil has a single level once the duty is fixed (fact 47).
- **The manager.**
  - It has no clock calls yet, and nothing in it measures RPC timing (fact 38).
  - Three of its paths would start the app without its hand-over, or give no message (fact 39).
- **The repository.**
  - The gate checks only one app folder, and skips silently when that folder is missing (fact 43).
  - The only copy of the pinned SDK sits in a temporary folder (fact 45).

### Facts that shape the plan

Sources and how they are cited:

- **Firmware:** flipperzero-firmware tag `1.5.1`, cited by path from the firmware's root. It is read only to learn how an API behaves (decision 3). SDK paths are relative to the 1.5.1 f7 SDK (API 88.2). Its `targets/f7/api_symbols.csv` is identical to the firmware's.
- **Web sources:** read on 2026-12-17 and 2026-12-18.
- **What is not cited:** other Flipper apps and other WWVB emulators. None was read for this plan.
- **Behaviour that only the device or the watch can show:** "likely" until D1 or M1 measures it.

| # | Fact | Evidence | Certainty |
|---|---|---|---|
| 1 | WWVB's time code works like this. Each second the carrier power drops by 17 dB at the start of the second. Full power returns after 0.2 s for a 0, 0.5 s for a 1 and 0.8 s for a marker. Markers come at seconds 0, 9, 19, 29, 39, 49 and 59. The drop's falling edge is the on-time point | NIST, "Enhanced WWVB Broadcast Format", revision 1.01 (2013); NIST SP 250-67 (2009). SP 432 still gives the pre-2006 10 dB | proven |
| 2 | The frame's fields: minutes at seconds 1-3 and 5-8; hours at 12-13 and 15-18; day of year at 22-23, 25-28 and 30-33; DUT1 sign at 36-38 (101 is +, 010 is -); DUT1 size at 40-43; year at 45-48 and 50-53; leap year at 55; leap-second warning at 56; DST at 57-58. Seconds 4, 10, 11, 14, 20, 21, 24, 34, 35, 44 and 54 are always 0. A frame gives the UTC minute that began at its own second-0 marker | the same | proven |
| 3 | The DST bits read 00 for standard time, 10 on the day DST begins, 11 while it is in effect and 01 on the day it ends. Bit 57 changes at 00:00 UTC on the change day, and bit 58 changes 24 hours later. From the UTC date: bit 57 is 1 from the second Sunday of March up to, but not including, the first Sunday of November. Bit 58 uses both dates plus one day. The change dates in 2026 are 8 March and 1 November; in 2027, 14 March and 7 November; in 2028, 12 March and 5 November; in 2099, 8 March and 1 November. In every US zone that keeps DST, the 24 hours around each change contain the local 2 a.m. switch. NIST recommends that receivers use the bits, and warns that some manufacturers misread them | NIST SP 432 (2009); Enhanced format p. 8; 15 U.S.C. 260a; NIST SP 960-14 (2009) p. 27; dates computed with the tz database | proven |
| 4 | NIST publishes two worked frames. The SP 432 figure is 2001, day 258, 18:42 UTC, with DUT1 -0.7 and flags 00. Its DST bits don't follow the 2001 rule, so tests pass its flags explicitly. Enhanced Table 10 is 4 July 2012, 17:30 UTC, with DUT1 +0.4, the leap-year bit 1 and DST 11 | NIST SP 432 figure; Enhanced format Table 10 | proven |
| 5 | No leap second comes at the end of December 2026. DUT1 has been -0.1 s since 29 October 2026, so the real WWVB likely sends DUT1 -0.1. V1 always sends DUT1 +0.0 and a leap-second warning of 0 | IERS Bulletin C 72 (2026-07-06); IERS Bulletin D 147 (2026-10-12) | proven |
| 6 | AM time-code receivers use a quartz filter about 10 Hz wide. NIST says low-cost receivers filter to "±10 Hz or less", and datasheets test at ±5 Hz | NIST SP 960-14 (2009); CME6005, MAS6180D and T4225B datasheets | proven |
| 7 | A carrier 18.7 Hz or 37.5 Hz off is outside that passband. It is weakened, not blocked. A single-filter model gives 12-24 dB of loss, ringing at the beat frequency when the carrier comes back, and low pulses 20-40 ms shorter. The watch's real filter is unknown | computed from the model; T4225B p. 7 | guess |
| 8 | Receivers delay their output edge 20-100 ms behind the carrier's edge. NIST recommends comparing at least two consecutive frames and trying for at least five minutes. NIST also says good receivers should sync in daytime as well as at night | datasheets; NIST SP 960-14 pp. 13, 17 | proven |
| 9 | Receiver chips overload at about 20-80 mV at their input, and detect 0.4-1.5 µV. A coil a few centimetres from the watch likely overloads it | CME6005 p. 7; MAS6180D p. 3; T4225B p. 6 | proven for the chips, likely for the watch |
| 10 | No public source names the receiver chip in any Casio watch. A watch that also receives the European and Japanese stations must decode AM. The owner's watch is assumed to decode WWVB's AM code, not only its newer phase code | Casio product pages; Everset ES100 datasheet (phase only) | guess |
| 11 | A manual receive works like this. Hold a button about 2 s until RCVD or RC flashes. A level from L1 to L3 shows after about 10 s. The result is GET with the date, or ERR. Hands-only models point the second hand at Y or N. The button and the mode differ by module | Casio operation guides for modules 3159, 3195, 3405, 3495, 3537 and 5121 | proven |
| 12 | Receives take 2-7 minutes, up to 14, on modules 3159, 3179, 3193, 3195, 3405, 3537 and 3547; 3-8, up to 16, on 3260, 3495 and 5444; 2-10, up to 20, on 3410, 3553, 5463 and 5678; and 1-7, up to 13, on 3061 | the same guides | proven |
| 13 | The watch receives by itself between midnight and 5 a.m. by its own clock, up to six times a night | the same | proven |
| 14 | These block a receive: low charge (Level 3); charge recovery, about 15 minutes after repeated receives; power saving Level 2; the wrong mode; a running countdown timer; a sensor reading; and a home city that isn't a reception city. An alarm cancels a receive. The charge indicators differ by module | the same; module 3537 and 5678 HTML guides | proven |
| 15 | Los Angeles, Denver, Chicago and New York are reception cities on every module checked; other cities vary. On older modules a dead battery resets the home city to Tokyo | the same | proven |
| 16 | With DST on AUTO, the watch takes summer time from the signal; Casio says to set OFF where DST isn't observed. On ON or OFF the watch likely ignores the bits, so a wrong bit can go unseen | the same | proven; ignoring the bits is likely |
| 17 | Changing the time by hand clears RCVD and doesn't block reception. RCVD plus GET with today's date shows a reception of time and date. The check screen still shows an earlier success after a later failure | 3159 "Signal Reception Troubleshooting" | proven |
| 18 | Casio promises a received time "off by less than one second" (older guides: up to one second). NIST asks products for ±0.5 s and calls ±0.2 s desirable | 3495 and 3553 guides; NIST SP 960-14 §3 | proven |
| 19 | The antenna sits on the watch's 12 o'clock side, and no guide gives its axis. The watch must not move during a receive. Appliances, office machines and phones disturb it, and strong static can set a wrong time | Casio guides | proven |
| 20 | `furi_hal_rfid_tim_read_start(freq, duty)` drives TIM1's CH1N on PB13, the coil driver. It runs at 64 MHz/N for whole N, with ARR = (64 MHz/freq) - 1 truncated and CCR = ARR × duty truncated. Asking for 60,000 gives N = 1,066 (60,037.52 Hz, +625 ppm). N = 1,067 gives 59,981.26 Hz (-312 ppm). No fixed N gives 60 kHz. The firmware itself drives this coil at 62.5 kHz for some readers | firmware `targets/f7/furi_hal/furi_hal_rfid.c:182-202`; SDK `targets/f7/api_symbols.csv:1621`; firmware `lib/lfrfid/lfrfid_worker_modes.c:111` | proven |
| 21 | `furi_hal_rfid_set_read_period` and `set_read_pulse` write ARR and CCR as raw counts, and take effect at once, since preload is off. Writing an ARR below the running count likely leaves a gap of about 1 ms | firmware `furi_hal_rfid.c:422-429`; SDK `api_symbols.csv:1613-1614` | proven; the gap is likely |
| 22 | `tim_read_pause` and `tim_read_continue` only clear and set MOE, so the counter and the carrier's phase run on. While MOE is 0, the pin isn't driven (OSSI is 0), and it likely floats. The firmware's own T5577 writer gates its field exactly this way. A compare value of 0 would hold the pin low instead | firmware `furi_hal_rfid.c:204-214`; `lib/lfrfid/tools/t5577.c:28-32`; RM0434 Rev 16 pp. 733, 791 | proven for the registers, likely for the pin |
| 23 | Nothing owns TIM1 except its bus bit. The Flipper crashes (furi_check) on a second start without a stop, a second stop, `furi_hal_pwm_start` on PA7, or field detection during a session. `furi_hal_pwm_set_params` on PA7 silently rewrites TIM1 under a running carrier | firmware `targets/f7/furi_hal/furi_hal_bus.c:200,266`; `furi_hal_pwm.c:22-45,99-110` | proven |
| 24 | PA7, GPIO header pin 2, set to alternate function 1, carries TIM1's CH1N. Switched after the start, it likely carries the same keyed carrier as the coil | firmware `furi_hal_pwm.c:22-45`; SDK `api_symbols.csv:3908`; SDK `furi_hal_gpio.h:87` | likely |
| 25 | N = 1,067 needs a request at or below 59,981.2558 Hz, so asking for the rounded 59,981.3 Hz gives N = 1,066 (60,037.5 Hz) without a warning. Every FAP is also built with `-fsingle-precision-constant`, `-Wdouble-promotion` and `-Werror`, so a frequency in the code is a single-precision value. Carrier settings are best given as whole counts | computed from fact 20; SDK `sdk.opts` | proven |
| 26 | With N = 1,066, duty 0.5 gives a compare value of 532 (49.9%), and `set_read_pulse(533)` gives exactly 50%. N = 1,067 is odd: 533/1,067 is as near as it gets | computed from fact 20 | proven |
| 27 | `furi_hal_rtc_set_datetime` writes the time and date in the RTC's init mode, inside a critical section, without checking them. ST says counting restarts 4 RTCCLK cycles (about 122 µs) after init mode ends. Neither ST's documents nor the SDK say whether the fraction of a second restarts too. On an STM32L4R5, which has the same RTC type, a user reads the fraction's start value right after a set | firmware `targets/f7/furi_hal/furi_hal_rtc.c:71-80,395-428`; RM0434 p. 974; AN4759 Rev 12 Table 6; SDK `lib/stm32wb_hal/Inc/stm32wbxx_ll_rtc.h:868`; ST community forum | likely, to be measured in M1 |
| 28 | Every boot re-enters the RTC's init mode, which likely shifts the second's phase. An aligned clock stays aligned only within one boot | firmware `targets/f7/furi_hal/furi_hal.c:39`; `furi_hal_rtc.c:206-211` | likely |
| 29 | The RTC's sub-second register counts from 255 down to 0 at 256 Hz, in 3.906 ms steps. Reading it, or the time register, freezes the time and date until the date register is read. So reads go sub-second, time, date, inside one critical section. The LL read is a header inline that needs no exported symbol | RM0434 pp. 972, 997; SDK `stm32wbxx_ll_rtc.h:1260-1263,1357` | proven |
| 30 | The tick and the RTC run on different crystals. The tick is SysTick at 1 kHz from the 32 MHz crystal. The RTC counts the 32.768 kHz crystal without calibration: about ±20 ppm is typical, which is 24 ms per 20 minutes, and the chip allows up to ±500 ppm. A schedule that runs free on the tick drifts against the clock | firmware `targets/f7/furi_hal/furi_hal_clock.c`; RM0434; Epson FC-135 datasheet | likely |
| 31 | `furi_delay_until_tick` returns at once, without waiting, for a deadline that has passed. The tick wraps after about 49.7 days. External apps run with insomnia, so the processor never enters STOP2, and TIM1 and the tick keep running | firmware `furi/core/kernel.c:141-167`; `applications/services/loader/loader.c:400-406`; `furi_hal_power.c:191-257` | proven |
| 32 | Thread priorities: an app's main thread and the RPC worker run at 16, the Bluetooth event thread at 17 and serial control at 18. Time slicing is on. The "Elevated" timer priority lifts the timer task above every thread, for the whole system. A wait inside a critical section passes its check, but likely doesn't wait | SDK `furi/core/thread.h:33-43`; firmware `targets/f7/ble_glue/ble_event_thread.c:94`; `furi_hal_serial_control.c:273`; `furi/core/timer.c:157-170` | proven |
| 33 | These can set the Flipper's clock during a session: RPC over USB, Bluetooth (the phone app) or the expansion port; the console's `date` command; the Clock settings app; and boot recovery | firmware `applications/services/rpc/rpc_system.c:172`; `bt/bt_service/bt.c:273`; `expansion/expansion_worker.c:195`; `cli/cli_main_commands.c:109` | proven |
| 34 | Notifications use a queue of eight, and a full queue blocks the caller. Sequences follow the volume and silent mode unless forced. `view_port_update` can block for up to 2 ms | firmware `applications/services/notification/notification_app.c:169-182,517`; `gui/view_port.c:187,208` | proven |
| 35 | RPC SetDateTime copies its fields without checks: weekday 1-7, with Monday 1 and Sunday 7, and the year stored minus 2000. Weekday 0 is forbidden, and Go's Sunday is 0. GetDateTime returns whole seconds only. A number too large for its field ends the RPC session | firmware `rpc_system.c:120-175`; `assets/protobuf/system.options` | proven |
| 36 | RPC StartApp passes the argument unchanged, and with none the app gets NULL. Exactly "RPC" is replaced, and anything that reads as "RPC" and a hex number is refused with status 15. Status 15 means not found, 16 means any load or API failure (with no reason given) and 17 means an app is open. The 512-byte limit isn't enforced | firmware `applications/services/rpc/rpc_app.c:123-180`; `lib/nanopb/pb_decode.c` | proven |
| 37 | `loader close` sends an exit signal. An app with a signal callback, or an event loop, obeys it, and one without is reported as "has to be closed manually". AppExitRequest works only for apps started in RPC mode | firmware `applications/services/loader/loader_cli.c:95-104`; `furi/core/event_loop.c:213-216`; `rpc_app.c:208-236` | proven |
| 38 | Screen frames go out from another firmware thread through the same send path as replies. The manager's writer sleeps 10 ms when the port is full. Nothing in this repository measures RPC timing, and no round trip has ever been measured | firmware `applications/services/rpc/rpc_gui.c:84-131`; this repository's `internal/usb/stream.go:190-213` and `internal/session/` | proven |
| 39 | Three traps in the manager. After status 16, an app that takes no USB is retried in the console with its path and no argument. A launch for an app that isn't listed returns without a word. If the target app is already open, the manager only focuses it | this repository's `internal/device/launch.go:70-82,219-221`; `internal/device/tabs.go:353-355` | proven |
| 40 | More from the manager. The page can send exactly nine message types. Tabs get a new state only when it changes. The fake Flipper answers date and time requests with "not implemented" and replies without delay. Tests run in synctest bubbles that start at midnight UTC on 2000-01-01. Outside the gate, no code handles time zones | this repository's `internal/web/socket.go:121-142`; `internal/fakeflipper/session.go:92-149`; `internal/device/tabs.go:302-305` | proven |
| 41 | The gate passes make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables. So the C tests run in the Mac's own time zone even under `TZ=UTC git commit`. Go and page tests run in the committer's environment | this repository's `internal/gate/code.go:74,137,165-168` | proven |
| 42 | The privacy gate refuses a clock time followed by a numeric offset, and the Mac's own zone name. Private terms under five characters match whole words only | this repository's `internal/gate/patterns.go:62-67`; `internal/gate/terms.go:38`; `internal/gate/scan.go:47-56` | proven |
| 43 | The gate checks one app folder, `flipper-app/`, and silently runs no app check when it is missing. The hook runs the gate source in the work folder | this repository's `internal/gate/gate.go:143`; `internal/gate/code.go:154-170`; `internal/gate/hook.sh:6-14` | proven |
| 44 | The reader's Makefile and its 485 mutant patches use paths relative to the app folder, so `git mv` keeps `make check` working. One continuous run of 484 of those mutants, four at a time, took about 131 s. That is already above plan 003's 2-minute budget | this repository's `flipper-app/Makefile`, `flipper-app/tests/mutant.sh`; file times of that run, in an ignored build folder of an earlier work tree | proven; the time is measured from file times |
| 45 | The 1.5.1 f7 SDK zip has the SHA-256 `dfde39df32ba8a9789b26afc1d702579ad8399a1c285770637cfe3287b2e2ffe`, the value Flipper publishes for it. Flipper's `directory.json` lists only the current release, so that second source goes away at the next release. ufbt 0.2.6 checks no hash. The only copies of that zip, ufbt 0.2.6 and toolchain 39 are in an earlier session's temporary folder | computed; `update.flipperzero.one/firmware/directory.json`; ufbt 0.2.6 `bootstrap.py` | proven |
| 46 | Part 15 sets a limit of 40 µV/m at 300 m at 60 kHz, with an average detector, and the coil very likely stays far below it. The rules that matter are no harmful interference (15.5(b)), the least field needed (15.15) and unwanted emissions no stronger than the fundamental (15.209(c)). 59-61 kHz is a protected time-signal band. Interference includes "misinterpretation", and 47 U.S.C. 333 forbids willful interference | 47 CFR 2.1, 2.106 footnote 5.56, 15.5, 15.15, 15.209 | proven for the text, likely for the margin |
| 47 | A duty other than 50% raises the 120 kHz harmonic near the coil's 125 kHz tuning. A 20 kHz square wave, whose third harmonic is exactly 60 kHz, puts a strong 100 kHz line into the restricted 90-110 kHz band | 47 CFR 15.205(a); computed | likely |
| 48 | An intentional radiator may be used only with its own antenna (15.203, 15.204(c)). A wire loop on the GPIO header is neither supplied nor authorized. The Flipper's public grants list nothing at 125 kHz or 60 kHz. A home-built device for personal use needs no authorization, but must meet the technical rules as far as it can (15.23) | 47 CFR 15.203, 15.204, 15.23; fccid.io grant list for the Flipper | proven for the text, likely in how it applies |

### What research changed

The brainstorm was written before this research. These findings change the plan, and each one is carried into a decision or a requirement below:

1. **The carrier can't be exactly 60 kHz, and receivers filter narrowly** (facts 6, 7, 20). D1 tries 59,981 Hz first and 60,037.5 Hz second. An exact 60 kHz average is a later rung, built only if needed (decisions 4, 20).
2. **The duty stays at 50%** (facts 46, 47).
   - The ideation's level control through the duty is dropped, and so is the 20 kHz square.
   - The coil has one level, set by distance, or for the loop by its resistor (decision 6).
3. **Whether a clock set restarts the fraction of a second is unproven** (fact 27). The brainstorm assumed "the SDK's own documentation" says so. It doesn't: only ST's header text and user reports point that way. M1 measures it first, and decision 8 has a fallback.
4. **The real station may reach the watch in daytime** (fact 8). NIST expects good receivers to sync by day, so R19's control receive may succeed. The proof then uses a closed steel tin, and a broadcast of a wrong time becomes the last resort, with limits (decision 13).
5. **Midnight to 5 a.m. is every radio clock's listening window** (facts 13, 46). No sync reaches into it (WR23).
6. **A wire loop raises the antenna rule** (fact 48). It stays the fallback, but only with the owner's OK given knowing that (owner question 8).
7. **DST AUTO is right only where US daylight saving time applies** (fact 16). The checklist says AUTO where it applies and OFF elsewhere (WR16).
8. **The 0.1 s criterion is tighter than Casio's own promise** (facts 8, 18). It splits into a Flipper side, which is measured, and a watch side, which is judged by eye (Acceptance Criteria).
9. **Three manager traps** would start the app without its hand-over or give no message (fact 39). WR4 and WR24 close them.
10. **Other programs can set the Flipper's clock mid-session** (fact 33). The app stops on a jump, and the checklist asks for Bluetooth off and qFlipper closed (WR8, WR16).
11. **UTC clock times of a daytime session reveal the time zone** (fact 42). Results record dates and durations only (WR20).
12. **The C tests run in the Mac's own zone, and the Go tests in the committer's** (fact 41). No test may depend on the process's time zone (decision 18).
13. **The only copy of the pinned SDK is in a temporary folder** (fact 45). S0.1 copies and verifies it first.
14. **The reader's mutants already take about 131 s** (fact 44). Each app gets its own limit and a budget, and the gate runs the apps in turn (decision 2).
15. **The session cap and the receive time.** Casio's longest receives take 20 minutes (fact 12), and typical ones take 2-10. V1 keeps R13's 20 minutes, counted from the first carrier, and tells the owner to start the receive at once (WR13, owner question 3).

### Deferred Questions, Answered

The brainstorm left seven questions to planning (see origin: Outstanding Questions):

| Question (origin) | Answer in this plan |
|---|---|
| R2: how does the manager measure the Flipper's clock after the set, and what bound does USB allow? | It brackets the clock's second edge. It polls GetDateTime around the next edges, time-stamps each request and reply, and intersects the intervals, so the edge is known to about one round trip. It confirms when the edge is within 20 ms of the Mac's and known within 10 ms, after up to four attempts. The real round trip is measured in M1 before the bound is final (Setting and Checking the Clock) |
| R12: how does the app keep its edges locked for 20 minutes? | A keying thread waits on absolute tick deadlines and re-anchors to the RTC every second, with one atomic read of sub-second, time and date. So the tick's drift never adds up, and the RTC's own drift is measured. Hardware timing (an RTC alarm or DMA) is built only if D1 shows edges late by more than 5 ms (Keying the Carrier) |
| R3 and R6: how does the difference reach the app, and what if it is missing or malformed? | As the start argument `wwvb1,<D>,<T>`. D is the Flipper's clock minus UTC in milliseconds, and T is the clock's reading when it was issued. The parser is strict. A missing, malformed, stale or wrong-version argument shows a screen that says why, and the coil never starts. Go and C test one shared table of examples (The Time Hand-over) |
| R11: what do the DST and leap bits mean, and when do they change? | From NIST (facts 2-5): the DST bits follow the UTC date by the rule in fact 3, in one replaceable function. The leap-year bit is 1 for the whole UTC leap year. V1 sends a leap-second warning of 0 and DUT1 +0.0 (The Time Code) |
| R18: if the plain signal fails, which options come next, in what order, and how is switching made safe? | The decision table in D1. Each rung is set as a whole count of the period, and switching means one stop, then a new session with a fresh hand-over. A rung that needs new code ends the sitting, and is built test-first before the next one |
| R16: what are the receive steps and times for the owner's model? | From Casio's guides (facts 11-19). The button, the longest time and the result display depend on the module number, which the owner reads in S0.3. The guide marks those parts until then (WR16) |
| R21: how do we move the SD reader and change the gate, test-first? | In two commits. Commit A makes the gate fail closed. Commit B teaches it `flipper-apps/<appid>/` and moves the reader in the same commit (G1, G2) |

### Before Building

Steps before any code. No hardware IDs, serial numbers, zone, home city or clock times are recorded.

- [ ] **S0.1, on the Mac, no device, do this first:** copy the SDK zip, ufbt 0.2.6 and toolchain 39 from the earlier session's temporary folder into the durable cache (decision 15). Check the zip against the SHA-256 in fact 45. A restart or a cleanup may empty that folder, and Flipper's server would then serve only the newer release (fact 45). The old work trees of earlier sessions are removed only after this copy, with the owner's OK (owner questions 17, 18).
- [ ] **S0.2, on the Mac, no device:**
  - Time `make -C flipper-app check` three times, wall clock and CPU, with the Xcode and LLVM versions.
  - Record the SHA-256 of the `.fap` that `make fap` builds. G2 must build the same file from the new folder.
- [ ] **S0.3, the owner, read-only, on the watch:** read the four-digit module number on the case back. Check three things:
  - The home city is a reception city in the Mac's own time zone (fact 15).
  - DST is AUTO where US daylight saving time applies, and OFF otherwise (fact 16).
  - The charge shows Level 1 or 2 with nothing flashing (fact 14).

  The repository records only what follows from the module: the receive button, the longest receive time and the result display (owner question 1).
- [ ] **S0.4, the owner, read-only:**
  - List the radio-controlled clocks, watches and weather stations at home.
  - Find a closed steel tin that holds the Flipper and the watch with about 2 cm to spare.
  - Say when the first device sittings can take place, in daytime and with the owner present (owner questions 6, 12).
- [ ] **S0.5, the owner, read-only:** does the watch's check screen show a successful receive in the last few days? Answer yes or no only. A yes means the real station likely reaches the watch at home (fact 8), so the proof needs the tin (decision 13).

The RPC round trip, whether a set restarts the second's fraction, and the RTC's drift are measured in M1's device step. They need M1's probe, and setting the clock needs the owner's OK (decision 16).

## Options Compared

| | A: the manager sets the Flipper's clock, then hands over the difference (recommended) | B: the manager only measures the Flipper's clock, then hands over the difference | C: the app alone, with a time zone stored on the Flipper | D: hardware-timed edges from the start |
|---|---|---|---|---|
| Where UTC comes from | The Mac, at every start | The Mac, at every start | The Flipper's clock and a stored zone. Wrong after any clock change, and the Flipper's clock is only as right as its last set | The Mac, as in A |
| The Flipper's own clock | Right to within about 20 ms after every sync (see origin: Key Decisions) | Left as it is, possibly seconds off | Unchanged | As in A |
| How close to the Mac | Within the clock check's uncertainty, about 10 ms, at the start. Plus the clock's drift, up to about 24 ms over 20 minutes | The same, because the measured phase goes into the hand-over | Seconds, or worse | About 1 ms better per edge than A, the same at the start |
| Risk of a wrong time | Low. No hand-over, no sending. Every check is test-first | Low, as in A | High: an old or wrong zone sets the watch hours wrong | Low, as in A |
| What it depends on | A clock set that restarts the fraction of a second (fact 27). Otherwise B takes over (decision 8) | Nothing new on the device | Nothing | DMA channels or the RTC alarm, which other code may use (fact 23); hard to test on the Mac |
| Verdict | **Build** | **Fallback**, if M1 shows that a set doesn't restart the fraction | Out of scope (see origin: Scope Boundaries) | Only if D1 shows edges more than 5 ms late |

A and B share all their code except the set. B is the probe's path in D1 (decision 17).

## Decisions

1. **Build option A, with B as its fallback.** The manager sets the Flipper's clock to the Mac's local time on the second and measures how close it landed. Then it starts Set My Watch with the difference between that clock and UTC. The app sends WWVB on the Flipper's own 125 kHz coil and never sends without that hand-over (see origin: Key Decisions, "Refuse rather than guess").
2. **One folder per app, and the gate checks each one** (see origin: Key Decisions).
   - The apps live in `flipper-apps/<appid>/`: `flipper-apps/sd_card_reader/` (moved) and `flipper-apps/set_my_watch/` (new). Each has its own Makefile, harness, fakes, tests, mutants and README.
   - The gate runs `make check` in every app folder, one app at a time, in name order. Each run has its own 5-minute limit, and each app aims to finish within 2.5 minutes (fact 44).
   - The gate fails closed: an `application.fam` in a folder it doesn't check stops the commit, where today it would be skipped (fact 43).
   - The change comes in two commits, each test-first (G1, G2). The shared harness parts are copied into each app, not shared, because the mutant copies use paths inside the app folder (fact 44). A Go test checks that the copies are identical byte for byte.
3. **Clean-room: every line is written for this project.**
   - The time code follows NIST's public descriptions only: SP 432 (2009 edition), SP 250-67 (2009) and "Enhanced WWVB Broadcast Format" revision 1.01 (2013). Receiver behaviour comes from NIST SP 960-14 and public receiver datasheets.
   - The Flipper code uses the SDK's public headers. The firmware's source (tag `1.5.1`) is read only to learn how an API behaves, never copied. ST's reference manual RM0434, application note AN4759 and the LL headers in the SDK describe the RTC and TIM1.
   - No other Flipper app and no other WWVB transmitter or emulator is read, locally or online. They may be named as products, nothing more.
   - The test decoder is written by a different helper session, from NIST's documents only, without reading the encoder (W1).
   - Casio's public operation guides are the only source for the watch.
   - Tools are fine: ufbt, Apple clang, llvm-cov and Homebrew's LLVM, as for the SD reader.
4. **The carrier is one of a closed set of whole counts, always at 50% duty.**
   - The release carrier is N = 1,067: 59,981.26 Hz, with ARR 1,066 and compare value 533. D1 tries it first, because it is the nearer of the two (facts 20, 26).
   - The second carrier is N = 1,066: 60,037.52 Hz, with ARR 1,065 and compare value 533 (exactly 50%). It is a rung of the ladder (decision 20).
   - An exactly 60 kHz average, from periods of 1,067, 1,067 and 1,066 counts in turn, is built only if both fail (decision 20).
   - The app starts the timer with the request that gives the same count (fact 25), pauses it at once, writes ARR and the compare value as whole counts (fact 21), and reads both back. Any other value stops the app before the first carrier.
   - No setting, argument or menu accepts a frequency or a duty. The DEBUG build alone accepts a carrier field in the hand-over, and only one of the closed set (The Time Hand-over).
5. **The hand-over is the start argument `wwvb1,<D>,<T>`.**
   - D is the Flipper's clock minus UTC, in milliseconds: the Mac's zone offset at that moment, minus the measured lag of the Flipper's clock.
   - T is the Flipper's clock reading when the manager built it, as whole seconds since 2000-01-01 on that clock.
   - The grammar is strict, the app checks T for freshness, and any change to the format bumps the tag (WR26). The details are under The Time Hand-over.
6. **One level.** The duty stays at 50% (fact 47), so the coil has a single level. Its strength at the watch is set only by distance. The wire loop's level is set by its series resistor. There is no level setting in the app (see origin: R9).
7. **Only the manager sets the Flipper's clock.** The app reads the clock and never writes it. It never treats it as UTC (WR7).
8. **If a set doesn't restart the fraction of a second (M1 measures it, fact 27), the manager passes the phase instead of retrying.**
   - It sets the clock to the nearest second, measures the lag, which can then be up to half a second, and puts it in D.
   - The watch is still set as exactly as in A. The Flipper's own clock may then be up to half a second off the Mac's.
   - The manager refuses only when the measurement itself is too uncertain (WR2).
   - A fine shift of the RTC (RTC_SHIFTR, steps of 1/256 s) is not built in V1 (owner question 11).
9. **Edges come from scheduled waits on the 1 kHz tick, re-anchored to the RTC every second.**
   - A keying thread at High priority waits for each edge with a timeout on a thread flag, so a stop wakes it at once.
   - Every second it reads the RTC's sub-second, time and date together and moves its schedule to the RTC (fact 30). It also checks that the RTC moved by one second (WR8).
   - Hardware timing, with DMA or the RTC alarm, is built only if D1 shows edges more than 5 ms late (decision 20; see origin: Scope Boundaries).
10. **The manager reuses the page's `launch` message.**
    - The page's "Set my watch" button sends `launch` with the watch app's path. The manager knows that app needs a hand-over, and runs the clock set and check before the start.
    - The same happens when the owner starts Set My Watch from the page's app list. No new page message is needed: the page can send only nine kinds today, and each new one touches many files (fact 40).
    - "Stop sending" in the page sends Back through the existing key messages.
11. **Only the app's UI thread makes sounds and draws.** The keying thread toggles the carrier and posts events. Notifications block when their queue is full, and `view_port_update` can block for up to 2 ms (fact 34). There is at most one sound a second (WR15).
12. **No sync between midnight and 5 a.m.** That is when radio clocks listen for the real station (facts 13, 46; owner question 4).
    - The manager refuses a sync whose latest end falls after midnight on the Mac's clock, or that starts before 5 a.m.
    - The app also refuses to start, and stops, when the Flipper's clock is between 00:00 and 05:00 (WR23).
13. **The proof uses a closed steel tin, and a broadcast of a wrong time is the last resort** (see origin: R19; owner question 7).
    - D1 first runs a control receive without the Flipper. If the watch receives the real station, the proof moves into a steel tin.
    - Only if the tin doesn't block the station either may a wrong time be sent: 2 or 3 minutes off, for at most one receive, with other radio clocks out of the room, followed at once by a correct sync and a check of the other clocks. This needs its own OK from the owner.
14. **Privacy.**
    - No time zone, offset, clock time, hand-over value, home city, DST setting or module number enters the repository (WR20, owner question 1).
    - Results record UTC dates and durations only.
    - Tests use made-up zones and made-up instants.
    - The manager never logs the hand-over or the zone.
    - Screens are recorded only from a made-up clock and offset, because a screen that shows both UTC and local time gives away the offset (decision 18).
15. **The SDK is pinned by checksum and cached outside temporary folders.**
    - `flipper-apps/sdk.mk` holds the firmware version, API, URL, SHA-256 and ufbt version. Both apps' Makefiles include it.
    - `make sdk` downloads the zip into `~/Library/Caches/flipper-manager/`, checks the hash, and only then deploys it with `ufbt update --hw-target f7 --local` into its own `UFBT_HOME` there (G3).
    - S0.1 copies today's only copy there first (fact 45; owner question 17).
16. **Every new kind of device step needs the owner's explicit OK, with a fresh backup first** (see origin: Dependencies). None is approved yet.
    - The steps in this plan:
      1. Install Set My Watch, and reinstall the SD reader if its build changed (G2).
      2. Set the Flipper's clock from the probe (M1d).
      3. Transmit with the coil (D1).
      4. Transmit inside the tin (D1).
      5. Broadcast a wrong time (D1, only if the tin fails).
      6. Connect and use the wire loop (D1c, W8).
    - Only the coordinating session touches the Flipper, never a helper session.
    - Before each device day with a new kind of step, the coordinator makes a fresh, MD5-verified backup of the SD card.
17. **The first slice is small, and the probe starts it.**
    - The first slice is the time code (W1-W5) plus the glue with a debug screen (W6). It has no guide and no page.
    - For D1, the repository's probe (`cmd/probe`) measures the Flipper's clock without setting it, builds the hand-over with the tested formatter, and starts the app with RPC StartApp (M1). This is option B. A hand-made argument typed into the console is never used, because a wrong D sets the watch wrong.
18. **No test depends on the process's time zone.**
    - The C tests run in the Mac's own zone and the Go tests in the committer's (fact 41). So C code never calls the C library's time-zone functions, and Go code takes its zone from an injected source.
    - In each Go package that touches zones, a `TestMain` sets `time.Local` to a made-up zone that no test expects. The page's tests pin `TZ` to UTC.
    - Test offsets are made up and are not US whole hours, for example +05:45, -03:30, -09:45, +14:00, -12:00 and 0.
19. **Tests from the start, at the SD reader's strictness** (see origin: R21).
    - Test-first, with each red-green cycle logged.
    - 100% of lines, functions, regions and branches in `core/` and `flipper/`.
    - The sanitizers, the 32-bit check and mutants for both core and glue.
    - Each app has its own fakes. The watch app's fakes refuse every misuse that crashes or misleads the real firmware (Test and Coverage Strategy).
20. **The ladder, if the plain signal fails.** D1 stops at the first rung that sets the watch. Each rung is one of the closed set, and switching means one stop, then a new start with a fresh hand-over.
    - **The watch shows a level but ends with ERR:** first place the watch farther away (overload), then unplug USB, then the other carrier, then keying with the pin held low (OSSI), then the exact 60 kHz average.
    - **The watch shows no level at any placement:** the wire loop (W8, owner question 8).
    - **The debug screen shows edges more than 5 ms late:** hardware timing.

    A rung that needs new code ends the sitting. That code is written test-first before the next sitting.

## Requirements (WR ids, so they don't clash with V1's R1-R17 or the SD reader's SR1-SR16)

WR1-WR22 restate the brainstorm's R1-R22 in the same order, with what research changed (see origin: Requirements). WR23-WR26 are new.

**Starting a sync from the Mac**
- **WR1 (R1).** The page has a "Set my watch" action.
  - If another app is open, it asks before closing it, as other launches do.
  - If Set My Watch itself is open, it asks: "Set My Watch is open. Start it again? If it is sending, your watch's receive must start again." A yes closes the app, then sets the clock and starts it fresh. The manager never only brings it to the front, as it does for other apps (fact 39).
- **WR2 (R2).** The manager sets the Flipper's clock to the Mac's local time on the second, then measures the lag of the Flipper's second edge and the uncertainty of that measurement.
  - It goes on when the lag is within 20 ms and the uncertainty within 10 ms. These are the starting bounds; M1d fixes them from measurements.
  - Otherwise it tries again, up to four attempts in all. Then it says so and doesn't start the app.
  - The app always keys from the measured lag, so the start error is the uncertainty, not the lag.
  - If a set doesn't restart the fraction of a second, decision 8 applies.
- **WR3 (R3).** The manager then starts the app with the hand-over (decision 5).
  - It reads the Mac's time and zone once per attempt, the zone from the Mac's Date & Time settings (owner question 14).
  - The zone is never logged, stored or written to the repository.
- **WR4 (R4).** If Set My Watch isn't installed, the page says so at once, before any clock set, and says how to install it.
  - If the Flipper won't start it, the page says why. If the Flipper's firmware differs from the pinned 1.5.1, it says that. If memory is short, it says that. It never says to rebuild for other firmware.
  - With no SD card, it says so.
- **WR5 (R5).** During a session the page shows:
  - what the manager did: the clock set, and the match in milliseconds;
  - a countdown to the next minute, and the time left;
  - the live screen;
  - a Stop control.

  The countdown and the time left are computed in the browser from fixed UTC instants in the state, not from a state pushed every second. The page shows no clock times (owner question 5). The status survives a page reload and a reconnect.

**Never a wrong time**
- **WR6 (R6).** The app sends only with a valid, fresh hand-over from that start.
  - Opened from the Flipper's menu, it says that a sync starts on the Mac and sends nothing. The same goes for an argument that is malformed, stale or of another version. Each case shows its own text.
  - Starting it from the console with an argument is a developer path, used only in D1 through the probe (decision 17).
- **WR7 (R7).** The app never treats the Flipper's clock as UTC. Every UTC instant is the clock's reading minus D.
- **WR8 (R8).** The app checks every second that the clock moved by one second, within 50 ms, measured on the tick.
  - On a jump it stops sending at once and says why.
  - A restart ends the session, and a new sync from the Mac is needed, because every boot likely shifts the clock's second (fact 28).
- **WR9 (R9).** The app sends only in a session that the owner started and attends.
  - The coil sends at the farthest placement that D1 found reliable. The wire loop sends with the largest resistor that worked.
  - Other radio clocks stay out of the room (WR16, decision 6).

**Transmitting**
- **WR10 (R10).** The app sends the time code minute after minute.
  - It starts at once, even in the middle of a minute: the first edge comes at the next UTC second after the start, with that minute's bits.
- **WR11 (R11).** Each frame carries UTC, with the DST bits and the leap-year bit right for its UTC date (fact 3).
  - The leap-second warning is 0, and DUT1 is +0.0 (fact 5).
  - The DST rule is one replaceable function.
  - The app sends only for UTC years 2026 to 2099.
  - A session never includes the last minute of 30 June or 31 December UTC, so a leap second can't fall inside it.
- **WR12 (R12).** The edges stay locked to the hand-over's time for the whole session.
  - Each falling edge comes within 5 ms of the instant the hand-over defines on the Flipper's clock.
  - The clock's own drift from the Mac over 20 minutes is measured in M1d. About 24 ms is expected.
  - The tick's drift never adds up, because the schedule moves to the RTC every second.
- **WR13 (R13).** A session lasts at most 20 minutes from its first carrier, the same for every watch (owner question 3).
  - A tone warns one minute before the end.
  - Back on the Flipper, short or long, or Stop in the page, ends it within 0.2 s.
  - Unplugging USB doesn't end it.
  - The app's exit always runs the same stop path.

**Guiding the owner**
- **WR14 (R14).** While sending, the Flipper shows:
  - the seconds to the next minute, in large digits;
  - the minute being sent, in the Flipper's local time;
  - the time left, and whether the sound is muted;
  - from the first second, "Start your watch's receive now".

  The release screen never shows UTC. The DEBUG screen shows UTC and never local time (decision 14).
- **WR15 (R15).** The Flipper ticks each second and sounds a distinct tone at the start of each minute.
  - There is at most one sound a second, and at second 0 the minute tone replaces the tick.
  - OK mutes or unmutes both for the session.
  - If D1 shows that the ticks lower the watch's receive level, the sound starts muted (owner question 10).
- **WR16 (R16).** A placement guide shows where the watch rests against the Flipper, from D1's findings. Screen-up arrangements come first (owner question 9). The guide is in `docs/setup.md`, and on the Flipper as pages that Down opens.

  The checklist:
  - The home city is a reception city in the same time zone as this Mac.
  - DST is AUTO where US daylight saving time applies, otherwise OFF.
  - The charge is Level 1 or 2 with nothing flashing, in the module's own terms.
  - No power saving, no countdown timer, and no alarm or chime in the next 20 minutes.
  - The watch rests still on a non-metal surface.
  - Bluetooth is off on the Flipper, and qFlipper and the phone app are closed (owner question 16).
  - Other radio clocks are out of the room.
  - It isn't between midnight and 5 a.m.

  How to judge: "When the receive ends, the watch shows GET if it worked and ERR if not. On hands-only models the second hand points to Y or N. Only that result counts. The check screen may show an earlier success" (fact 17).

**Fallback emitter**
- **WR17 (R17).** If the coil can't set the watch at any placement or rung, a wire loop on GPIO pin 2 becomes a supported option.
  - The loop is about 2 cm across, from pin 2 through a series resistor to GND. Pin 2 can carry the coil's own keyed carrier (fact 24).
  - It is chosen on the app's idle screen, where the choice is stored.
  - It is connected only while the app is closed, with the owner's OK given after reading the antenna note (fact 48, owner question 8).

**First device session (go/no-go)**
- **WR18 (R18).** Before the rest is built, the first slice is tried on the watch (D1). It runs under one approval, in one or more daytime sittings with at most three full receives each (owner question 6).
  - It answers whether the coil sets the watch, at which placement and distance, and whether it overloads the watch up close.
  - It stops at the first option that works. Only on failure does it climb the ladder (decision 20).
- **WR19 (R19).** D1 proves that the Flipper set the watch.
  - First the owner changes the watch's time by a few minutes by hand, which clears its RCVD mark.
  - Then a control receive runs without the Flipper, at the same place, within 30 minutes of the next step.
  - Then the receive with the Flipper runs.
  - If the control succeeds, the proof moves into a steel tin, with its own control first. Only if the tin fails too may a wrong time be broadcast, under decision 13's limits.
- **WR20 (R20).** Findings are facts: the placements, distances and settings that worked, with their margins. They hold UTC dates and durations only. They contain no clock times, no readings of the watch's time, no home city, no DST setting, no offset, no hand-over and no photos. The module number goes in only if the owner allows it (owner question 1).

**Repository**
- **WR21 (R21).** Both apps keep today's strictness: test-first, full coverage, mutation tests, each with its own fakes, tests and time budget.
  - The commit checks cover every app folder and fail closed (decision 2).
  - `make fap` builds both apps before every commit that touches `flipper-apps/`.
- **WR22 (R22).** The pinned SDK can be fetched again by `make sdk`, and is checked against the SHA-256 in `flipper-apps/sdk.mk` before use. ufbt is pinned to 0.2.6 (decision 15).

**New**
- **WR23.** No sync runs between midnight and 5 a.m. local time (decision 12).
  - The page refuses before asking anything.
  - The app refuses to start, and stops, by the Flipper's clock.
- **WR24.** The manager never starts Set My Watch without its hand-over (fact 39).
  - No console retry after status 16.
  - An immediate "not installed" for an app that isn't listed.
  - A fresh close, set and start when it is already open (WR1).
- **WR25.** Checks that need nothing from the Flipper come before any question, close, clock set or start, so a refusal changes nothing on the Flipper. They run in this order:
  1. The watch app is listed.
  2. The Mac's date is in 2026-2099.
  3. The session's latest end falls before midnight, and its start after 5 a.m.

  After a yes to a question, the night check runs again, before the close.
- **WR26.** Every change to the hand-over bumps its version tag (owner question 15). An app that gets another version says: "This Set My Watch doesn't match the manager. Install it again as the setup guide says."

## Scope Boundaries

- **In:**
  - the watch app with the coil, and the loop if D1 needs it;
  - the manager's clock set and check, the hand-over and the start;
  - the page's action, status, countdown and Stop;
  - the guide and checklist;
  - the gate's per-app layout and the SDK pin;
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
- **Built only if D1 shows a need** (see origin: Scope Boundaries):
  - the other carrier as a release option;
  - the exact 60 kHz average;
  - keying with the pin held low;
  - hardware-timed edges;
  - the wire loop.
- **One watch** (radio-only, with a US home city), **one Flipper, one Mac.**

## Technical Approach

### Architecture

```mermaid
flowchart LR
  subgraph Mac
    Page["Page (web/src)<br/>Set my watch, status,<br/>countdown, Stop"]
    Manager["Manager (Go)<br/>launch, clock set and check,<br/>hand-over, watch status"]
    Probe["cmd/probe<br/>(D1 and M1d only)"]
  end
  subgraph Flipper["Flipper Zero, firmware 1.5.1"]
    RPC["RPC: Ping, Get/SetDateTime,<br/>StartApp, screen, keys"]
    RTC["RTC (LSE crystal)<br/>local time, no zone"]
    subgraph App["Set My Watch (FAP)"]
      UI["UI thread<br/>screens, keys, sounds"]
      Key["Keying thread<br/>edges from RTC + D"]
      Core["core/ (pure C)<br/>calendar, DST, frame,<br/>schedule, hand-over, rules"]
    end
    TIM1["TIM1 CH1N<br/>59,981 Hz, 50%"]
  end
  Watch["Radio-only G-Shock"]
  Page <-- WebSocket --> Manager
  Manager <-- USB serial --> RPC
  Probe -. USB serial .-> RPC
  RPC --> RTC
  RPC -- "StartApp wwvb1,D,T" --> App
  Key --> Core
  UI --> Core
  Key -- "read SSR/TR/DR" --> RTC
  Key -- "MOE on/off" --> TIM1
  TIM1 -- "PB13: 125 kHz coil<br/>(PA7: wire loop, if built)" --> Watch
```

- **The core** (`flipper-apps/set_my_watch/core/`) is pure, integer-only C. It works out the calendar, the DST bits, the frame, the edge schedule, the hand-over and the session rules. It knows no SDK and is tested at 100% on the Mac.
- **The glue** (`flipper-apps/set_my_watch/flipper/`) owns the threads, TIM1, the RTC reads, the screen and the sounds. It is tested on the Mac against strict fakes of the SDK, and on the Flipper by D1 and D2.
- **The manager** adds the clock set and check to its RPC session, the hand-over formatter, and the watch status in its state. It reuses the `launch` page message (decision 10).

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
  P->>M: launch(watch app path)
  M->>M: WR25 checks: listed, date, night
  M->>F: lock and open-app checks
  alt another app or Set My Watch open
    M->>P: confirm question
    P->>M: answer yes
    M->>M: night check again
    M->>F: loader close, wait until closed
  end
  M->>F: stop screen stream, pause keys
  M->>F: Ping / GetDateTime x10 (round trips)
  M->>F: SetDateTime (sent so it lands on the second)
  M->>F: GetDateTime around the next edges (bracket)
  M->>M: lag e, uncertainty u: pass, or retry (up to 4 attempts)
  M->>F: restart screen stream and keys
  M->>F: StartApp(path, "wwvb1,D,T")
  F->>A: start with the argument
  A->>A: parse, check freshness, TIM1 free, night, year
  A-->>W: 60 kHz carrier, keyed at each UTC second
  M->>P: state: watch status (match, start, latest end)
  O->>W: hold the receive button ~2 s
  W-->>O: level, then GET (or ERR) after 2-20 min
  O->>A: Back (or Stop in the page sends Back)
  A->>A: one stop path: carrier off, pins reset, exit
  M->>P: 2 s check: no app open, the status ends
```

1. **Click.** The page sends `launch` with `/ext/apps/Tools/set_my_watch.fap`.
2. **Checks that need no Flipper state** (WR25). The app must be in the list that the manager has read. If the list is still loading, the manager waits for it rather than saying "not installed". The Mac's date must be in 2026-2099. The session's latest end must fall before midnight and its start after 5 a.m. Any refusal is a message only.
3. **Lock and open app.** The existing checks run: DesktopIsLocked, then AppLockStatus.
   - Locked: the `locked` message, worded for this action.
   - Another app open: the existing question.
   - Set My Watch open: its own question (WR1).
   - After a yes, the night check runs again, then the existing close with `loader close`.
4. **Clock set and check.** Detailed below. Keys pause and the screen stream stops for the whole step. Both come back before any message.
5. **Start.** StartApp with the path and the hand-over. Status 15 means not installed: the list is read again, then a message. Status 16 gives the firmware-or-memory message, with no console retry (WR24). Status 17 means another app opened in between: the launch starts over once, clock step included.
6. **The app starts.** It checks the argument, its freshness and the night window. It checks that TIM1 is free, starts the carrier at the next UTC second, and keys every second.
7. **Status.** The manager puts a watch status in its state and sends `focus_remote` to the clicking tab. The page shows "Clock set, within N ms of your Mac", a countdown to the next minute, the time left, the live screen and "Stop sending".
8. **The owner** holds the watch's receive button and rests it in the guide's placement. GET with today's date usually comes after 2-10 minutes (fact 12).
9. **End.** The owner presses Back, or "Stop sending", which sends Back. The cap, midnight, a clock jump or the leap-second guard can also end the session. The app runs its one stop path and exits. The manager's 2-second check sees no app open and ends the status.

### The Time Code

The core encodes one frame per UTC minute, as 60 symbols: 0, 1 or marker (facts 1, 2).

- **Calendar** (`core/calendar.c`).
  - Days since 2000-01-01, day of year, weekday and leap year, for 2000-2099, with whole numbers only.
  - Within that range a leap year is any year divisible by 4. The century rule would never be exercised before 2100, so the code says so, and nothing transmits outside 2026-2099 (WR11).
  - The encoder's calendar counts days from the date. The test decoder walks month lengths instead (decision 3, W1), so the two can't share a mistake.
- **DST** (`core/dst.c`). One function, `wwvb_dst_bits(utc_date)`, citing 15 U.S.C. 260a and NIST's description (fact 3).
  - Bit 57 is 1 from the second Sunday of March up to, but not including, the first Sunday of November, by UTC date.
  - Bit 58 is the same, with both dates one day later.
  - A change of law means replacing this one function and its tests. A permanent-DST bill passed the House on 2026-07-14 and is pending in the Senate.
- **Frame** (`core/frame.c`). It takes the UTC minute plus flags (DUT1 sign and size, leap-second warning, DST, leap year) as inputs, so tests can pass NIST's own flags.
  - The release path computes the flags from the date: DST from `dst.c`, leap year from the year, leap-second warning 0, DUT1 +0.0.
  - Markers at 0, 9, 19, 29, 39, 49 and 59. Always-zero bits stay zero. BCD weights as fact 2 gives them.
- **Golden vectors**, typed from NIST's documents into the tests, with the flags each document shows:
  - SP 432 figure: 2001, day 258, 18:42 UTC, DUT1 -0.7, leap 0, warning 0, DST 00. The symbols are `M10000010M`, `000101000M`, `001000101M`, `100000010M`, `011100000M`, `000100000M`.
  - Enhanced format, Table 10: 2012-07-04 17:30 UTC, DUT1 +0.4, leap 1, warning 0, DST 11. The symbols are `M01100000M`, `000100111M`, `000101000M`, `011000101M`, `010000001M`, `001001011M`.
  - The SP 432 figure's DST bits don't follow the date (fact 4). The test passes them as given and doesn't check them against the rule.
- **Schedule** (`core/schedule.c`). From a reading of the Flipper's clock and D, it gives the current UTC second and minute, the symbol for that second, and the two edge offsets: carrier off at the second's start, on again after 200, 500 or 800 ms.
  - It handles the start in mid-minute (WR10), minute, hour, day and year rollovers, and day 365 or 366.
  - It works in whole milliseconds, with D split by floor division and floor modulo, so negative offsets round the same way as positive ones.
- **Session rules** (`core/session.c`). Given the session's state and the latest reading, it decides on stop reasons and sounds.
  - Stop reasons: cap (20 minutes from the first carrier), midnight by the Flipper's clock, the last minute of 30 June or 31 December UTC (WR11), a clock jump (WR8), the year leaving 2026-2099, the owner's stop, and the exit signal.
  - Sounds: the minute tone at second 0, the tick otherwise, the warning a minute before the cap, the end tone, and nothing when muted. At most one a second.
- **Texts** (`core/texts.c`). Every screen text, so word-for-word tests and the fit test (27 characters a line in the small font) run on the Mac.

### The Time Hand-over

```
argument = "wwvb1," d "," t [ "," carrier ]   ; the carrier field only in the DEBUG build
d        = "0" / [ "-" ] nonzero *7DIGIT       ; milliseconds, |d| <= 50,401,000 (14 h + 1 s)
t        = "0" / nonzero *9DIGIT               ; whole seconds since 2000-01-01 on the Flipper's clock
carrier  = "c1065" / "c1066"                   ; ARR of the closed set (decision 4)
nonzero  = "1" / "2" / "3" / "4" / "5" / "6" / "7" / "8" / "9"
```

- **What the parser refuses:** no `+`, no leading zeros, no spaces, nothing after the last field. At most 40 characters in all. A missing argument (NULL), an empty one and anything else are refused too. The argument never begins with `RPC`, which the firmware refuses or replaces (fact 36).
- **Freshness:** the app reads the clock once at the start. The hand-over is fresh if that reading minus T is between 0 and 30 s. StartApp may take up to 15 s to load an app.
- **Range of D:** the Mac's zone offset lies between -12 h and +14 h, and the lag within ±1 s.
- **What the app shows for each refusal** (WR6):
  - no argument: how to start a sync;
  - malformed: "The start command was garbled";
  - another version: the reinstall text (WR26);
  - stale: "The time from the Mac is too old".

  The coil never starts in any of them.
- **One source of truth.** `core/contract.h` holds:
  - the version tag, the cap, the freshness window, the bound on D, the night window and the carrier set;
  - a table of examples, valid and invalid, with made-up offsets: +05:45, -03:30, -09:45, ±14:00 and 0.

  A Go test in the manager parses that header. It checks that the Go formatter gives exactly the valid examples, never one of the invalid ones, and that the Go constants match the header's. A second Go test checks that the formatter never writes the carrier field (decision 4).
- **Privacy.** The manager never logs the argument, and no test or fixture holds a US whole-hour offset (decision 18).

### Setting and Checking the Clock

This lives in the manager (`internal/device/clock.go`), with the RPC calls in `internal/session/requests.go`. It runs while keys are paused and the screen stream is stopped (fact 38).

1. **One reading.** The attempt reads the Mac's wall clock, its monotonic clock and the zone once. If wall time and monotonic time disagree by more than 5 ms at the end of the attempt, the Mac's clock was stepped, and the attempt doesn't count.
2. **Round trips.** Ten Ping requests give the shortest round trip and the spread. If the shortest is over 20 ms, the attempt fails as "USB too slow".
3. **Set.** The target is the next local second at least 300 ms away. The manager sends SetDateTime so that it arrives at that second: at the target minus half the shortest round trip.
   - The fields are checked first: year 2000-2099, and the weekday with Monday as 1 and Sunday as 7. Go's Sunday is 0 (fact 35).
   - A Go test proves that no field can overflow its protobuf type.
4. **Check.** The manager polls GetDateTime around the next three second edges. Each reply gives a whole second, read at some moment between the request's send and its reply.
   - Two replies that straddle an edge bracket it. The brackets of several edges, shifted by whole seconds, are intersected.
   - The polls are spaced so that their phase against the edge differs each time. A single edge then narrows to about one round trip, and three edges to less.
   - The result is the lag e (the Flipper's edge minus the Mac's) and its uncertainty u, half the bracket's width.
5. **Decide.** Pass when |e| ≤ 20 ms and u ≤ 10 ms. Otherwise retry, moving the send time by -e, up to four attempts in all. That takes about 3 s each, and about 12 s at most (WR2).
   - If e stays the same over two attempts, the set doesn't restart the fraction (fact 27). The manager then keeps the nearest second, stops retrying and passes e on (decision 8).
6. **Hand-over.** D is the zone offset minus e, rounded to a millisecond. T is the Flipper's clock reading now: the value it was set to, plus the time since, minus e.
7. **Restore.** The screen stream and keys come back, and only then the start or a message.

The fake Flipper gets a fake RTC (`internal/fakeflipper/rtc.go`), with no goroutines, so it is safe in synctest.

- It keeps an offset from the bubble's clock, and stores SetDateTime's fields unchecked, as the firmware does.
- GetDateTime returns whole seconds.
- By default a set restarts the second's phase. A switch keeps the old phase instead (decision 8).
- It takes lists of delays for each request and reply: unequal and jittery. It can hold a reply behind a screen frame, stall the port for 10 ms during the set, or jump the clock during the check.
- Its defaults are marked "likely" until M1d replaces them with measurements.

### Keying the Carrier

**Start** (glue, `flipper/carrier.c`). The order is fixed, and the fake TIM1 refuses any other:

1. If TIM1's bus is already enabled, another app or service is using it. The app shows "The 125 kHz coil is busy" and sends nothing (fact 23).
2. `furi_hal_rfid_tim_read_start` with the request that gives the chosen count. Then at once `furi_hal_rfid_tim_read_pause`, then `furi_hal_rfid_set_read_period` and `furi_hal_rfid_set_read_pulse` with whole counts, then a read-back of ARR and the compare value (decision 4).
3. The keying thread starts. It switches the carrier on (`tim_read_continue`) only at the first scheduled edge.

**The keying thread** (`flipper/keying.c`, priority High; decision 9):

- **Anchor.**
  - Each second, while the carrier is steady, the thread reads the RTC's sub-second, time and date registers in that order, inside one critical section (fact 29).
  - It pairs each read with the tick count and the cycle counter that the firmware already runs for its microsecond delays. Several reads at different tick phases give the moment the RTC's second began, in tick time, to within about 1 ms. The sub-second register's 3.9 ms steps are narrowed by the vernier between 1 ms and 3.906 ms.
  - It never waits inside a critical section (fact 32).
- **Jump check** (WR8). The new anchor must be the last one plus one second, within 50 ms, and the clock's reading must have moved by exactly one second. Otherwise it stops with "The Flipper's clock changed".
- **Edges.** The core turns the anchor, D and the clock's reading into the next two edges. The thread waits for each edge with `furi_thread_flags_wait` and a timeout counted to the edge's tick, so a stop flag wakes it at once.
  - A deadline that has already passed counts as a missed edge. The debug screen shows it. A missed edge is never made up late, and three in a row stop the session.
  - The tick is 32 bits and wraps after about 49.7 days. All tick arithmetic is wrap-safe, and the tests start near the wrap (fact 31).
- **Keying** is MOE off and on (pause and continue). The counter keeps running, so the carrier's phase continues across each gap (fact 22).
  - While MOE is off, the pin isn't driven and likely floats. That is the firmware's own way of gating this field. If D1 shows ringing or a weak drop, keying with the pin held low (OSSI) is a rung (decision 20).
  - The carrier is keyed fully off. That is a deeper drop than WWVB's 17 dB, and AM receivers detect it all the same (likely, checked in D1).
- **Events to the UI thread**, through a message queue that never blocks the keying thread: each second's symbol, the stop reason and the worst lateness.

**Stop** (`flipper/carrier.c`, one function, called exactly once on every exit). It runs pause, the loop pin back to analog (if used), `furi_hal_rfid_tim_read_stop` once, `furi_hal_rfid_pins_reset`, and the backlight back to auto.

- The paths that call it: Back (short or long), the page's Stop (Back), the cap, midnight, a clock jump, the leap-second guard, the year range, three missed edges, the exit signal from `loader close` (a signal callback set with `furi_thread_set_signal_callback`; fact 37), and any error after the start.
- The fake TIM1 fails a test that exits without exactly one stop and one pins reset.

### The App: Screens, Keys and Sounds

- **Idle**, with no valid hand-over, the menu start included:
  - "Start a sync from the Mac: click Set my watch in the manager page." Or the refusal text (WR6).
  - Down opens the guide. Back exits.
  - In a build with the wire loop, the emitter choice sits here, never on the sending screen.
- **Sending:**
  - the seconds to the next minute in large digits;
  - the minute being sent, in the Flipper's local time;
  - the minutes left, the mute state, and "Start your watch's receive now";
  - the backlight kept on.

  Back stops. OK mutes or unmutes. Down shows the guide while the carrier keeps going.
- **Ended:**
  - the reason, in plain words: the owner's stop, 20 minutes up, midnight, the clock changed, or the coil busy;
  - "If your watch shows GET with today's date, it is set." Back exits.
- **Guide:** pages of text on the same ViewPort, turned with Up and Down, with no text box or widget, so no extra fakes are needed. Every page passes the fit test.
- **Sounds:** a short click each second and a higher, longer tone at second 0. A two-tone warning a minute before the cap, and a falling tone at the end.
  - They follow the Flipper's volume and silent mode (fact 34). They come only from the UI thread, at most one a second.
  - Mute lasts for the session only (owner question 10).
- **DEBUG build** (`make fap DEBUG=1`, used in D1):
  - state, stop reason, ARR and compare value, time left;
  - UTC minute and second, and the DST and leap flags;
  - the worst edge lateness and the missed edges since the start;
  - TIM1's state at the start, and the free heap.

  It shows no local time (decision 14). It also accepts the carrier field (decision 4).

### The Manager

- **Known app.** `internal/device/apps.go` gets `"Tools/set_my_watch.fap": {Name: "Set My Watch", NeedsTime: true}` (owner question 2).
  - A Go test reads `flipper-apps/*/application.fam`. It checks that each app's appid, category and name match the known app's path and Name. The comparison ignores case, the way the open-app check does (fact 39).
- **Launch** (`internal/device/launch.go`) for a `NeedsTime` app:
  - the WR25 checks before `begin`;
  - the new question for itself (WR1);
  - the new steps `setting_clock` and `checking_clock` between closing and starting;
  - StartApp with the hand-over;
  - for status 16, the firmware comparison with the pin, then the memory check, never `loadInConsole`;
  - for status 17, one restart of the whole launch.
- **Unlisted app.** `launch` with a path that isn't in the list gives `app_missing` at once, where today `Tab.start` is silent (fact 39).
- **Watch status** in `State`: `watch: {started, latest_end, match_ms, uncertainty_ms}`, with UTC instants as text and durations in milliseconds.
  - `latest_end` is StartApp's send time + 15 s + 20 min + 1 s, whether or not the reply came. So the page never shows the end before the app's own (contract.h).
  - The Service holds the status, so it survives a page reload, a second tab and a reconnect.
  - It ends when `latest_end` passes, when the 2-second check finds no app open, or when another app is open. `clone()` copies the new field.
  - A connect while Set My Watch runs leaves it alone: no close, no restart.
- **Messages** (`internal/device/messages.go`, with word-for-word tests). The texts are drafts. M2 and M3 settle them.

| Code | When | Text (draft) |
|---|---|---|
| `app_missing` (watch wording) | the watch app isn't listed, or status 15 | "Set My Watch isn't installed on the Flipper. Install it as the setup guide says, then click Set my watch again." |
| `watch_firmware` | status 16, and the Flipper's firmware isn't 1.5.1 | "Set My Watch is built for firmware 1.5.1, and this Flipper has {version}. It can't start until the project supports {version}." |
| `no_memory` (watch wording) | status 16, and the memory check finds too little | "The Flipper is short of memory. Restart it, then click Set my watch again." |
| `start_failed` (watch wording) | status 16, any other cause | "The Flipper couldn't start Set My Watch. Restart it and try again. If it repeats, install the app again." |
| `clock_unconfirmed` | four attempts without a pass | "The Flipper's clock couldn't be matched to your Mac's closely enough. Nothing was sent. Try again in a minute." |
| `night` | WR23 | "Radio clocks listen for the real time signal from midnight to 5 a.m., so Set my watch is off from about 20 minutes before midnight until 5 a.m." |
| `bad_date` | the Mac's date is outside 2026-2099 | "Your Mac's date looks wrong. Check it in System Settings, then try again." |
| `locked` (watch wording) | locked Flipper | "The Flipper is locked. Press Back three times on the live screen to unlock it, then click Set my watch again." |
| `launch_interrupted` (two watch variants) | the connection drops before StartApp, or after it | "Nothing was sent." / "If the Flipper's screen shows it sending, start your watch's receive. Otherwise click Set my watch again." |
| `watch_ended` | the status ends without Stop from this page | "Set My Watch isn't running any more. If your watch didn't show GET when its receive ended, click Set my watch again." |
| (start event) | after StartApp succeeds | "Clock set, within {N} ms of your Mac. Hold your watch's receive button until RC or RCVD flashes, then rest it as the guide shows. If the Flipper's screen says it refused, do what it says." |

- **Page** (`web/src/watch.ts`, new).
  - The "Set my watch" button sits beside "Show SD card in Finder". It is disabled while a launch runs.
  - The status panel shows the match, the countdown to the next minute (60 minus the seconds of `Date.now()`, the same in every zone, since all zone offsets are whole minutes) and the time left. It also shows "Stop sending", which sends Back and takes the focus.
  - The texts for each code are in `web/src/messages.ts`. If D1 yields a placement drawing, it is an SVG file shown with an `img` element, as `web/src/icon.svg` is.
- **Probe** (`cmd/probe`, decision 17). It prints only round trips and bracket widths, never D, a clock reading or the argument. It has three flags:
  - `-clock`: read-only. Round trips with the stream on and off, and the next edges bracketed.
  - `-watch`: option B. It measures D without a set, then starts Set My Watch with RPC StartApp.
  - `-set`: sets the clock. Used only in M1d, with its own OK.
- **devfake** (`cmd/devfake`). A fake Set My Watch takes the argument and shows a sending screen. Controls end it, refuse it, or jump the fake clock. devfake always injects a made-up zone offset, never the Mac's (decision 18).

### Transmit Rules

These follow from Part 15 (facts 46-48). Each is a requirement or a decision above, and each is in `docs/setup.md`:

1. Send only on demand, in a session that the owner started and attends (WR9).
2. Never between midnight and 5 a.m. (WR23).
3. At most 20 minutes, and stop once the watch shows GET (WR13).
4. The least field that works: the farthest reliable placement, or the loop's largest working resistor (decision 6).
5. The correct time only. A wrong time only in D1, under decision 13.
6. Only the closed set of carriers, at 50% duty (decision 4).
7. Other radio clocks out of the room, and farther than ten times the reach measured in D1.
8. On any report that another clock was affected, stop, and don't send again until the cause is found. The guide has a section "If another clock was affected".
9. The docs say: personal use; an unlicensed transmitter under Part 15, coupling by induction; never measured. They make no claim of compliance or certification.

### Budgets

| Timing (Flipper side, per edge) | Bound | How it is known |
|---|---|---|
| Clock check uncertainty at the start | ≤ 10 ms | measured at every sync (WR2) |
| RTC drift from the Mac over 20 minutes | ≤ 24 ms at 20 ppm | M1d measures it |
| Anchor of the RTC's second in tick time | ≤ 2 ms | fake tests with a ppm difference; D1 |
| Tick resolution | ≤ 1 ms | by design |
| Lateness of the wake-up | ≤ 5 ms (aim ≤ 3) | DEBUG screen in D1 |
| **Total** | **≤ about 40 ms** | Acceptance Criteria |
| The watch's own receiver delay | 20-100 ms (fact 8) | the same as with the real station; judged by eye |

| Memory | Budget |
|---|---|
| Main thread stack (manifest) | 2 KB |
| Keying thread stack | 1 KB |
| Frame, schedule and session state | under 1 KB |
| ViewPort, queue and texts | under 2 KB |
| **Total** | **under 8 KB**. D2 compares the free heap before and after in the same state |

### Layout, Gate and SDK Pin

```
flipper-apps/
  README.md             the folder's rules: app folders and allowed files
  sdk.mk                firmware 1.5.1, API 88.2, URL, SHA-256, ufbt 0.2.6
  sd_card_reader/       moved from flipper-app/ with git mv (G2), unchanged inside
  set_my_watch/
    application.fam     appid set_my_watch, name "Set My Watch", category Tools
    Makefile            check, fap, install, property, mutants
    README.md           state, tests, build, "What only the Flipper can show"
    core/               calendar, dst, frame, schedule, handover, session, texts, contract.h
    flipper/            app, carrier, keying, rtc_read, screens, sounds
    tests/              copied harness, fakes, decoder/, mutants/, test files
```

- **What sits in `flipper-apps/`:** each entry is an app folder or one of the allowed files (`README.md`, `sdk.mk`).
  - An app folder's name matches `^[a-z0-9_]+$` and equals the appid in its `application.fam`. It holds a `Makefile`.
  - The gate refuses symlinks, submodules, other names, and folders whose names differ only in case. It also refuses any path under the old `flipper-app/`.
  - Every message names the folder.
- **The gate's runs:** `make check` in each app folder in turn, each with a 5-minute limit. A timeout kills make's whole process group.
- **SDK:** `make sdk` (both Makefiles include `../sdk.mk`) downloads the zip with `curl --fail` to a temporary name in the cache and compares its SHA-256 with the pinned value.
  - On a match it renames the file. Otherwise it deletes the file and stops with "The file differs from the pinned SDK. Don't change the hash."
  - It deploys with `ufbt update --hw-target f7 --local <zip>` into `UFBT_HOME` in the cache, and writes a stamp.
  - `make fap` checks the stamp, the SDK's `components.json` (1.5.1, f7) and the API line before it builds.
  - `make check` never needs the SDK, ufbt or the network. Its self-test proves that the hash check refuses a wrong file and accepts the right one, using a small text sample.
- **Install:** `make install` builds, then copies and starts the app with no argument through the pinned ufbt, with the manager stopped. The start shows the refusal screen, a free check of WR6.

### System-Wide Impact

- **Interaction graph.**
  - Page click → `launch` → device.Tab → connection.launch → WR25 checks → lock and open-app checks → question and close (console) → clock set and check (RPC session, with keys paused and the screen stream stopped) → StartApp (RPC) → the loader starts the FAP → the app's UI and keying threads → TIM1 → coil.
  - In parallel, the manager's 2-second open-app check keeps the watch status alive or ends it. The screen stream mirrors the Flipper's screen into the page.
- **Error propagation.**
  - RPC errors in the clock step end the attempt, and after four attempts the launch ends with `clock_unconfirmed`. ERROR_DECODE closes the session (fact 35), which the session layer reports as lost. The fields are checked first, so it can't happen.
  - StartApp statuses map to the messages above.
  - In the app, every failure after the TIM1 start goes through the one stop path. Before the start, failures only show text.
- **State lifecycle.**
  - The Flipper's clock is changed by the set, and stays changed, deliberately, after a failed check too. The next attempt sets it again.
  - The watch status lives only in the manager's memory. A manager restart loses it, while the app keeps sending until the cap. The page then shows only the live screen.
  - TIM1 is released on every exit path, and the fake proves it.
  - No file is written on the Flipper in V1. The loop's emitter choice, if built, is the only stored setting.
- **API surface parity.**
  - Every start of Set My Watch from the page, by the button or from the app list, takes the same `NeedsTime` path.
  - Starts from the Flipper's menu or the console get no hand-over and send nothing (WR6).
  - qFlipper, the phone app and the console's `date` can set the Flipper's clock during a session (fact 33). The app detects it (WR8), and the checklist asks for them to be closed (WR16).
- **Integration scenarios** (each a test, not only unit tests):
  1. Fake Flipper with RTC delays and a fake watch app. A click with NFC open → question → yes → close → set and check → start. The argument parses in the C parser's example table, and the page shows the countdown from the instants.
  2. The click at 23:45 local in a made-up zone, with NFC open: the night message, no question, no `loader close`, no SetDateTime.
  3. Status 16 with a firmware version other than 1.5.1: the firmware message, and the console sees no `loader open`.
  4. Set My Watch already open, then the page reloads mid-session: the question, the restart, and after the reload the same status and countdown.
  5. In the C glue's fakes: a 20-minute session with a 500 ppm tick-to-RTC difference, a clock jump at minute 7, and Back at a random tick. The decoder reads the timeline, and every edge lies within one tick plus one anchor error of its instant, up to the jump. Then exactly one stop and one pins reset.

## Implementation Units

Every unit is test-first: write the test, watch it fail, then write the code, and log each red-green cycle. The prerequisites are G1-G4. The watch app's units are W1-W9, and the manager's M1-M4. The device steps are M1d and D1-D3, run only by the coordinating session, each with the owner's OK for its kind of step (decision 16). W8, W9, D1b and D1c are built or run only if D1 shows a need.

### Phase 0: before building (no new code)

**S0. Facts and safety copies.** S0.1-S0.5 under Before Building. S0.1 comes first, because a restart may empty the temporary folder that holds the only SDK copy.

### Phase 1: room for a second app (no device)

**G1. The gate fails closed (commit A)**
- Goal: no app folder can be skipped by the commit checks, on any branch that has this commit (decision 2).
- Files: `internal/gate/code.go`, `internal/gate/code_test.go`, `cmd/gate/main_test.go`.
- Test scenarios:
  - A staged `flipper-apps/x/application.fam`, or any `application.fam` outside `flipper-app/`, is refused, and the message names the folder.
  - `flipper-app/application.fam` is checked as today. A tree with no `application.fam` still runs no make (`TestCheckCodeLeavesOutATreeWithoutTheApp` stays).
  - Unstaged changes under `internal/gate/` or `cmd/gate/` refuse the commit. The hook runs the gate's source from the work folder (fact 43), so an unstaged edit would check the commit with code that isn't committed.
- Verification: `go test -race ./internal/gate ./cmd/gate` at 98% or more. After the merge, `go run ./cmd/gate install` and `go test -count=1 -run ChecksAreOn ./internal/gate` from the main work folder.

**G2. One folder per app, and the reader moves (commit B)**
- Goal: the gate checks every `flipper-apps/<appid>/`, and the SD reader moves there in the same commit, unchanged inside.
- Files:
  - `internal/gate/code.go`, `internal/gate/gate.go`, `internal/gate/app_test.go`, `cmd/gate/main_test.go`;
  - `git mv flipper-app flipper-apps/sd_card_reader`;
  - `flipper-apps/README.md`, `.gitignore` (`/flipper-apps/*/build/`);
  - the reader's README links (`../../docs/...`);
  - `README.md`, `docs/setup.md`, `docs/development.md`: paths, the anchor `#the-flipper-apps-c-code`, the 5-minute limit where it still says a minute, and the per-app order.
- Test scenarios, one per rule:
  - an app folder's name and its appid must match;
  - each app folder needs a `Makefile`, and the existing `GNUmakefile` and `makefile` rules apply per app;
  - symlinks, submodules, other names and case twins under `flipper-apps/` are refused, and `TestPreCommitAcceptsNamesThatDifferOnlyInCase` still holds for other folders;
  - any path under `flipper-app/` is refused;
  - two apps run in name order, each with its own limit;
  - a timeout kills make's process group;
  - every message names the folder.
- Verification:
  - `make -C flipper-apps/sd_card_reader check`: all 485 mistakes caught, 100% coverage. Timed three times against S0.2.
  - `make fap` builds a `.fap` with the same SHA-256 as S0.2's. If it differs, find why before anything else. A reinstall waits for the owner's OK and gets an MD5 check.
  - A fresh clone passes `make check` without the SDK.

**G3. The SDK pin**
- Goal: the SDK is fetched, checked against its SHA-256 and deployed by one target, from a cache outside temporary folders (decision 15, WR22).
- Files: `flipper-apps/sdk.mk`; the reader's `Makefile` (`include ../sdk.mk`, targets `sdk`, `fap`, `install`); `flipper-apps/sd_card_reader/tests/sdk_selftest.sh`; `docs/development.md` (make sdk, the pinned ufbt, offline use, how to pin a new release).
- Test scenarios (in `make check`, without network):
  - the checker refuses a wrong file and accepts the right one, on a small text sample with its own known hash;
  - the pinned value is 64 lowercase hex digits;
  - `make fap` stops when the stamp, `components.json` or the API line doesn't match.

  The hash variable's name avoids the words key, token and secret.
- Verification:
  - `make -C flipper-apps/sd_card_reader sdk fap`, once from S0.1's cache with the network off, and once with the network on.
  - The ufbt version and the toolchain's hash are recorded in `docs/development.md`, together with the Xcode and LLVM versions.

**G4. One harness kit, copied per app**
- Goal: the generic parts of the reader's harness live in `tests/kit/` and `tests/kit.mk`, which each app copies byte for byte (decision 2).
  - The generic parts: `check.h`, `run.c`, the self-test, the probes, `coverage.awk`, `mutant.sh`, the arm stand-ins and the generic rules.
- Files: `flipper-apps/sd_card_reader/tests/kit/`, `tests/kit.mk`, the reader's `Makefile`, and `internal/gate/kit_test.go`.
- Test scenarios:
  - the Go test fails when two apps' kit files differ, or when an app's `Makefile` doesn't include `tests/kit.mk`;
  - `check` must not be a hand-written rule outside the kit;
  - the mutant runner first proves that an unpatched copy passes;
  - a hung mutant stops at its limit.
- Verification: the reader's 485 mistakes are still caught, coverage is unchanged, and the `.fap` hash still matches.

### Phase 2: the first slice (no device)

**W1. The test decoder, written separately**
- Goal: a decoder that can catch the encoder's mistakes (decision 3).
  - A different helper session writes it, test-first, from NIST SP 432, SP 250-67 and the Enhanced format only. That session never reads `core/`.
  - It walks month lengths and counts Sundays, where the encoder counts days.
- Files: `flipper-apps/set_my_watch/tests/decoder/decoder.c`, `decoder.h`, `decoder_test.c`. This unit also starts the app folder: `application.fam`, `Makefile` and the kit copied from G4.
- Test scenarios:
  - NIST's two worked frames decode to their stated minute and flags.
  - Refused: a moved marker; a non-zero always-zero bit; a BCD digit above 9; a minute of 60; a day of 0 or past the year's end; a DUT1 sign other than 101 or 010.
  - Low pulses are classed as 0.2, 0.5 and 0.8 s within ±2 ms of the timeline.
  - A start in mid-minute is decoded from the next full frame.
  - Two frames in a row must differ by exactly one minute.
- Verification: `make test` greps that nothing under `tests/decoder/` includes a `core/` header.

**W2. Calendar and DST**
- Goal: whole-number calendar for 2000-2099 and the DST rule in one function (The Time Code).
- Files: `core/calendar.c`, `calendar.h`, `core/dst.c`, `dst.h`, and their tests.
- Test scenarios:
  - Known weekdays: 2000-01-01 was a Saturday and 2026-12-18 is a Friday.
  - The DST anchors 2026 8 March and 1 November; 2027 14 March and 7 November; 2028 12 March and 5 November; 2099 8 March and 1 November.
  - Day 366 in leap years. The year-4 rule, with a comment on why there is no century rule.
  - In `make check`, the boundary frames of every year 2026-2099, decoded by W1 and about a thousand frames in all:
    - the last minute before and the first minute after each change of bit 57 and of bit 58;
    - 28 February, 29 February and 1 March of every leap year;
    - 31 December to 1 January.
  - `make property` checks every minute from 2000 to 2099 against the decoder: 52,596,000 frames, the core only, with DST checked from 2007. It runs before every commit that touches calendar or DST code, and the commit message says it passed. Both run times go in the app's README.
- Mutants: a wrong day count in a month; the Sunday search off by one week; bit 58 without its extra day; bits 57 and 58 swapped; leap year from the wrong year.

**W3. The frame encoder**
- Goal: the 60 symbols of a UTC minute, flags as inputs (The Time Code).
- Files: `core/frame.c`, `frame.h`, `tests/frame_test.c`.
- Test scenarios:
  - Both NIST vectors, symbol for symbol, with their own flags.
  - Every marker and every always-zero bit, for every minute of a sample day.
  - The release flags from the date.
  - A round trip through W1's decoder for the boundary frames.
- Mutants: a wrong BCD weight; a moved marker; a zero bit set; the DUT1 sign swapped; bit 55 from the wrong year; bit 56 set; a wrong minute after second 59.

**W4. The hand-over parser and the contract**
- Goal: the strict parser and `core/contract.h` with the shared constants and examples (The Time Hand-over).
- Files: `core/handover.c`, `handover.h`, `core/contract.h`, `tests/handover_test.c`.
- Test scenarios:
  - Every example row, valid and invalid.
  - NULL and empty arguments.
  - Each grammar rule on its own: `+`, a leading zero, a space, a trailing comma, an extra field.
  - The `RPC` prefix.
  - D at its bounds and one past them.
  - Freshness at -1, 0, 30 and 31 s.
  - The carrier field, accepted only in the DEBUG build and only from the closed set.
  - Random strings are never accepted unless the grammar allows them.
- Mutants: a leading zero accepted; `+` accepted; freshness one second off; `c1067` accepted; the carrier field accepted in the release build; a malformed or stale hand-over accepted.

**W5. Schedule and session rules**
- Goal: from a clock reading and D, the edges, the stop reasons and the sounds (The Time Code).
- Files: `core/schedule.c`, `schedule.h`, `core/session.c`, `session.h`, `core/texts.c`, `texts.h`, and their tests.
- Test scenarios:
  - The first edge after a start in mid-minute.
  - Negative and positive D, with millisecond parts.
  - Minute, hour, day and year rollovers.
  - The cap at exactly 20 minutes from the first carrier, and the warning at 19.
  - The stop at 00:00 by the Flipper's clock, and the refusal to start from 00:00 to 05:00.
  - The leap-second guard on 30 June and 31 December, and the year range.
  - The jump check at ±50 ms, unaffected by a 500 ppm difference.
  - At most one sound a second, the minute tone instead of the tick at second 0, and none when muted.
  - Every text fits its line (27 characters in the small font).
- Mutants: the start in mid-minute one second off; the cap one second off; the jump limit doubled; the tick and the minute tone in the same second; midnight by UTC instead of the Flipper's clock.

**W6. The glue, first slice**
- Goal: the smallest app that can set the watch: the hand-over, the TIM1 checks, keying from the RTC, the refusal and DEBUG screens, Back, the exit signal and the cap (decision 17).
  - Before any glue code, the README's section "What only the Flipper can show" is written. It lists what the fakes can't prove, and which device step checks each item.
- Files: `flipper/app.c`, `carrier.c`, `keying.c`, `rtc_read.c`, `screens.c`; `tests/fake_sdk/` (`furi`, `furi_hal_rfid`, `furi_hal_rtc`, `furi_hal_bus`, `gui`, `notification`, `input`, the LL RTC inlines); and `tests/glue_test.c`.
- The fakes refuse every misuse (Test and Coverage Strategy). Among them:
  - one clock in microseconds, with the tick and the RTC apart by a ppm value that isn't zero by default;
  - the sub-second, time and date read rules;
  - waits inside a critical section;
  - TIM1 started twice, stopped twice, or started while busy, and any `furi_hal_pwm` call;
  - notifications from the keying thread, or a full queue;
  - an exit without exactly one stop and one pins reset.
- Test scenarios:
  - Integration scenario 5 (System-Wide Impact).
  - Every stop path.
  - The start order and the read-back.
  - TIM1 busy.
  - A NULL argument sends nothing.
  - `loader close` reaches the signal callback.
  - Back as Press, Short, Release; as Press, Long, Repeat, Release; and as the page sends it, with no time between the three events.
  - The tick near its wrap.
- Mutants, named `glue-*` so the runner builds the glue:
  - no TIM1 busy check; a second start; no pins reset; pause and continue swapped;
  - the sub-second register read alone, or outside the critical section; no re-anchor to the RTC;
  - a missed edge made up late; Long Back unbound; no signal callback;
  - a notification from the keying thread; a transmission with a NULL argument.
- Verification:
  - `make check`: 100%, all mistakes caught, and the 32-bit check. The check fails on float helpers (`__aeabi_f*`, `__aeabi_d*`) in the core and the glue, and builds with `-Wredundant-decls`.
  - `make fap` and `make fap DEBUG=1` for both apps.

**M1. The manager's clock, hand-over and probe**
- Goal: Ping, GetDateTime and SetDateTime in the session; the set and check of Setting and Checking the Clock; the hand-over formatter tied to `contract.h`; and the probe's three flags (decision 17).
- Files:
  - `internal/session/requests.go`, `requests_test.go`;
  - `internal/device/clock.go`, `clock_test.go`;
  - `internal/device/handover.go`, `handover_test.go`, `contract_test.go`;
  - `internal/fakeflipper/rtc.go`, `rtc_test.go`, wired into `session.go`;
  - `cmd/probe/main.go`, `main_test.go`.
- Test scenarios:
  - **The set:** Sunday is sent as 7. The year stays within 2000-2099. No field can overflow. Timestamps are taken after the write returns.
  - **Stream and keys:** the stream is stopped and keys paused during timing, and both are restored before any message.
  - **Brackets:** asymmetric and jittery delays give the right lag within the reported uncertainty.
  - **Retries:** four attempts, then `clock_unconfirmed`.
  - **Other cases:**
    - a Mac clock step voids an attempt;
    - in the fake's keep-phase mode, the nearest second and the measured lag are passed on (decision 8);
    - a reply held behind a screen frame;
    - a 10 ms port stall during the set.
  - **Zones:** they are injected, and `TestMain` sets `time.Local` to a made-up zone. The offsets are +05:45, -03:30, -09:45, +14:00, -12:00 and 0, crossing 00:00 UTC. The bubble moves to a made-up instant before each scenario, and 1999 and 2100 have their own tests.
  - **The formatter** gives exactly `contract.h`'s valid examples, and never writes the carrier field.
  - **The probe:** no SetDateTime without `-set`, and no StartApp without `-watch`. Its output holds no clock field, D or argument.
- Verification: `go test -race ./...` at 98% or more per package. The clock code waits on timers and never spins on `time.Now()`.

### Phase 3: on the device, first time (each kind of step needs the owner's OK)

**M1d. Measure the Flipper's clock**
- Needs: the OK to set the Flipper's clock (decision 16, step 2), and a fresh backup. The manager is stopped.
- Steps:
  1. `go run ./cmd/probe -clock`: 50 round trips with the screen stream on and 50 with it off, then the edge's bracket width.
  2. With the OK, `-set`, then `-clock`: does the edge land on the target second, within the bracket? That answers fact 27.
  3. After 20 minutes, `-clock` again, read-only: the drift in ppm.
  4. The clock is left correct.
- Records: round trips (shortest, median, longest) with and without the stream; bracket widths; whether the set realigns; drift in ppm. No clock values.
- Updates: the fake RTC's defaults, WR2's bounds, and which branch of decision 8 applies.

**D1. Go/no-go with the watch**
- Needs:
  - OKs for installing the app (DEBUG build) and for transmitting with the coil and in the tin (decision 16, steps 1, 3, 4);
  - a fresh backup;
  - S0.3-S0.5 done; W1-W6, M1 and M1d done;
  - other radio clocks out of the room and at least 5 m away, never just behind a shared wall;
  - NIST's WWVB status page checked for an outage that day.
- **Sittings** (owner question 6): at most three full receives each, with 10 minutes of light for the watch after each. Sitting 1: the level screens, then the proof. Later sittings: the tin if needed, then overload, then reach with and without USB.
- **Attended:** the owner stays within reach. If the owner doesn't answer for 5 minutes, the coordinator stops the app: with the page's Stop while the manager runs, otherwise with the manager stopped and `loader close`. The chosen way is tried once before the first transmission.
- **Placements**, screen-up first (owner question 9). Each record says which side faced up and whether a key could be pressed.
  - P1: the Flipper face up on non-metal spacers, the watch under its back, over the 125 kHz antenna.
  - P2: the watch on edge against the Flipper's back edge.
  - P3: the Flipper face down, the watch face up under the antenna.
  - P4: the watch beside the Flipper's side.

  Each is tried with the watch at 0° and at 90°.
- **Steps:**
  1. The owner changes the watch's time by a few minutes by hand, which clears RCVD.
  2. A control receive without the Flipper at the test spot, within 30 minutes of step 5.
  3. Level screens: the probe's `-watch` starts the app with the release carrier, N = 1,067. Each placement is held at 10 cm, the level read after about 10 s, then the receive cancelled the module's way. At most 12 screens a sitting.
  4. A sweep at the best placement: 30, 15, 8, 4 and 2 cm, then contact. It records where L1 first appears (`d_level`) and whether the level drops or ERR comes up close (overload).
  5. The proof: a full receive with the Flipper at the chosen distance.
  6. Timing: the DEBUG screen's worst lateness and missed edges, after 5 minutes with the page's live screen on and after 5 minutes with it off.
  7. If step 2 succeeded, the proof moves into the steel tin, with its own control first: the watch at least 2 cm from the walls, the Flipper on battery.
  8. Later sittings: reach with and without USB (`d_max`, the farthest distance with a level), and the overload check. If the real station is too strong to measure the reach, owner question 13 applies.
- **Success:** RCVD was cleared before, and after the receive with the Flipper the watch shows RCVD and GET with today's date. Its minute and seconds match the Mac's. Its hour matches too, if the home city shares the Mac's zone. The control failed, or the proof ran in the tin.
- **Stop at once on:** a crash or restart; a stop path that fails; the watch showing a wrong time; another clock affected; the owner unavailable.
- **Decision table** (decision 20):

| Result | Next |
|---|---|
| The proof passes | Record the margins, then the later sittings. W7 and M2-M4 start |
| Levels, but ERR | Farther away; then USB unplugged; then N = 1,066 (DEBUG carrier field); then W9's held-low keying; then W9's exact 60 kHz (D1b) |
| No level at any placement or carrier | The wire loop: W8, then D1c, with its own OK (owner question 8) |
| Edges more than 5 ms late | W9's hardware timing, then D1b |
| The control succeeds and the tin doesn't block it | A wrong-time broadcast, with its own OK, under decision 13 |

- **Records** (WR20), per attempt:
  - the UTC date, the sitting number, the placement code, the side up, the distance and the carrier;
  - USB on or off, the level, the result, and how long the receive took;
  - the control's result, the tin, the lateness, the missed edges.

  No clock times, home city, DST setting, hand-over or photos. The module number only if the owner allows it (owner question 1).

**D1b and D1c (only if needed).** D1b tries the rungs that need W9. D1c connects the loop after W8, with its own OK: the resistor starts at 47 kΩ and steps down to a 330 Ω floor, and the loop is connected only while the app is closed. Both follow D1's records and stop rules.

### Phase 4: the rest, after a pass in D1

**W7. The full app**
- Goal: the release app. It adds the screens, keys, sounds, guide pages and texts of The App: Screens, Keys and Sounds, with the guide built from D1's findings.
- Files: `flipper/screens.c`, `sounds.c`, `guide.c`, `core/texts.c`, and their tests.
- Test scenarios:
  - Every text word for word, and every page passes the fit test.
  - OK toggles mute. Down and Up turn the guide pages while the carrier keeps going.
  - The warning and end tones.
  - The release screen never shows UTC, and the DEBUG screen never shows local time.
  - The backlight is on while sending and back to auto on every exit.
  - Over a fake 20-minute session, no second has two sounds, and every sound comes from the UI thread.
- Mutants: a sound from the keying thread; a mute that doesn't stop the minute tone; the backlight not restored.

**W8. The wire loop (only if D1 shows no level, and the owner says yes to question 8)**
- Goal: PA7 carries TIM1's CH1N through the loop, with the coil off, chosen on the idle screen and stored in `APP_DATA_PATH` (WR17).
- Files: `flipper/emitter.c`, a storage fake, and their tests.
- Test scenarios:
  - `init_ex` only after the start, and PA7 back to analog on every exit.
  - The choice can't change while sending.
  - A stored value that isn't in the closed set falls back to the coil.
  - The coil pin is held low while the loop sends (technical question).

**W9. Ladder rungs (only if D1 needs them)**
- Goal: keying with the pin held low (OSSI), the exact 60 kHz average, and hardware-timed edges, each test-first against the fake TIM1 (decision 20).
  - The average needs ARR preload and a circular DMA table of 1,066, 1,066 and 1,065, on a channel that the firmware leaves free (DMA1 channel 3 or DMA2 channel 4). Its sidebands at ±20 kHz are estimated in the unit's README.
- Verification: as W6, plus D1b.

**M2. Launch with the hand-over**
- Goal: the `NeedsTime` path in The Manager, closing every trap of fact 39 (WR1, WR4, WR24, WR25).
- Files: `internal/device/apps.go`, `launch.go`, `messages.go`, `state.go`, `service.go`, `tabs.go`, and their tests; `internal/device/fam_test.go`.
- Test scenarios:
  - **The checks before anything else:**
    - Integration scenario 2.
    - A click while the list loads waits for it.
    - A Mac date outside 2026-2099 is refused.
    - After a yes, the night check runs again.
  - **When something is open:**
    - The Flipper is locked.
    - Another app is open, and the answer is yes, or no.
    - Set My Watch is open, and is closed and started fresh.
    - The close times out (`cannot_close`).
  - **The start:**
    - Status 15, then the list is read again.
    - Status 16 with another firmware (scenario 3), with low memory, or with any other cause. In every case the console sees no `loader open`.
    - Status 17 starts over once, clock step included.
    - The connection drops before StartApp, or after it.
  - **The status:**
    - It survives a reload and a second tab, and `clone()` copies it.
    - It ends at `latest_end`, or when no app is open.
    - A connect while the app runs leaves it alone.
    - `latest_end` comes 1 s after the fake app's own stop.
  - **Tied to the files:** the `application.fam` test (each appid, category and name), and `sdk.mk`'s version equals the Go constant for the pinned firmware.
- Verification: 98% per package, with the race detector.

**M3. The page**
- Goal: the button, the status panel, the countdown, "Stop sending" and the texts (The Manager, WR5).
- Files: `web/src/watch.ts`, `watch.test.ts`, `page.ts`, `messages.ts`, `protocol.ts`, `style.css`, and their tests. `web/vite.config.ts` sets `process.env.TZ = 'UTC'` at its top, because a `TZ` in `test.env` doesn't reach the worker threads.
- Test scenarios:
  - **The countdown:**
    - With fake timers, it runs from the state's instants, with no state update.
    - Its text is the same under made-up zones.
  - **Ending:**
    - The panel ends at `latest_end`, or when the status goes.
  - **Stop sending:**
    - It sends Back as Press, Short and Release.
    - It takes the focus.
  - **Texts:**
    - Every new message code has its text, word for word.
    - No text shows a clock time.
  - **The button:**
    - It is disabled during a launch.
- Verification: the page's 98% thresholds, through the gate's `node --run test`.

**M4. devfake, browser tests and docs**
- Goal: the whole flow in the browser, and the docs for the owner and for development.
- Files:
  - `cmd/devfake/main.go`, `control.go`, and their tests;
  - `internal/fakeflipper/` (a fake Set My Watch);
  - `web/browser/watch.test.ts`, `playwright.config.ts` (`timezoneId: 'UTC'`);
  - `docs/setup.md`, `README.md`, `docs/development.md`, `docs/protocol.md`;
  - `flipper-apps/set_my_watch/README.md`;
  - `internal/docs_test.go`, or the nearest package that already reads the docs.
- Test scenarios:
  - **devfake's zone:** run with another `TZ` in its environment, devfake still uses its made-up offset.
  - **Browser:** the button, the question, the status, "Stop sending", the reload, `watch_ended` and the night message.
  - **The docs' links:** every relative Markdown link and heading anchor in tracked docs resolves.
- Docs:
  - **`docs/setup.md`:**
    - A new section, "Set your watch": Install; Set the watch; the checklist (WR16); the guide; how to judge the result; the transmit rules; "If another clock was affected"; Good to know; and a table "The page says | What to do".
    - Each page message gets its own row, plus "GET, but the hour is off: check the home city, and the DST setting".
    - It also says to install Set My Watch again after each update of the project.
  - **`docs/protocol.md`:**
    - The watch status, as UTC instants and durations.
    - The new steps and codes.
    - That only the manager builds the start argument, with its grammar.
- Verification: the gate's three runs pass. The browser tests run by hand before the merge, as today.

### Phase 5: together on the device

**D2. The coordinator's device checklist (release build)**
- Needs: the OKs from D1, and a fresh backup.
- Checks:
  - **Stop paths:** every stop path on the device: Back short and long, the page's Stop, the cap after a full 20 minutes, `loader close` and an unplug.
  - **The clock:** a clock jump made with the console's `date`, needing the OK for clock sets. A restart mid-session.
  - **Starting:** the menu start sends nothing.
  - **Memory:** free memory before and after, in the same state.
  - **Timing:** Back takes no more than 0.2 s.
  - **On the page:** the status after a page reload, and after a manager restart.
- Records: as in D1, plus each path's result.

**D3. The owner's checklist**
- The routine end to end, from the guide alone: the checklist, one click, the watch's receive, GET with today's date, then the watch side by side with the Mac (Acceptance Criteria). One sync with the Flipper on USB, one with the cable pulled mid-session.
- The owner says whether the guide and the texts were clear. Changes go into W7, M3 and M4 before the plan is marked done.

## Test and Coverage Strategy

**Manager (Go and the page)**
- The existing gate: tests first, at least 98% per package and for the page, and the race detector.
- The fake Flipper gets the fake RTC and a fake Set My Watch (M1, M4).
  - The fake RTC answers as the firmware does: fields unchecked, whole seconds, delays that differ per request and reply, and a switch that keeps the old phase.
  - The fake app takes the argument, refuses what the C parser refuses, and shows a sending screen.
- **Zones** (decision 18):
  - Every zone is injected, and every test zone is made up.
  - `TestMain` sets `time.Local` to a made-up zone that no test expects, so any use of the local zone fails.
  - Expected times are never written in Go's default format, which prints an offset after the clock time and is refused by the privacy gate.
  - No local `time.Time` goes into `State`.
- **Privacy tests:** after every watch scenario, all states, events, messages, errors and logs are searched for the made-up offset and the argument.
- **Browser tests** run the whole program with `cmd/devfake` in Chromium and WebKit. Playwright's zone is UTC, and devfake's offset is made up.

**Watch app (C), from its first commit, as strict as the SD reader**
- Test-first, with each red-green cycle logged.
- `core/` and `flipper/` keep 100% of lines, functions, regions and branches (llvm-cov). Code that can't be reached is removed or reshaped, not excused.
- The host tests run with AddressSanitizer and UndefinedBehaviorSanitizer, then again for coverage. The compiler choice is the reader's, because Xcode 17's sanitizer runtime hangs on macOS 26.
- The 32-bit check compiles the core and the glue for the Flipper's processor. It fails on float helper calls.
- Mutants per unit (W2-W7), each caught by a test. A mutant that builds and survives fails the check. So does a patch that no longer applies.
- **The fakes refuse what the firmware would punish or hide.** Each rule is written test-first, with a test that the fake refuses the misuse:
  1. **One clock** in microseconds. The tick and the RTC run at a settable ppm difference, non-zero by default.
  2. **RTC reads.** The sub-second register counts down at 256 Hz. Reading the sub-second or time register freezes time and date until the date is read. A read outside one critical section, or a sub-second read without the date, is a violation. A test hook sets the clock as another tool would.
  3. **The tick** is 32 bits, and tests start near its wrap. A wait for a deadline that has passed returns at once. A wait inside a critical section is a violation. A step budget stops a busy loop.
  4. **TIM1.** Violations:
     - a second start; a stop twice; a stop or pause without a start;
     - a start while the bus is enabled;
     - any `furi_hal_pwm` call;
     - an exit without exactly one stop and one pins reset;
     - a carrier outside the closed set, or a duty other than 50%.
  5. **Notifications** use a queue of eight. A put that would block, a call from the keying thread, or two sounds in one second is a violation.
  6. **Input:** Back short and long, and Back as the page sends it.
  7. **Exit:** `loader close` sends the exit signal from another context. An app that ignores it fails.
  8. **PA7**, if W8 is built: `init_ex` after the start, and analog on every exit.
  9. **No test can forget the checks.** The harness checks for zero violations after every test, through a teardown hook in `run.c`.
- The decoder in `tests/decoder/` is independent (W1). `make test` greps that it includes no `core/` header.
- `make property` runs every minute of 2000-2099, outside the gate. It runs before every commit that touches calendar or DST code, and the commit message says it passed.
- No C code calls the C library's time-zone functions. The core takes every instant as numbers.
- **Before commits and merges:**
  - `make fap` runs for both apps before every commit that touches `flipper-apps/`, and the commit message says it passed.
  - A clean merge runs no pre-commit hook. So before a merge is pushed, the coordinator runs every app's `make check`, `go test -race ./...` and the page's tests on the merged tree.

**Ways the gate could pass while the feature is broken**

| Path | What closes it | Unit |
|---|---|---|
| A test reads the process's time zone | Injected zones, a `TestMain` that sets a made-up `time.Local`, the page's `TZ` pinned, devfake's made-up offset | M1-M4 |
| A C fake kinder than the firmware | The strict fakes above, with a test that each refuses its misuse | W6 |
| A kind fake Flipper (instant replies, no RTC) | The fake RTC with delays, stalls and the keep-phase switch | M1 |
| The Go formatter and the C parser drift apart | `contract.h`, read by a Go test | W4, M1 |
| The console retry, an unlisted app, or the app already open | M2's tests, including no `loader open` in the console log | M2 |
| A mutant copy that fails for another reason | The unpatched copy must pass first | G4 |
| A trivial `check` target, or kit files that drift | The kit test | G4 |
| A symlinked or case-twin app folder | G2's folder rules | G2 |
| An app folder that the gate doesn't know | Fail closed | G1 |
| `make fap` not in the gate | Run before every commit, and stated in the message | all W units |
| `make property` not in the gate | Run before calendar and DST commits, and stated in the message | W2, W3 |
| Browser tests not in the gate | Run by hand before the merge | M4 |
| The manifest's name differs from the manager's | The `application.fam` test | M2 |
| A decoder that shares the encoder's mistakes | Another author, NIST only, another calendar method, the grep | W1 |
| Device-only facts taken from fakes | The fakes' defaults are marked likely until M1d and D1 measure them; the README lists what only the Flipper can show | W6, M1d, D1 |
| The owner's offset in a fixture, a log or a screenshot | Made-up offsets only; the privacy tests; screens recorded only from a made-up clock | all |

## Acceptance Criteria

### Functional (see origin: Success Criteria)

- [ ] With the Flipper on USB and the watch in the guide's placement, one click on "Set my watch" and a manual receive set the watch. The receive ends with GET, or Y on hands-only models, and today's date. Only the result at the end of that receive counts (fact 17).
- [ ] Side by side afterwards, the watch's seconds change together with the Mac's clock, with no visible lag, judged by eye. A slow-motion video may help, and is not kept in the repository.
- [ ] D1's proof shows that the Flipper set the watch: the control receive failed, or the proof ran in the steel tin.
- [ ] The core's tests pass NIST's two worked frames, and every boundary frame of 2026-2099 in `make check`, decoded by the separate decoder. `make property` passes every minute of 2000-2099.
- [ ] Opened without the Mac, from the menu or with a missing, malformed, stale or wrong-version argument, the app never transmits (W6 tests, D2).
- [ ] After a sync, the Flipper's own clock shows the correct local time. That means within 20 ms, or within half a second if decision 8 applies.
- [ ] The commit checks pass for both apps at today's strictness, and G1-G4's rules hold.

### Timing: the 0.1 s bar, split into what can be measured

- [ ] **Start:** the clock check's uncertainty is 10 ms or less. The page shows the match.
- [ ] **Edges:** the DEBUG screen's worst lateness stays at or under 5 ms over a full session, with the live screen on and off. There are no missed edges.
- [ ] **End:** the probe's read-only check after 20 minutes finds the clock within 25 ms of where its drift should take it (M1d).
- [ ] **Stop:** Back or "Stop sending" turns the carrier off within 0.2 s.
- [ ] **The watch side:** the watch's own receiver adds 20-100 ms, as it does with the real station (fact 8). It is judged by eye, as above.
- The bar is relative to the Mac's clock, so the Mac's own small error from true time doesn't count against it (see origin: Dependencies).

### Safety and privacy

- [ ] A sync can't start or run between midnight and 5 a.m. (WR23). It never runs longer than 20 minutes (WR13), and it stops on a clock jump (WR8).
- [ ] Only the closed set of carriers, at 50% duty, can be sent (decision 4).
- [ ] The repository holds no time zone, offset, clock time of a session, hand-over value, home city, DST setting or module number (WR20, decision 14).
- [ ] Free memory after the app exits equals free memory before, in the same state, and the lowest stays above 20,000 B (D2).

### Quality gates

- [ ] Every unit test-first, with its cycles logged.
- [ ] 100% for the watch app's `core/` and `flipper/`, all its mutants caught. At least 98% for each Go package and for the page.
- [ ] `make fap` for both apps before each commit that touches `flipper-apps/`. The `make property` runs are recorded.
- [ ] The docs change in the same commit as the behaviour (M4, G2, G3).

## Risks

| Risk | Response |
|---|---|
| The coil can't set the watch: the carrier is 18.7 or 37.5 Hz off a narrow filter, the coupling is too weak, or the watch decodes only WWVB's phase code (facts 6, 7, 10) | D1 first, before anything else is built. The ladder (decision 20), then the wire loop (owner question 8) |
| The coil overloads the watch up close (fact 9) | D1's distance sweep. The guide uses the farthest reliable placement |
| A wrong time sets the watch, the worst outcome (see origin: Key Decisions) | The strict hand-over with its version tag and freshness check. The contract shared between Go and C. Refusal screens. The jump stop. Correct time only, and the tin before any wrong-time broadcast |
| Other radio clocks pick up the Flipper, which is interference (fact 46) | The night rule, the cap, attended sessions, the least field, other clocks out of the room and beyond ten times the reach, and a stop on any report. Reach measured with and without USB |
| A clock set doesn't restart the fraction of a second (fact 27) | M1d measures it before anything depends on it. Then decision 8 passes the phase |
| USB round trips are too slow or noisy for 20 ms (fact 38) | M1d measures with the stream off and on. The bounds follow the measurement. Four attempts, then a clear message |
| The RTC drifts more than 20 ppm | M1d measures it. If it drifts more than 25 ppm, the end bound is restated from the measurement and the Changes say so. The watch's own tolerance is ±0.5 s (fact 18) |
| Edges come late: another thread, a full screen update, a long critical section | High priority, waits that never sit in a critical section, the UI thread kept apart. D1 measures it. Hardware timing is a rung |
| TIM1 misuse crashes the Flipper (fact 23) | The bus check, one stop path, no `furi_hal_pwm` calls, and fakes that refuse each misuse |
| Another tool sets the Flipper's clock during a session (fact 33) | The jump check stops the session (WR8). The checklist closes qFlipper and the phone app, and asks for Bluetooth off |
| A loop on the GPIO header breaks the antenna rule (fact 48) | Only with the owner's informed OK (owner question 8), as a home-built device under 15.23, at the largest resistor that works |
| A law changes the DST bits. A permanent-DST bill passed the House on 2026-07-14 | One replaceable function with its own tests. NIST's announcement decides the new bits |
| A leap second falls inside a session | The guard on 30 June and 31 December (WR11). IERS announces each one months ahead (fact 5) |
| The SD reader breaks in the move | `git mv` with its paths unchanged inside. All 485 mutants, its coverage and its `.fap` hash are checked (G2, G4) |
| The only SDK copy disappears | S0.1 copies it first. `make sdk` fetches and checks it from then on |
| Two apps make the commit checks slow | A limit per app, a 2.5-minute aim each, and the faster mutant runner (G4). S0.2 measures the starting point |
| The owner's zone leaks into the repository through a fixture, a log or a screenshot | Decisions 14 and 18, the privacy tests, and the privacy gate |
| The watch's module behaves unlike the guides that were read | S0.3 reads the module number. The guide marks module-specific steps until then |
| The manager restarts mid-session and forgets the status | The app keeps sending until the cap or Back. The page shows the live screen. The cap ends it anyway |
| Static electricity can set a wrong time (fact 19) | The guide: rest the watch on a non-metal surface, keep it still, and touch nothing during the receive |
| A firmware update stops both apps | The firmware stays pinned. The manager names the mismatch (WR4). `docs/development.md` describes how to pin a new release |

## Open Questions

### For the owner (a default applies if there is no answer)

1. May the repository name your watch's module number? Default: no. It records only what follows from it: the receive button, the longest receive time and how the result shows.
2. Is "Set My Watch", in the Flipper's Tools menu, the right name and place? Default: yes.
3. One cap of 20 minutes for every watch, from the first carrier, with a warning a minute before the end? If your module can take up to 20 minutes (fact 12), the screen tells you to start the receive at once. Default: yes.
4. No sync between midnight and 5 a.m.? The page refuses from about 20 minutes before midnight, and the app stops at midnight. Default: yes.
5. Should the page show only the time left ("18 min left") instead of clock times? Default: only the time left, plus the seconds to the next minute.
6. May D1 take several daytime sittings under one approval, with at most three full receives each? Default: yes. Sitting 1 covers the level screens and the proof. Later sittings cover the tin if needed, overload, and reach with and without USB.
7. The proof: a steel tin first, and a broadcast of a wrong time only if the tin fails, with its own OK? Default: yes.
8. The wire loop. FCC rules allow a transmitter to be used only with the antenna it came with (15.203, 15.204), and a loop on the GPIO header isn't one. A home-built transmitter for personal use needs no authorization, but must meet the technical rules as far as it can (15.23). Build the loop if the coil fails? Default: yes, only if D1 shows the coil can't set the watch, and with a separate OK before it is connected.
9. If the watch sets only with the Flipper face down, is it fine that its screen and keys are hidden during a sync? Default: screen-up arrangements first. Face down only on a frame that keeps the keys free, with USB in so the page shows the screen and Stop, and with the sound on.
10. Ticks on by default, with mute for the session only? Default: yes. If D1 shows that the ticks lower the watch's level, the sound starts off.
11. If setting the Flipper's clock doesn't restart its fraction of a second, is a Flipper clock up to half a second off the Mac's acceptable? The watch is still set exactly. Default: yes. A fine shift of the Flipper's clock isn't built in V1.
12. During every transmission, will you stay within reach of the Flipper? If you don't answer the coordinator for 5 minutes, the coordinator stops the app. Default: yes.
13. If the real station is so strong at home that the coil's reach can't be measured, may the coil still be accepted? Default: yes. Record "reach unknown", keep other radio clocks out of the room and at least 5 m away, and try to measure again in another room.
14. Should the manager take the time zone from your Mac's Date & Time settings, even if its own environment sets `TZ`? Default: yes.
15. Should the manager check the installed app's version before it sets the clock? Default: no. Every change bumps the version tag, the app's refusal says to reinstall it, and the guide says to reinstall after each update.
16. During a sync: Bluetooth off on the Flipper, and qFlipper and the phone app closed, since both can set the Flipper's clock? Default: yes, as a checklist line.
17. May the SDK cache live in `~/Library/Caches/flipper-manager/`, and may S0.1 copy the SDK there now? Default: yes.
18. After S0.1, may the coordinator remove the eight old work trees of earlier sessions? Each is checked for unmerged work first. Default: yes.

### Settled during planning

The flow analysis looked at the plan from the owner's side, the device's and the repository's, and the three sometimes disagreed. This plan chose:

| Question | Choice |
|---|---|
| The cap | One cap, 20 minutes, from the first carrier (WR13). A cap per module would put the module class into the code |
| How D1 starts the app | The probe, measuring without a set (option B), with RPC StartApp. No hand-made argument and no clock set in D1 (decision 17) |
| A set that keeps the old phase | Pass the measured phase; don't refuse every sync (decision 8) |
| Test offsets | Made-up, never US whole hours. Negative offsets that cross 00:00 UTC cover the DST cases, since the bits follow the UTC date (decision 18) |
| Set My Watch already open | Always ask, because after a manager restart nobody knows whether it is sending (WR1) |
| Mute | For the session only. Storage comes only with the loop (W8) |
| UTC on the Flipper's screen | Split by build: the release build shows local time only, and the DEBUG build UTC only (decision 14) |
| The Flipper's orientation | Screen-up arrangements first, and each record says which side faced up (D1) |
| D1's size | Several sittings, three full receives each, for the watch's charge (fact 14) |
| The carrier in the argument | Only the DEBUG build accepts it, only from the closed set, and the manager never sends it (decision 4) |
| Advice after status 16 | Firmware or memory, never "rebuild for other firmware" (WR4) |
| The text after a restart or unplug | Only what the manager saw: "Set My Watch isn't running any more" |
| A drawing on the page | An SVG file shown with `img`, because the gate accepts binary pictures only under `docs/images/` and the page's policy blocks inline SVG |
| The guide on the Flipper | Pages of canvas text on the ViewPort, with no text box or widget (W7) |
| Judging success | Only the result at the end of the receive, never the check screen (WR16, fact 17) |
| A DST hint on the page | The docs only. Working it out would use the zone outside the sync (WR3) |
| A test with the phone app connected | Out of scope. The checklist line and the jump stop cover it |
| Measuring the RTC after every sync | No. It is a developer-only, read-only run of the probe |
| The time limit of the clock step | Four attempts, about 12 s at most (WR2) |
| The first start after an install | `make install` starts the app with no argument, which checks WR6 for free |
| Stopping in D1 | The page's Back while the manager runs. Otherwise the manager is stopped first, then `loader close` |

### Technical, to settle during the work

- Does a clock set restart the RTC's fraction of a second? (M1d; fact 27)
- What are the shortest RPC round trip and its spread, with the screen stream on and off? Do the writer's 10 ms sleeps occur? (M1d)
- How far does the RTC drift from the Mac over 20 minutes? (M1d)
- Which carrier does the watch accept, and at what distance does it overload? (D1)
- Does the coil's pin float while MOE is off, and does the coil ring at the gaps? (D1; W9's held-low keying if it does)
- Are `furi_hal_bus_is_enabled`, `furi_thread_set_signal_callback` and the cycle counter's access usable from an app in API 88.2? (W6 reads `api_symbols.csv` before any glue)
- Does the start request give N = 1,067 on the device? The read-back answers it. (W6, D1)
- How late do edges come at High priority, with the screen stream on and off, and with the screen redrawn every second? (D1)
- Can the coil's pin be held low while PA7 drives the loop, without upsetting the RFID driver? (W8)
- Does `loader close` reach the signal callback of an app started over RPC? (W6 reads the loader, D2 checks)
- Does a stale argument typed in the console show the refusal? This is checked once, in D1.
- Does status 16 come back for low memory, and does the manager's memory check tell it apart? (M2)
- Does the firmware leave DMA1 channel 3 and DMA2 channel 4 free? (W9, only if needed)
- Does Playwright's zone or the bubble's start instant change devfake's behaviour? (M4)

## Alternatives Considered

- **A 20 kHz square wave, whose third harmonic is exactly 60 kHz.** Dropped. It puts a strong 100 kHz line into the restricted 90-110 kHz band, and 140 kHz near the coil's tuning (fact 47).
- **Level control through the duty.** Dropped for the same reason: any duty other than 50% raises the 120 kHz harmonic near 125 kHz (fact 47).
- **A drop of 17 dB instead of fully off.** A square wave's fundamental is proportional to sin(π × duty), so a 17 dB drop needs a duty under 5%. That breaks the 50% rule. Fully off it is, and D1 checks it.
- **A phone app or computer audio whose harmonic reaches 60 kHz, or a dedicated WWVB transmitter board.** Not the Flipper app the owner asked for. They are not read, either (decision 3).
- **Waiting for the real station at night.** The watch already does that, between midnight and 5 a.m. S0.5 tells whether it works at home. This plan is for setting the watch on demand.
- **Bluetooth from the phone.** Out of scope in V1 (see origin: Scope Boundaries).
- **A zone stored on the Flipper.** Option C.
- **Hardware-timed edges from the start.** Option D.
- **A new page message for the watch.** The `launch` message already carries a path (decision 10).

## Future Considerations

- **Bluetooth.** A sync from the phone, or a nightly mode, once D1 tells how far the signal reaches and whether the watch hears WWVB at home (see origin: Scope Boundaries).
- **Other stations.** MSF at 60 kHz, DCF77 at 77.5 kHz and JJY at 40 or 60 kHz would each need their own frame module, carrier and rules check. The core keeps WWVB's code in its own module for that reason.
- **Installing from the page,** as the SD reader's plan foresees (SR14).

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
  - NIST SP 250-67, "NIST Time and Frequency Radio Stations: WWV, WWVH, and WWVB" (2009)
  - NIST, "Enhanced WWVB Broadcast Format", revision 1.01 (2013)
  - NIST SP 960-14, "Recommended Practices for Manufacturers and Users of Radio Controlled Clocks" (2009)
  - 15 U.S.C. 260a (daylight saving time)
  - IERS Bulletin C 72 (2026-07-06) and Bulletin D 147 (2026-10-12)
  - NIST's WWVB status page, for outages on D1's days
- **Receivers and crystals, for behaviour only:** the CME6005, MAS6180D and T4225B receiver datasheets, the Everset ES100 datasheet, and the Epson FC-135 crystal datasheet.
- **The Flipper and its chip, for how the API behaves:**
  - the SDK of firmware 1.5.1, target f7 (API 88.2): its headers, `sdk.opts` and `targets/f7/api_symbols.csv`
  - the firmware's source at tag `1.5.1`, read only to learn behaviour, at the paths in the facts table
  - ST RM0434 Rev 16, the STM32WB55 reference manual (RTC and TIM1)
  - ST AN4759 Rev 12, on the RTC
  - ST's LL headers in the SDK
  - a report on ST's community forum about the sub-second register after a set on an STM32L4R5, as evidence only
- **Rules:** 47 CFR 2.1 and 2.106 (footnote 5.56); 47 CFR Part 15: 15.5, 15.15, 15.23, 15.31, 15.203, 15.204, 15.205 and 15.209; 47 U.S.C. 333; and fccid.io's grant list for the Flipper.
- **The watch:** Casio's operation guides for modules 3061, 3159, 3179, 3193, 3195, 3260, 3405, 3410, 3495, 3537, 3547, 3553, 5121, 5444, 5463 and 5678, from Casio's support site.
- **This repository:** the code paths cited in facts 38-44 and under The Manager.

## Changes

### 2026-12-18: first version

- Written from the brainstorm of the same day.
- Research: eight reports on WWVB, the FCC rules, the SDK and firmware 1.5.1, the RTC and receivers, Casio's guides, the manager and page, the app and gate, and the repository's docs. Three independent checks of those reports confirmed most claims and corrected 40.
- A flow analysis from the owner's, the device's and the repository's side, then a completeness check, found about 150 gaps. They are folded into the requirements, the units and the questions above.
- What research changed is listed under Problem Frame. The analyses' disagreements and their resolutions are under Settled during planning.
