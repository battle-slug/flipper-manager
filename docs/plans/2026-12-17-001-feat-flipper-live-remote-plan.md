---
title: "feat: Flipper live remote, app launcher and status (V1)"
type: feat
status: active
date: 2026-12-17
origin: docs/brainstorms/2026-12-17-flipper-live-remote-requirements.md
---

# feat: Flipper live remote, app launcher and status (V1)

## Overview

Build one program for an Apple Silicon Mac that controls a USB-connected Flipper Zero from a browser page. V1 shows the Flipper's live screen, sends button presses, launches apps from the SD card and shows device status. Card reading and app management come later and reuse this base (see origin: `docs/brainstorms/2026-12-17-flipper-live-remote-requirements.md`).

## Problem Statement

The user wants to run their Flipper from their Mac instead of its small screen. The full goal is a card reader and complete device manager. V1 proves the USB connection and gives control of the apps already on the device.

## Before Building

- [x] **User:** update the Flipper to firmware 1.5.1 with [qFlipper](https://flipperzero.one/update), microSD card inserted
- [x] Leave the Flipper's USB port alone until the user confirms that the update is finished
- [x] Create the Git repository, with checks that refuse private data, keys and untested code (see `docs/development.md`)

## Rules for Building

The user added these on 2026-12-17. They apply to every phase.

- **Tests first:** write the test, watch it fail, then write the code. Tests run at least 98% of every package's code.
- **Nothing private in the repository:** no names, logins, keys, addresses, or details of the user's Mac or Flipper. Git hooks check every commit and message and, before a push, the whole history. The user's GitHub user name with GitHub's no-reply address may be on commits.
- **Nothing private from the program:** no tracking and no internet connections. Messages and logs never contain hardware IDs or Bluetooth addresses.

## What Research Changed

These come from the firmware 1.5.1 source, the official release package and a read-only check of the device. Where this table and the origin document differ, this table applies.

| Requirement | Change | Reason |
|---|---|---|
| R3 | The "no Flipper found" message also covers an app that has taken over USB and a Flipper that was locked with a PIN before the manager connected. After a PIN lock while connected, the message is "The Flipper isn't answering" | The first two make the USB port disappear. While connected, the port stays but is silent until the Flipper is unlocked |
| R6 | Other websites can neither **see** nor control the Flipper through the manager | The screen would leak too |
| R7 | The live screen may pause briefly, with a label, while the manager checks, closes or starts an app | Naming and closing apps, learning why one can't start, and how much memory an app has left, only work in the text console, which cannot run during a live session |
| R10 | The list comes from app files on the SD card | In 1.5.1 the main apps are files there, and the Flipper's own list command names only settings pages |
| R11, R12 | Some apps, including Snake, cannot be closed remotely. The user leaves those with Back on the live screen | They do not respond to the firmware's close request |
| R15 | "Old firmware" means older than 1.5.1 | Closing apps needs 0.104.0 or newer, and 1.5.1 is the version checked |
| Success criterion 2 | Excludes Bad USB, U2F, Remote (USB) and GPIO's USB-UART bridge | Remote (USB) takes over the USB port. The others refuse to run while the manager is connected |

## Deferred Questions, Answered

| Question from the origin document | Answer |
|---|---|
| How do streaming and input work, and how responsive are they? | Both use the Flipper's binary control protocol. A screen is 1,024 bytes and is sent when it changes. Phase 1 measured the speed: 95% of menu presses show a new picture within 31 ms |
| How are apps reported? | List `/ext/apps/<category>/*.fap` over the protocol |
| How can the open app be identified and closed? | The protocol says only whether an app is open. `loader info` and `loader close` in the console give its name and close it |
| How can the program holding the port be found? | Run `lsof` on the Flipper's `/dev/cu.*` and `/dev/tty.*` paths |
| How are other websites blocked? | Listen on 127.0.0.1 only, and accept only the manager's own Host and Origin. See Security |
| Which language and packaging? | Go, built as one file with the web page inside. See Technical Choices |

## Technical Approach

### Architecture

```mermaid
flowchart LR
  T1[Browser tab] <-->|WebSocket| S
  T2[Browser tab] <-->|WebSocket| S
  subgraph M[flipper-manager, one Go program]
    S[Web server] <--> D[Device service: one owner, one queue]
  end
  D <-->|USB serial| F[Flipper Zero]
```

The device service is the only code that touches the USB port. Tabs send it requests and receive state.

### Technical Choices

| Part | Choice | Reason |
|---|---|---|
| Program | Go 1.26.12 or newer | One file to run, with no runtime to install. Older versions have known security holes in the parts that the web server uses |
| USB | `go.bug.st/serial` v1.8.0 | Finds ports by USB ID and reports a busy port |
| Protocol | Generated from `flipperzero-protobuf` tag 0.25 | This exact commit is used by firmware 1.5.1. Code generation was tested |
| WebSocket | `github.com/coder/websocket` v1.8.16 | Small, with built-in Origin checks |
| Page | TypeScript and Vite, no UI framework | V1 is one screen. Reconsider when the card desk is planned |

### Project Layout

```text
cmd/flipper-manager/main.go       the program: puts the parts below together
cmd/devfake/                      the same program with a fake Flipper, development only
cmd/probe/main.go                 checks the connection to a real Flipper
cmd/gate/main.go                  checks every commit for private data, keys and tests
internal/usb/                     what a USB port can do, and one shared reader for it
internal/machost/                 finds the Flipper and whatever holds its port
internal/console/console.go       text console: prompt, device_info, loader info/close/open, free
internal/session/session.go       binary protocol: requests, replies, screen frames
internal/device/service.go        connection states, status, idle release
internal/device/tabs.go           what each tab sees and asks for
internal/device/messages.go       every message about the Flipper
internal/device/keys.go           press, long press, repeat, release
internal/device/launch.go         app list, launch and switch flow
internal/web/                     page, WebSocket, Host and Origin checks
internal/manager/manager.go       start, stop, single instance, open browser
internal/flipperpb/               generated protocol code
internal/fakeflipper/fake.go      scripted Flipper for tests
internal/gate/                    what cmd/gate looks for
proto/                            protocol files, pinned to tag 0.25
web/page.go                       puts the built page into the program
web/src/                          the page
web/browser/                      tests of the whole program in real browsers
docs/setup.md                     for the user
docs/development.md               for changing the code
```

### Connection States

```mermaid
stateDiagram-v2
  [*] --> Waiting
  Waiting --> Blocked: qFlipper running or port in use
  Blocked --> Waiting: check again every 2 s
  Waiting --> Connecting: Flipper found and port free
  Connecting --> UpdateNeeded: firmware older than 1.5.1
  UpdateNeeded --> Connecting: user clicks Check again
  Connecting --> Ready: session answers
  Connecting --> Connecting: no answer, wait for the Flipper
  Connecting --> Waiting: unplugged
  Ready --> Console: check, close or start an app
  Console --> Ready: done
  Ready --> Waiting: unplugged or silent for 5 s
  Ready --> Released: no tabs for 30 s
  Released --> Waiting: a tab opens
```

**Rules**

- Never open the port while qFlipper is running or another program holds it. This keeps automatic reconnect from interrupting a firmware update.
- In `UpdateNeeded`, close the port and stay off it until the user clicks "Check again".
- With no tabs open for 30 seconds, close the port so other tools, Bad USB and U2F can use it. A silent Flipper is the exception (see below).
- A connection that broke within 2 seconds is not tried again for 2 seconds, unless the Mac slept, because it would break again at once.

**Connecting**

1. Find a port with USB ID 0483:5740 and a serial number starting `flip_`.
2. Check for qFlipper and other port holders, then open the port exclusively.
3. Drop and raise the DTR signal, then wait up to 5 seconds for the `>: ` prompt. This gives a fresh console from any earlier state and leaves the Flipper's open app alone. It takes about 0.2 seconds. Do it directly after opening the port: a reset that arrives about 150 ms after the last console began makes the next one take about 4 seconds (measured on the real Flipper).
4. Read `device_info` for the name and firmware version.
5. Send `start_rpc_session`, read to the end of the echoed line, then require a reply to a ping.
6. Start the screen stream, read status and list apps.

If no prompt appears, report "The Flipper isn't answering", keep the port open and send nothing until the Flipper sends something. A busy or PIN-locked Flipper queues every change of DTR, and a full queue makes it restart (read in the firmware source). So never reset a silent Flipper a second time, also not by opening the port again. The port stays open as long as the Flipper is silent, also when the last tab closes, qFlipper opens or the Mac sleeps. Only unplugging ends the wait.

Known limit: while locked with a PIN, the Flipper ignores new connections. If the Mac sleeps or the cable is replugged during that time, the Flipper stays silent after unlocking until it is plugged in again (read in the firmware source).

**Leaving a session:** release held keys, stop the stream, then repeat step 3.

### Live Screen and Buttons

- Frames are 128x64, one bit per pixel, eight rows per byte, lowest bit at the top. Rotate the picture by the orientation sent with each frame.
- Software presses are not remapped for rotated apps, so the Up button always sends Up.
- The page sends only "key down" and "key up". The program sends the Flipper's event sequence:
  - Down: `PRESS`
  - Still held at 300 ms: `LONG`, then `REPEAT` every 150 ms
  - Up before 300 ms: `SHORT`, then `RELEASE`
  - Up later: `RELEASE`
- Release held keys when the remote loses focus, the pointer leaves a button, the tab closes or the session ends. After an unexpected disconnect, send `RELEASE` for all six keys on reconnect.
- Discard presses made while the screen is paused or disconnected. The screen is paused while an app starts, and while the Flipper keeps back the answer whether an app is open for more than 300 ms, because then an app is loading and keys would reach the next screen late.
- Keyboard: arrow keys, Enter for OK, Escape or Backspace for Back.
- Keep only the newest frame for each tab, so a slow tab skips frames and never blocks the Flipper. A new tab gets the latest frame at once.
- The first tab to press a key owns it until release.

### Launching an App

1. Ignore the click if a launch is already running.
2. If the Flipper is locked, ask the user to unlock it on the live screen first.
3. Ask whether an app is open. If not, go to step 7. If the chosen app takes the USB port, ask the user first, because this ends the connection. After the yes, start again at step 2, without asking that question again.
4. Switch to the console, read the app's name with `loader info`, and return to the live screen before showing anything. If it is the chosen app, focus the remote and stop. If another app in the list has a name that fits as well, nobody can tell which one is open: ask as in step 5.
5. Show which app is open, warn about unsaved work, and offer "Close it and continue" or "Cancel". Cancel has the initial focus, so a stray Enter does nothing.
6. After confirmation, run `loader info` again:
   - Same app: run `loader close`, then check for up to 5 seconds that it closed.
   - Different app: ask again with the new name.
   - No app: continue.
   - Cannot be closed, or still open after 5 seconds: return to the live screen, explain, and stop. Do not launch later.
7. Start the app by its file path. Allow 15 seconds, because loading from the SD card blocks other replies. Send nothing else in that time. If another app turns out to be open after all, go back to step 3 once, then say that the Flipper is busy.
8. If the Flipper only says that the app can't start, try once more in the console with `loader open "<path>"`, with the keys still paused, again for up to 15 seconds and with nothing else typed meanwhile. Then return to the live screen. The console leaves the largest free block about 10 KB larger than a live session does, which takes about 15 KB in all, and only its answer says why: NFC of 1.5.1 needs one free block of about 106 KB, and after hours of use the Flipper may not have one (`Preload failed, <path>: Not enough memory`). A restart frees it. Skip this try for an app that takes the USB port, and for a path that the console can't take. Without the console's answer, or with one that the manager doesn't know, name low memory first, then the app or the firmware.

   If the console opened the app, wait a second, because `loader open` answers as soon as the app runs and the app goes on taking memory for its start. Then ask `free` before returning. The session needs memory when it comes back, and firmware 1.5.1 restarts the Flipper when it can't get it. With less than 24,576 bytes free in all (about 15 KB for the session and its screen, plus about 9 KB for the app while it works), or a largest free block under 4,096 bytes, close the app again as in step 6, but only if it is still the app that the console opened, check that it has gone, then return to the live screen and say that the Flipper lacks memory, with both numbers. The block is for the session's two thread stacks: `start_rpc_session` runs in a thread with a 4,096-byte stack, as `free` does, whose block is free again when the session starts, and the session's own thread then needs 3,080 bytes for its 3,072-byte stack and the heap's block header. Even if the app doesn't close, say the same, add to the details that it may still be open, and return. If `free` answers in other words, keep the app open, as before this step.

Only accept paths from the list the program produced. Cancel any open confirmation after a disconnect, Mac sleep or closed tab. A launch from another tab withdraws an open confirmation. If the connection is lost while an app that takes the USB port starts, that is the expected result and not an error.

**App labels**

| App | Shown as |
|---|---|
| Bad USB, U2F | Unavailable: "Needs the USB connection. Use it on the Flipper with the manager stopped" |
| Remote (USB) | Warning before launch: "This disconnects the manager until you close the app on the Flipper" |
| GPIO | Available, with a note that its USB-UART bridge only works with the manager stopped |
| Other shipped apps | Normal name |
| Apps the manager does not know | Name made from the file name |

### Status

| Item | Source | Refresh |
|---|---|---|
| Name, firmware | `device_info` | On connect |
| Battery level and charging | Protocol property `pwrinfo` (`charge.level`, `charge.state`) | Every 30 s |
| SD card space | Protocol storage info for `/ext` | On connect and every 60 s. Without a card, every 5 s |
| App open or not, keypad locked or not | Protocol lock status and desktop status | Every 2 s. Also the connection check, paused during a launch. The keypad comes first, because the Flipper keeps the other answer back while an app loads, for up to 15 s. The open app's name is forgotten after a key from the page and after an answer that came late, because another app may be open by then |

Known limits: an app switch made with the Flipper's own buttons between two checks, without a slow answer, leaves the old name until the next key from the page or the next launch. Keys pressed in the first 300 ms of a slow answer still reach the next screen late.

### Messages the User Sees

| Situation | Message and next step |
|---|---|
| No Flipper found | "No Flipper found. Connect it with a data cable and unlock it. If an app such as Remote (USB) is open on it, close that app." |
| Port in use | "{Program} is using the Flipper. Quit it and this page will connect by itself." The program is "Another program" if macOS does not name it |
| qFlipper running | "qFlipper is open. Finish there, then quit it." |
| macOS gives no answer about the port | "Your Mac didn't say whether another program is using the Flipper. This page keeps trying. If nothing changes, restart your Mac." |
| Not answering | "The Flipper isn't answering. It may be locked or waiting for a button press. If not, unplug it and plug it back in." |
| Old firmware | "Firmware {version} is too old. Stop the manager, update with qFlipper, then start it again." |
| An app has taken the USB port | "{App} is open on the Flipper and uses the USB connection. Close it on the Flipper and this page will connect by itself." |
| Newer or custom firmware | Connects, with "Not tested with firmware {version}. Some things may not work." |
| No SD card | "There is no SD card in the Flipper. Insert the SD card to see your apps." |
| No app files | "The Flipper's apps are missing from the SD card. Stop the manager, run the firmware update again in qFlipper, then start the manager again." |
| App list failed | "The app list couldn't be read. Refresh the list." |
| Flipper locked | "The Flipper is locked. Press Back three times quickly on the live screen, then open {App} again." |
| App will not close | "{App} can't be closed from here. Press Back on the live screen until it closes." |
| App will not start | "{App} couldn't start. It may not match your firmware. Stop the manager, update the app, then start the manager again." If the Flipper doesn't say why: "{App} couldn't start. Restart the Flipper to free working memory: on the Flipper itself, hold Left and Back for 5 seconds. If that fails, stop the manager, update the app or the firmware, then start the manager again." |
| Not enough memory for the app, or the app left too little for the live screen | "The Flipper doesn't have enough working memory to open {App}. Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again." |
| App file gone | "{App} is no longer on the SD card. Choose another app." |
| Another app keeps opening | "The Flipper is busy and can't open {App} now. Wait a moment, then try again." |
| Connection lost during a launch | "The connection was lost while opening {App}. If {App} isn't open when the Flipper is back, open it again." |
| Answer not understood | "The Flipper gave an answer the manager doesn't understand. Close the open app on the live screen, then try again." |
| Manager stopped | "The manager has stopped. Start it again on your Mac." |

If an app was closed for a launch that then ends with a message, the message adds "{App} was closed.", because work may have been lost there.

Each message has a "Technical details" section. Leave the Flipper's hardware ID and Bluetooth address out of it and out of logs.

### Security

- Listen on `127.0.0.1:47800` only.
- Reject any request whose Host is not `127.0.0.1:47800` or `localhost:47800`. The WebSocket library trusts any Origin that matches the Host, so this check is needed to stop DNS rebinding.
- Require a matching Origin on the WebSocket, and reject a missing one.
- Reject any request that the browser marks as coming from another website (`Sec-Fetch-Site` other than `none` or `same-origin`). Such a website could open the manager in a window and let a double click land in it.
- Do not allow the page to be framed, and allow only its own scripts (Content-Security-Policy).
- Change device state only through the WebSocket, never through a plain web request.
- Show names from the Flipper as text, never as HTML.
- Make no exception for development. `cmd/devfake` serves the built page under the same rules.

Other programs run by the same Mac user are out of scope, because they can already open the USB port directly.

### Starting and Stopping

- Start from Terminal. Print the address and open the browser.
- If the manager is already running, open its page and exit. If another program uses port 47800, say so and accept `--port`.
- On Ctrl-C or a closed Terminal window, release keys, end the session, close the port and tell open pages. Leave the Flipper's app open.
- Treat waking from sleep as a lost connection.

## System-Wide Impact

- **Interaction graph:** a click goes from the tab to the web server, the device queue and the USB port. The result returns as a state update to every tab. Launching can also switch between session and console, which pauses the screen for all tabs.
- **Error propagation:** USB and protocol errors become one of the messages above in `internal/device`. The web layer never invents its own device errors. Only connecting is retried automatically. Launching and closing are not.
- **State lifecycle risks:** held keys, a half-finished app switch and an outdated confirmation are the risky states. Each has a cleanup rule above. The program stores nothing on disk.
- **API surface parity:** the WebSocket is the only interface, and all tabs use the same messages.
- **Integration scenarios:** see the fake Flipper tests in Phase 2 and the device checklist in Phase 5.

## Implementation Phases

### Phase 1: Prove the connection

- [x] Create the Go module, pinned `proto/` files and generated code
- [x] Build `internal/usb`, `internal/console` and `internal/session` (commit 1a6106a; tests in internal/usb/stream_test.go, internal/console/console_test.go, internal/session/session_test.go)
- [x] Write a small test command that connects, reads status and counts frames (cmd/probe, commit 55f7e4a; TestPrintsWhatItFinds and TestCountsThePicturesOfThreeSeconds in cmd/probe/main_test.go)
- [x] With the user's go-ahead, measure on the updated Flipper, using only the main menu

**Gate:** at least 95% of menu presses show a new frame within 100 ms, and leaving and re-entering a session works 20 times in a row. These targets are our own choice. If they are missed, stop and review before building the page.

**Passed on 2026-12-17:** all 60 presses showed a new picture, 95% of them within 31 ms. All 20 switches worked, the slowest in 0.34 s.

### Phase 2: Device service

- [x] Build `internal/fakeflipper` with prompt, session, frames, app states and forced disconnects (commit 1a6106a; TestTwentyRoundsBetweenConsoleAndSession, TestPicturesFollowTheKeys, TestOpenNameAndCloseAnApp and TestSessionEndsWithTheCableAndWorksAgainAfterReplugging in internal/fakeflipper/integration_test.go)
- [x] Build connection states, queue, keys, health check and idle release (commits 1a6106a, 3eb4ac1; TestLastTabCloses and TestFlipperFallsSilentWhileReady in internal/device/service_test.go, TestKeysHeldKeyRepeats in internal/device/keys_test.go)
- [ ] Detect qFlipper and port holders. Confirm qFlipper's process name once it is installed (partly: detection in TestQFlipperRunningWithTheRealPgrep and TestHoldersWithTheRealPrograms, internal/machost/programs_test.go; process name not confirmed)
- [x] Test: unplugging in every state, silent port, busy port, qFlipper running, PIN lock, sleep (TestCableIsPulled*, TestSilentFlipperIsPluggedInAgain, TestPortInUse, TestQFlipperKeepsThePortClosed, TestLockWithPIN* and TestWakingFromSleepConnectsAgain in internal/device/service_test.go; TestCableIsPulledDuringALaunch in internal/device/launch_test.go; TestRandomUse in internal/device/random_test.go)
- [x] Test: a key held during a tab close, a disconnect and an app switch always ends in `RELEASE` (TestNoKeyStaysPressed in internal/device/launch_test.go)
- [x] Run all tests with Go's race detector (the pre-commit gate runs go test -race ./..., internal/gate/code.go; passed again on 2026-12-17 with one real-Mac test skipped)

### Phase 3: Page with live remote and status

- [x] Build `internal/web` with the security rules and tests for each (commit 3eb4ac1; TestRefusesOtherHosts, TestOnlyAnswersGetAndHead, TestProtectsEveryAnswer and TestRefusesWhatOtherWebsitesAskFor in internal/web/server_test.go; TestOnlyItsOwnPageMayConnect in internal/web/socket_test.go; TestListensOnlyOnThisMac in internal/manager/manager_test.go)
- [x] Build the screen, buttons, keyboard control with a visible focus state, status and messages (commit 0cad2bc; web/src/screen.test.ts, keys.test.ts, status.test.ts and messages.test.ts; focus styles in web/src/style.css)
- [x] Test frame drawing in all four orientations ('draws a horizontal picture as it is on the panel' and the three tests after it in web/src/screen.test.ts)
- [x] Test two tabs, a slow tab and a page left open after the program stops ('two tabs show the same' in web/browser/tabs.test.ts; TestSlowTabGetsOnlyTheNewestState in internal/device/tabs_test.go; 'says that the manager has stopped, and comes back with it' in web/browser/connection.test.ts)

### Phase 4: App launcher

- [x] List apps with labels, plus the missing SD card and missing app messages (TestShippedApps in internal/device/apps_test.go; TestSDCardIsMissing and TestSDCardWithoutApps in internal/device/service_test.go; all 11 apps with the right labels on the real Flipper, 2026-12-17)
- [x] Build the launch and switch flow with the confirmation dialog (commits 3eb4ac1, 0cad2bc; TestYesClosesTheAppAndStartsTheOther in internal/device/launch_test.go; web/src/dialog.test.ts; NFC opened from the page on the real Flipper, 2026-12-17)
- [x] Test every branch of step 6 in "Launching an App", plus double clicks, a failed start and a disconnect while the dialog is open (TestYesClosesTheAppAndStartsTheOther, TestYesDoesNotCountForAnotherApp, TestOpenAppIsClosedOnTheFlipperDuringTheQuestion, TestAppCannotBeClosed and TestAppFailsToStart in internal/device/launch_test.go; TestOnlyOneLaunchAtATime in internal/device/tabs_test.go; 'takes a question back when the Flipper is unplugged, and changes nothing' in web/browser/launch.test.ts)

### Phase 5: Finish

- [ ] Package as one Apple Silicon file and check whether macOS shows any approval prompt (partly: one file with the page inside, "Build it" in docs/setup.md and TestFilesIsTheContentOfDist in web/page_test.go; approval prompt not checked)
- [x] Write `docs/setup.md`: first start, firmware update, common problems. Include "stop the manager before updating" (commit 21face5; sections "Start it", "Update the Flipper's firmware" and "If something doesn't work")
- [ ] Complete the device checklist with the user

**Device checklist:** follow the setup guide from scratch, use Sub-GHz, NFC and Infrared without touching the Flipper, play Snake, switch from Sub-GHz to NFC, unplug and reconnect, lock and unlock with a PIN, sleep and wake the Mac, open qFlipper while the manager is running. When the console opens NFC with little memory left (step 8), compare `free` straight after `loader open` with `free` a second later, to check that a second is enough for the app to take its memory. Measured on 2026-12-17 with firmware 1.5.1, but not with little memory left: NFC had taken all its memory by the time `loader open` returned. From 0.01 s to 2 s after it, `free` read 37,928 to 37,976 bytes, with a largest block of 26,096 to 28,176 bytes. So the wait is a margin for apps that take memory later. The guard build then opened NFC from the page twice and closed it with Back, with no message and no restart.

## Acceptance Criteria

### Functional

- [x] R1, R2: one command opens the page and connects without choosing a port (real Flipper at 78c6194: connected by itself with one command, 2026-12-17; TestRunsUntilItIsStopped in internal/manager/manager_test.go)
- [ ] R3: unplugging, restarting or a PIN lock shows the right message, and the page reconnects by itself (partly: simulated Flipper only, TestCableIsPulledWhileReady and TestLockWithPINWhileReady in internal/device/service_test.go and the PIN-lock flow on 2026-12-17; unplugging and PIN lock on the real Flipper not done)
- [x] R4: a busy port names the program when macOS reveals it, and connects once it is free (TestPortInUse in internal/device/service_test.go; TestHoldersWithTheRealPrograms in internal/machost/programs_test.go)
- [x] R5: two tabs show the same state, and their actions do not conflict (the three tests in web/browser/tabs.test.ts; TestRandomUse in internal/device/random_test.go)
- [x] R6: requests with a foreign Host or Origin, or no Origin on the WebSocket, or from another website, are refused (TestRefusesOtherHosts and TestRefusesWhatOtherWebsitesAskFor in internal/web/server_test.go; TestOnlyItsOwnPageMayConnect in internal/web/socket_test.go)
- [x] R7, R8, R9: live screen, six buttons, long presses and clear keyboard focus all work (real Flipper 2026-12-17: live picture at 78c6194, 1,200 presses through the page on earlier code; all six keys and long presses in web/browser/keys.test.ts, with the simulated Flipper; 'says in words whether the keyboard controls the Flipper' in web/src/keys.test.ts)
- [x] R10: every `.fap` file under `/ext/apps/<category>/` is listed with the right label (all 11 apps with the right labels on the real Flipper, 2026-12-17; TestShippedApps and TestOnlyAppFilesAreListed in internal/device/apps_test.go)
- [x] R11, R12, R13: no app is ever closed without a confirmation naming that same app, or saying its name is unknown (checkAgreement in internal/device/bench_test.go checks every close in the device tests; TestYesDoesNotCountForAnotherApp and TestOpenAppWithoutAName in internal/device/launch_test.go)
- [x] R14, R15: all status items are shown, and every blocked action gives a reason and next step (real Flipper 2026-12-17: firmware, battery and SD card shown; 'shows the name, firmware, battery and SD card of the Flipper' in web/src/status.test.ts; TestMessages in internal/device/messages_test.go; NFC failing for lack of memory gets the general "couldn't start" message until the NFC message change is merged)
- [ ] R16, R17: the setup guide works from scratch, and every message matches the table above (partly: messages match the table, TestMessages in internal/device/messages_test.go; the guide not yet followed from scratch)

### Non-functional

- [ ] The Phase 1 speed target still holds in the finished page (partly: 1,200 presses through the page on the real Flipper, none over 32 ms, 2026-12-17, but on code before 78c6194, which changed how internal/device handles keys and checks; not measured since)
- [x] No key stays stuck after any tested failure (TestNoKeyStaysPressed in internal/device/launch_test.go; TestKeysRandomUseNeverLeavesAKeyStuck in internal/device/keys_test.go)
- [ ] The manager never opens the port while qFlipper is running (partly: TestQFlipperKeepsThePortClosed and TestQFlipperUpdatesTheFlipper in internal/device/service_test.go; qFlipper's process name not yet confirmed)

### Quality

- [x] Go and page tests pass, including the race detector, and run at least 98% of the code (2026-12-17 at dcba52f: go test -race ./... passed with TestNewAsksTheRealMac skipped, every package 99.3% or more apart from generated code; the page's 220 tests at 100%; 46 browser tests passed)
- [ ] The device checklist is completed on the real Flipper

## Dependencies and Risks

| Risk | Response |
|---|---|
| Streaming is slower than expected | Phase 1 gate, before any page work |
| The manager interrupts a firmware update | qFlipper check, port released on old firmware, setup guide warning. A browser-based updater is not detected between its own reconnects, so the guide and every message that asks for an update say to stop the manager first |
| Firmware behaves differently from its source | Phase 1 and the device checklist test the real device |
| A later firmware changes the console text | Show "Not tested" for newer versions, and keep all console parsing in `internal/console` |
| Closing an app loses unsaved work | Confirmation that names the app and is checked again just before closing |
| An app that the console opened leaves too little memory for the session, and the Flipper restarts when the live screen comes back | Step 8 closes it below 24,576 bytes free or a 4,096-byte block. The session comes back all the same if the manager can't close the app, and on the next connection, without a new check, if the connection is lost or the Mac sleeps between `loader open` and the close. These cases keep the risk of a restart. The limits come from measurements with firmware 1.5.1, and other firmware may need more |
| The protocol repository has no licence file | Fine for personal use. Settle this before sharing the program |

## Alternatives Considered

- **Browser talks to USB directly:** rejected in ideation. Several tabs could not share the port, and browser support is limited.
- **Mac app window first:** the user chose the browser page first. The page can move into an app window later.
- **Node.js program:** it would need a runtime and a native USB module on the Mac.
- **Pressing Back repeatedly to close apps:** it could trigger actions inside an app. `loader close` is the firmware's own request to exit.

## Out of Scope

Carried from the origin document: card reading screen, card library, installing or deleting apps, file management, firmware updating, dedicated hardware controls, Intel Macs, public download, Apple signing, automatic updates, several Flippers and Bluetooth.

Recording real USB sessions (ideation idea 7) also waits. V1 uses a scripted fake Flipper instead.

## Sources

- **Origin document:** [docs/brainstorms/2026-12-17-flipper-live-remote-requirements.md](../brainstorms/2026-12-17-flipper-live-remote-requirements.md). Carried forward: browser page first, a Mac program owns the USB port, Apple Silicon only, ask before closing an app, update firmware first.
- **Ideation:** [docs/ideation/2026-12-17-flipper-mac-manager-ideation.md](../ideation/2026-12-17-flipper-mac-manager-ideation.md)
- **Firmware 1.5.1 source:** [flipperzero-firmware](https://github.com/flipperdevices/flipperzero-firmware/tree/1.5.1)
  - App start and lock status: `applications/services/rpc/rpc_app.c`
  - Screen and input: `applications/services/rpc/rpc_gui.c`, `applications/services/gui/gui.c`, `applications/services/gui/view_port.c`
  - Button timing: `applications/services/input/input.c`
  - Naming and closing apps: `applications/services/loader/loader_cli.c`, `furi/core/event_loop.c`
  - USB console and PIN lock: `applications/services/cli/cli_vcp.c`, `applications/services/desktop/desktop.c`
  - USB conflicts: `applications/main/bad_usb/bad_usb_app.c`, `applications/main/u2f/u2f_app.c`, `applications/system/hid_app/hid.c`, `applications/main/gpio/usb_uart_bridge.c`
- **Protocol:** [flipperzero-protobuf 0.25](https://github.com/flipperdevices/flipperzero-protobuf/tree/0.25)
- **Official Mac app, for session and rotation handling:** [qFlipper source](https://github.com/flipperdevices/qFlipper)
- **Firmware update and recovery:** [update guide](https://docs.flipper.net/zero/basics/firmware-update), [recovery guide](https://docs.flipper.net/zero/basics/firmware-update/firmware-recovery)
- **WebSocket Origin rules:** [coder/websocket](https://github.com/coder/websocket)
