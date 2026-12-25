---
date: 2026-12-25
topic: signal-scanner
---

# Signal Scanner V1: What is sending around the Flipper, in plain words

## Problem Frame

The Flipper can receive remotes, sensors, cards and card readers, but with one app per radio. Each app shows codes rather than meanings, and the Sub-GHz app hears only one modulation at a time. Nothing answers the simple question "what is around me, and what does it say?"

Signal Scanner is one app that listens, names what it hears, shows the readings as text, and saves everything to the SD card. V1 needs only the Flipper. The [ideation](../ideation/2026-12-25-signal-scanner-ideation.md) has the research behind it, and the ideas that wait: Wi-Fi and Bluetooth through a module, and decoding on the Mac.

Three limits come from the hardware: cards and tags answer only within a few centimetres, the Sub-GHz receiver hears one frequency at a time, and the Flipper can't look for Bluetooth devices.

## Requirements

**Listening**
- R1. Opening the app starts listening at once, with nothing to set. It goes on until the owner leaves the app, for minutes or overnight, also while the screen is dark.
- R2. It covers the bands where remotes and sensors send: 315, 345, 390, 433, 868 and 915 MHz, each with the modulation that most devices there use. The recording step (R25) may change this list.
- R3. It catches short signals. It checks every band many times a second, and when it hears something, it stays there until the signal ends.
- R4. It learns the rhythm of a device that sends regularly and is back on its frequency when the next transmission is due.
- R5. Dropped on 2026-12-25: no infrared for now.
- R6. It never sends on Sub-GHz. The build fails if the app could.

**One entry per device**
- R7. The app keeps one entry per device, not per signal. Signals belong together if they have the same type and ID. Unknown signals belong together if band, modulation, length and pattern match.
- R8. Every entry is of one kind: weather, remote, tyre, door and alarm, meter, card or tag, reader, or unknown.
- R9. An entry says what the device is, its readings with units, its frequency, modulation and strength, when it was first and last heard, how often, its rhythm, and how sure the app is.
- R10. "Sure" has three levels in words: the checksum fits, only the pattern fits, or it is a guess. A guess carries a question mark wherever it is shown.
- R11. A signal that the app can't read is an entry too, with everything that can be measured.

**Screens**
- R12. The main screen is one list, last heard first. Each row has the kind and the most useful reading. The top row counts the devices and those first heard in the last 5 minutes. Right narrows the list to one kind at a time.
- R13. OK opens an entry as text that scrolls. Back returns to the list, and from the list it leaves the app.
- R14. A new device blinks the LED. There is no sound and no vibration. When the list is full, the entries heard longest ago leave the screen but stay in the files.

**Cards, tags and readers**
- R15. One press to the left of the list is the card page. While it is open, the app looks for NFC cards, 125 kHz tags and readers, and says that the other listening is paused if it is.
- R16. A card or tag shows what it gives openly: its type and number, links, text, contacts and Wi-Fi logins on NFC tags, the transit card data that the firmware can read, and an animal chip's country, number and temperature. It becomes an entry in the list.
- R17. Of a bank card, the app shows only that it is one. Its number is never shown or saved.
- R18. A reader nearby becomes an entry too, with the measured frequency if it is a 125 kHz reader.

**Saving**
- R19. Each start begins an empty list with a folder of its own on the SD card, named by date and time. The folder holds the entries as text, a table with every reading and its time, and recordings in the Flipper's own formats, which its built-in apps can open.
- R20. Everything is saved as it is heard. If the Flipper restarts, at most the last minute is lost.
- R21. The app keeps a few recordings per device, so that one busy device can't fill the card. The table keeps every reading.
- R22. Without an SD card, or when it is nearly full, the app goes on listing and says that it isn't saving.
- R23. One press further left than the card page is a list of earlier folders by date. OK opens one as the same kind of list. Listening goes on meanwhile.

**Which sensors it reads**
- R24. From the start, the app names what the firmware can already decode: 51 protocols, mostly gate, car and alarm remotes.
- R25. An early build comes first. It only listens and records. The owner runs it at their place, and rtl_433 on the Mac then names what the recordings hold.
- R26. V1 reads the sensors found that way on the Flipper itself, the most frequent first, up to about ten types. If there are none, it reads widespread weather sensors such as AcuRite, LaCrosse and Oregon instead.
- R27. The owner's recordings never enter the repository. Tests use made-up signals of the same types.

## Success Criteria

- After an hour at the owner's place, every row of the list says in words what it is, or that it is unknown.
- For every sensor type of R26, the Flipper shows the same readings that rtl_433 finds in the same recording.
- From a sensor with a steady rhythm in range, the app hears at least 8 of 10 transmissions, counted from the times in the table.
- After a night on the charger, the app still runs and the files are complete.
- A card or tag held to the back shows its text within 3 seconds.
- Copied to the Mac, the text opens in an editor and the table in a spreadsheet. On the Flipper, a recording opens in the built-in app for its radio.

## Scope Boundaries

- **No Wi-Fi, Bluetooth or drones.** They need a module, and come after V1.
- **No decoding on the Mac for the owner.** In V1, rtl_433 is a tool for development only.
- **No infrared for now.** The owner took it out on 2026-12-25.
- **No LoRa and no Zigbee.** The Flipper's receiver can't decode them. LoRaWAN sensors can show up only as unknown signals.
- **Nothing that sends:** no replaying of signals, no copying of cards, no posing as a card.
- **No messages between people,** such as pager texts.
- **Not yet:** what is new since the last visit, finding a device by its strength, giving devices names of one's own, and a page for the scanner in the manager. The page can already start it like any other app.

## Key Decisions

- **One way of working, no modes.** A short walk and a whole night differ only in how long the app runs.
- **Recordings decide which sensors come first.** No readable sensor is at hand to test with, so guessing could teach the app sensors that nobody near has. The early build also tests the riskiest part, the listening, before the rest is built.
- **One list instead of kinds first.** Readings are visible without a press.
- **A new list at every start,** with the old ones readable on the Flipper. Places don't mix, and nothing needs deleting.
- **A page of its own for cards.** Taking turns through all radios would waste listening time on cards that aren't there.
- **The name is Signal Scanner.**

## Dependencies / Assumptions

- Firmware 1.5.1, as for the other apps.
- Installing the early build and the app on the owner's Flipper are new device steps. Each needs their OK.
- That quick checks and returning in time catch most signals is known only from a simulation with clean reception: 94% of transmissions, against 33% with the firmware's own hopping.
- The Flipper's clock gives the times. Nothing needs it to be exact.

## Outstanding Questions

### Resolve Before Planning

None.

### Deferred to Planning

- [Affects R3, R4][Needs research] How fast does the receiver change bands on the device, and how often does noise stop it? If quick checks fall short, the fallback is to stay longer on fewer bands.
- [Affects R7][Technical] How closely must two unknown signals match to count as one device?
- [Affects R1, R14, R15][Technical] About 134 KB of memory is free after a restart, and less with the manager's live screen. Which parts are loaded only while they are used, and how many entries fit?
- [Affects R16][Technical] Can the app load the card parsers that the firmware keeps on the SD card?
- [Affects R25][Technical] How long should a recording be, and how many per device, for rtl_433 to name it?

## Next Steps

→ `/ce:plan` for structured implementation planning, with the early build of R25 as its first part.
