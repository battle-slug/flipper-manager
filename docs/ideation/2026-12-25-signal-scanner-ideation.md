---
date: 2026-12-25
topic: signal-scanner
focus: A Flipper app that listens with every radio it has (and a Wi-Fi module if one is connected), names and reads what it finds, shows it as text on the Flipper, and saves it to the SD card
---

# Ideation: A Flipper app that finds and reads the signals around it

## Codebase Context

**Repository.** Two C11 apps live in `flipper-apps/`, each with a portable `core/`, thin `flipper/` glue and hand-written SDK fakes. `make check` demands full coverage of both parts under the sanitizers. Apps are built for firmware 1.5.1 (f7, API 88.2). The Mac manager starts apps with an argument, and the SD Card Reader app shows the SD card in Finder. About 134 KB of memory is free after a restart, and an app's own code is loaded into it.

**What the Flipper can hear, from the source of firmware 1.5.1**

| Radio | Range | What the firmware already reads | Limit |
|---|---|---|---|
| Sub-GHz (CC1101) | 300-348, 387-464 and 779-928 MHz | 51 protocols, mostly gate, car and alarm remotes, plus raw recording. They sit in flash and are open to apps (`subghz_protocol_registry`) | One frequency and one modulation at a time |
| Infrared | Remotes in the same room | 14 protocols. The universal remote lists on the SD card name keys, 771 of them for TVs | The firmware's driver needs TIM2, which Sub-GHz also needs |
| 125 kHz | A few centimetres | 24 tag formats. An animal chip gives its country and, if it has a sensor, its temperature | Needs TIM1 and TIM2 |
| NFC, 13.56 MHz | A few centimetres | 12 card types, and 27 parsers for particular cards as separate files on the SD card | Shares an SPI bus with Sub-GHz |
| Reader fields | A few centimetres | `furi_hal_rfid_field_is_present` measures a field's frequency from 80 to 200 kHz, and `furi_hal_nfc_field_is_present` says whether there is one at 13.56 MHz | Says that a reader is there, not whose |
| Bluetooth | - | Nothing. ST's notes on the radio firmware that ships with it, the "light" stack, say that it "is not able to scan" | Needs a module |

**Wi-Fi modules.** The official board has an ESP32-S2, which has no Bluetooth, and comes with debugger firmware. ESP32Marauder (MIT) is a common replacement. Its settings for this board switch Bluetooth off. On boards that have Bluetooth, it prints one name or address and a strength per device, not the data that the device sends. ESP-IDF's scan gives each network's name, channel, strength, security, Wi-Fi generation and country, and can be passive.

**What public decoders read.** rtl_433 has 415 decoders, 359 of them on by default. By name, about 170 are for weather and temperature, 60 for meters and tanks, 50 for remotes and switches, 42 for tyres and 31 for alarms and smoke. Of its decoder files, 91% read a sender's ID and 78% check the data for errors. Its notes put on/off keying first at 315, 345, 390 and 433 MHz, and frequency-shift keying first at 868 and 915 MHz. The firmware's default frequencies leave out 345 MHz, which door and window sensors use.

**Measured on 2026-12-25, on the Mac only**
- **Decoders as code:** the 26 decoders of Flipper's own Weather Station app take 25.7 KB, about 1 KB each. At that rate, rtl_433's 359 would need about 340 KB, and the Flipper has 256 KB of memory in all.
- **Listening:** a simulation of nine made-up senders over 30 minutes, 10 runs. The firmware's hopping (100 ms on each of 6 frequencies, one modulation) decoded 33% of all transmissions. Glances of 2 ms at each frequency that stop at the first signal decoded 54%, and the same glances plus returning when a known sender is due 94%. Senders of one short packet went from 0% to 84-91%. The simulation assumes clean reception, and it tells the senders apart perfectly.
- **Decoding later:** a made-up thermometer signal with 8% timing noise, saved in the Flipper's raw format and turned into rtl_433's text format, came back as Nexus-TH, 21.4 °C, 48%.

**Licences.** This project is MIT. rtl_433, the Weather Station app and Theengs Decoder are GPL, so their code can't go into an app here. ProtoView (BSD-2-Clause) and opendroneid-core-c (Apache-2.0) can, with their notices.

**Similar apps.** A quick search found none that covers all of this. Specter finds only NFC readers, and ProtoView shows only Sub-GHz signals.

**Past learnings.** There is no `docs/solutions/`. Every new kind of device step needs the owner's explicit OK. The apps so far are written from public specifications and SDK headers only.

**Not tried yet:** anything on the Flipper itself, infrared alongside Sub-GHz, the firmware's card parsers from another app, and decoding of real recordings.

## Ranked Ideas

### 1. One entry per device, in plain words
**Description:** The app keeps one entry per device, not per signal: what it is, its name, its readings, frequency, modulation and strength, how often it sends, when it was last heard, and how sure the app is. "Sure" has three levels: the checksum fits, only the pattern fits, or it is a guess from the rhythm and the band. Each session is a folder on the SD card with a text file and the raw recordings in the Flipper's own formats, which its built-in apps can open. A sketch in 21 columns and 7 rows:

```
Heard here 14   new 3    Outdoor thermometer
>Weather  21.4C  48%     21.4 C   48% humidity
 Tyre     232kPa 24C     Battery OK  channel 1
 Remote   gate, CAME     433.92 MHz AM -71 dBm
 Door     opened         Sends every 57 s
 Reader   125.0 kHz      Heard 12x, last 10:42
 Unknown  915.0 x12      Sure: checksum fits
```

**Rationale:** This is the list the owner asked for, and every other idea feeds it. Most decoders give an ID to group by and a check to base "sure" on.
**Downsides:** Car keys and phones change their IDs, so they appear several times. The list holds neighbours' devices, and a bank card's number must never be saved. A busy place needs a limit on entries in memory.
**Confidence:** 85%
**Complexity:** Medium
**Status:** Explored

### 2. Listening that catches short signals
**Description:** The app glances at each band for about 2 ms with the modulation that fits it, stops at the first signal, and receives the rest of it. Once it has heard a sender with a steady rhythm a few times, it returns to that frequency when the next transmission is due. It also listens for infrared, through the receiver's own pin interrupt. It never sends on Sub-GHz or infrared, and a build check can refuse any transmit call.
**Rationale:** Many sensors send for a few hundredths of a second, once a minute. What the app never hears, no decoder can read. TI's data for the CC1101 allows it: it settles in 75 µs once each frequency's calibration is saved.
**Downsides:** The numbers come from a simulation. Noise will cause false stops, and several sensors of one kind blur the rhythm. The infrared part needs its own small driver.
**Confidence:** 70%
**Complexity:** High
**Status:** Explored

### 3. Sensor readings on the Flipper, from a table
**Description:** Each sensor type is one row in a table: pulse lengths, bit positions, units and error check. One small engine reads them all. That covers temperature, humidity, rain, wind, tyre pressure, door sensors and unencrypted meters.
**Rationale:** It puts the readings on the Flipper's own screen, and code for each sensor would soon fill the memory. rtl_433 can check the results independently, as a separate program on the Mac.
**Downsides:** Rows must be written from public descriptions, not from GPL code. Each needs its own test signals. Some sensors need more than a row, and those without a checksum give false readings.
**Confidence:** 70%
**Complexity:** High
**Status:** Explored in part: a few common sensors for the first version

### 4. Hold it to the back: cards, tags and readers
**Description:** A second screen tries NFC and 125 kHz in turn and shows what a card or tag gives openly: links, contacts and Wi-Fi logins on NFC tags, some transit card data, an animal chip's country and temperature. It also notices readers nearby, with the measured frequency for those at 125 kHz.
**Rationale:** Cards answer only at touch range, so they need a screen of their own instead of a turn in the scan. The firmware has nearly all of the reading code.
**Downsides:** Protected cards show only their type and number. Loading the firmware's parsers from another app is untested. The firmware's NFC app needs 106 KB in one piece, so this part must load only what it uses.
**Confidence:** 80%
**Complexity:** Medium
**Status:** Explored

### 5. Wi-Fi, Bluetooth and drones through a module
**Description:** The app looks for a module when it starts, and hides these parts if there is none. Wi-Fi gives each network's name, channel, strength, security and generation. A module with Bluetooth adds device names, open sensor readings (BTHome, Ruuvi), and the identity and position that registered drones in the US must broadcast. Our own module firmware would only receive, and would pass on what devices announce as short lines. Marauder's output could be a second source for networks.
**Rationale:** It is the only practical way to Wi-Fi and Bluetooth with the Flipper's stock firmware.
**Downsides:** The module has to be flashed, and a new toolchain comes with it. How much it can find depends on the board. Random addresses make many short-lived entries.
**Confidence:** 60%
**Complexity:** High
**Status:** Unexplored

### 6. The Mac names what the Flipper can't
**Description:** The app saves recordings that it can't read. The manager turns them into rtl_433's text format, runs rtl_433 on them if it is installed, and writes the names and readings back to the list.
**Rationale:** 359 decoders for the price of a small converter, with the path already shown to work on a made-up signal. As a separate program, its licence doesn't touch this project's.
**Downsides:** It works only at the Mac and needs rtl_433 from Homebrew. Real recordings, and those with frequency-shift keying, are untested.
**Confidence:** 85%
**Complexity:** Low to medium
**Status:** Unexplored

## Rejection Summary

| # | Idea | Reason Rejected |
|---|------|-----------------|
| 1 | Take turns through every radio | Cards and tags answer only at touch range, so their turns waste listening time. Replaced by ideas 2 and 4 |
| 2 | Scan with the Flipper's own Bluetooth by flashing ST's full stack | Needs custom firmware. The manager and the apps are tested on stock 1.5.1 only |
| 3 | A 2.4 GHz strength meter from Bluetooth's test mode | The firmware allows the test mode only with the full stack |
| 4 | Read pager messages | They are other people's messages, and US law restricts receiving them |
| 5 | Record Wi-Fi traffic | The same. The app reads only what networks announce |
| 6 | Pose as a blank card to learn what a door reader or terminal asks for | It sends to other people's equipment |
| 7 | LoRa and Zigbee | The CC1101 can't demodulate LoRa, and Zigbee is at 2.4 GHz |
| 8 | Z-Wave network names | Only the IDs of a network and its nodes are open. Little to read for a decoder of its own |
| 9 | One decoder in code per device | About 1 KB each. Replaced by idea 3's table |
| 10 | The Mac's own Wi-Fi and Bluetooth as the missing module | Works only at the desk, not where the Flipper goes |
| 11 | Ask an AI service what an unknown signal is | It would send recordings off the Mac, and this project sends nothing anywhere |
| 12 | Match unknown signals against public collections | Large downloads with unclear licences. The remote lists on the SD card cover common TVs |
| 13 | Support for nRF24 modules | A second kind of module that finds less than an ESP32 with Bluetooth |
| 14 | A second CC1101 on the GPIO pins, to hear two bands at once | Needs more hardware. Worth another look if idea 2 falls short on the device |
| 15 | A moving spectrum picture | Shows energy, not what sent it. The firmware's Frequency Analyzer comes close |
| 16 | A warning about jamming | A busy band and a jammer look alike without a reference |
| 17 | What is new or gone since the last visit | Good, but it needs idea 1's entries first. A second version |
| 18 | Find a device by its strength | The same |
| 19 | Warn about trackers that travel along | Needs Bluetooth, so idea 5 first |
| 20 | Read old recordings again with new decoders on the Flipper | Idea 6 does it with more decoders |
| 21 | A page in the manager that shows the survey | Finder already copies the files. It fits idea 6 later |
| 22 | iButton keys | Not wireless: they need contact with the pins. A small addition to idea 4 |
| 23 | Position from a module's GPS | Only for boards that have one. A detail of idea 5 |
| 24 | Overnight logging, a short and a long mode, how long each band was heard | Details of idea 2 for the brainstorm |
| 25 | Load each radio's part only while it is used | A matter for the plan. The memory may demand it |
| 26 | A made-up street of signals as a test bench | A matter for the plan. The simulation above is its first version |

## Session Log
- 2026-12-25: Initial ideation. Grounding came from the repository, the source of firmware 1.5.1, the sources of rtl_433, ESP32Marauder and Flipper's own apps, a few public pages, and three measurements on the Mac. 56 raw ideas, 6 survived. The ideas and the critique were one agent's work, without the skill's group of helpers, to save tokens.
- 2026-12-25: The owner chose to brainstorm a first version that needs only the Flipper: ideas 1, 2 and 4, with a few common sensors from idea 3. Ideas 5 and 6 wait.
- 2026-12-25: The owner took infrared out of the first version. The infrared part of idea 2 waits.
