---
title: "feat: Card reader: read cards in the manager; a PC/SC reader only as a separate Flipper app"
type: feat
status: superseded
superseded_by: docs/plans/2026-12-17-003-feat-sd-card-in-finder-plan.md
date: 2026-12-17
origin: owner request of 2026-12-17 ("I need Flipper to work as a regular card reader"), ideation idea 4 "Card desk"
---

# feat: Card reader (V2, draft)

> **Superseded.** The owner meant an SD card reader: the Flipper's microSD card in the Finder. See [the SD card plan](2026-12-17-003-feat-sd-card-in-finder-plan.md). This plan, for reading NFC and 125 kHz cards, is kept for reference and won't be built unless asked for.

## Overview

The owner wants the Flipper to "work as a regular card reader" and asks whether that is better as a Flipper app or as part of the manager. The answer depends on what "card reader" means, so this plan splits the work:

- **Phase 1, in this repository:** a "Read a card" panel in the manager's page. It shows a card's type and number for NFC (13.56 MHz) and 125 kHz cards, with a Copy button. Firmware 1.5.1 already ships the reader code as two small console plugins, `nfc` and `rfid`, so no Flipper app is needed. These plugins also need far less Flipper memory than the NFC app, which failed to load today.
- **Phase 2, in a separate repository, only if the owner confirms it:** a Flipper app that makes the Flipper a USB smart card reader (CCID) that any Mac program can use through PC/SC. The manager only lists and starts it. If a Mac program just needs a PC/SC reader, a store-bought USB contactless reader does this with no code (option F), so Phase 2 is only for the case where the Flipper itself must be the reader.
- **Not built:** a keyboard wedge that types numbers, and a reader driver on the Mac.

## Problem Frame

### What "regular card reader" can mean

| # | Meaning | What the Mac sees | Where the code runs |
|---|---|---|---|
| 1 | A smart card reader that any Mac program can use through PC/SC or CryptoTokenKit, mainly for contactless cards | A USB CCID reader, bound by Apple's own class driver | The Flipper (a new app) |
| 2 | A keyboard-wedge reader that types a card's number, like cheap USB RFID readers | A keyboard | The Flipper (HID app), or the manager with Accessibility permission |
| 3 | Read a card and show or export its data in the manager's page | Only the manager's page | The manager |

- Read literally, "regular card reader" is meaning 1. That is also what a typical Mac user would mean, because off-the-shelf contactless readers are PC/SC readers (guess).
- This owner's history points to meaning 3: their first request was to use the Flipper "as a card reader" and to manage it fully, and the ideation turned that into "Card desk: read NFC, 125 kHz and iButton, results on the Mac" (`docs/ideation/2026-12-17-flipper-mac-manager-ideation.md:52-58`). The everyday use of meaning 2, putting a number into a form, is covered by meaning 3 plus a Copy button (guess).
- The owner must say which Mac programs need the reader. That answer decides whether Phase 2 exists (see Open Questions).
- A fourth reading is possible but less likely here (guess): using the Flipper's microSD card from Finder, like a USB SD card reader. Official firmware cannot do that in place: the Apps Catalog's "Mass Storage" app (built for API 88.2) only "implements a mass storage device over USB for disk images". If the owner meant this, the answer is the Mac's SD slot with an adapter, or file access in qFlipper or the manager, not this plan.

### Facts that shape the plan

| Fact | Evidence | Certainty |
|---|---|---|
| nfc.fap loads 105,148 B of sections: 81,833 B of code and data that stay, plus 23,315 B of relocation data (`.fast.rel.*`) that the loader frees after linking. Each section needs its own free block of its size + 1,024 B, one after another: 66,340 B for `.text`, then 17,855 B and 17,489 B for the next largest. So a largest free block of 77-97 KB can still fail, as it did today | re-measured from the section headers in the official `flipper-z-f7-resources-1.5.1.tgz` (SHA-256 matches update.flipperzero.one); fw 1.5.1 `lib/flipper_application/elf/elf_file.c:478-486,602-618,767-769` | proven |
| Heap 190,208 B; about 140 KB free after a restart; largest free block 77-97 KB after hours, and the NFC app then failed with "Not enough memory". The manager's console holds at least 17 KB | owner's measurements on the device | proven |
| The console's `nfc` plugin is 19,814 B of code and data (`.text` 12,720 B) plus 6,074 B of relocation data while it loads; `rfid` is 4,952 B plus 1,109 B. Both load from the SD card for each command and are freed afterwards. A plugin that is listed but cannot load prints "failed to load external command". A missing plugin file, or no SD card, gives "could not find command `nfc`" instead, because the console lists the plugin folder when the card mounts | measured as above; fw 1.5.1 `lib/toolbox/cli/shell/cli_shell.c:173-177,180-197,252-253,286-289`; `lib/toolbox/cli/cli_registry.c:118-161` | proven |
| A console NFC read also needs an 8 KB NFC worker, a 4 KB sub-shell, a 1 KB thread for `nfc`, a 4 KB thread for each sub-command (`scanner`, `raw`) and a 4 KB scanner worker | fw 1.5.1 `lib/nfc/nfc.c:253`, `cli_shell.h:11`, `nfc_cli.c:124`, `cli_shell.c:233-237` with `cli_registry.c:34` and `cli_registry_i.h:16`, `lib/nfc/nfc_scanner.c:249` | proven |
| So a console NFC read needs roughly 41 KB plus small allocations (say 45 KB). While the plugin loads it needs blocks of 13,744, 8,038 and 5,163 B and smaller; one free block of about 32 KB always suffices. The NFC app needs a 66,340 B block, then 17,855 B and 17,489 B blocks, and keeps 82 KB | sum of the rows above | estimate |
| `nfc` opens a sub-shell and refuses only while the app called "NFC" is open. It does not lock the loader, and the sub-shell holds the NFC chip from `nfc` until `exit`. `rfid` refuses while any app is open and locks the loader for the whole read, so no app can open meanwhile | fw 1.5.1 `applications/main/nfc/cli/nfc_cli.c:64-76,80,101,105-113,124`; `cli_shell.c:212-219`; `applications/main/lfrfid/lfrfid_cli.c:569` | proven |
| Starting NFC code while another program holds the NFC chip crashes the Flipper: `nfc_alloc` checks the chip lock, which gives up after 100 ms | fw 1.5.1 `lib/nfc/nfc.c:242`; `targets/f7/furi_hal/furi_hal_nfc.c:259-271` | proven |
| `scanner -t` waits until a card is found or Ctrl-C, then prints the protocol tree (names only, no UID). `raw -p <14a\|14b\|15\|felica> -s -d <hex>` selects the card and prints `UID: .. ATQA: .. SAK: ..` (14a), the UID (14b, 15) or `IDm: .. PMm: ..` (FeliCa), bytes separated by spaces, even when the frame sent after it times out. `-p` and `-d` are both required, and a bare protocol name is refused ("Key '14a' is not supported"); the usage comment at the end of `nfc_cli_command_raw.c` is out of date. Data cannot be empty, so a frame is always sent after the select | `nfc_cli_command_scanner.c:28-68`; `nfc_cli_raw_iso14443_3a.c:27-31,68`; `nfc_cli_raw_iso14443_3b.c:38-51`; `nfc_cli_raw_iso15693_3.c:38-40`; `nfc_cli_raw_felica.c:12-15`; `nfc_cli_command_raw.c:152-171,317-330,348-352`; `nfc_cli_command_processor.c:131-148,286-292,308-312`; `lib/toolbox/args.c:56-68`; `nfc_cli_format.c:36-50` | proven |
| `rfid read` waits for a card or Ctrl-C, then prints `<Protocol> <HEX>`, the decoded fields and "Reading stopped" | `applications/main/lfrfid/lfrfid_cli.c:75-119` | proven |
| `dump` always writes the card to a file on the SD card | `nfc_cli_command_dump.c:142-143,197-199` | proven |
| Each `apdu` command powers the card up once and down at the end, so card state is lost between `apdu` commands. `raw -k` is the exception: it keeps the field on and the poller running until a `raw` without `-k` | `nfc_cli_command_apdu.c:190-221`; `nfc_cli_command_raw.c:98-109,284-289`; `nfc_cli_raw_iso14443_3a.c:80` | proven |
| Firmware 1.5.1 has no CCID code. The CCID app moved out of the firmware into kidbomb/flipper-ccid-app (GPL-3.0), a dummy T=0 card that replaces the USB serial port while it runs | flipperzero-firmware PRs #4407, #4431 (merged); no `ccid` or `iso7816` path in the 1.5.1 tree (commit 9e810dc); `api_symbols.csv` exports only the libusb header `usb_ccid.h` (line 92), no CCID interface | proven |
| macOS starts its own CCID class driver for any USB interface of class 0x0B, subclass 0. No driver install is needed. The same holds for store-bought readers: Apple also bundles the open-source CCID driver, whose list includes the ACS ACR122U and ACR1252, HID OMNIKEY 5022 and Identiv uTrust 3700 F | `/System/Library/LaunchDaemons/com.apple.usbsmartcardreaderd.plist:23-28`; `man 7 SmartCardServices` (USB SMART CARD READER DRIVERS); `/usr/libexec/SmartCardServices/drivers/ifd-ccid.bundle/Contents/Info.plist` | proven; untested with a Flipper |
| Only one USB interface set runs at a time. A CCID or HID app ends the console and the manager's session until it exits | fw 1.5.1 `furi_hal_usb.c:329-358`; `cli_vcp.c:116-131` | proven / likely |
| A FAP's API major must match the firmware's, and it changed at almost every release | fw `application_manifest.c:17-43`; `api_symbols.csv` line 2 at each tag | proven |
| An app started over RPC with args "RPC" can exchange bytes with the manager over the same session | fw 1.5.1 `applications/services/rpc/rpc_app.c:146-149,497-515`; `proto/application.proto:55-57` | proven |
| When an app fails to start, RPC only says `ERROR_APP_CANT_START`, because it asks the loader for no reason. The console's `loader open <name or path>` prints the loader's reason, for example `Preload failed, <path>: Not enough memory`, or starts the app. The console's `free` prints "Maximum heap block" | `rpc_app.c:159-170`; `applications/services/loader/loader_cli.c:78-80`; `loader.c:517-520,657-667`; `lib/flipper_application/flipper_application.c:279-288`; `cli_main_commands.c:426-437` | proven |
| NFC has run out of memory during a read while the Flipper was connected to qFlipper over USB (firmware 1.3.4; the crash log shows 8,944 B of heap free). The open PR #4513 would show a dialog instead of crashing. Whether qFlipper was streaming the screen is not stated | flipperzero-firmware issue #4249 and PR #4513, re-checked 2026-12-17 | reported |

## Options Compared

| Criterion | A: CCID reader app | B: keyboard-wedge app | C: manager with console commands | D: virtual reader on the Mac | E: small app talking to the manager over RPC |
|---|---|---|---|---|---|
| Ordinary Mac programs, no driver | Yes, through Apple's class driver (untested with a Flipper) | Yes, as typed text. A new USB keyboard can open Keyboard Setup Assistant, and digits depend on the Mac's layout | No, only the manager's page, plus Copy | Only after a sudo install of a C reader bundle and probably a Login Items approval | No, only the page |
| Reliability | Unknown until a spike. The reference CCID code supports T=0 only, crashes on SetParameters with T=1 and ignores Escape. The firmware's ISO-DEP helper rejects replies split over several frames (over about 253 B); the app can chain them itself, as nfc-ccid says it does | Good for numbers (prior art in the catalog) | Good for numbers. Console texts can change with firmware | Poor: `apdu` powers the card down after every command. `raw -k` keeps it on, but the relay would need its own ISO-DEP layer and one console round trip per frame (untested) | Good. Card state can be kept across steps |
| Flipper memory | Small (estimate 20-30 KB). The console is freed while it runs | Flipper Wedge: 35 KB of code and data (measured), plus runtime | Small: about 45 KB, largest block 13,744 B (estimate) | As C or E | Small (guess: 15-25 KB) |
| Manager's connection | Lost while the app runs. Back on the Flipper ends it | Lost over USB. Kept over Bluetooth, which needs pairing | Kept. The live screen pauses during a read | Kept | Kept, with the live screen |
| Privacy and security | Every local program can use the reader while it runs, by design | Types card numbers into whatever window has focus | Best: data stays in the manager's memory and in one tab | Card traffic passes through a system driver and a local socket | Like C |
| TDD and coverage | C core testable on the Mac with clang and llvm-cov (measured working). USB and NFC glue only on hardware | Like A | All Go, with the fake Flipper and the existing 98% gate | C bundle in system processes, hard to test | C core plus Go. Glue only on hardware |
| Licences | Built against the GPL SDK. Reusing the GPL CCID code makes it GPL-3.0. MIT only if written from scratch | Flipper Wedge is MIT. An own app is like A | Nothing new | vpcd is GPL-3.0. An own bundle is free to choose | Like A |
| Distribution and updates | Rebuild for each firmware API major, or let the Apps Catalog do it | Like A | Nothing to install. Re-check console texts after each update | Retest after every macOS update, plus the Flipper side | Like A, plus an installer in the manager |
| Effort (guess) | Large: weeks | An hour to try Flipper Wedge, days to build one | Days | Largest | About a week |

**F (found in review): buy a standard USB contactless reader.** For meaning 1 this is simpler and more reliable than any Flipper app. macOS has built-in support for USB CCID class-compliant readers (`man 7 SmartCardServices`), and Apple's bundled CCID driver lists common contactless readers such as the ACS ACR122U (072F:2200), ACS ACR1252 (072F:223E), HID OMNIKEY 5022 (076B:5022) and Identiv uTrust 3700 F (04E6:5790) (`/usr/libexec/SmartCardServices/drivers/ifd-ccid.bundle/Contents/Info.plist`). It needs no code, no GPL app and no rebuild per firmware, and the Flipper and the manager stay connected. For meaning 2, a USB keyboard-wedge reader is the same kind of answer (guess, no model checked). Option A is only worth building if the owner wants the Flipper itself to be that reader.

## Decisions

1. **Phase 1 is meaning 3, inside the manager, using the firmware's console commands.** It needs no Flipper code, runs on stock 1.5.1, needs roughly 45 KB of Flipper memory in small blocks (the largest 13,744 B) instead of the NFC app's 66,340 B block plus two of about 17.5 KB, keeps the manager connected and stays in Go under the existing test and privacy checks. It also gives the owner a way to read cards on days when the NFC app does not fit in memory.
2. **Meaning 2 is a Copy button, not typing.** Typing needs either a USB keyboard mode, which drops the manager and depends on the keyboard layout, or Accessibility permission for the manager, which then types personal numbers into whatever window has focus. If the owner insists on typing, try the existing Flipper Wedge app (MIT, in the Apps Catalog, built for API 88.2) before building anything.
3. **Meaning 1: recommend a store-bought CCID reader (F) first. Only if the owner wants the Flipper itself to be the reader, it is a separate Flipper app in its own repository, under GPL-3.0, built after the owner confirms it and after a spike that needs no code (P0).** The manager cannot provide it, because the Flipper itself must present the USB reader. Details under "Where the reader app lives".
4. **No virtual reader on the Mac (D).** It needs a sudo-installed C bundle outside the Go and TDD workflow. It would also need app E on the Flipper, or its own ISO-DEP layer over `raw -k` frames (untested), because `apdu` powers the card down after each command.
5. **E stays in reserve.** Build it only if the console texts prove fragile across firmware updates, or if the page needs multi-step card reads.
6. **Read identity data only:** card type, UID or ID, and the fields the firmware decodes (ATQA and SAK, facility code and card number). Never read bank card, passport or key data, never use `dump`, `emulate` or any write command.
7. **No app may be open during a read.** `rfid read` refuses otherwise, and `nfc` beside another NFC app crashes the Flipper. The launcher's confirmation dialog is reused.
8. **Card data is never broadcast.** It goes to the asking tab only as an event, never into the shared state, messages, technical details, logs or files.

### Where the reader app lives (Phase 2)

A separate public repository, not a folder in this one:

- **Licence:** the natural sources (the CCID app and nfc-ccid) are GPL-3.0, so the app is GPL-3.0, while this repository stays plain MIT. A folder with its own licence would be possible (guess, not legal advice), but anyone reusing this repository would then have to track two licences.
- **Toolchain and checks:** C with ufbt and a 303 MB ARM toolchain, against Go with a 98% coverage gate. Neither check fits the other's code.
- **Releases:** the app must be rebuilt for each firmware API major. The Apps Catalog does this, but it expects a public repository and a manifest pinned to a commit.
- **No shared code:** the manager knows the app only by its file path and by the fact that it takes the USB port.

## Requirements

**Phase 1**
- CR1. A "Read a card" panel offers "NFC card" and "125 kHz card". It shows the card's type and number, plus the decoded fields that the firmware reports.
- CR2. A read waits up to 30 seconds for a card and can be cancelled. Then the live screen returns.
- CR3. If an app is open, the panel asks first with the launcher's dialog. R11-R13 of V1 apply: nothing is closed without confirmation.
- CR4. Only the tab that asked sees the result. Copy puts the number on the clipboard only on click. Clear, closing the tab, a disconnect or stopping the manager removes it. Nothing is stored on the Mac or the Flipper, logged or shown in technical details.
- CR5. Every failure gives a reason and a next step (see the table below).
- CR6. If NFC or another app cannot start for lack of Flipper memory, the message says so. It recommends restarting the Flipper, or "Read a card" for card numbers (owner request of 2026-12-17).
- CR7. `docs/setup.md` says plainly what the manager's reader can and cannot do: other Mac programs cannot use it, and the NFC app can fail to start from the manager when memory is short, with the fix.

**Phase 2 (only after the owner says yes)**
- CR8. Mac programs see the Flipper as a contactless reader through PC/SC with no installation, while the app runs.
- CR9. The manager lists the app with a warning that it disconnects the manager until Back is pressed on the Flipper.

## Scope Boundaries

- Not in Phase 1: the PC/SC reader, typing into other apps, a card library or any storage, writing, emulating or copying cards, bank cards, passports, MIFARE keys, iButton, Bluetooth, and any local interface for other programs.
- A local interface for other Mac programs is out, because any local process or a website using DNS rebinding could then ask for card numbers.
- Phase 2 is a separate project, with its own plan once P0 has passed.

## Technical Approach (Phase 1)

### Reading a card

1. The tab sends `read_card` with `nfc` or `rfid`. Ignore it unless the Flipper is ready and no launch or read is running.
2. If the Flipper is locked, ask the user to unlock it on the live screen.
3. Ask whether an app is open (RPC). If one is, show the launcher's confirmation and close it with the launcher's steps 4-6 (`loader info`, then `loader close`, then check again).
4. Pause the screen with the label "Reading a card", end the session and open the console (the existing `inConsole` path).
5. **NFC:** send `nfc` and wait for the `[nfc]` prompt. Run `scanner -t` and wait up to 30 s. Send Ctrl-C on cancel or timeout. For the root protocol (14a, 14b, 15 or FeliCa), run `raw -p <protocol> -s -d <frame>`, with `-c` when the frame needs a CRC (for 14a, HLTA is `raw -p 14a -sc -d 5000`; the expected "Timeout" after it is not an error). The frame is a read-only request, chosen on test tags (open question). Then `exit` at once: the sub-shell holds the NFC chip until then. Other protocols, such as ST25TB, give the type only.
   **125 kHz:** run `rfid read` and wait up to 30 s, with Ctrl-C on cancel or timeout.
6. Go live again. Send the result as an event to the asking tab only (named `tag`, not `card`; see Risks).
7. During a read, the console stream shows whether the Flipper is still there. Unplugging, Mac sleep and a closed tab end the read as they end a launch.

### Messages the User Sees (new)

| Situation | Message and next step |
|---|---|
| No card within 30 s | "No NFC card was found." (or "No 125 kHz card was found.", never a bare "card", which already means the SD card) / "Hold the card flat against the Flipper and try again." (Where on the Flipper to hold it: check on the device) |
| Card left before it was read | "The card moved away before it was read." / "Hold it still and try again." |
| Number not available | "This is a {type} card. The manager can't show its number." |
| Number is random (4-byte UID starting 08) | Shows the number, with "This card shows a new number each time." (likely; source to confirm: NXP AN10927) |
| "failed to load external command", and `free` shows a largest block below about 32 KB (the plugin's sections plus 1,024 B each, loaded one after another; estimate) | "The Flipper doesn't have enough free memory to read cards now." / "Restart the Flipper, then try again." |
| "failed to load external command" with a larger block (the file doesn't match the firmware or is damaged), or "could not find command" while the SD card is in (the file is missing) | "The Flipper's card reading files are missing or don't match its firmware." / "Stop the manager, run the firmware update again in qFlipper, then start the manager again." (Every next step that asks for an update says to stop the manager first, as `docs/setup.md` does) |
| "could not find command" and the session reports no SD card | The existing "There is no SD card in the Flipper." message |
| NFC app cannot start, and `loader open` reports "Not enough memory" | "NFC needs more free memory than the Flipper has now." / "Restart the Flipper, then open NFC before other apps. To read a card's number, use Read a card." |
| Answer not understood | The existing "unexpected" message, with the Flipper's text left out of the technical details |

### Privacy rules

- The result is an event to one tab (V1: events are never skipped), never part of `State`, which goes to every tab.
- Errors from card commands never contain the console's answer. Today `console.unexpected` quotes up to 200 characters (`internal/console/console.go:148-150`), and `detail(err)` shows them in the page (`internal/device/messages.go:173-178`).
- The page keeps the result in memory only: no localStorage, sessionStorage or IndexedDB, and no copy unless clicked. Copied text may reach the owner's other Apple devices through Universal Clipboard (guess). `docs/setup.md` says so.
- Tests and docs use made-up values from one list. The gate refuses other values after `UID:` and `IDm:` and in `rfid` answers.

## Implementation Units

Every unit is test first: write the failing test, watch it fail, then write the code. Every package keeps at least 98% coverage under `go run ./cmd/gate`.

### Phase 1: in this repository

**U1. Explain an app that cannot start for lack of memory** (owner request of 2026-12-17; skip whatever the current NFC fix has already delivered)
- Goal: CR6. Today `ERROR_APP_CANT_START` gives "It may not match your firmware" (`msgStartFailed`, `internal/device/messages.go:119-126` on 2026-12-17), which is wrong when memory is the cause.
- Files: `internal/console/console.go` (new `Open`, which returns the loader's reason, and `Memory`), `internal/device/launch.go`, `internal/device/messages.go`, `web/src/messages.ts`, `docs/setup.md`.
- Approach: after `ERROR_APP_CANT_START`, open the console and run `loader open "<app path>"` once. The loader then prints its own reason, such as `Preload failed, <path>: Not enough memory` or an API mismatch (`loader_cli.c:78-80`, `loader.c:517-520`, `flipper_application.c:279-288`). Map "Not enough memory" to the memory message, the API texts to the firmware message, and anything else to today's text. If the app starts this time (`inConsole` has ended the RPC session by then, `internal/device/service.go:282-287`, which may free some memory; guess), it is simply open, which is what the user asked for. Read `free` only to add "Maximum heap block" to the technical details. Do not compare that block with the app's largest section: sections load one after another, and today NFC failed with a largest block of 77-97 KB, above the 66,340 B its `.text` needs, so such a check would have blamed the firmware. Optional: a "Restart the Flipper" button, using the RPC reboot request (`proto/system.proto:14-21`) after the confirmation dialog.
- Test scenarios: the loader says "Not enough memory", an API text, another text, or nothing because the app opened; `free` text unknown; console lost; NFC and a catalog app; restart confirmed and cancelled.
- Verification: on the device, on a day when NFC no longer loads, launching it from the manager shows the memory message. After a restart, NFC opens.

**U2. Console card commands**
- Goal: typed results from `nfc` and `rfid` without raw text leaking out.
- Files: `internal/console/cards.go`, `internal/console/cards_test.go`, fuzz tests.
- Approach: enter and leave the `[nfc]` sub-shell after stripping terminal codes (the existing `terminalCode`). Run `scanner -t` with a cancel that sends Ctrl-C. Parse the protocol tree, then the `raw ... -s` activation line, then the `rfid read` lines. Recognise "failed to load external command", "NFC app is running", "this command cannot be run while an application is open" and "could not find command".
- Test scenarios: each protocol's output, a card leaving between scan and select, cancel while waiting, timeout, ANSI codes split across reads, an unknown protocol name, a very long answer, and a check that no error string contains a UID.
- Verification: 100% of the new file covered, and the fuzz tests run for 60 s with no failure.

**U3. Fake Flipper with made-up cards**
- Goal: the device service and the page can be tested without a Flipper or a real card.
- Files: `internal/fakeflipper/cards.go`, `internal/fakeflipper/console.go`, `cmd/devfake/control.go`.
- Approach: add the `nfc` sub-shell, `scanner`, `raw`, `exit` and `rfid read` to the fake console. A control command puts a made-up card on the fake Flipper or takes it away. Scripted failures: plugin missing, no memory, NFC app open, card leaves, no answer.
- Verification: the console tests from U2 also pass against the fake, and transcripts match the ones recorded in U7.

**U4. Read flow in the device service**
- Goal: CR2-CR5.
- Files: `internal/device/cards.go`, `internal/device/state.go` (a `Read` progress without card data), `internal/device/tabs.go`, `internal/device/messages.go`.
- Approach: the steps under "Reading a card". Reuse the launch confirmation and its cleanup rules. A read and a launch never run at the same time.
- Test scenarios: no app open; an app open, then Cancel or confirm; an app that cannot be closed; the asking tab closes during a read; a second tab asks; unplug, sleep or manager stop during each step; timeout; cancel; plugin failures; the session restarts afterwards. Also a privacy check: after a read with a made-up UID, the UID appears in no `State` JSON, message, detail or error.
- Verification: race detector clean, and the coverage gate passes.

**U5. Page panel**
- Goal: CR1, CR2, CR4.
- Files: `web/src/cards.ts`, `web/src/protocol.ts`, `web/src/page.ts`, `web/browser/cards.test.ts`, `docs/protocol.md`.
- Approach: two buttons, a progress line ("Hold the card to the Flipper"), Cancel, then the result with Copy and Clear. Keyboard reachable with a visible focus. Names come from the Flipper and are shown as text, never as HTML.
- Test scenarios: vitest for each state. In Playwright, on Chromium and WebKit: Copy works on `127.0.0.1` (the clipboard needs a secure context; check WebKit), a reload removes the result, a second tab never sees it, and no storage API holds it.
- Verification: `npm test` keeps 98% coverage, and `npm run test:browser` passes.

**U6. Privacy guard and documents**
- Goal: CR4, CR7.
- Files: `internal/gate/patterns.go` and its tests, `docs/setup.md`, `docs/protocol.md`, `README.md`.
- Approach: a gate rule for card values (see Privacy rules). The setup guide explains the panel and states: "Other Mac programs can't use the Flipper as a card reader through the manager." It also gives the NFC memory note and its fix.
- Verification: the gate refuses a test file with a non-listed UID and accepts the listed ones.

**U7. Device checklist** (with the owner's go-ahead, manager connected, no real personal cards)
- Use blank test tags: an NTAG or Ultralight sticker, and an EM4100 or T5577 fob (guess at what is available). Record each console transcript once through a filter that replaces every UID and ID with a made-up value in memory, so no raw recording is ever written to disk (a deleted file can survive in snapshots and backups, which would break "never stored").
- Check: each read works when the NFC app would no longer load (largest free block below 66,340 B); cancel; card removed; the frame chosen for each protocol has no side effects; the live screen returns; and no card number appears in anything the manager shows or prints except the asking tab's result.

### Phase 2: separate repository, only after the owner says yes to meaning 1

**P0. Spike without code** (owner's go-ahead; manager stopped; the Flipper may crash and restart)
- Install the catalog app "CCID" (alias `ccid_test`, version 1.0, built for API 88.2, "Emulates a USB smart card reader (CCID) with an ISO7816 T=0 card"; source kidbomb/flipper-ccid-app) with qFlipper or lab.flipper.net, and open it on the Flipper.
- On the Mac, check that `system_profiler SPSmartCardsDataType` lists a reader, and that the PC/SC probe from the Mac research connects to the dummy card (ATR `3B 00`).
- Then press Back and check that the serial port returns and the manager reconnects by itself.
- **Gate:** if macOS does not list the reader, or the Flipper crashes (SetParameters with T=1), stop and report before any building.

**P1. Repository:** GPL-3.0, ufbt pinned to SDK 1.5.1 (API 88.2), CI with the ufbt action, and host tests with Apple clang, llvm-cov and UBSan. Its own commit checks copy this repository's privacy rules.

**P2. CCID core (portable C, no firmware headers):** builds and parses messages with bounds checks on every length; this fixes the reference code's unchecked OUT buffer. It answers every PC-to-reader command, including Escape and GetParameters, and SetParameters for T=0 and T=1 without crashing, and sends NotifySlotChange.

**P3. PC/SC part 3 core:** the ATR for storage cards from ATQA and SAK, and for ISO-DEP cards from the ATS historical bytes. It handles `FF CA` (UID, ATS), `FF B0` and `FF D6` for Ultralight, and optionally `FF 82` and `FF 86` for Classic, with `6A 81` for anything else. Other APDUs pass through to ISO 14443-4 cards. The firmware's ISO-DEP helper rejects replies chained over several frames (over about 253 B; `lib/nfc/helpers/iso14443_4_layer.c:133`). Either return a clean error for them, or chain in the app on the exported 14443-3A frame calls (`api_symbols.csv:2180-2183`), as nfc-ccid's README says it does ("Long frames are chained on the ISO-DEP side").

**P4. Flipper glue (kept thin):** the app's own USB interface and descriptors (VID:PID still to decide), the NFC poller bridge with presence checks, a screen saying "Reader mode. Press Back to return to the manager", and the serial port restored on exit.

**P5. Manager side (this repository):** a label marking that the app takes the USB port, a hint, and a confirmation before start. Optional: show "visible to Mac apps" through PCSC.framework (cgo; `github.com/ebfe/scard`, BSD-2). Later, install it with the app manager (RPC storage write, after checking the API version).

**P6. Mac checklist:** PC/SC lists the reader; tags give the right ATR and `FF CA` answer; a T=1 card exchanges APDUs; removing the card is noticed; leaving the app brings the manager back.

## Test and Coverage Strategy

**Manager (Go and page)**
- The existing gate: at least 98% per package and for the page, the race detector, and tests first.
- Console parsers get table tests from redacted transcripts, plus Go fuzz tests.
- The device flow runs against the fake Flipper, including every failure in U4.
- Browser tests run the whole program with `cmd/devfake` in Chromium and WebKit.
- Privacy property tests, after every read scenario, search all serialised output (states, events, messages, errors and page storage) for the made-up UID bytes.

**Flipper app (C, Phase 2)**
- Split the code into a portable core (CCID, PC/SC part 3, ATR, APDU routing) and glue (USB, NFC, GUI). The core must not include firmware headers.
- Core: host tests with Apple clang 17, `-fprofile-instr-generate -fcoverage-mapping` and `llvm-cov`. This was measured working on this Mac, with line, branch and function coverage plus lcov output. Target 100% of lines and branches, with UBSan. ASan hung in a sandbox (cause unknown), so try it outside the sandbox.
- Glue: a short, fixed list of files, excluded from the coverage figure by name. Each of their paths is covered by the P6 checklist.
- CI builds the `.fap` with the ufbt action for the pinned SDK and runs the host tests.
- The firmware's own unit-test runner needs a special firmware build, and the QEMU emulator FlipperZeroEmu is unverified. Neither is planned.

## Risks

| Risk | Response |
|---|---|
| Console texts change in a later firmware | Keep all parsing in `internal/console`, show "Not tested with firmware" as in V1, and re-record transcripts in the device checklist after each update |
| The frame sent after a select disturbs some card | Use read-only requests, test them on blank tags, and fall back to type only |
| The `nfc` plugin does not load either, when memory is very fragmented (its sections need blocks of 13,744 B and smaller, about 26 KB in all; estimate) | Memory message with "Restart the Flipper" (U1) |
| "Card" already means the SD card in the manager (`readCard`, `cardDue` and "There is no SD card in the Flipper." in `internal/device/service.go:460-480` and `messages.go:78-84`) | Name the new code after tags or the reader (for example `reader.go` and a `tag` event), and say "NFC card" or "125 kHz card" in every message |
| Any local program, also one of another macOS user, can open the manager's socket by sending the expected Host and Origin headers (`internal/web/server.go:98-107`, `socket.go:38`), then ask for a read like a tab and get the number | Decide before U4: a per-run secret in the address that the manager opens (design is a guess), or accept and document it, since a read still needs a card held to the Flipper within 30 s |
| The user opens NFC on the Flipper during a read, and both claim the NFC chip: crash and restart | Reads are short and the page says "Don't use the Flipper while reading". The manager reconnects after the restart |
| A card number leaks through error text, logs, the clipboard or test data | Redaction (U2), result sent to one tab only (U4), gate rule (U6), privacy property tests |
| Many modern cards use random UIDs, so "the number" changes each time | Say so in the result |
| Phase 2: macOS rejects a T=0-only descriptor, or the Flipper crashes on T=1 or Escape | P0 gate; P2 answers every command |
| Phase 2: an Apple-silicon laptop asks to approve each new USB mode (guess) | Mention it in the app's README; check in P0 |
| Phase 2: firmware API changes break the app at each release | Apps Catalog builds, a pinned SDK in CI, and an API check in the manager before launch |
| Phase 2: borrowing OmniKey's 076B:3A21 could route the Flipper to a vendor driver if one is installed. Apple's bundled CCID driver lists it as "Generic USB Smart Card Reader", but the built-in class driver is preferred unless `useIFDCCID` is set (`man 7 SmartCardServices`) | Prefer an own VID:PID that Apple's class driver also binds (P0 checks this) |
| Licence: GPL-3.0 app beside the MIT manager | Separate repositories, and no app code or binary in this one |

## Open Questions

**For the owner**
1. Which Mac programs must use the reader? If none, Phase 2 is dropped. If some, would a store-bought USB contactless reader do (option F), or must the Flipper itself be the reader?
2. Which cards: NFC, 125 kHz or both, and which kinds (door badges, transit cards, stickers)?
3. Is a Copy button enough, or must numbers be typed into other apps?
4. If Phase 2 goes ahead: GPL-3.0 in a separate repository, or a slower MIT rewrite from scratch?
5. Is non-official firmware acceptable? nfc-ccid keeps the console and the reader together, but needs a patched firmware.
6. Did "regular card reader" mean NFC and 125 kHz cards, or access to the Flipper's microSD card like a USB SD card reader (see Problem Frame)?

**Technical, to settle during the work**
- The read-only frame for each protocol after `raw -s`, and whether some card types cannot report a UID through the console.
- Settled in review: the "106 KB" figure is the sum of all 1.5.1 nfc.fap sections, 105,148 B, including 23,315 B of relocation data freed after loading. The loader needs a 66,340 B block, then 17,855 B and 17,489 B blocks (`elf_file.c:478-486`).
- Actual Flipper heap use of a console NFC read, measured with `free` before and during a read.
- Whether the NFC app can read cards on 1.5.1 while the manager is connected (issue #4249 crashed on 1.3.4 with qFlipper connected).
- Whether WebKit allows the clipboard on `http://127.0.0.1`.
- Phase 2: the ATR and protocols to announce over CCID, the VID:PID, whether macOS sends Escape or SetParameters with T=1, and the real time per APDU (estimated at 5-60 ms).

## Alternatives Considered

- **Building an own keyboard-wedge app (B):** it drops the manager over USB and depends on the keyboard layout. Flipper Wedge already exists if typing is ever needed.
- **A manager-run wedge using Accessibility (B'):** it types personal numbers into whatever window has focus, and needs a system permission.
- **Using nfc-ccid as it is:** it needs a patched firmware (API 88.5), while the project targets official 1.5.1.
- **Porting Space-Raler/nfc_bridge:** it has no licence, so its code cannot be reused.
- **Console `dump`:** it always saves the card to the SD card.
- **A virtual reader on the Mac (D) and a CryptoTokenKit extension:** CryptoTokenKit adds tokens, not readers. Reader slots come only from Apple's daemons, and NFC slots are iOS-only.

## Sources

- Firmware 1.5.1: [flipperzero-firmware/1.5.1](https://github.com/flipperdevices/flipperzero-firmware/tree/1.5.1). The files named in the tables above are under `applications/main/nfc/cli`, `applications/main/lfrfid`, `lib/toolbox/cli/shell`, `lib/flipper_application`, `lib/nfc`, `applications/services/rpc` and `applications/services/cli`.
- CCID history: [PR #4407](https://github.com/flipperdevices/flipperzero-firmware/pull/4407), [PR #4431](https://github.com/flipperdevices/flipperzero-firmware/pull/4431), [kidbomb/flipper-ccid-app](https://github.com/kidbomb/flipper-ccid-app)
- Prior art: [Manawyrm/nfc-ccid](https://github.com/Manawyrm/nfc-ccid), [Space-Raler/nfc_bridge](https://github.com/Space-Raler/nfc_bridge), [DangerousThings/flipper-wedge](https://github.com/DangerousThings/flipper-wedge), [alexherington/flipper-nfc](https://github.com/alexherington/flipper-nfc)
- PC/SC part 3 ATRs and pseudo-APDUs: [ACS API-ACR122U v2.04](https://www.acs.com.hk/download-manual/419/API-ACR122U-2.04.pdf), [Microsoft PC/SC for NFC](https://learn.microsoft.com/en-us/windows-hardware/drivers/nfc/pc-sc-interface)
- macOS smart card support: `man 7 SmartCardServices`, [Apple deployment guide](https://support.apple.com/guide/deployment/depd0b888248), `/usr/libexec/SmartCardServices/drivers/ifd-ccid.bundle/Contents/Info.plist`, `CryptoTokenKit.framework/Headers/TKSmartCard.h:43-45` (`createNFCSlot` is unavailable on macOS)
- Memory: [issue #4249](https://github.com/flipperdevices/flipperzero-firmware/issues/4249), [PR #4513](https://github.com/flipperdevices/flipperzero-firmware/pull/4513), section headers of `flipper-z-f7-resources-1.5.1.tgz` from update.flipperzero.one
- Apps Catalog API (catalog.flipperzero.one, API 88.2): "CCID" (`ccid_test`), "Flipper Wedge", "Mass Storage"
- Building apps: [ufbt](https://github.com/flipperdevices/flipperzero-ufbt), [Apps Catalog contributing](https://github.com/flipperdevices/flipper-application-catalog/blob/main/documentation/Contributing.md)
- GPL and plug-ins: [GPL FAQ](https://www.gnu.org/licenses/gpl-faq.en.html#GPLAndPlugins)
- Research of 2026-12-17 into the firmware, the Mac and existing Flipper apps, summarised in the facts above
