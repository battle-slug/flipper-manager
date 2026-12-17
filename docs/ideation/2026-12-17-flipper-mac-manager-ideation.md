---
date: 2026-12-17
topic: flipper-mac-manager
focus: Localhost app to use a USB-connected Flipper Zero as a card reader and fully manage it (launch, use, install and delete apps; control hardware), on any Mac
---

# Ideation: Flipper Zero Mac Manager

## Codebase Context

The project is greenfield: no code, docs or past learnings. Grounding comes from a read-only probe of the connected device on 2026-12-17.

**Observed**
- One USB serial port (`/dev/cu.usbmodemflip_*`, VID 0x0483, PID 0x5740). `start_rpc_session` is the command that moves it from CLI to protobuf RPC.
- The device ran firmware from before external apps. Its `loader` had only `list` and `open`, and there was no `/ext/apps` folder.
- While an app was open, `nfc`, `rfid`, `ikey`, `ir`, `subghz`, `gpio`, `led`, `crypto` and `update` answered "Other application is running, close it first". `storage`, `power`, `input`, `ps`, `free` and `device_info` worked.
- An unfinished firmware update was on the SD card. It could not be installed.

**Assumptions to verify**
- Installing external apps needs newer firmware, and app builds must match its API version.
- Newer firmware changes CLI commands, possibly including card reading.
- RPC can stream the screen and accept input.
- `input send` Back presses can close an open app (documented in the CLI usage text, not tried).
- Web Serial works in Chromium browsers but not Safari.

## Ranked Ideas

### 1. Device service
**Description:** One Mac program owns the USB port, queues requests, serves the web page, detects what the firmware supports and handles an open app that blocks a command.
**Rationale:** There is one port, and an open app blocks most hardware commands. Every other feature depends on this.
**Downsides:** Must run on Intel and Apple Silicon. Wide sharing probably needs Apple signing. Closing apps by button press is untested.
**Confidence:** 90%
**Complexity:** Medium
**Status:** Explored

### 2. Firmware gate
**Description:** Detect old firmware or a broken update and explain what is locked. Use Flipper's official updater for the first update; a built-in updater can come later.
**Rationale:** Installing apps appears impossible on the old firmware, and newer firmware may change the commands we build on.
**Downsides:** Adds a step outside the app, and updating carries some risk.
**Confidence:** 90%
**Complexity:** Low
**Status:** Unexplored (decision accepted: update firmware before building)

### 3. Live remote
**Description:** Show the Flipper's screen in the interface, with keyboard and clicks as its buttons.
**Rationale:** One feature makes every built-in and installed app usable.
**Downsides:** Limited to the Flipper's own menus. Screen streaming is untested.
**Confidence:** 80%
**Complexity:** Medium
**Status:** Explored

### 4. Card desk
**Description:** A "Read a card" action covers NFC, 125 kHz and iButton, with results in a searchable library on the Mac.
**Rationale:** The first capability requested, and a large screen clearly beats the device's here.
**Downsides:** Read detail may vary by firmware and card type. Card data is sensitive and needs protected storage.
**Confidence:** 75%
**Complexity:** Medium-High
**Status:** Unexplored

### 5. App manager
**Description:** Browse, install, launch and delete apps, with a compatibility check before each install.
**Rationale:** Core request.
**Downsides:** Depends on idea 2 and on a source of compatible app builds.
**Confidence:** 75%
**Complexity:** Medium
**Status:** Unexplored

### 6. Safe changes
**Description:** Check uploads before they replace anything, and back up before deletes or updates.
**Rationale:** An interrupted copy had already left a broken update.
**Downsides:** Backups contain Bluetooth keys and card data.
**Confidence:** 85%
**Complexity:** Medium
**Status:** Unexplored

### 7. Recorded fake Flipper
**Description:** Save real USB sessions and replay them as tests.
**Rationale:** There is one device, and some failures are risky to recreate.
**Downsides:** Recordings need redacting and go stale when firmware changes.
**Confidence:** 70%
**Complexity:** Low-Medium
**Status:** Unexplored

## Rejection Summary

| # | Idea | Reason Rejected |
|---|------|-----------------|
| 1 | Browser only, no Mac program | Believed not to work in Safari; makes sharing across tabs harder |
| 2 | Support both browser and Mac USB connections | Two connection types before one is proven |
| 3 | Cards trigger Mac actions, plus extensions | Follow-up to idea 4 |
| 4 | Recorded button macros | Follow-up to idea 3 |
| 5 | Describe the whole device in one settings file | Too much machinery for one device |
| 6 | Store the manager on the Flipper | A new Mac still needs something installed first |
| 7 | Port sharing / app-in-the-way handling | Folded into idea 1 |
| 8 | Capability check | Folded into idea 1 |
| 9 | Mac-side card library | Folded into idea 4 |
| 10 | Device backups and offline copy | Folded into idea 6 |
| 11 | Verified, resumable transfers | Folded into idea 6 |

## Session Log
- 2026-12-17: Initial ideation: 32 raw ideas, merged to 15 plus 3 combinations (18 candidates), 7 survived. Critique was done by the orchestrator, without a separate critic agent.
- 2026-12-17: User accepted the recommendations: update firmware first, brainstorm ideas 1 and 3 together as the first version. User asked whether it should be a real Mac app instead of a browser page; to be settled in the brainstorm.
