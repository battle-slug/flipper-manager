---
title: "feat: SD card in Finder: the Flipper lends its microSD card to the Mac over USB"
type: feat
status: draft
date: 2026-12-17
origin: "Owner, 2026-12-17: \"I need Flipper to work as a regular card reader. Research and plan how to do that: is that better to code as an app or make it part of the current project.\" Clarified: \"I mean I need an SD card reader. So when the Flipper is connected via USB, it's seen in the Finder as an SD card.\""
replaces: docs/plans/2026-12-17-002-feat-card-reader-plan.md
---

# feat: SD card in Finder (draft)

This plan replaces `docs/plans/2026-12-17-002-feat-card-reader-plan.md`, which planned reading NFC and 125 kHz cards, a meaning the owner did not intend.

## Overview

The owner wants the Flipper's microSD card to show up in Finder while the Flipper is plugged in over USB, like a card in an SD card reader.

Only code running on the Flipper can make the Mac see a USB disk, and firmware 1.5.1 has no such mode. So the work splits in two:

- **A Flipper app (FAP), "SD Card Reader" (working name), in its own repository under GPL-3.0.** It unmounts the card on the Flipper, takes over USB as Remote (USB) does, and serves the card's raw blocks as a USB mass storage disk. When Finder ejects the card, the app mounts it on the Flipper again and gives USB back.
- **A small part in this repository.** A "Show SD card in Finder" button starts the app. While the card is lent, the page says so and offers Open in Finder and Eject. Afterwards the page connects again by itself, as it already does after Remote (USB). Installing the app from the page comes later.

Answer to the owner's question, "an app or part of the current project": the part that makes Finder see the card can only be a Flipper app. The manager adds the one-click start, the "card is in Finder" state and the reconnect.

What to expect: at best about 300 KB/s reading and 150 KB/s writing, the fastest that the author of an existing app of this kind saw ("your results may vary", sd-mounter `README.md:7`). That is roughly 6 minutes to read 100 MB and 11 minutes to write it. While the card is lent, the page has no live screen, and the Flipper can't run its apps, because they live on that card. For large copies and backups, the Mac's SD slot or a USB card reader is far faster.

## Problem Frame

### What the owner asked for

- **"Seen in the Finder as an SD card":** a removable disk in Finder's sidebar under Locations, with the card's own name and files, that Finder can eject. That is how a card in a USB card reader looks: the generic external-disk icon, not an SD card icon (likely), and the card's label as its name, likely "FLIPPER SD" (fact 10).
- **"When the Flipper is connected via USB":** over the cable that the manager already uses. Official firmware can't do this by itself on every plug-in, because an app only runs while it is open (likely). The closest is one click in the manager or one menu item on the Flipper. Lending automatically on every plug-in is owner question 1.

### What stands in the way

- USB runs one interface set at a time, so the serial link (console and RPC) and a USB disk can't both run unless the app builds a composite device of its own (option B).
- The manager's RPC session locks USB. The app must unlock it, as Remote (USB) does, which ends the session.
- The Flipper's own file system code (FatFs) and the Mac's FAT driver must never both have the card mounted, or they overwrite each other's changes.
- Full-speed USB, and an SD card on an SPI bus that moves one 512-byte block per command, keep speeds in the hundreds of KB/s.

### Facts that shape the plan

Firmware sources are flipperzero-firmware tag `1.5.1` (commit 9e810dc). Apple sources are the newest published `IOSCSIArchitectureModelFamily-139.0.2`. macOS 26 runs a newer, unpublished version of that driver, so every claim about its behaviour is "likely" until it is measured.

| # | Fact | Evidence | Certainty |
|---|---|---|---|
| 1 | Firmware 1.5.1 has no USB mode that shows the card. Its interface sets are CDC (single, dual), HID and HID with U2F, one at a time. A switch drops USB for 500 ms | `targets/f7/api_symbols.csv:4165-4168`; `targets/f7/furi_hal/furi_hal_usb.c:15` | proven |
| 2 | An app can define its own USB device and reach the card directly. The SDK exports `furi_hal_usb_set_config`, `furi_hal_usb_lock`, `furi_hal_usb_unlock`, `furi_hal_usb_set_state_callback`, `furi_hal_sd_read_blocks`, `furi_hal_sd_write_blocks`, `furi_hal_sd_is_present`, `storage_sd_unmount`, `storage_sd_mount` and `furi_hal_power_get_usb_voltage`. API version 88.2 | `api_symbols.csv:2,1565,1662-1669,1755-1760,3375-3377` | proven |
| 3 | An RPC session locks USB and unlocks it when it ends. Remote (USB) and the USB-UART bridge unlock it and switch anyway. The console doesn't lock USB. The lock is one flag, not a count, so the old session's unlock at its end also clears a lock that an app took meanwhile. The manager already expects the port to vanish when Remote (USB) starts, and searches again afterwards | `applications/services/rpc/rpc_cli.c:49,89`; `applications/system/hid_app/hid.c:178`; `applications/main/gpio/usb_uart_bridge.c:108`; `furi_hal_usb.c:377-384,413-420`; this repository's `internal/device/launch.go:184-198`, `internal/device/service.go:142-147` | proven |
| 4 | `storage_sd_unmount` returns "denied" while any file on the card is open and never closes files. It returns "not ready" if the card isn't mounted | `applications/services/storage/storage_processing.c:446-466`; `storages/storage_ext.c:157-168` | proven |
| 5 | While the card is unmounted and stays in place, the storage service only reads the card-detect pin once a second. Other callers get "not ready" without touching the card. A card that is pulled out and put back is mounted again by the Flipper itself | `storage_ext.c:317-345`; `storage_processing.c:84-91,485-494` | proven |
| 6 | The SD driver moves one 512-byte block per command. Its 8-sector read cache stays correct because writes invalidate it | `targets/f7/furi_hal/furi_hal_sd.c:688-802,820-837,957` | proven |
| 7 | While an app is open, the Flipper never locks itself, so a PIN lock can't switch USB away during lending. A PIN lock switches the USB console off | `applications/services/desktop/desktop.c:124-142,389-399`; `applications/services/cli/cli_vcp.c:177-185` | proven |
| 8 | The Flipper's internal folder `/int` is the folder `/ext/.int` on the card. It holds Bluetooth keys and settings, so a lent card shows them to the Mac | `storage_processing.c:558-567` | proven |
| 9 | The Flipper never checks or repairs the card's file system. It mounts whatever it finds, also after a crash | `storage_ext.c:54-61`; `lib/fatfs/ff.c:383` (exFAT dirty flags defined, never read) | likely |
| 10 | A card of about 32 GB that the Flipper formatted is FAT32: it picks exFAT only from 64 Mi sectors (32 GiB) up. It labels the card "Flipper SD", which FatFs stores in capitals on FAT, so the label reads "FLIPPER SD". 1.5.1 has an exFAT bug that can leave 0-byte files. It was fixed after 1.5.1 | `storage_ext.c:217,224`; `lib/fatfs/ff.c:5065,5373`; flipperzero-firmware issue #4464 and PR #4477 | likely (the owner's card is not measured) |
| 11 | An app built for another API major version doesn't load. The owner's Flipper reports API 88.2 in `device_info` | `lib/flipper_application/application_manifest.c:17-43`; this repository's `testdata/flipper-1.5.1/device_info.bin:24-25` | proven |
| 12 | The official Mass Storage app 1.5 (GPL-3.0, Apps Catalog build for API 88.2) shows only image files of 1.44 MB to 2 GB. It refuses to start while USB is locked ("Connection is active!"). It reads the PREVENT flag from byte 5 instead of byte 4. macOS puts the flag in byte 4 and 0 in byte 5, so the app accepts macOS's lock by accident, and a Finder eject should end it | flipperzero-good-faps@6b838dc `mass_storage/mass_storage_app.c:86-91`, `scenes/mass_storage_scene_start.c:3-20`, `helpers/mass_storage_scsi.c:243-247`; Apple `IOSCSIArchitectureModel/SCSIPrimaryCommands.cpp:956-976` | code proven; effect on macOS 26 likely |
| 13 | An existing app already lends the whole card: aaronjamt/flipperzero-sd-mounter (GPL-3.0, v0.1.0, 2025-12-16). It unmounts the card, suspends the storage service's thread, unlocks USB and serves raw blocks. Its author's best speeds: "300kB/s read and 150kB/s write". Its only release is for API 87.1, so it doesn't load on 1.5.1. It puts the card's serial number into the USB serial number | sd-mounter@553f4ba `sd_mounter.c:82,143-179`; `sd_raw.h:48-61,80,104`; `helpers/mass_storage_usb.c` (`mass_storage_usb_start`); `README.md:7-9`; release asset names | proven |
| 14 | macOS needs no driver. Its own mass storage driver takes class 8, subclass 6, Bulk-Only. Reads and writes time out after 30 s and are retried up to 20 times | `IOUSBMassStorageDriver.kext/Contents/Info.plist` on macOS 26 | proven |
| 15 | macOS locks removable media with PREVENT ALLOW MEDIUM REMOVAL. On a Finder eject it sends PREVENT (allow), then START STOP UNIT (LoEj=1, Start=0). If the lock fails, it treats the device as manual-eject and sends TEST UNIT READY every second | `IOSCSIBlockCommands/IOSCSIBlockCommandsDevice.cpp:257,266,1073,1442-1484,1644` | proven for 139.0.2, likely on macOS 26 |
| 16 | macOS never sends SYNCHRONIZE CACHE to removable media, so a write must be on the card before the app reports it done. If MODE SENSE fails, macOS mounts the disk read-only | same file `:403-427,1238-1249,2224-2231` | proven for 139.0.2 |
| 17 | When the FAT is dirty, for example after an unplug without eject, macOS checks and repairs it before mounting | DiskArbitration-535.120.1.0.1 `diskarbitrationd/DAMount.c:1666-1685` | proven for that source |
| 18 | macOS writes `.fseventsd`, `.Spotlight-V100`, `._` files, `.DS_Store` and `.Trashes` to FAT volumes. The Flipper's file browser hides dot files, and the manager already skips `._` copies of apps | eclecticlight.co 2025-11-18 and 2025-11-15; fw `applications/services/dialogs/dialogs.c:14`; `internal/device/apps.go:40-42` | likely |
| 19 | Apple-silicon laptops can ask whether a new accessory may connect. Apple doesn't say whether a new USB identity of a known device counts as new | support.apple.com/102282 | guess |
| 20 | Over RPC, files can only be read and written whole: reads stream from byte 0 in 512-byte parts. There are no file dates, names must be ASCII, and a rename copies and then deletes | flipperzero-protobuf 0.25 `storage.proto`; fw `rpc_storage.c:344-476`; `storage_external_api.c:478-522`; `lib/toolbox/path.c:109-134` | proven |
| 21 | RPC reads of whole files on the owner's Flipper: 129-139 KB/s (1 KB = 1,024 bytes), with or without the screen stream (three files, three runs each). Writes were not measured | measured on the owner's Flipper, 2026-12-17 | measured |
| 22 | Full-speed USB carries at most 1,216,000 B/s of bulk data. Flipper's documentation says its SD reads reach "almost 600 kibibytes per second" | USB 2.0 specification, Table 5-9; docs.flipper.net/zero/basics/sd-card | proven |
| 23 | macFUSE's kernel backend on Apple silicon needs "Reduced Security" set in Recovery. Its FSKit backend doesn't. FUSE-T is free only for non-commercial use | github.com/macfuse/macfuse/wiki/Getting-Started; FUSE-T `License.txt` | proven |
| 24 | One USB device can offer a drive and a serial port at once: CircuitPython boards do. A Flipper app would need its own CDC code, because the firmware's CDC helpers serve only its built-in interfaces | docs.circuitpython.org/en/latest/docs/workflows.html; fw `targets/f7/furi_hal/furi_hal_usb_cdc.c` | likely |

### Before Building

Measurements taken on the owner's Flipper. No hardware IDs, serial numbers or volume names are recorded.

- [x] **S0.1, read-only:** Settings → Storage → SD Card Info. Record the type (FAT32 expected), whether the label is "FLIPPER SD" on FAT32 or "Flipper SD" on exFAT (the Flipper formatted it, fact 10), and total and free space. **Result, 2026-12-17,** read with the console's `storage info /ext`: FAT32, a 32 GB card (31.9 GB usable) with about 40 MiB in use. The card has no label, so the Flipper didn't format it (it would have named it "FLIPPER SD"), and Finder will likely show it as "NO NAME".
- [ ] **S0.2, reversible:** Settings → Storage → Unmount SD Card, then Mount SD Card. Do it once with the manager stopped and once with the manager connected and idle. Record whether the unmount succeeds, how long until the card is mounted again, whether the apps come back, and what the page shows meanwhile. This shows whether anything holds a file open at idle.
- [x] **S0.3, read-only, on the Mac:** check that the Flipper runs at 12 Mb/s. **Result, 2026-12-17:** on macOS 26, `system_profiler SPUSBHostDataType` lists the Flipper with a link speed of 12 Mb/s; `SPUSBDataType` no longer lists it.
- [ ] **S0.4, writes and deletes a 16 KB file, with the owner's OK:** Settings → Storage → Benchmark SD Card. Record the write and read KB/s for 512 B and 1,024 B blocks.
- [ ] **S1, with the owner's OK:** the spike with the official Mass Storage app (see Phase 0).
- [x] RPC read speed: 129-139 KB/s (fact 21).

The owner also decides open questions 1-8 (the defaults apply otherwise), provides a spare microSD card for every test that lends a card, and backs up the main card before it is lent the first time.

## Options Compared

| | A: lending app plus a button in the manager (recommended) | B: A as a composite device that keeps the serial link | C: a volume served by the manager over RPC (WebDAV) | D: FUSE over RPC | E: official Mass Storage app with an image file | F: the card in the Mac's SD slot or a USB reader |
|---|---|---|---|---|---|---|
| What Finder shows | The card itself as a removable disk under Locations and on the Desktop, with its own name (likely "NO NAME" on the owner's card, which has no label, and "FLIPPER SD" on a card that the Flipper formatted) and Eject, like a card in a USB reader. Only after a click, not on every plug-in (owner question 1) | Same as A | A server (127.0.0.1) under Locations, not a disk, not on the Desktop by default | A volume. FUSE-T shows a server called localhost. macFUSE's kernel backend can look like a local disk | A removable disk with the image's files only, not the card's | The card itself |
| Speed | Best seen with sd-mounter: 300 kB/s read, 150 kB/s write (measured by its author). Our estimate: 250-450 KB/s read, 100-250 KB/s write | Like A, minus the share that the screen takes | Read 129-139 KB/s (measured, whole files only). Write not measured (estimate 50-200 KB/s). Every open reads the whole file | Like C | About 0.21 MiB/s (measured by others on a fork) | Tens of MB/s (estimate) |
| Manager stays connected | No. It shows "card is in Finder" and connects again by itself after the eject | Yes for the screen and keys. Apps can't start and storage is unavailable | Yes. Keys pause during long transfers | Yes | No. The app also refuses to start while the manager is connected | Yes, but the Flipper has no card |
| Flipper can use its card meanwhile | No. The card is unmounted, and the Flipper's apps live on it | No | Yes, at the same time. A file open on the Flipper can't be read over RPC | Yes | No other app can run | No |
| Risk to the card's data | Medium. An unplug without eject or a crash can leave a damaged FAT that the Flipper won't check. The Mac can also erase or repartition the card. The Mac adds hidden files and sees `/.int` | Like A, plus much more untested code | Low for the file system. Uploads replace whole files, and renames copy then delete. A server on 127.0.0.1 is open to every program and account on the Mac unless each mount needs a secret | Like C, plus the FUSE layer | Low for the card. The image can be damaged | Low after Unmount on the Flipper. A small card is easy to lose or damage |
| What to build, where, test-first fit | A C app in its own repository: a host-tested core at 100%, plus thin firmware glue tested on the device. A small Go part here, under the 98% gate with the fake Flipper | A, plus the app's own CDC-ACM and RPC session and a new connect path in the manager. Most of it testable only on the device | Go only, here: WebDAV server, whole-file cache, staged uploads with MD5 checks, Mac metadata filter, one queue with the device loop. Fully testable with the fake Flipper | C plus cgo and a FUSE binding. Mount tests need FUSE installed | Nothing | Nothing |
| Licence | The app is GPL-3.0 (GPL SDK, reused GPL USB code). The manager stays MIT | GPL-3.0 | MIT plus `golang.org/x/net/webdav` (BSD-3) | macFUSE: own licence, no bundling with commercial software. FUSE-T: non-commercial use only | GPL-3.0, used as is | None |
| Signing or approval | None for the app or a Mac driver. Maybe an accessory prompt for the new USB identity (unknown) | Like A | No signing. A mount without admin rights is likely. Other programs need permission for network volumes | Admin install. macFUSE's kernel backend needs Reduced Security in Recovery | Like A | None |
| Verdict | **Build** | Defer | Not for this goal: Finder doesn't show an SD card. Possible later for "Flipper files while connected" | Rejected | Spike only (S1) | Recommend for large copies and backups |

**A0, an existing app that does A:** sd-mounter (fact 13). Not for daily use: it doesn't load on 1.5.1 without a rebuild, it suspends a system thread, it waits for the card to be removed after an eject, and it exposes the card's serial number in its USB serial number. It is a good reference, and, rebuilt, an optional spike on a spare card (S2).

Why WebDAV for C: RPC moves only whole files, and a WebDAV GET or PUT is one whole file with a clear end. NFS version 3 has no open or close (RFC 1813), so a server couldn't tell when a file is complete and would have to upload after a quiet period. NFS (go-nfs, Apache-2.0) remains the fallback if macOS's WebDAV client proves too slow. SMB needs an AGPL server. FSKit needs a paid developer account. File Provider is a Swift sync extension.

## Decisions

1. **Build option A.** On official firmware it is the only option where Finder shows the card itself as a removable disk.
2. **The app lives in its own repository under GPL-3.0.** It is built on the GPL SDK and reuses the official Mass Storage app's USB code. It needs the C toolchain `ufbt` and checks of its own, and a rebuild for each firmware API major version. This repository stays MIT and holds no app code or binary, as plan 002 decided for its reader app. Its MIT LICENSE file was added on 2026-12-17 (commit 0201a75).
3. **The app's core is written from scratch, test first.** The USB descriptors and callbacks come from Mass Storage, with its notice. The app doesn't suspend the storage thread as sd-mounter does: fact 5 shows that the service leaves an unmounted card alone while it stays in place, and a suspended thread would block every service that touches storage.
4. **The manager's part stays small and lives here.** It knows the app, starts it with the argument `lend`, shows the lent state, finds the disk with `diskutil` for Open and Eject, and connects again afterwards. Installing from the page comes later (U6).
5. **The app keeps these safety rules.** Each one is a requirement below.
   - Only one side mounts the card: unmount first, and stop at once if the card leaves the Flipper.
   - Write through: a write is on the card before the status goes back.
   - Accept PREVENT, read from byte 4, so that a Finder eject reaches the app.
   - Report "medium not present" after the eject.
   - Keep lending while the Mac sleeps.
   - Never give the card back silently after an unplug without eject.
   - Ask before Back while the Mac may hold the card: it locked the card, or has read it since it was offered and hasn't ejected it.
   - Lock USB while lending, and check every second that the lock and the app's own USB interface still hold. The old RPC session unlocks USB when it ends, perhaps after the app's lock (fact 3).
6. **Privacy.**
   - The USB strings are fixed: vendor "Flipper", product "SD Card", no serial number. They never contain the card's serial number or the Flipper's name.
   - The volume name appears only in the page, never in logs or technical details.
   - The manager runs only `diskutil` and `open`, with fixed arguments and no shell.
7. **Every test that lends a card uses a spare card first.** The owner's main card is lent only after the device checklist passes and after a backup.
8. **Not built:**
   - B: deferred.
   - C and D: they don't show an SD card in Finder.
   - E: spike only.
   - F: in the setup guide as the fast way for large copies.

## Requirements (SR ids, so they don't clash with V1's R1-R17)

- **SR1.** In the page, "Show SD card in Finder" makes the Flipper's microSD card appear in Finder as a removable disk, with its own name and files.
- **SR2.** The same works without the manager, from the app on the Flipper.
- **SR3.** Before lending, the page asks and says what stops until the eject: the live screen and the Flipper's apps. Cancel has the initial focus.
- **SR4.** The Flipper and the Mac never have the card mounted at the same time.
- **SR5.** Each write from the Mac is on the card before the Flipper reports it done.
- **SR6.** Eject in Finder, or Eject in the page, gives the card back to the Flipper. The page then connects again and lists the apps without a click. Target: within 10 s of the eject (our choice; measured in F6 and U7).
- **SR7.** The card stays lent and mounted while the Mac sleeps and after it wakes (to be verified in F6).
- **SR8.** An unplug without eject, a card pulled out, or Back on the Flipper never leaves the card with both sides. The Flipper's screen and the page say what to do next. Back asks first while the Mac holds the card.
- **SR9.** While the card is lent, the page says "Your SD card is in Finder" and offers Open in Finder and Eject. It never says "No Flipper found" then, also not after the manager restarts.
- **SR10.** Read-only lending is available as a choice. The default depends on owner question 2.
- **SR11.** If the app is missing, or was built for other firmware, the page says so and how to fix it.
- **SR12.** No card serial number, Flipper name or volume name goes into USB strings, logs, technical details or the repository.
- **SR13.** `docs/setup.md` covers the speed, "eject first", what macOS writes to the card, the hidden settings folder, and when to use the Mac's SD slot instead.
- **SR14 (later).** The page can install or update the app. The manager checks its API version and its MD5 after the upload.

## Scope Boundaries

- **In:** the card inside the Flipper, lent to this Mac over the USB cable, read-write and read-only. The manager's button, lent state, Open, Eject and reconnect. Installing from the page later.
- **Out:**
  - Using the Flipper as a reader for other cards (the app stops when its card leaves)
  - Keeping the live screen while the card is lent (B)
  - A served volume (C) and FUSE (D)
  - Formatting, repairing or partitioning cards, and GPT cards (the Flipper can't mount them)
  - Multi-block SD transfers for more speed, until measurements justify them
  - The Apps Catalog, Bluetooth, Windows, Linux and Intel Macs
- **Only if the owner asks:** lending by itself on every plug-in (owner question 1).

## Technical Approach

### Architecture

```mermaid
flowchart LR
  P[Browser tab] <-->|WebSocket| M[flipper-manager]
  M <-->|USB serial: console and RPC| F[Flipper firmware]
  M -->|diskutil, open| D[macOS disks]
  F -. starts .-> A[SD Card Reader app]
  A <-->|USB mass storage: raw 512-byte blocks| K[macOS driver] --> V[Finder volume]
```

The app and the serial link never run at the same time. The manager learns that the card is lent from the vanished port and from `diskutil`, not from the Flipper.

### Lending, step by step

```mermaid
sequenceDiagram
  participant Tab
  participant Manager
  participant App as SD Card Reader app
  participant Mac as macOS and Finder
  Tab->>Manager: lend
  Manager->>Tab: confirm: live screen and apps stop until the eject
  Tab->>Manager: yes
  Manager->>App: start /ext/apps/USB/sd_card_reader.fap with "lend"
  App->>App: unmount the card on the Flipper
  App->>Mac: USB switches from serial to mass storage
  Manager->>Tab: state "lent"
  Mac->>App: INQUIRY, TEST UNIT READY, PREVENT (lock), READ CAPACITY, MODE SENSE, READ ...
  Manager->>Tab: disk found: Open in Finder, Eject
  Mac->>App: on Eject: PREVENT (allow), START STOP UNIT (eject)
  App->>App: report no medium, mount the card on the Flipper
  App->>Mac: USB switches back to serial, app exits
  Manager->>App: connect as usual
  Manager->>Tab: state "ready", apps listed
```

### The Flipper app

**Start.** Path `/ext/apps/USB/sd_card_reader.fap`, category USB. The argument `lend` lends at once and `lend-ro` lends read-only. Without an argument, the app shows "Show this SD card on the computer? OK / Back".

1. If no card is present, show "No SD card" and wait for Back.
2. With the owner's OK (question 4), create the empty files `/.metadata_never_index` and `/.fseventsd/no_log` once, so that Spotlight and FSEvents leave the card alone (likely; check in F6).
3. Call `storage_sd_unmount`.
   - Denied: try again for up to 2 s, because an RPC request can hold a folder open for a moment, and open folders count as open files (`storage_processing.c:275,456`). Then show "The Flipper is using a file on the card. Try again in a moment, or restart the Flipper." Back exits.
   - Not ready while a card is present: lend anyway, so that the Mac can check a card that the Flipper couldn't mount.
4. Save the USB configuration, unlock USB, set the mass storage configuration and lock USB. The lock is only a precaution: the old RPC session unlocks USB when it ends, which can come after the app's lock (fact 3). So the app checks every second that USB is still locked and still runs its own interface, and locks again. If another interface took over, it reports medium gone and gives the card back.

**SCSI commands while lending.** One logical unit, 512-byte blocks, Get Max LUN 0.

| Command | Answer |
|---|---|
| INQUIRY | Direct-access, removable, vendor "Flipper", product "SD Card". VPD pages 0x00 and 0x80 with a fixed serial number. Other pages: ILLEGAL REQUEST |
| TEST UNIT READY | GOOD while lent. After an eject, a card removal or an unplug: NOT READY, MEDIUM NOT PRESENT (3A/00) |
| REQUEST SENSE | Fixed-format sense of the last error, then cleared |
| READ CAPACITY (10) | Last block and 512 |
| READ FORMAT CAPACITIES | Correct block count. macOS doesn't send it; other hosts do |
| MODE SENSE (6) and (10) | Header only, any page. Write-protect bit set in read-only mode. Never fails, because a failure makes macOS mount read-only (fact 16) |
| PREVENT ALLOW MEDIUM REMOVAL | GOOD. Remember the PREVENT field from byte 4, for the Back warning |
| START STOP UNIT | LoEj=1 and Start=0: medium gone, give the card back. Others: GOOD |
| READ (10), WRITE (10) | Range checked: out of range gives ILLEGAL REQUEST, LBA OUT OF RANGE (21/00). Card errors give MEDIUM ERROR. In read-only mode, writes give DATA PROTECT, WRITE PROTECTED (27/00). A write returns GOOD only after the driver reports the block written |
| SYNCHRONIZE CACHE (10), VERIFY (10) | GOOD (writes go straight to the card) |
| Anything else | ILLEGAL REQUEST, INVALID COMMAND OPERATION CODE (20/00) |

The transport follows the USB Bulk-Only Transport rules: it checks each 31-byte command block, answers with a 13-byte status, handles the 13 host and device mismatch cases with residue or phase error, and recovers after a reset.

**Events while lending**

| Event | The app does |
|---|---|
| Eject from the Mac (START STOP UNIT, LoEj=1, Start=0) | Medium gone, give the card back, exit |
| USB suspended while USB power stays (Mac asleep) | Keep lending. Screen: "Computer asleep" |
| USB power gone (cable out) | Medium gone. Screen: "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card there. Hold OK to give it to the Flipper now." When the cable returns, offer the card again, so that macOS checks it (fact 17) |
| Card leaves the Flipper | Stop all card access at once and report medium gone. Screen: "Card removed. Put it back, then check it on the Mac before you trust it." The Flipper mounts the returned card by itself (fact 5). Then exit |
| Back while the Mac may hold the card: it locked the card, or has read it since it was offered and hasn't ejected it | "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what it is writing." The lock alone isn't enough, because macOS 26's lock is only likely (fact 15) |
| Back when no computer has read the card yet, or after an eject | Give the card back, exit |
| Card read or write error | MEDIUM ERROR to the Mac, counted on the screen |
| Mount fails when the card comes back | "The Flipper couldn't read the card. Lend it to the Mac to check it." Restore USB, exit |

**Giving the card back.** Report no medium, then call `storage_sd_mount`. Its power reset alone takes about 350 ms, and up to 10 tries 1 s apart follow a failure (`furi_hal_sd.c:919-934`, `storage_ext.c:30-97`). If the Mac left the FAT32 free-cluster count unknown, the mount also reads the whole FAT, about 4 MiB on a 32 GB card (`lib/fatfs/ff.c:3179-3180,4388-4460`; size an estimate). Then unlock USB, restore the saved configuration and exit. Mounting before restoring USB means the manager finds the card ready when it reconnects. Card presence is checked before every command and every 100 ms, faster than the storage service's 1 s check. The screen is redrawn at most twice a second, because the display shares the SD card's SPI bus (`furi_hal_spi_config.c:400-432`; the effect on speed is a guess).

### The manager

- **Knowing the app:** `USB/sd_card_reader.fap` joins the known apps as "SD Card Reader", marked as taking the USB connection and as lending the card. The button appears when the app is listed.
- **Starting it:** the launcher's checks run as today: the Flipper must be unlocked, and an open app is closed only after a confirmation. Then the lend confirmation, then `StartApp(path, "lend")`.
  - The lost port is the expected result, as for Remote (USB).
  - If the port is still there 10 s later and the app is open, the app refused, and its screen in the page says why.
  - "Can't start" means the app doesn't match the firmware.
- **Lent state:** a new phase `lent`. Every 2 s, with a 3 s limit like the other Mac checks, `diskutil list -plist external physical` and `diskutil info -plist` find the whole disk whose media name matches the app's INQUIRY strings, and its mount points.
  - **Open in Finder** runs `/usr/bin/open -- <mount point>`.
  - **Eject** runs `/usr/sbin/diskutil eject <disk>`.
  - Both accept only values from the latest scan, as the launcher accepts only listed paths.
- **Return:** when the serial port is back, the manager connects as usual and reads the app list again.
- **After a manager restart:** the same disk scan finds a lent card and shows `lent` instead of "No Flipper found".

**Messages the user sees (new)**

| Situation | Message and next step |
|---|---|
| Lending started, no disk yet | "Your Flipper is handing its SD card to your Mac." / "This takes a few seconds." |
| No disk after 20 s | "Your Mac hasn't shown the card yet." / "If your Mac asks whether to allow the accessory, choose Allow. If not, press Back on the Flipper." |
| Disk found | "Your Flipper's SD card is in Finder as {volume}." / "Eject it in Finder or here when you're done. The Flipper takes it back, and this page connects again by itself." |
| The app didn't lend | "The Flipper didn't hand over its SD card." / "Its screen says why. Press Back there, then try again." |
| App missing | "The SD Card Reader app isn't on the Flipper's SD card." / "Install it as the setup guide says, then try again." |
| App built for other firmware | "SD Card Reader doesn't match the Flipper's firmware." / "Rebuild it for firmware {version}, install it again, then try again." |
| Eject refused | "Your Mac can't eject the card while a program uses a file on it." / "Close that file, then try again." |
| Disk gone, Flipper not back | "The card left Finder without being ejected." / "Plug the Flipper in again. If the card shows up in Finder, eject it there." |
| Back, but the card didn't mount | The existing "There is no SD card in the Flipper." |

The volume name appears only in the page, as text, never in technical details or logs.

## Implementation Units

Every unit is test first: write the test, watch it fail, then write the code.

### Phase 0: measure and try, no new code (with the owner's go-ahead)

**S0. Measurements**
- Goal: know the card's format, whether unmounting works at idle, and the card's own speed.
- Files: none. Results are added to this plan without IDs.
- Steps: S0.1-S0.4 under "Before Building".
- Verification: each result is recorded. An exFAT card or a refused unmount is reported before building.

**S1. Spike with the official Mass Storage app.** It writes a 4 MB image file to the card. The owner's OK is needed.
- Goal: check macOS 26 with a Flipper USB disk: mounting, the eject path (fact 12 predicts that a Finder eject ends the app), an accessory prompt, speed, and hidden files.
- Steps:
  1. Install the app from the Apps Catalog with qFlipper or lab.flipper.net.
  2. Start it from the manager. Expected: "Connection is active!"
  3. Stop the manager, open the app on the Flipper and create a 4 MB image. The app only zeroes the image's first 4 KiB, so macOS will call the disk unreadable: choose Initialize and erase it as MS-DOS (FAT). This writes only inside the image file (`mass_storage/scenes/mass_storage_scene_file_name.c:18-23`; `.catalog/README.md`).
  4. Note any accessory prompt. Time a 2 MB copy in each direction.
  5. List the hidden files that macOS creates. Eject in Finder, and check whether the app ends by itself.
  6. Run `diskutil info` while the disk is mounted, and record its media name and protocol.
- Gate: if macOS doesn't mount the disk, or a Finder eject doesn't end the app and nobody knows why, stop and report.

**S2 (optional). Spike with sd-mounter, rebuilt for SDK 1.5.1, on a spare card only**
- Goal: whole-card speed and behaviour before writing code.
- Measure:
  - read speed with `dd` from the raw disk (read only)
  - the time until the volume appears in Finder
  - eject, and the Flipper mounting the card again
  - the manager reconnecting

### Phase 1: the Flipper app (own repository, which gets its own detailed plan)

**F1. Repository and tools**
- Goal: a GPL-3.0 repository that builds the app and runs host tests with coverage.
- Files: `application.fam`, `LICENSE`, `tests/Makefile`, CI with the `ufbt` action pinned to SDK 1.5.1 (API 88.2), and commit checks copied from this repository's privacy rules.
- Test first: one failing host test before any code.
- Verification: `ufbt` builds the `.fap`. Host tests run with Apple clang, `-fprofile-instr-generate -fcoverage-mapping`, `llvm-cov` and UBSan. Plan 002 found this working on this Mac. Try ASan outside the sandbox.

**F2. Bulk-Only Transport core** (portable C, no firmware headers)
- Goal: correct command blocks, statuses, mismatch cases, resets and Get Max LUN.
- Files: `core/bot.c`, `core/bot.h`, `tests/bot_test.c`.
- Test first: a table of command blocks (valid, too short, wrong signature, wrong LUN, length mismatch in each direction), each with the expected status, residue and stall. Also a seeded random test.
- Verification: 100% of lines and branches, clean under UBSan.

**F3. SCSI core and block device interface**
- Goal: the command table above, sense data, medium states and read-only mode.
- Files: `core/scsi.c`, `core/scsi.h`, `core/blockdev.h`, `tests/scsi_test.c`, `tests/mac_session_test.c`.
- Test first: one test per row of the command table. `mac_session_test` replays the order of Apple's published driver: TEST UNIT READY, PREVENT lock, READ CAPACITY, MODE SENSE page 3F, reads and writes, PREVENT allow, START STOP UNIT, then TEST UNIT READY every second. It uses an in-memory disk with injected errors.
- Verification: 100%. The replay passes, and no MODE SENSE ever fails.

**F4. Lending state machine**
- Goal: the events table above, with no direct firmware calls.
- Files: `core/lend.c`, `core/lend.h`, `tests/lend_test.c`.
- Test first: one test per row of the events table, plus every unmount and mount result, with a fake clock and fake USB, power and card events.
- Verification: 100%. In no test does the card get mounted while it is lent.

**F5. Firmware glue** (kept thin)
- Goal: connect the core to the firmware.
- Contents:
  - USB descriptors and callbacks, taken from Mass Storage with its notice
  - the block device on `furi_hal_sd_*`
  - storage unmount and mount
  - screen, input and arguments
  - in debug builds, a RAM log of the last 256 SCSI commands, shown after the card is back
- Files: `glue/usb_msc.c`, `glue/sd_block.c`, `glue/app.c`.
- Test first: these files can't run on the Mac. They are listed by name and left out of the coverage figure. F6 covers each of their paths.
- Verification: builds without warnings. F6.

**F6. Device checklist, on a spare card**
- Lending and returning:
  - Finder mounts the card and shows its name.
  - Copy files each way and time it.
  - Eject in Finder.
  - The Flipper mounts the card again, apps open, and the manager reconnects.
- Failures:
  - Sleep and wake the Mac.
  - Unplug without ejecting, then plug in again. macOS checks the card.
  - Pull the card out.
  - Press Back briefly and hold it.
- Other checks:
  - Read-only mode refuses writes in Finder.
  - The SCSI log matches the replay test.
  - `.metadata_never_index` and `.fseventsd/no_log` work.
- Then repeat on the main card, after a backup.

### Phase 2: the manager (this repository)

**U1. Know the app and start it with an argument**
- Goal: SR1 and SR11, basics.
- Files:
  - `internal/device/apps.go`, `internal/device/state.go` (`App.Lends`)
  - `internal/session/requests.go` (`StartApp` takes an argument; today it sends only the path, `requests.go:94`)
  - `internal/fakeflipper/storage.go`, `internal/fakeflipper/screen.go` (a lending app that takes USB when started with `lend`, or refuses on request)
  - `cmd/devfake/control.go` (controls: eject, unplug, refuse)
- Test first:
  - The app is listed with its label, and a `._` copy is skipped.
  - The argument reaches the Flipper.
  - The fake app takes USB and gives it back.
- Verification: `go run ./cmd/gate` passes: at least 98% for each package, and the race detector is clean.

**U2. Lend flow and lent state**
- Goal: SR3, SR6, SR8 (the manager's side), SR9.
- Files:
  - `internal/device/lend.go` (new)
  - `internal/device/launch.go` (shared checks), `internal/device/service.go` (`after()` gives `lent`)
  - `internal/device/state.go` (phase `lent`, lent-card details), `internal/device/messages.go`, `internal/device/tabs.go` (request `lend`)
- Test scenarios:
  - Confirm and Cancel. Locked Flipper. Another app open, closed after confirmation.
  - The port vanishes, as expected. The port stays and the app refuses. "Can't start". The app is missing.
  - Unplugging while lent. The Mac sleeps while lent. The manager restarts while lent.
  - The Flipper comes back and the apps are read again.
  - A second tab sees the same state.
- Verification: the gate passes, and so does the race detector.

**U3. Find, open and eject the lent card on the Mac**
- Goal: SR6 (Eject from the page), SR9.
- Files:
  - `internal/machost/disks.go` (new) and its tests
  - the Mac interface in `internal/usb/usb.go`
  - `internal/device/lend.go`
  - `testdata/diskutil/*.plist` with made-up names
- Approach:
  - Use the existing injectable `run` with fixed program paths, and pass arguments after `--` where the tool accepts it.
  - Match the media name of the whole disk, and read mount points from its partitions.
  - If an answer can't be understood, hide the buttons. Lending still works.
- Test scenarios:
  - Answers: no disk, one, two, a partition without a mount point, a name with spaces and non-ASCII characters.
  - Failures: `diskutil` fails, times out or prints nonsense. The eject is refused because a file is in use.
  - A test checks that the volume name never appears in logs or technical details.
- Verification: the gate passes.

**U4. Page**
- Goal: SR1, SR3, SR9.
- Files: `web/src/lend.ts` (new), `web/src/protocol.ts`, `web/src/page.ts`, `web/browser/lend.test.ts`, `docs/protocol.md` (messages `lend`, `open_card`, `eject_card`, and the phase `lent`).
- Test first: a vitest test for each state.
- Playwright, on Chromium and WebKit, with `cmd/devfake`:
  - lend, confirm, the lent panel, devfake "eject", and the live screen again
  - Cancel has the focus
  - the volume name is shown as text, never as HTML
- Verification: `npm test` keeps 98%, and `npm run test:browser` passes.

**U5. Documents**
- Goal: SR13.
- Files: `docs/setup.md` (a section "See the SD card in Finder"), `docs/protocol.md`.
- Content:
  - The speed, and "eject before unplugging".
  - Never erase or initialize the card on the Mac. Choose Eject if macOS calls it unreadable.
  - Plain ASCII names for files copied onto the card: the Flipper reads names in code page 850, and the manager's RPC hides other names (`targets/f7/fatfs/ffconf.h:89`; `lib/toolbox/path.c:109-134`; `rpc_storage.c:242`).
  - Delete Immediately, or empty the Trash before ejecting, because files moved to the Trash stay in `.Trashes` on the card and keep their space (likely).
  - What macOS writes, and `dot_clean`.
  - The hidden settings folder.
  - Read-only lending.
  - The Mac's SD slot or a USB reader for large copies.
  - Rebuilding the app after a firmware update.
- Verification: the owner follows the section from scratch in U7.

**U6 (later). Install or update the app from the page**
- Goal: SR14.
- Files:
  - `internal/session/storage.go` (`WriteFile`, `MD5`)
  - `internal/console/console.go` (read `firmware_api_major` and `firmware_api_minor` from `device_info`)
  - `internal/device/install.go`
  - `internal/web/socket.go` (uploads in parts, because a message from the page may have at most 4 KiB, `socket.go:21-23`)
  - `web/src/install.ts`
  - a model of writes in the fake Flipper, including its 1 KB input buffer and 3 s wait (fact 20 and the RPC research)
- Approach:
  - Check the file before writing it: the `.fapmeta` API major must equal the Flipper's.
  - Send 512-byte chunks under one command ID, with a ping after every 8 chunks. The window is measured in U7.
  - Stop at the first error and delete the partial file. Compare the MD5 afterwards. Read the app list again.
- Test scenarios: success. An error in the middle. MD5 mismatch. Wrong API. Not an app file. Too large. No card.
- Verification: the gate passes. On the device, the installed app's MD5 matches and the app starts.

### Phase 3: together on the device

**U7. Device checklist with the owner** (spare card first, then the main card after a backup)
- The whole flow from the page: Show SD card in Finder, Open in Finder, copy, Eject in the page, Eject in Finder.
- Every message in the table, including "app missing" and "built for other firmware".
- Restart the manager while the card is lent. Sleep the Mac while lent. Unplug while lent.
- Time from the eject until the apps are listed (SR6).

## Test and Coverage Strategy

**Manager (Go and the page)**
- The existing gate: tests first, at least 98% per package and for the page, and the race detector.
- The fake Flipper models the lending app: it takes USB, refuses or can't start, and is ejected or unplugged through devfake controls. Recorded `diskutil` answers with made-up names stand in for the Mac.
- Browser tests run the whole program with `cmd/devfake` in Chromium and WebKit.
- Privacy tests: after every lend scenario, search all states, events, messages, errors and logs for the made-up volume name.

**Flipper app (C)**
- Portable core, without firmware headers: transport, SCSI and the lending state machine. 100% of lines and branches on the Mac, with clang, `llvm-cov` and UBSan.
- `mac_session_test` replays Apple's published command order. After F6, the replay is updated to the order that the device's SCSI log shows.
- The glue is a short, fixed list of files, left out of the figure by name. The F6 checklist covers each path.
- Every test that lends a card runs on a spare card until F6 has passed.

## Risks

| Risk | Response |
|---|---|
| An unplug without eject, or a crash while the Mac writes, leaves a damaged FAT that the Flipper mounts without a check (facts 9, 17) | "Eject first" in the app, the page and the guide. After an unplug, the app waits for the cable so that macOS can check the card. Spare card first, backup before the main card |
| The Mac erases or repartitions the lent card: in Disk Utility, or with Initialize when macOS can't read it. Any erase removes the Flipper's apps, databases and settings. A GUID partition map or a Mac format also makes the card unreadable to the Flipper, which reads only a card without a partition table or with an MBR, until it is formatted on the Flipper and the firmware is installed again (likely; `lib/fatfs/ff.c:3048-3064`, `targets/f7/fatfs/ffconf.h:175`) | The guide says: never erase or initialize the card on the Mac, and choose Eject if macOS calls it unreadable. Read-only lending prevents it. The backup restores it |
| The USB lock is lost when the old RPC session ends after the app locked (fact 3) | The app checks the lock and its own interface every second and locks again. If another interface took over, it reports medium gone and gives the card back |
| Finder previews and Spotlight copy card contents, such as text files of captured keys, into caches on the Mac (likely; eclecticlight.co 2026-05-18 and 2024-11-29) | `/.metadata_never_index` (owner question 4). The guide names the preview caches. It stays on the owner's own Mac |
| macOS 26 behaves differently from the published driver source (lock, eject, no cache flush) | Spike S1, the SCSI log in F5, and a replay test updated from that log |
| The unmount is refused because a service holds a file open | Measurement S0.2, a clear message, and trying again |
| A new USB identity brings an accessory prompt, maybe each time | Checked in S1, and covered in the setup guide |
| Slower than expected | Numbers in the page and the guide, and the Mac's SD slot for large copies. Multi-block transfers only after measuring |
| The Mac sees `/.int` with the Bluetooth keys | Owner question 3. Read-only lending as a choice. Finder hides dot folders |
| Clutter from macOS (`._` files, `.fseventsd`, `.Spotlight-V100`) | The two opt-out files (owner question 4) and `dot_clean` in the guide. The manager already skips `._` apps |
| An exFAT card on 1.5.1 (0-byte file bug) | Measurement S0.1. Advise FAT32, which the Flipper chooses for this size, or a newer firmware once tested |
| A firmware update changes the API, and the app stops loading | Rebuild for each firmware. The manager names the mismatch. U6 checks before it installs |
| GPL app beside the MIT manager | Separate repositories. No app code or binary here |
| A card pulled out and put back is mounted by the Flipper while the app still serves it | The app checks presence before every command and every 100 ms, faster than the Flipper's 1 s check, and stops all access at once |
| Settings the Flipper changes while the card is lent are lost (for example the dolphin's progress) | Minor. Mentioned in the guide |
| `diskutil` output changes after a macOS update | Read plist keys only. If an answer is unknown, the Open and Eject buttons are hidden, and lending still works |
| Any program with permission for removable volumes can read the card while it is lent | Same as any SD card in this Mac. Mentioned in the guide |

## Open Questions

### For the owner (a default applies if there is no answer)

1. Should the card appear only when you click "Show SD card in Finder", or every time the Flipper is plugged in? Default: on click, because lending stops the live screen and the Flipper's apps.
2. Read-write or read-only lending? Default: read-write, with read-only as a choice in the page.
3. Is it fine that your Mac sees the card's hidden `.int` folder, which holds Bluetooth keys and settings? Default: yes, it's your own Mac, and Finder hides it.
4. May the app create two empty hidden files at the card's root, so that Spotlight and FSEvents don't write to it? Default: yes.
5. Do you have a spare microSD card for the first tests? Default: yes, use one until the device checklist passes.
6. May we back up the main card before its first lend? Default: yes.
7. Does your Mac have an SD slot, or do you have a USB card reader? Default: use it for anything above about 50 MB.
8. Should the app live in a separate private repository under GPL-3.0? Default: yes.
9. Install the app with `ufbt` first, and add installing from the page later? Default: yes.
10. Are about 300 KB/s for reading and 150 KB/s for writing acceptable? If not, the Mac's SD slot is the answer.
11. Do you need the live screen while the card is lent (option B, weeks of extra work)? Default: no.
12. The app's firmware glue (USB, card access, screen) can't run on the Mac, so it is left out of the app's coverage figure and covered by the device checklist instead. Does that fit your rule of near-100% coverage? Default: yes, with the glue kept to a short, fixed list of files.

### Technical, to settle during the work

- Does macOS 26's driver still lock with PREVENT, eject with START STOP UNIT, skip SYNCHRONIZE CACHE, and poll TEST UNIT READY after an eject? (S1, F6)
- Does the mass storage identity bring an accessory prompt, and each time? (S1)
- Does the Mac keep USB power to the Flipper while it sleeps, on battery and on the charger? This decides whether the app can tell sleep from an unplug. (F6)
- Does any service hold a file open at idle, so that the unmount fails? (S0.2)
- How long does mounting take after the Mac wrote to the card? Does macOS leave the FAT32 free-cluster count valid, or does the Flipper read the whole FAT, about 4 MiB, each time (`lib/fatfs/ff.c:3179-3180,4388-4460`)? That decides whether SR6's 10 s hold. Does each mount's power cycle matter? (F6)
- What media name does `diskutil` show for the app's INQUIRY strings? (S1, F6)
- Does `/.metadata_never_index` at the root still work on macOS 26? Does `.fseventsd/no_log`? (F6)
- How many write chunks can be in flight before the Flipper's 1 KB input buffer overflows? (U6)
- Would multi-block SD commands (CMD18, CMD25) through the exported SPI calls be worth their risk? Only after F6's numbers.
- After the app takes USB, does the firmware's app-start bookkeeping end cleanly when it was started over RPC with an argument? Remote (USB) is started without one today. (U7)

## Alternatives Considered

- **B, a composite device:** likely possible (fact 24). But while the card is lent, the Flipper can't open apps anyway, so the kept link would show only the lending screen and the battery. It needs its own CDC-ACM and RPC session in the app and a connect path without the console in the manager, almost all of it testable only on the device.
- **C, a WebDAV or NFS volume served by the manager:** no Flipper code, MIT, and the Flipper keeps its card. But Finder shows a server, not an SD card, at 129-139 KB/s, with whole-file transfers, ASCII names, no dates and copy-based renames.
- **D, FUSE:** an admin install, Reduced Security for the macFUSE kernel backend, cgo in a project that has none, and licences that don't fit MIT.
- **E, the official Mass Storage app:** only an image file, never the card's own files.
- **A disk image on the Mac mirrored by the manager over RPC:** it would look like a disk, but every change becomes a two-way sync at about 130 KB/s with conflicts. Copying a full card first would take hours, and a copy of `/.int` would sit on the Mac.
- **A read-only disk image that the manager builds from RPC reads and serves to `hdiutil attach` over HTTP (`man hdiutil` on macOS 26 lists HTTP images):** it keeps the Flipper usable, but it needs a virtual FAT layer, Finder shows a disk image rather than the card, nothing can be written, and reads stay at about 130 KB/s (guess, not tried).
- **sd-mounter as it is:** see A0 under Options Compared.

## Sources

- **Firmware 1.5.1:** [flipperzero-firmware/1.5.1](https://github.com/flipperdevices/flipperzero-firmware/tree/1.5.1). Files named above are under these folders:
  - `applications/services/storage`, `applications/services/rpc`, `applications/services/cli`, `applications/services/desktop`
  - `targets/f7/furi_hal`, `targets/f7/api_symbols.csv`
  - `lib/fatfs`, `lib/flipper_application`
- **exFAT bug:** [issue #4464](https://github.com/flipperdevices/flipperzero-firmware/issues/4464), [PR #4477](https://github.com/flipperdevices/flipperzero-firmware/pull/4477)
- **Official Mass Storage app:** [flipperzero-good-faps](https://github.com/flipperdevices/flipperzero-good-faps) at 6b838dc, `mass_storage/`. Catalog entry: [manifest](https://github.com/flipperdevices/flipper-application-catalog/blob/main/applications/USB/mass_storage/manifest.yml)
- **Whole-card prior art:** [aaronjamt/flipperzero-sd-mounter](https://github.com/aaronjamt/flipperzero-sd-mounter) at 553f4ba
- **macOS block driver:** [IOSCSIArchitectureModelFamily-139.0.2](https://github.com/apple-oss-distributions/IOSCSIArchitectureModelFamily/tree/IOSCSIArchitectureModelFamily-139.0.2)
- **macOS disk handling:** [DiskArbitration-535.120.1.0.1](https://github.com/apple-oss-distributions/DiskArbitration), `man diskutil`
- **USB:** [Bulk-Only Transport 1.0](https://www.usb.org/sites/default/files/usbmassbulk_10.pdf); USB 2.0 specification, Table 5-9
- **Flipper documentation:** [SD card](https://docs.flipper.net/zero/basics/sd-card)
- **Accessory security:** [Apple support 102282](https://support.apple.com/102282)
- **macOS hidden files:** [Eclectic Light, file systems in macOS 26](https://eclecticlight.co/2025/11/18/which-local-file-systems-does-macos-26-support/), [.DS_Store explainer](https://eclecticlight.co/2025/11/15/explainer-ds_store-files-2/), [FSEvents opt-out](https://developer.apple.com/library/archive/documentation/Darwin/Conceptual/FSEvents_ProgGuide/FileSystemEventSecurity/FileSystemEventSecurity.html)
- **Served volumes and FUSE:**
  - [golang.org/x/net/webdav](https://pkg.go.dev/golang.org/x/net/webdav), [willscott/go-nfs](https://github.com/willscott/go-nfs), [RFC 1813](https://www.rfc-editor.org/rfc/rfc1813)
  - [macFUSE Getting Started](https://github.com/macfuse/macfuse/wiki/Getting-Started), [FUSE-T](https://github.com/macos-fuse-t/fuse-t)
- **Composite drive and serial:** [CircuitPython workflows](https://docs.circuitpython.org/en/latest/docs/workflows.html)
- **This repository:**
  - `docs/plans/2026-12-17-001-feat-flipper-live-remote-plan.md`
  - `internal/device/launch.go`, `internal/device/apps.go`, `internal/session/requests.go`, `internal/web/socket.go`
  - `testdata/flipper-1.5.1/device_info.bin`
- **Measured on the owner's Flipper, 2026-12-17:** RPC read speed (fact 21)

## Changes After the Challenge (2026-12-17)

On 2026-12-17 the draft was checked again against the primary sources. These points changed:

1. Speed: "at best", with the source's own caveat, and the 100 MB write time added (Overview).
2. Finder's view: the generic external-disk icon (likely) and the label "FLIPPER SD", because FatFs stores FAT labels in capitals (Problem Frame, fact 10, S0.1, options table).
3. USB lock: the old RPC session's unlock can clear the app's lock, so the app checks it every second (fact 3, decision 5, start step 4, risks).
4. Unmount: retried for up to 2 s, because an RPC request can hold a folder open (start step 3).
5. Back: the warning covers any Mac access since the card was offered, not only the PREVENT lock (decision 5, events table).
6. Giving the card back: the citation fixed, and a possible full FAT read on mount added (Giving the card back, technical questions).
7. S1: the new image must be formatted on the Mac first.
8. Risks: erasing or repartitioning the card on the Mac, the lost USB lock, and preview caches on the Mac. Option C: a server on 127.0.0.1 is open to every program and account on the Mac.
9. Guide (U5): never erase on the Mac, plain ASCII names, and the Trash.
10. Licence: the challenge found no LICENSE file; the MIT text was added the same day in commit 0201a75 (decision 2).
11. Owner question 12: the app's glue is left out of its coverage figure.
12. Alternatives: a read-only disk image served to `hdiutil` over HTTP.
13. Citations: `api_symbols.csv:4165-4168`, `service.go:142-147`, and "1 KB = 1,024 bytes" for fact 21.
