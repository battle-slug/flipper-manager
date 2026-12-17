---
date: 2026-12-17
topic: flipper-live-remote
---

# Flipper Manager V1: Live Remote, Launcher and Status

## Problem Frame

The user has a Flipper Zero connected by USB and wants to run it from their Mac instead of its small screen and buttons. The full goal is a card reader and complete device manager. V1 proves the USB connection and gives control of every app already on the device, as the base for card reading and app management.

Source: `docs/ideation/2026-12-17-flipper-mac-manager-ideation.md` (ideas 1 and 3).

## Requirements

**Starting and connecting**
- R1. The user starts one program on their Mac, and the interface opens in their browser at a localhost address.
- R2. The program finds a connected Flipper without the user choosing a port.
- R3. If the Flipper is missing, unplugged or restarting, the page says so and reconnects by itself when the device returns.
- R4. If another program is using the Flipper's USB port, the page says so, names the program when it can, and says how to fix it.
- R5. Several browser tabs can be open at once. They show the same state, and their actions don't conflict.
- R6. The manager can be reached only from this Mac, and other websites open in the browser cannot control the Flipper through it.

**Live remote**
- R7. The page shows the Flipper's screen live.
- R8. The user can press Up, Down, Left, Right, OK and Back by clicking or with the keyboard, including long presses.
- R9. Keyboard control is active only when the remote has focus, and the page shows when it is active.

**App launcher**
- R10. The page lists the apps the connected Flipper reports, and the user can open one with a click.
- R11. If another app is open, the manager says which one when it can, warns that unsaved work may be lost, and offers "Close it and continue" or "Cancel".
- R12. After the user confirms, the manager closes the open app, checks that it closed, then launches the chosen one. If it won't close, the manager stops, says so, and points the user to the live screen.
- R13. The manager never closes an app without confirmation.

**Status**
- R14. The page shows device name, connection state, battery level and charging state, firmware version, and SD card space.
- R15. When an open app or old firmware prevents an action, the page gives the reason and the next step.

**Setup and errors**
- R16. Setup instructions cover first start, macOS approval prompts if any, updating the firmware, and common problems.
- R17. Every error message says in plain words what happened and what to do next. Technical detail is available separately.

## Success Criteria
- Following only the setup instructions, the user gets from a connected Flipper to a working live screen.
- The user can open, use and leave any listed built-in app without touching the Flipper, except where the app itself needs a physical action.
- Screen and buttons feel responsive enough to play the Snake game.
- Unplugging and reconnecting recovers without restarting the program.
- Launching an app while Sub-GHz is open follows R11 to R13.

## Scope Boundaries
- Not in V1: a dedicated card reading screen or card library, installing or deleting apps, file management, firmware updating, and dedicated hardware controls. Built-in card apps can still be used through the live remote.
- One user and one Apple Silicon Mac. No Intel build, public download, Apple signing or automatic updates.
- One Flipper at a time.
- USB only, no Bluetooth.

## Key Decisions
- **Browser page first:** Quickest to build and change. The page can move into a Mac app window later.
- **A Mac program owns the USB port:** There is one port, and several tabs must share it.
- **Apple Silicon only:** The user narrowed this from the original "any Mac".
- **Ask before closing an app:** An open app can hold unsaved captures.
- **Update firmware first, with Flipper's official updater:** Newer firmware may change the commands V1 relies on.

## Dependencies / Assumptions
- The user updates the Flipper to current firmware before development against the device starts.
- An unfinished update on the SD card must not be installed.
- Assumed, not tested: the firmware can stream its screen and accept button presses over USB at a usable speed.

## Outstanding Questions

### Resolve Before Planning
None.

### Deferred to Planning
- [Affects R7, R8][Needs research] How do screen streaming and button input work on the updated firmware, and how responsive are they?
- [Affects R10][Needs research] How does the updated firmware report its apps, including external ones?
- [Affects R11, R12][Needs research] What is the most reliable way to identify and close the open app?
- [Affects R4][Technical] How can the program holding the port be identified?
- [Affects R6][Technical] How will requests from other websites be blocked?
- [Affects R1][Technical] Which language and packaging best suit a single program on an Apple Silicon Mac?

## Next Steps
→ `/ce:plan` for structured implementation planning
