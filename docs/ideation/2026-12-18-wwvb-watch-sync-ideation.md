---
date: 2026-12-18
topic: wwvb-watch-sync
focus: A Flipper Zero app that takes the exact time over USB or Bluetooth and sends it as the US WWVB time signal, so a radio-controlled G-Shock sets itself
---

# Ideation: WWVB time signal for a radio-controlled watch

## Codebase Context

**Repository.** A Mac-only Go 1.26 program (`cmd/`, `internal/`, `proto/`, `web/`) drives one USB-connected Flipper Zero over protobuf RPC and serves a page on 127.0.0.1:47800 that mirrors the Flipper's screen. Firmware is pinned to 1.5.1 (f7, API 88.2). "Bluetooth isn't supported" was a V1 scope boundary. `flipper-app/` holds exactly one C11 app, the SD Card Reader. It has a portable `core/` (events in, actions out), thin `flipper/` glue and hand-written SDK fakes that are never more forgiving than the firmware. `make check` demands 100% line, function, region and branch coverage under ASan and UBSan, a 32-bit `-Wconversion` build, and mutants that are all caught. Go needs at least 98% coverage per package. The commit gate assumes one app and refuses private data and local time zones (all times are UTC).

**Time today.** Nothing sends `SetDateTime` or `GetDateTime`; they exist only as generated types. `DateTime` counts whole seconds and has no zone. The session drops unsolicited app messages (command_id 0). Apps start through `StartApp(path, args)`.

**SDK facts (firmware 1.5.1).**
- **Coil.** `furi_hal_rfid_tim_read_start(freq, duty)` drives the 125 kHz-tuned coil from TIM1 at any frequency, but only in whole periods of the 64 MHz clock. So 60 kHz comes out as 60,037.5 Hz, while a 20 kHz square wave's third harmonic is exactly 60 kHz. `pause` and `continue` key the carrier.
- **Timing.** A 1 ms tick and `furi_delay_until_tick` are available. TIM2 and DMA can be reached through LL, but there is no channel allocator, and the firmware polices buses and interrupt slots with `furi_check`.
- **RTC.** The API gives whole seconds. Sub-seconds are readable with `LL_RTC_TIME_GetSubSecond` (1/256 s), which must be read together with TR and DR.
- **Bluetooth.** Peripheral only: a custom GATT service is possible, but there is no central role and no GATT client.
- **Mac link.** An app can talk to the Mac over RPC DataExchange (started with the exact argument "RPC") or register its own CLI command.

**Past learnings.** There is no `docs/solutions/`. Every new kind of device step needs the owner's explicit OK. The clean-room precedent applies: public specs and SDK headers only. A "What only the Flipper can show" checklist comes before the glue. The RPC session needs at least 24,576 B of free heap.

## Ranked Ideas

### 1. Fresh UTC from the Mac at every start, never the Flipper's own clock
**Description:** The manager already holds the USB RPC session. It sends `SetDateTime`, timed so that it lands on a UTC second edge, then checks the result with `GetDateTime` and the session's existing Ping. The uncertainty is about half the shortest USB round trip. It then starts the beacon with the RTC-minus-UTC offset (whole seconds) and the measured phase as its start argument. An offset, unlike a timestamp, does not go stale while the app loads. The app reads SSR, TR and DR together, inside a critical section, to lock its 100 ms grid to the RTC's sub-second phase.

The rule that makes this safe: the app never broadcasts without that fresh argument. Firmware 1.5.1 has no time zone, so the RTC holds whatever local wall time a tool last wrote. Read as UTC, it would set the watch wrong by hours. During a run, the app compares elapsed RTC time with elapsed tick time and stops on any step, for example the phone app rewriting the clock. After a reboot, which re-phases the RTC, it needs a new sync.

**Rationale:** This is "takes the exact time via USB" with the smallest change: two RPC requests the repo already generates, with no app-to-Mac channel and no Bluetooth. It removes the largest error in the chain (up to 1 s) and the worst failure (a watch confidently wrong by hours).
**Downsides:**
- Accuracy inherits the Mac's own sync error; macOS's built-in sync can be tens of ms off, more after sleep.
- qFlipper or the phone app may rewrite the clock when they connect.
- The firmware does not validate `SetDateTime` (and `DateTime` weekdays run 1-7, while Go's Sunday is 0).
- Setting the Flipper's clock is a new kind of device step that needs the owner's OK.
- Whether the RTC should keep local time (recommended, so the clock the owner sees stays right) needs a decision.

**Confidence:** 80%
**Complexity:** Medium
**Status:** Explored

### 2. Zone-free WWVB beacon on the 125 kHz coil
**Description:** A new on-device app. A portable core turns a UTC minute into WWVB's 60-bit frame:
- BCD fields and the markers at 0, 9, 19, 29, 39, 49 and 59
- the leap-year bit, and a leap-second warning of 0
- DUT1 of +0.0 s with sign bits 101
- the US DST bits by the federal rule: bit 57 changes at 00:00 UTC on the change day and bit 58 a day later

It schedules the keying on absolute, UTC-phased 100 ms deadlines (`furi_delay_until_tick`), not the reader's relative 100 ms wait, which drifts. The glue keys the coil with on/off keying through `pause` and `continue`, which holds up if the receiver is overloaded. It runs for up to about 20 minutes, the most a Casio reception is said to take, and buzzes at start and stop. The watch's home city converts UTC to local time, so no zone appears anywhere.

The test oracle is an independent decoder, written clean-room and anchored to the worked example in NIST's published format. It decodes the carrier timeline the glue actually produces. Mutants swap the DST bits, flip the DUT1 sign, wrap day 366 and make an edge one tick late. The every-minute sweep of 2000-2099 lives in `make property`. API-level fakes cover only the calls this version uses, including the firmware's crash rules (a second `tim_read_start` without a stop).
**Rationale:** This is the product. A frame error that repeats every minute passes the watch's own consistency check and shows up only on a DST weekend or at New Year, so the oracle must not share the encoder's reading of the spec. Being zone-free also keeps the privacy gate quiet.
**Downsides:** Whether the coil couples to this watch at 60 kHz is unproven until idea 3. The default carrier is 37.5 Hz high (+625 ppm). The fakes allow only the relative 100 ms wait today, so absolute deadlines need a test-first change to them.
**Confidence:** 70%
**Complexity:** Medium-High
**Status:** Explored

### 3. Go/no-go sitting before building the rest
**Description:** As soon as the beacon's first slice runs (the encoder and on/off keying), spend one owner-approved sitting on the questions that decide the architecture. Go cheapest first and stop at the first success:
- (a) Does the plain 60,037.5 Hz carrier set the watch, at which placement and distance, and where does overload begin (a distance and duty sweep)?
- (b) A canary proves that the Flipper set the watch, not Fort Collins: set the watch a few minutes wrong by hand, in daytime, then sync, with other radio clocks out of the room.
- (c) Only if that fails, climb the ladder:
  - the exact 20 kHz square, whose third harmonic is exactly 60 kHz, using only the exported API
  - 59,981 Hz
  - a DMA-dithered exact 60 kHz
  - last, a few-cm wire loop on GPIO pin 2, which carries the coil's TIM1 output at the same time, with at least 330 ohms in series
- (d) Confirm that an edge-timed `SetDateTime` realigns the RTC's second (idea 1).

Record margins (the distance, duty and frequency that still worked) in a facts table, in UTC only, with no times read off the watch.
**Rationale:** Three or four yes/no answers decide whether exact-carrier DMA, hardware-timed edges, an app-to-Mac channel or an external loop is ever needed. At a few cm, overload and placement likely matter more than the carrier's 37.5 Hz error, and the ladder tests exactly that.
**Downsides:**
- Several new kinds of device step (transmitting, a deliberately wrong time, rewriting the Flipper's clock) each need the owner's OK.
- A canary can also set other radio clocks nearby.
- Switching rungs must stop TIM1 cleanly, or `furi_check` restarts the Flipper.
- One watch on one day gives anecdotes, hence the margins.

**Confidence:** 80%
**Complexity:** Low-Medium
**Status:** Explored

### 4. Guided sync: one button on the Mac, aim mode on the Flipper
**Description:** One "Set my watch" button on the manager page aligns and measures the Flipper's clock (idea 1), starts the beacon with the offset argument through the existing StartApp confirm flow, and counts down to the next UTC minute.

On the Flipper, an aim mode gives:
- a tick each second and a long beep at the minute marker
- a countdown to :00 ("start receive now")
- a checklist: a US home city so the watch picks WWVB, auto-DST on, hold the receive button, and enough charge on solar models
- placement advice from physics: over the coil's centre the field points out of the Flipper's back, while the watch's ferrite rod lies in the watch's plane, so the coil's rim, or the watch on edge, should beat flat over the centre
- the lowest strength that works

Progress shows on the mirrored screen, so no new app-to-Mac channel is needed.
**Rationale:** The likeliest failure of a correct transmitter is a watch held wrong or a receive started at the wrong moment. One click plus audible feedback makes the first try work.
**Downsides:** The page cannot show live bits, because the session drops unsolicited app messages. Installing the app from the page stays deferred (plan 003). The placement advice is physics until idea 3 measures it.
**Confidence:** 65%
**Complexity:** Medium
**Status:** Explored

### 5. Make room for a second app first
**Description:** The gate, Makefile, coverage rules and fakes were built for one app. There are two ways to change that:
- (a) One folder per app, with a shared kit (harness, coverage script, mutant runner, fakes) and a gate that runs `make check` in every app folder. The gate change is written test-first.
- (b) A second `App()` in the existing manifest. The pinned ufbt builds every app in it and wants `APPID=` to launch one. This path accepts shared fakes, one mutant run and one 5-minute make budget.

Either way, add a `make sdk` target. It fetches the pinned 1.5.1 SDK into a durable cache outside the repo and checks a committed SHA-256, because today the only copy is in a temporary folder. Also make ufbt's own import check fail instead of only warning. A source scan would wrongly reject static-inline LL calls.
**Rationale:** Without this, the time app inherits the SD reader's fake, which refuses any wait but 100 ms, and its 485-mutant run, or it waits on a rushed gate change. A lost SDK copy would stall the build.
**Downsides:** It is churn the owner never sees, and moving the working SD reader carries some risk (its mutant patches use paths relative to the app, so a move keeps them valid). Path (b) is faster now but drags later.
**Confidence:** 80%
**Complexity:** Medium (Low for path b)
**Status:** Unexplored (settled as a prerequisite in the V1 brainstorm)

## What the Critique Established

Four critics checked these against the pinned SDK headers and the firmware 1.5.1 source. Recollections are marked.

**Flipper clock**
- Firmware 1.5.1 has no time zone setting. The RTC holds local wall time, and `furi_hal_rtc_get_timestamp` treats those fields as UTC.
- `furi_hal_rtc_set_datetime` writes in INIT mode, and the pinned LL header says the counters restart from the new value when INIT clears. So an edge-timed set very likely realigns the second. Every boot also enters INIT mode, so a reboot loses the alignment.
- RPC `SetDateTime` is not validated by the firmware.

**Timers and the RPC link**
- The DWT cycle counter likely stops during idle WFI; TIM2 keeps counting.
- RPC app mode needs the argument to be exactly "RPC" and replaces it, so it cannot carry an offset.
- A confirm with no pending event crashes, and overlapping DataExchange requests overwrite each other in release builds.
- A second `furi_hal_rfid_tim_read_start` without a stop crashes, and so does enabling TIM1 for PWM while the coil holds it. GPIO pin 2 (PA7) can mirror the coil's TIM1 output at the same time.
- `furi_hal_rfid_tim_read_start` turns ARR preload off, so a DMA period table must turn it back on.
- `furi_hal_rfid_field_is_present` reports only 80-200 kHz fields, so it cannot check a 60 kHz carrier.

**Build**
- ufbt builds every app in one manifest.

**WWVB and the watch**
- WWVB DST bits (57, 58): 00 standard time, 10 DST begins today, 11 DST in effect, 01 DST ends today. The DUT1 sign is 101 for plus and 010 for minus. A 00-to-11 canary cannot reveal the bit order.
- Casio guides, as recalled: a manual reception takes 2-10 minutes and up to about 20. There are up to six overnight attempts between midnight and 05:00, which stop after a success. Solar models refuse to receive at low charge.

**Range and holdover**
- At a few cm, the 60 kHz field is likely far above real WWVB, so overload is likelier than weak coupling. A rough estimate also lets it reach other radio clocks within metres. The 20 kHz square's 5th harmonic (100 kHz) lies in a restricted band, at a tiny level.
- An RTC calibration trim persists through reboots and factory reset, and holdover after a trim is still tens of ms a day because of temperature.

## Open Questions

1. What does "exact" mean to the owner: matching the phone or Mac to the second, or a measured figure in tens of ms? The answer decides whether any of the large items is ever needed.
2. Which watch module is it (reception time, receive button, low-charge lockout)?
3. Does the watch fail to receive WWVB at home, which would make a nightly mode matter, or is this an on-demand sync?
4. Must it work away from the Mac (Bluetooth), and on which phone? Web Bluetooth is not in iOS Safari.
5. If the coil cannot set the watch at any placement, is a small wire loop on the GPIO header acceptable?
6. May the manager rewrite the Flipper's clock? Recommended: keep local time and pass the offset.

## Rejection Summary

| # | Idea | Reason Rejected |
|---|------|-----------------|
| 1 | Edge-timed clock set and Mac-side phase probe | Folded into idea 1 |
| 2 | Never treat the Flipper's RTC as UTC | Folded into idea 1 as its core rule |
| 3 | Exact-enough first version with no new channel | Split into ideas 1 and 4; its stance (no router, no Bluetooth, no DMA unless measured) is kept |
| 4 | Honest clock: error bound, label, refusal, RTC trim | Refusal folded into idea 1. The trim persists through reboots and factory reset, and "milliseconds a day" holdover is unrealistic |
| 5 | NTP-style time servo over the RPC app channel | Not needed unless idea 3 shows the realigned clock falls short. It is large and in two languages; DWT stalls in WFI; RPC mode forbids other arguments; a stray confirm crashes |
| 6 | Smart Mac, dumb player | Makes every sync depend on the Mac. A calendar-free player cannot refuse a stale schedule, and a DMA player is harder than the encoder it replaces |
| 7 | Exact 60,000 Hz carrier ladder | Folded into idea 3 as contingency rungs; the plain carrier is tried first |
| 8 | Error budget, then hardware-timed edges | Budget folded into ideas 1-3. TIM2/DMA edges only if measured lateness demands them (large, on timers the firmware polices) |
| 9 | Nightstand dock for the watch's overnight receive | Deferred. Without the Mac it usually ends in refusal. Hours of emission in every nearby clock's receive window can set or jam other clocks, and the Flipper stays unlocked all night. Revisit if the watch cannot receive WWVB at home |
| 10 | Bluetooth in two tiers | Deferred. A phone-set clock is local time, and a stored offset goes an hour wrong after a DST change. The precise custom-GATT path is large, absent from iOS Safari, and needs authenticated writes. USB alone satisfies "USB or Bluetooth" for a first version |
| 11 | Placement and aim mode (full) | Minimal form folded into idea 4. Sensing the watch through the read path cannot see 60 kHz, and cradle CAD files would trip the gate |
| 12 | Full "Set my watch" panel | Slim form folded into idea 4. Installing from the page was deferred; live bits need app messages the session drops; a cross-check needs a second encoder |
| 13 | Canary sessions with a measurement matrix | One canary folded into idea 3. The matrix turns acceptance into hours of research |
| 14 | Measure the watch against UTC to the millisecond | Measures the watch instead of setting it. A microphone adds a privacy surface, and real precision is tens of ms |
| 15 | Virtual bench with register-level fakes | Independent decoder and NIST-anchored vectors folded into idea 2. A register emulator is large with heavy drag, and a filter model would encode an unmeasured bandwidth |
| 16 | Multi-app kit, gate loop, exports check | Survives as idea 5. The exports check is replaced by ufbt's own import validation |
| 17 | Flat second artifact in the same folder | Kept as path (b) of idea 5 |
| 18 | Stations as data (DCF77, MSF, JJY, BPC) | No US need. Each station brings its own civil-time rules, and BPC lacks an official public spec for clean-room work |
| 19 | Device-fact cards that parameterize the fakes | Process machinery. A facts table like plan 003's records the same, and a card-to-fake generator lets doc edits change tests |
| 20 | Replay WWVB as a raw IR signal through an external loop | Not the app asked for. It needs a hand-wound loop, repeats a stale file while the key is held, and at 60 kHz its timeline runs 625 ppm fast |
| 21 | One time model for every source | A multi-source model for sources that don't exist yet. Admitting the phone-set local clock as a source is wrong by an hour after DST |
| 22 | Acceptance protocol (canary, ms measurement, fact cards) | Canary folded into idea 3. The millisecond pass line depends on rejected machinery |

## Session Log
- 2026-12-18: Initial ideation. Grounding came from a repo scan, a learnings search and a check of the pinned SDK and firmware 1.5.1 source. Six framed agents gave 60 raw ideas, merged to 20 candidates plus 4 combinations (24). Four critics (feasibility, repo fit and cost, owner value, risk and truth) judged all 24 and corrected the grounding where the source settled it. 5 survived.
- 2026-12-18: The owner chose to brainstorm ideas 1-4 together as the first version, with idea 5 as a prerequisite decision. The open questions go to that brainstorm.
