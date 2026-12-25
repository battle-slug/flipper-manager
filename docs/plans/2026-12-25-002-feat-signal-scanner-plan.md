---
title: "feat: Signal Scanner, a list of what sends around the Flipper"
type: feat
status: active
date: 2026-12-25
origin: docs/brainstorms/2026-12-25-signal-scanner-requirements.md
---

# feat: Signal Scanner

## Overview

One app for the Flipper that listens on Sub-GHz, names what it hears, lists it in plain words and saves everything on the SD card. A page of its own reads cards, tags and readers. V1 needs only the Flipper. Infrared (R5) waits, as the owner decided on 2026-12-25 (see origin: `docs/brainstorms/2026-12-25-signal-scanner-requirements.md`).

Listening comes first. How much the Flipper really catches is the big unknown, and which sensors are worth reading depends on what is around. So part 1 is an early build that only listens and records. Its recordings settle the numbers and the sensors for the rest.

## What the owner sees

1. **Open the app.** It listens at once, also while the screen is dark. The list fills by itself, last heard first, and the LED blinks for a new device. The top row counts the devices, and those first heard in the last 5 minutes.
2. **OK opens an entry** with everything known about it. Right shows one kind at a time.
3. **Left is the card page.** Hold a card, tag or reader to the back, and its text appears. Listening pauses meanwhile, and the screen says so.
4. **Left again** lists earlier folders by date. OK opens one as the same kind of list. Listening goes on meanwhile.
5. **Back leaves.** Everything is already saved.

The cursor stays on its entry when the order changes. If it is on the first row, it stays there and shows the latest. An open entry is never dropped from a full list.

## How it works

### Listening (R1-R4, R6)

- **Rounds.** The radio visits 315, 345, 390, 433.92, 868.35 and 915 MHz for 2 ms each. The firmware's own call to change the frequency calibrates the receiver. With all that belongs to it, a change takes 1.0 to 1.3 ms on the Flipper, more than a tick of the processor. So the first of two readings comes as soon as the strength has settled, and the second one after the next tick, 0 to 375 µs late in turns, because readings at every tick can keep step with a signal whose bits last whole ms, and then always miss it.
- **Stop.** A strength 7 dB above the band's own floor stops the round, and more in a band that does so for nothing again and again. The floor follows the quiet readings slowly, so that a constant transmitter becomes part of it.
- **AM or FM.** All bands are watched with the AM setting, the widest one. At a stop, the app records at once and looks at the receiver's data 24 times within 3 ms. Gaps mean AM. Without any it is FM: then it loads the FM setting and goes on. What that setting doesn't hear counts as nothing. So every band gets both, which is more than R2 asks. (At first the strength decided. It is too slow for that: see step 1.6.)
- **Still there?** In AM, as long as pulses come evenly. In FM, as long as the strength is up.
- **End.** 40 ms of silence, 3 s, or 4,096 lengths. Then the rounds go on.
- **Two settings of our own.** They are the firmware's AM650 and FM476 without automatic calibration, because the app has just calibrated. FM also gets four times the data rate (MDMCFG4 0x69 instead of 0x67). The receiver then gives lengths in steps of about 6.5 µs instead of 26.
- **Rhythm.** After three signals of one device whose distances are multiples of one period, the app expects the next. It is on that frequency, with the right setting, 30 ms before the time, and waits until 30 ms after. Each miss widens this by 20 ms. After five misses it stops expecting. **Cut-off signals count too.** The rounds always come too late for a sensor that sends one short packet, so its first signals are never whole. If only whole signals counted, the simulation would catch 54% instead of 95%.

These numbers are start values from the simulation. Part 1 sets the final ones.

### From a signal to an entry (R7-R11, R24)

A finished recording is tried in this order:

1. **The firmware's decoders,** with a list of our own that holds its 51 protocols without its two recorders, which would take about 12 KB. The decoder's text gives the device's number after `Sn:`, or the code itself after `Key:` where there is none. A table of ours turns each protocol's name into words and a kind, such as "Blinds remote, Somfy".
2. **Our sensor table** (part 4).
3. **Unknown.** Two unknown signals are one device if band and AM or FM agree, their pulse lengths fall into the same few classes within 15%, and they have the same number of bits. For a cut-off signal, the number of bits doesn't count. Once a signal of a rhythm can be read, its unknown entry becomes that device's entry and keeps its times. A steady rhythm of 10 s to 15 min makes it a "sensor?", and irregular times a "remote?".

"Sure" is "checksum fits" only where a checksum was tested, and "pattern fits" for the rest of 1 and 2. The guesses of 3 carry their question mark. Up to 64 entries stay in memory.

### Files (R19-R23)

Each start gets a folder in the app's data folder, made with its first entry, for example `2026-12-25_1042`:

- **`list.txt`** has one block per entry, with the same lines as on the screen. The first line is the row in the list, so the page for earlier lists needs no other format. It is written once a minute if something changed, and on leaving. The last line says that it is complete.
- **`older.txt`** takes the blocks of entries that left a full list.
- **`readings.csv`** has one line per reading: time, device, reading, unit, strength. Readings and recordings are written as they are heard.
- **Recordings** are `.sub`, `.nfc` and `.rfid` files, at most 3 per device and 500 per folder.

The firmware replaces a file by deleting it and copying the new one. So the app writes `list.new` first, and the page for earlier lists takes that one if `list.txt` isn't complete.

Without a card, or with less than 10 MB free, the top row says "not saving", and the list goes on. When there is a card again, the next minute writes the whole list.

### Cards, tags and readers (R15-R18)

The page takes turns, because NFC and 125 kHz share a timer: NFC about 0.5 s, 125 kHz twice 0.9 s, because its tags use two kinds of modulation, and reader fields 0.2 s. A turn takes 2.5 s, so a card shows its text within 3 s even if it comes at the worst moment.

- **125 kHz:** the firmware's reader and its text for each of 24 formats.
- **NFC:** the firmware's scanner gives the type. Then a full read of the types that its card parsers know, and the text from the parser. 27 parsers lie on the SD card, and 24 of them need nothing but the firmware. Without a parser, the page shows type and number.
- **Bank cards:** the app asks a card only whether it has a payment application. If it does, the page says "Bank card", and nothing else is asked, shown or saved.
- **Readers:** the measured frequency from 80 to 200 kHz, or "NFC reader".
- A card is read once. The next read waits until it is gone or another one is there.

### Threads and memory

- **Radio thread,** high priority: rounds and recording, nothing else. It fills one of two buffers of 8 KB and hands it over. If both are full, it counts a lost signal.
- **Main thread:** decoding, entries, files, keys and text. Decoding happens after recording, so what is saved is exactly what was decoded, and a slow SD card can't disturb the radio.
- **GUI thread:** draws the finished text, as in Set My Watch.
- **Awake.** The app keeps the Flipper from sleeping, as Set My Watch does, so it goes on listening in the dark.
- **Room.** About 134 KB is free after a restart. A rough budget is 40 KB for the code, 16 KB for the buffers, 10 KB for the decoders, 13 KB for the entries and 6 KB for stacks. With the manager connected, 24 KB must stay free, or it closes the app. The card page first frees the buffers and decoders, because the firmware's NFC threads alone take 12 KB. If memory is short, the page says so instead of starting.

## The open questions from the origin

| Question | Answer |
|---|---|
| How fast can the receiver change bands (R3, R4)? | Measured on 2026-12-25: up to 1.27 ms per change, and 12.1 ms per round of 2 ms per band. The simulation catches 95% at 2 ms, 94% at 2.5 ms and 87% at 4 ms. Saving the calibration per band would be faster still, but the firmware doesn't open the chip's bus to apps |
| When are two unknown signals one device (R7)? | The rule above. Part 1's recordings set the numbers |
| What fits in memory (R1, R14, R15)? | The budget above. Part 1 logs the lowest free memory |
| Can the app load the firmware's card parsers (R16)? | The needed calls are open to apps, and 24 of 27 parsers need nothing from the NFC app. The first step of part 3 proves it on the device |
| How long must recordings be (R25)? | The whole signal, at most 3 s. Made-up AM and FM signals of that kind were named by rtl_433 |

## Steps

Every step is test first. Branch: `feat/signal-scanner`, from `main`.

### Part 1: listen and record (R1-R4, R6, R25)

- [x] **1.1 The app's folder:** `flipper-apps/signal_scanner/` with `application.fam`, `Makefile`, `README.md` and fakes, after the pattern of `set_my_watch`. `make check` also fails if the code names a call that sends, such as `furi_hal_subghz_tx`, `subghz_transmitter_` or `nfc_listener_`. The fakes don't have these calls either.
- [x] **1.2 `core/listen.c`:** rounds, floors, stop, AM or FM, and end, as a function from time and strength to the next action. `tests/street.c` is the ideation's simulation as a test: nine made-up senders, of which the rounds alone must catch at least 45%.
- [x] **1.3 `core/recording.c` and `core/report.c`:** lengths to `.sub` text, at most 512 per line. One line of `stops.csv` per stop: time, band, strength, floor, AM or FM, length, number of lengths, file. One line of `minutes.csv` per minute: rounds, time spent on stops, the longest tuning, recordings saved and lost, free memory, floors. And the text of the screen.
- [x] **1.4 `flipper/`:** `radio.c` (thread, settings, recording), `files.c`, and `signal_scanner.c` with one screen: time, stops per band, recordings, time per round, free memory. The fakes crash as the firmware does, for example when TIM2 is taken twice.
- [x] **1.5 `cmd/signals` and `internal/signals`** on the Mac: reads a folder of recordings, rebuilds radio samples from the lengths, runs rtl_433 on them, and prints a table of what it named, how often, and what stayed unknown. rtl_433 gets the samples through a pipe, so nothing is written to the disk. Tests use made-up recordings and a stand-in for rtl_433.
- [x] **1.6 On the Flipper, with the owner's OK:** about an hour at the owner's place, then a night. Copy the folder to the Mac, outside the repository, and name the recordings.
  - The first hour, on 2026-12-25: 296,765 rounds of 12.1 ms, no recording lost, at least 49 KB of memory free, and the battery still full. But only 76 stops and 6 recordings, none with a name. The numbers showed why. A thermometer stopped the app 13 times within a second, 12 times it was taken for FM, and the only recording ended after 42 ms. The receiver tells the strength right only once after its start, and then follows it over some 10 ms. The rules, the simulated street and the fake Flipper all took it for quick. Now both simulations are as slow as the real one, the data tell AM from FM, and even pulses keep a signal.
  - Half an hour with that build, on the same day: 138,877 rounds of 12.8 ms, and 421 stops that took 1.7% of the time. 29 recordings, 3 lost. Six have a name: three of a thermometer, three of a remote control. It showed three more mistakes. A signal that begins with a carrier was taken for FM. After a constant sender, its band stayed deaf to weaker ones. And two buffers for recordings were too few. All three are repaired, and held by tests with made-up signals.
  - A quarter of an hour with the repaired build: 69,387 rounds of 12.9 ms, 362 stops that took 1.4% of the time, 14 recordings, 1 lost. The thermometer was too weak to be read this time, and no remote control was heard. So the first repair has not met a real signal yet.
  - A sender at 315 MHz came back every 96 s, and was always over before the app could record it. Rounds miss the beginning of such short messages. Waiting on one band could catch it.
  - No night: the owner found half an hour enough.

**Then decide,** together with the owner:

| Measured | As planned if | Otherwise | In these 45 minutes |
|---|---|---|---|
| Time per round | at most 15 ms | Visit fewer bands | 12.9 ms |
| Time lost to noise | under 10% | Raise the 7 dB | 1.2% |
| Recordings per band | something real in each | Drop bands that hold only noise | 433.92 MHz: 36, six with a name. 868.35 MHz: 5, 315 and 390 MHz: 1 each, none with a name. 345 and 915 MHz: none |
| Lowest free memory | at least 24 KB with the manager connected | Smaller buffers, fewer entries | 49 KB |
| Sensors that rtl_433 named | at least one | Take AcuRite, LaCrosse and Oregon for part 4 | one |

Proposed: go on as planned, with all six bands. 45 minutes in one place are too few to drop one.

### Part 2: the list (R7-R14, R19-R24)

- [ ] **2.1 `core/entries.c`:** grouping, kinds, how sure, order, the full list.
- [ ] **2.2 `core/names.c` and `flipper/decode.c`:** the firmware's 51 protocols in words.
- [ ] **2.3 `core/rhythm.c`:** expecting the next signal, learned from cut-off signals too. The street test must now catch at least 85%.
- [ ] **2.4 `core/text.c` and `flipper/screen.c`:** rows of 21 characters, 7 to a screen, for the list, an entry and earlier lists. Tests check that each text fits.
- [ ] **2.5 Files:** list, older entries, readings, limits, and a card that is missing, full or removed.
- [ ] **2.6 On the Flipper, with the owner's OK:** the list during a walk and over a night.

### Part 3: the card page (R15-R18)

- [ ] **3.1 Proof on the Flipper, with the owner's OK:** load the parser for NFC tags with links and text from a small test build, and note the memory it takes.
- [ ] **3.2 `core/cards.c` and `flipper/cards.c`:** turns, reading, parsers, bank cards, readers. The radio sleeps before the page starts, and starts again when the page closes.

### Part 4: sensors on the Flipper (R26, R27)

- [ ] **4.1 `core/sensors.c`:** one engine for the ways the found sensors code their bits, and one table row per type, written from public descriptions and our recordings, never from GPL code.
- [ ] **4.2 `tests/encoder.c`** makes signals of each type with made-up numbers. `make oracle` gives the same signals to rtl_433 on the Mac, which must read the same values. It isn't part of `make check`, because rtl_433 may be missing.

### Part 5: finish

- [ ] **5.1** The app's README, its row in `flipper-apps/README.md`, a section in `docs/setup.md`, and a sentence in the main README.
- [ ] **5.2** The acceptance criteria on the Flipper, with the owner's OK.

## What needs the owner's OK

Each of these is asked for when it is due: installing the early build and later builds on the Flipper, installing rtl_433 on the Mac (`brew install rtl_433`), and copying recordings to a folder on the Mac. The recordings hold the neighbours' devices, so they never enter the repository or a test.

## Acceptance criteria

- [ ] After an hour at the owner's place, every row says in words what it is, or that it is unknown.
- [ ] For every sensor type of part 4, the Flipper shows the same readings that rtl_433 finds in the same recording.
- [ ] From a sensor with a steady rhythm in range, `readings.csv` has at least 8 of 10 transmissions.
- [ ] After a night on the charger, the app still runs and its files are complete.
- [ ] A card or tag shows its text within 3 seconds. One that takes longer to read shows its type and number first.
- [ ] The text and the table open on the Mac, and a recording opens in the Flipper's own app for its radio.
- [ ] A bank card leaves no number in any file or on the screen.
- [ ] `make check` passes with every line, function, region and branch of `core/` and `flipper/` covered, and so do the commit checks.

Cases that need a test across the parts:

- A signal arrives while a slow SD card is still writing the list.
- The card page opens in the middle of a recording. The radio must have let go of TIM2 before the 125 kHz reader takes it, or the Flipper restarts.
- The SD card is pulled out and put back during a run.
- The list is full while an entry is open.
- The manager sets the Flipper's clock during a run. Rhythms count ticks, so they aren't affected.

## Risks

- **Noise.** The simulation has none. A strong mobile phone mast next to 868 or 915 MHz could stop the rounds again and again. The floor should absorb it, and part 1 shows whether it does.
- **The step size of FM.** That the receiver gives lengths in steps of an eighth of a bit at its data rate comes from memory of the CC1101's datasheet. The first FM recording shows it.
- **Memory in pieces.** After hours of use, free memory can be split up. The app takes its large buffers once, at the start.
- **Nothing readable around.** Then part 4 takes the common weather sensors, and only a neighbour's sensor or a bought one can prove them.
- **Signals the Flipper can't decode,** such as LoRa, show up only as unknown. The app must not make them look like more.

## Alternatives considered

- **Take turns through all radios,** the obvious reading of the first request. Cards answer only at touch range, so their turns would waste listening time.
- **Decode while receiving,** as the firmware does. 51 decoders at every pulse would slow the radio thread, and the saved recording could differ from what was decoded.
- **Save the calibration from the start.** It halves the time per band but needs SPI code of our own, and the simulation gains nothing from it: 95% at 1 ms as at 2 ms.
- **Watch 868 and 915 MHz in FM.** The simulation catches 95% either way, and it takes two more changes of the setting per round.
- **Extend Flipper's Weather Station app.** It is GPL, reads only weather sensors, and hears one modulation at a time.
- **Give rtl_433 the lengths as text.** It reads that format only as AM.

## Left out

As in the origin: Wi-Fi, Bluetooth and drones, infrared, decoding on the Mac for the owner, LoRa and Zigbee, anything that sends, messages between people, what is new since the last visit, finding a device by its strength, names of one's own, and a page in the manager.

## Sources

- **Origin:** [docs/brainstorms/2026-12-25-signal-scanner-requirements.md](../brainstorms/2026-12-25-signal-scanner-requirements.md). Carried over: recordings decide the sensors, one list, a new list at every start, a page of its own for cards.
- **Research and measurements:** [docs/ideation/2026-12-25-signal-scanner-ideation.md](../ideation/2026-12-25-signal-scanner-ideation.md). Added while planning, on the Mac only: the simulation again, with this plan's choices (six runs of 30 minutes, clean reception), and made-up recordings, turned into radio samples and given to rtl_433. AM with the stock setting was named in 12 of 12 tries. FM at 58 µs per bit with 6 µs of timing noise was named in 1 of 12 with the stock setting and in 12 of 12 with four times the data rate.
- **Patterns here:** `flipper-apps/set_my_watch/flipper/set_my_watch.c` (screen, keys, crash rules), `flipper-apps/set_my_watch/Makefile`, `flipper-apps/sd_card_reader/tests/fake_sdk/` (threads, storage), `internal/device/launch.go` (the 24 KB that must stay free).
- **[Firmware 1.5.1](https://github.com/flipperdevices/flipperzero-firmware/tree/1.5.1):** `targets/f7/furi_hal/furi_hal_subghz.c`, `lib/subghz/devices/cc1101_configs.c`, `applications/main/subghz/helpers/subghz_txrx.c`, `applications/main/nfc/plugins/supported_cards/`, `targets/f7/api_symbols.csv`.
- **[rtl_433](https://github.com/merbanan/rtl_433)** (GPL): used only as a separate program on the Mac.
