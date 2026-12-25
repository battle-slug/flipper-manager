---
title: "feat: Signal Scanner's data on the manager's page, explained"
type: feat
status: completed
date: 2026-12-25
origin: docs/brainstorms/2026-12-25-signals-page-requirements.md
---

# feat: Signals on the manager's page

## Overview

Below the Flipper's screen, the page gets a section for what [Signal Scanner](2026-12-25-002-feat-signal-scanner-plan.md) has saved: its folders, the signals in each, and everything about one signal, with explanations and links. The manager reads the SD card over the connection it has anyway, and lets rtl_433 on the Mac name the recordings (see origin: `docs/brainstorms/2026-12-25-signals-page-requirements.md`).

## What the owner sees

```text
+--------------------------------------------+
|  the Flipper's screen          buttons     |
+--------------------------------------------+
|  Signals around the Flipper      Refresh   |
|                                            |
|  Today, 12:03      1 h 0 min   41 recorded |
|  listening now                             |
|  Today, 12:02      1 min        1 recorded |
+--------------------------------------------+

|  All folders                               |
|  Friday, 25 December 2026, 12:03           |
|                                            |
|  Devices with a name                       |
|  Nexus-TH    21.5 °C  45 %    heard 6 times|
|                                            |
|  Signals       Show 78 without a recording |
|  12:41:07  Nexus-TH       433.92   weak    |
|  12:39:55  A remote?      315      strong  |
|                                            |
|  About this listening                      |
|  > Silence on 433.92 MHz        -95 dBm    |

|  Back to the folder    Earlier    Later    |
|  Nexus-TH                                  |
|  Thermometer, 12:41:07                     |
|                                            |
|  Temperature   What a thermometer sends... |
|  21.5 °C       What this value means...    |
|                Read more: ...              |
|  (every value like this)                   |
|  ||| | || |||  the pulses                  |
```

Rows are links with addresses of their own (`#signals/2026-12-25_120339/00012`), so the browser's Back works, and so does a second tab.

## How it works

### The app lets others read (R4)

In the firmware, opening a file that another program has open doesn't fail. **It waits until the file is closed, however long that takes** (`storage_file_open`, `FuriWaitForever`). While Signal Scanner holds its tables open, a request for them would hang the whole USB session. So the app collects its lines in memory and opens a table only to add them, every 10 seconds. A crash then costs 10 seconds of lines instead of a minute.

The manager must not be used with the build of this morning while that one listens. It exists on one Flipper only, and gets replaced first.

### Reading the card (R13, R14)

- `session.Read` asks for the size of a file, refuses one that is too large, and then takes it in parts. The limit of 5 seconds counts from the last part, because a long table takes longer than that.
- The Flipper answers one request after the other. So the manager reads one file at a time, between its own checks, and an app that is to be launched comes first.
- Folder names must look like the app's (`2026-12-25_120339`), and recordings like `00001`. Everything else is refused before the Flipper hears of it. There is no request for writing.

### Naming (R6-R8)

- **Work happens only while a page asks.** Each request for a folder goes on for up to a second: it reads the next recordings, has them named, and answers with all that is known by then and how many are left. The page asks again at once while something is left. Nobody looks, nothing runs.
- The strongest recordings come first, because they are the most likely to be whole. An opened signal comes before all others.
- What was read stays in memory until the manager stops: tables, names and values, but no pulses. A folder is read again only if its table has grown.
- **rtl_433** gets the recording as radio samples through a pipe, as in `cmd/signals`. Its answer has the model, all values, and the number of its decoder, which its own help text describes in words. The manager looks for the program in the path and in Homebrew's two folders, on every visit, so that it needs no restart after an installation.
- **Shape.** For every recording, with or without rtl_433, the manager works out: packets, how many are the same, the shortest step, the way the bits are coded, and their number. What usually sends like that is not a rule of our own: tried on 516 public recordings of known devices, such rules were wrong more often than right. Instead the page has a small table, counted once from [these recordings](https://github.com/merbanan/rtl_433_tests): how many models of each kind send in the same way on the same band. So it can say "14 of 16 known devices that send like this are weather sensors", or that there are too few to say.

### Requests

New are three addresses, for reading only, next to the WebSocket. They pass the same checks of host and origin.

| Address | Answer |
|---|---|
| `/api/signals` | the folders: began, length, recordings, listening or not, and whether rtl_433 is there |
| `/api/signals/<folder>` | its numbers, devices and signals, and how many are still to be read |
| `/api/signals/<folder>/<recording>` | one signal with all its lengths, packets, shape and values |

Not the WebSocket, because this data belongs to one tab and one moment. The state that all tabs share stays as small as it is.

### Explanations (R9-R12)

They are part of the page, one entry for each piece of data: a title, what it is, how it is measured, what this value means, and links. The text about the value is worked out from it, such as "15 dB above the silence: weak".

- Every value that rtl_433's decoders give at least ten times gets a text of its own. The others are explained by their unit or, at the end, by saying that rtl_433 gives a value of this name.
- A model links to its decoder in rtl_433's sources, where its makers, its message and often a picture are described. The page has a list of which model belongs to which file. It holds names only.
- A test checks that every entry has a text and a link. The links themselves are opened once by hand, with a script that stays out of the repository, because tests must not use the internet.

## The open questions from the origin

| Question | Answer |
|---|---|
| How fast can the manager read while the app listens, and does that disturb it? | Measured in step 6, before the sizes and pauses above become final. |
| In which order are recordings named, and what is kept? | Strongest first, the opened one before all. Names and values stay in memory, pulses don't. |
| Which features of the pulses say something about the sender? | Number of packets that are the same, how pulses and pauses code the bits, how many bits, how long it lasts, AM or FM, and the band. |
| Which pages are good and lasting enough? | rtl_433's sources, the Flipper's own documentation, Wikipedia, makers' data sheets, and the authorities' own pages. No shops, and no forums. |

## Steps

Each step is test first and ends with a commit through the gate.

- [x] **1. The app closes its tables.** `flipper/files.c`: lines wait in memory, and are added every 10 s, every minute and at the end. The fake storage refuses a second opening, as a wait without an end would.
- [x] **2. Reading over the connection.** `internal/session`: size and content of a file. `internal/device`: readings take their turn with everything else, and fail at once without a connection. The fake Flipper has files, and hangs on one that is open, like the real one.
- [x] **3. What a folder says.** `internal/signals`: folders, tables, devices with all values, shape, from any card, so that `cmd/signals` uses the same code. rtl_433's description of its decoders.
- [x] **4. The three addresses.** `internal/web`, wired in `internal/manager`, described in `docs/protocol.md`. `cmd/devfake` gets made-up folders, and a stand-in for rtl_433.
- [x] **5. The page.** `web/src/signals.ts` and its parts: folders, folder, signal, the picture of the pulses, explanations and links. Browser tests: browse, go back, keyboard, no key reaches the Flipper, no connection, no data, no rtl_433.
- [x] **6. On the Flipper, with the owner's OK:** fresh backup, the new build, then the page while it listens. Measure how fast files are read, and whether rounds get slower or recordings get lost.
  - Half an hour on 2026-12-25, by the owner's choice without another backup. The first 15 minutes alone: 12.73 ms a round, nothing recorded, nothing lost. Then 15 minutes with the page open: 12.84 ms a round, 29 recordings, 3 lost, at least 49 KB of memory free. So reading costs the rounds about 1%.
  - The list of folders came after 0.13 s, the open folder with its 421 signals after 0.6 s, and a recording with 3,913 lengths after 0.9 s. Reading all 29 recordings, 160 KB, took 2.2 s. The four keys that were pressed meanwhile brought their pictures after 0.08 to 0.13 s, and without reading after 0.02 to 0.07 s.
  - The recordings showed what the page explained badly: a remote control was "perhaps a weather sensor", a strong sender after a stronger one "far away", and noise an alarm sensor. That is repaired.
  - The manager now reads KeeLoq itself, which many remote controls use. rtl_433 expects a longer wake-up than some of them send.
- [x] **7. Words.** `README.md`, `docs/setup.md` (rtl_433), the app's README. Open every link once.

## Acceptance criteria

- [x] With the app listening, the page shows today's folders, and an open folder grows by itself.
- [x] A made-up thermometer shows its model, 21.5 °C and 45 %, each with an explanation and a link.
- [x] Without rtl_433, every signal still opens with its picture, its numbers and what usually sends like that, and one line says how to get names.
- [x] No value in the opened signal is without an explanation, and no explanation without a link.
- [x] No link contains a device's number or anything else that was recorded.
- [x] The page makes no request to another address, in any browser test.
- [x] Reading a folder never delays a key by more than the time for one file.
- [x] A name outside the app's folder is refused, whatever the page asks for.

## Risks

- **A long table.** A file can only be read whole. While a table of 1 MB is on its way, keys wait. The page asks for it less often the longer it takes.
- **Wrong names.** Some of rtl_433's decoders have no checksum and find a device in noise. The page says how often a device was heard, and that a single time may be chance.
- **Links die.** They go to pages that have been there for years. A dead one costs a click, and the text stays.

## Left out

Deleting, copying, sending, alarms, and the list of devices that the finished app will keep. All as in the origin.

## Sources

- **Origin:** [requirements](../brainstorms/2026-12-25-signals-page-requirements.md): rtl_433 on the Mac, short lists and one long page per signal, explanations shipped with the page, tables that others can read.
- Patterns: `internal/device/service.go` (`serve`), `internal/session/requests.go` (`List`), `web/src/apps.ts` (rows), `web/browser/manager.ts` (no foreign request).
- Firmware 1.5.1: `applications/services/storage/storage_external_api.c` (waiting for a file), `applications/services/rpc/rpc_storage.c` (reading in parts of 512 bytes).
- [rtl_433](https://github.com/merbanan/rtl_433), a separate program under the GPL.
