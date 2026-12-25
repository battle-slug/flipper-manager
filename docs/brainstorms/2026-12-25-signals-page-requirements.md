---
date: 2026-12-25
topic: signals-page
---

# Signal Scanner's data on the manager's page

## Problem Frame

[Signal Scanner](../../flipper-apps/signal_scanner/README.md) records what sends around the Flipper. So far its data can only be read as files: tables of numbers and recordings of pulses. The Flipper's own screen is too small to explain them, and shows only how many there are.

The owner wants to read the data on the manager's page, below the picture of the Flipper's screen: browse the folders, open one, and have every piece of data explained in full, with links for further research on the internet. The reader is curious but no radio expert.

## Requirements

**Browsing**

- R1. Below the Flipper's screen and buttons, the page has a section for Signal Scanner's data. It lists the app's folders on the SD card, the newest first. Each row says in words when the listening began, how long it lasted and how many signals it has.
- R2. A folder opens on the page. It shows the devices that have a name, then all signals in a table: time, what it is, band, strength and length. The owner can sort out the noise: signals without a recording are counted, and shown only on request.
- R3. A signal opens on the page in extended form, with everything that is known about it. From there, the next and the previous signal are one click away, and so is the folder.
- R4. The folder of an app that is still listening opens too, and shows what is saved so far. The page brings it up to date while it is open.
- R5. If there is no data, the section says how to get some. If the data can't be read right now, for example because the SD card is lent to the Mac, it says why and what to do.

**What a signal is**

- R6. If rtl_433 is installed on the Mac, the manager lets it name each recording. A known device shows its name, what kind of device it is, and every value it sent, such as temperature, humidity and battery.
- R7. Without rtl_433, everything else works, and the section says in one line what the program adds and how to install it.
- R8. An unknown signal is explained as far as the data goes: a picture of its pulses, how many packets there are, whether they repeat, and which kinds of devices usually send like that on this band. The page says clearly that this is a guess.

**Explanations and links**

- R9. Every piece of data in the extended form has an explanation: what it is, how it is measured, and what this very value means, such as "15 dB above the silence: weak, from far away or through walls". That holds for the folder's own numbers too: rounds, silence of the bands, lost recordings, free memory.
- R10. Every explanation has at least one link for further research. A named device links to what is publicly known about its model.
- R11. The explanations are part of the page, so they work without the internet.
- R12. A link opens in a new tab, and only when it is clicked. No link contains anything that was recorded, such as a device's number.

**Safety and privacy**

- R13. The manager only reads. It changes nothing on the SD card, and saves nothing on the Mac.
- R14. Only the folder of Signal Scanner can be read this way, whatever a page asks for.
- R15. Keys pressed in this section don't reach the Flipper.

## Success Criteria

- The folders recorded on 2026-12-25 can be browsed on the page while the app is listening, and nobody has to look at a file.
- A made-up thermometer recording shows the device's name, its temperature and its humidity, each explained.
- Somebody who knows nothing about radio can say after reading one unknown signal's page what was measured, and what might have sent it.
- The page still sends nothing to the internet by itself. Every link has been opened once and leads where it says.

## Scope Boundaries

- No deleting, renaming or copying of recordings. The SD card in Finder does that.
- No playing back. Signal Scanner never sends, and neither does this page.
- No alarm or live ticker for each new signal. An open folder is brought up to date now and then.
- No other files on the SD card. This isn't a file manager.
- What the finished Signal Scanner will save, such as its list of devices, cards and readings, gets its view here when that part of the app is built.

## Key Decisions

- **rtl_433 on the Mac names the signals.** Chosen by the owner on 2026-12-25. It knows several hundred devices today, while the Flipper app can't name any yet. It stays a separate program that the owner installs, because its licence doesn't fit into this project's code.
- **Lists are short, the opened piece is long.** Explanations next to every row would bury the data. Whoever opens a signal wants all of it.
- **The explanations are written for this page,** not fetched. That keeps the promise that nothing leaves the Mac, and they can speak about the very value.
- **The app must let others read its tables while it listens.** Today they are locked until the owner presses Back.

## Dependencies / Assumptions

- Signal Scanner's early build, and its three kinds of files.
- One long night can hold up to 3,000 recordings. Reading and naming them all takes minutes over USB, so names have to appear bit by bit.

## Outstanding Questions

### Deferred to Planning

- [Affects R1, R4][Technical] How fast can the manager read files while the app listens, and does that disturb the listening?
- [Affects R6][Technical] In which order are recordings named, and what is kept in memory?
- [Affects R8][Needs research] Which features of the pulses say something about the kind of sender?
- [Affects R10][Needs research] Which pages are good and lasting enough to link to, also per model?

## Next Steps

→ `/ce:plan` for structured implementation planning
