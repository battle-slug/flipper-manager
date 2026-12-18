---
title: "feat: SD card in Finder: the Flipper lends its microSD card to the Mac over USB"
type: feat
status: completed
date: 2026-12-17
origin: "Owner, 2026-12-17: \"I need Flipper to work as a regular card reader. Research and plan how to do that: is that better to code as an app or make it part of the current project.\" Clarified: \"I mean I need an SD card reader. So when the Flipper is connected via USB, it's seen in the Finder as an SD card.\" Later the same day: \"I don't want the app that someone developed, I need you to develop an app from scratch, and have it covered with tests from the very beginning.\""
replaces: docs/plans/2026-12-17-002-feat-card-reader-plan.md
---

# feat: SD card in Finder

This plan replaces `docs/plans/2026-12-17-002-feat-card-reader-plan.md`, which planned reading NFC and 125 kHz cards, a meaning the owner did not intend.

## Overview

The owner wants the Flipper's microSD card to show up in Finder while the Flipper is plugged in over USB, like a card in an SD card reader. Later the same day the owner asked for an app written from scratch, not one that someone else developed, and covered by tests from the very beginning.

Only code running on the Flipper can make the Mac see a USB disk, and firmware 1.5.1 has no such mode. So the work splits in two:

- **A Flipper app (FAP), "SD Card Reader", written from scratch in `flipper-app/` in this repository, under its MIT licence.** It has tests from its first commit and uses no other app's code. It unmounts the card on the Flipper, takes over USB as Remote (USB) does, and serves the card's raw blocks as a USB mass storage disk. When Finder ejects the card, the app gives USB back and mounts the card on the Flipper again.
- **A small part in the manager.** A "Show SD card in Finder" button starts the app. While the card is lent, the page says so and offers Open in Finder and Eject. Afterwards the page connects again by itself, as it already does after Remote (USB). Installing the app from the page comes later.

Answer to the owner's question, "an app or part of the current project": the part that makes Finder see the card can only be a Flipper app. It is our own app, written from scratch in `flipper-app/` in this repository, under MIT, with tests from its first commit. It uses no other app's code. The manager adds the one-click start, the "card is in Finder" state and the reconnect.

What to expect: at best about 320 KB/s reading and 220 KB/s writing, and less once the handling of each 64-byte packet counts. This is judged from the card's own speed through the Flipper's file system (S0.4: 444 KB/s reading and 275 KB/s writing with 512-byte blocks) and the most that full-speed USB carries (fact 22). The first version moves each chunk from the card and then over USB, one after the other, so the two times add up. The card's own speed, about 400 and 250 KB/s, would need the two to overlap, with two buffers; they come only if U6's numbers call for them. That is roughly 5 minutes to read 100 MB and 7 to 8 minutes to write it. While the card is lent, the page has no live screen, and the Flipper can't run its apps, because they live on that card. For large copies and backups, the Mac's SD slot or a USB card reader is far faster.

## Problem Frame

### What the owner asked for

- **"Seen in the Finder as an SD card":** a removable disk in Finder's sidebar under Locations, with the card's own name and files, that Finder can eject. That is how a card in a USB card reader looks: the generic external-disk icon, not an SD card icon (likely), and the card's label as its name. The owner asked for the name "Flipper_SD_card", but FAT32 names hold at most 11 characters. So the app names the card "Flipper_SD" on its first read-write lend, and Finder shows that name (decision 10, U4b). A read-only lend writes nothing, the name included.
- **"When the Flipper is connected via USB":** over the cable that the manager already uses. Official firmware can't do this by itself on every plug-in, because an app only runs while it is open (likely). The closest is one click in the manager or one menu item on the Flipper. Lending automatically on every plug-in is owner question 1.
- **"An app from scratch, covered with tests from the very beginning":** every line of the app is written for this project, from public specifications and the Flipper SDK's headers. No other app's code is used, and no third-party app is installed on the Flipper (decision 3). The app's core is written test-first and keeps 100% coverage from its first commit (decision 9).

### What stands in the way

- USB runs one interface set at a time, so the serial link (console and RPC) and a USB disk can't both run unless the app builds a composite device of its own (option B).
- The manager's RPC session locks USB. The app must unlock it, as Remote (USB) does, which ends the session.
- The Flipper's own file system code (FatFs) and the Mac's FAT driver must never both have the card mounted, or they overwrite each other's changes.
- Full-speed USB, and an SD card on an SPI bus that moves one 512-byte block per command, keep speeds in the hundreds of KB/s.

### Facts that shape the plan

Firmware sources are flipperzero-firmware tag `1.5.1` (commit 9e810dc). Apple sources are the newest published `IOSCSIArchitectureModelFamily-139.0.2`. macOS 26 runs a newer, unpublished version of that driver, so every claim about its behaviour is "likely" until it is measured. Both are read only to learn how an API or the Mac behaves. No code is taken from them (decision 3). Decision 3 names Apple's published open-source code as a reference for how macOS behaves as the host. It is never copied. Facts 12 and 13 record other apps only as products that exist. Some of their sources were read for the first version of this plan; they are not read again.

| # | Fact | Evidence | Certainty |
|---|---|---|---|
| 1 | Firmware 1.5.1 has no USB mode that shows the card. Its interface sets are CDC (single, dual), HID and HID with U2F, one at a time. A switch drops USB for 500 ms | `targets/f7/api_symbols.csv:4165-4168`; `targets/f7/furi_hal/furi_hal_usb.c:15` | proven |
| 2 | An app can define its own USB device and reach the card directly. The SDK exports `furi_hal_usb_set_config`, `furi_hal_usb_lock`, `furi_hal_usb_unlock`, `furi_hal_usb_set_state_callback`, `furi_hal_sd_read_blocks`, `furi_hal_sd_write_blocks`, `furi_hal_sd_is_present`, `storage_sd_unmount`, `storage_sd_mount` and `furi_hal_power_get_usb_voltage`. API version 88.2 | `api_symbols.csv:2,1565,1662-1669,1755-1760,3375-3377` | proven |
| 3 | An RPC session locks USB and unlocks it when it ends. Remote (USB) and the USB-UART bridge unlock it and switch anyway. The console doesn't lock USB. The lock is one flag, not a count, so the old session's unlock at its end also clears a lock that an app took meanwhile. The manager already expects the port to vanish when Remote (USB) starts, and searches again afterwards | `applications/services/rpc/rpc_cli.c:49,89`; `applications/system/hid_app/hid.c:178`; `applications/main/gpio/usb_uart_bridge.c:108`; `furi_hal_usb.c:377-384,413-420`; this repository's `internal/device/launch.go:184-198`, `internal/device/service.go:142-147` | proven |
| 4 | `storage_sd_unmount` returns "denied" while any file on the card is open and never closes files. It returns "not ready" if the card isn't mounted | `applications/services/storage/storage_processing.c:446-466`; `storages/storage_ext.c:157-168` | proven |
| 5 | While the card is unmounted and stays in place, the storage service only reads the card-detect pin once a second. Other callers get "not ready" without touching the card. A card that is pulled out and put back is mounted again by the Flipper itself, but only if a check saw it gone: the service checks the card only once a second passes with no storage call, and that mount power-cycles the card, mounted or not. A quicker swap goes unseen, and an unmount of the app's stays in force (D9) | `storage_ext.c:317-345`; `storage_processing.c:84-91,485-494` | proven |
| 6 | The SD driver moves one 512-byte block per command. Its 8-sector read cache stays correct because writes invalidate it | `targets/f7/furi_hal/furi_hal_sd.c:688-802,820-837,957` | proven |
| 7 | While an app is open, the Flipper never locks itself, so a PIN lock can't switch USB away during lending. A PIN lock switches the USB console off | `applications/services/desktop/desktop.c:124-142,389-399`; `applications/services/cli/cli_vcp.c:177-185` | proven |
| 8 | The Flipper's internal folder `/int` is the folder `/ext/.int` on the card. It holds Bluetooth keys and settings, so a lent card shows them to the Mac | `storage_processing.c:558-567` | proven |
| 9 | The Flipper never checks or repairs the card's file system. It mounts whatever it finds, also after a crash | `storage_ext.c:54-61`; `lib/fatfs/ff.c:383` (exFAT dirty flags defined, never read) | likely |
| 10 | A card of about 32 GB that the Flipper formatted is FAT32: it picks exFAT only from 64 Mi sectors (32 GiB) up. It labels the card "Flipper SD", which FatFs stores in capitals on FAT, so the label reads "FLIPPER SD". 1.5.1 has an exFAT bug that can leave 0-byte files. It was fixed after 1.5.1 | `storage_ext.c:217,224`; `lib/fatfs/ff.c:5065,5373`; flipperzero-firmware issue #4464 and PR #4477 | likely; the owner's card is FAT32 without a label (S0.1) |
| 11 | An app built for another API major version doesn't load. The owner's Flipper reports API 88.2 in `device_info` | `lib/flipper_application/application_manifest.c:17-43`; this repository's `testdata/flipper-1.5.1/device_info.bin:24-25` | proven |
| 12 | The official Mass Storage app (GPL-3.0, in the Apps Catalog for API 88.2) shows an image file on the card as a USB disk, not the card itself | its Apps Catalog entry | proven |
| 13 | An app that lends the whole card exists: sd-mounter (GPL-3.0, v0.1.0, 2025-12-16). Its author reports at best "300kB/s read and 150kB/s write". Its only release is for API 87.1, so it doesn't load on 1.5.1 | its README and release page | proven |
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

- [x] **S0.1, read-only:** Settings → Storage → SD Card Info. Record the type (FAT32 expected), whether the label is "FLIPPER SD" on FAT32 or "Flipper SD" on exFAT (the Flipper formatted it, fact 10), and total and free space. **Result, 2026-12-17,** read with the console's `storage info /ext`: FAT32, a 32 GB card (31.9 GB usable) with about 40 MiB in use. The card has no label, so the Flipper didn't format it (it would have named it "FLIPPER SD"). The app names it "Flipper_SD" on its first read-write lend (decision 10).
- [x] **S0.2, reversible:** Settings → Storage → Unmount SD Card, then Mount SD Card. Do it once with the manager stopped and once with the manager connected and idle. Record whether the unmount succeeds, how long until the card is mounted again, whether the apps come back, and what the page shows meanwhile. This shows whether anything holds a file open at idle. **Result, 2026-12-17,** with the manager connected and idle: the unmount worked, so nothing holds a file open at idle. The page kept showing the card and its apps until the app list was read again. Then it said: "There is no SD card in the Flipper. Insert the SD card to see your apps." The mount took about 0.3 s. The page showed the card and its 11 apps again by itself after about 3.6 s. The mount dialog warns: "This may turn off power for external modules". The case with the manager stopped wasn't needed.
- [x] **S0.3, read-only, on the Mac:** check that the Flipper runs at 12 Mb/s. **Result, 2026-12-17:** on macOS 26, `system_profiler SPUSBHostDataType` lists the Flipper with a link speed of 12 Mb/s; `SPUSBDataType` no longer lists it.
- [x] **S0.4, writes and deletes a 16 KB file, with the owner's OK:** Settings → Storage → Benchmark SD Card. Record the write and read KB/s for 512 B and 1,024 B blocks. **Result, 2026-12-17,** with the manager connected, in KB/s:

  | Block | Write | Read |
  |---|---|---|
  | 1 B | 4 | 5 |
  | 8 B | 30 | 39 |
  | 32 B | 100 | 135 |
  | 256 B | 246 | 380 |
  | 512 B | 275 | 444 |
  | 1,024 B | 290 | 500 |

  So expect at best about 400 KB/s reading and 250 KB/s writing through USB, to be measured in U6, if card and USB transfers overlap. When they take turns, as in the first version, their times add up: at most about 320 and 220 KB/s (Overview).
- **S1 and S2: dropped on 2026-12-17,** because the owner wants no third-party app. The Mass Storage app and its test image were installed for S1 and removed again before it ran. Their questions move to the first device test of our own app (U6): how macOS mounts and ejects it, whether an accessory prompt appears, the hidden files, and the speed.
- [x] RPC read speed: 129-139 KB/s (fact 21).
- [x] Uploads through the console's `storage write_chunk`, 4 KB at a time: about 120 KiB/s (2026-12-17). A restore from the backup would run at about this speed.
- [x] **Backup, 2026-12-17:** every file on the card, 1,089 files in 73 folders with 5.1 MiB of data, the hidden settings folder `/ext/.int` included, copied through the console in 86 s. Each copy matched the MD5 that the Flipper computed for it. A manifest lists every folder, and every file's path, size and MD5. The backup is kept on the owner's Mac, outside the repository. The 40 MiB in use is mostly 32 KiB clusters.

The owner's open questions keep their defaults until answered. The owner has no spare card, so the first device test (U6) runs on the owner's card. It starts from this backup, which is made again right before the first lend (decision 7).

## Options Compared

| | A: lending app plus a button in the manager (recommended) | B: A as a composite device that keeps the serial link | C: a volume served by the manager over RPC (WebDAV) | D: FUSE over RPC | E: official Mass Storage app with an image file | F: the card in the Mac's SD slot or a USB reader |
|---|---|---|---|---|---|---|
| What Finder shows | The card itself as a removable disk under Locations and on the Desktop, named "Flipper_SD" from its first read-write lend on (decision 10), with Eject, like a card in a USB reader. Only after a click, not on every plug-in (owner question 1) | Same as A | A server (127.0.0.1) under Locations, not a disk, not on the Desktop by default | A volume. FUSE-T shows a server called localhost. macFUSE's kernel backend can look like a local disk | A removable disk with the image's files only, not the card's | The card itself |
| Speed | At best about 320 KB/s read and 220 KB/s write in the first version, where card and USB transfers take turns; up to the card's own 400 and 250 KB/s if they overlap (S0.4, fact 22). Measured in U6 | Like A, minus the share that the screen takes | Read 129-139 KB/s (measured, whole files only). Write not measured (estimate 50-200 KB/s). Every open reads the whole file | Like C | About 0.21 MiB/s (measured by others on a fork) | Tens of MB/s (estimate) |
| Manager stays connected | No. It shows "card is in Finder" and connects again by itself after the eject | Yes for the screen and keys. Apps can't start and storage is unavailable | Yes. Keys pause during long transfers | Yes | No | Yes, but the Flipper has no card |
| Flipper can use its card meanwhile | No. The card is unmounted, and the Flipper's apps live on it | No | Yes, at the same time. A file open on the Flipper can't be read over RPC | Yes | No other app can run | No |
| Risk to the card's data | Medium. Our USB and SCSI code is new, and the app writes the card's name into its root directory. An unplug without eject or a crash can leave a damaged FAT that the Flipper won't check. The Mac can also erase or repartition the card. The Mac adds hidden files and sees `/.int` | Like A, plus much more untested code | Low for the file system. Uploads replace whole files, and renames copy then delete. A server on 127.0.0.1 is open to every program and account on the Mac unless each mount needs a secret | Like C, plus the FUSE layer | Low for the card. The image can be damaged | Low after Unmount on the Flipper. A small card is easy to lose or damage |
| What to build, where, test-first fit | A C app in `flipper-app/` here: a host-tested core at 100%, plus thin glue tested on the device. A small Go part under the 98% gate with the fake Flipper. One set of commit checks for both | A, plus the app's own CDC-ACM and RPC session and a new connect path in the manager. Most of it testable only on the device | Go only, here: WebDAV server, whole-file cache, staged uploads with MD5 checks, Mac metadata filter, one queue with the device loop. Fully testable with the fake Flipper | C plus cgo and a FUSE binding. Mount tests need FUSE installed | Nothing | Nothing |
| Licence | MIT, like the rest of this repository. The app only calls the firmware's API (decision 2) | MIT, like A | MIT plus `golang.org/x/net/webdav` (BSD-3) | macFUSE: own licence, no bundling with commercial software. FUSE-T: non-commercial use only | GPL-3.0 | None |
| Signing or approval | None for the app or a Mac driver. Maybe an accessory prompt for the new USB identity (unknown) | Like A | No signing. A mount without admin rights is likely. Other programs need permission for network volumes | Admin install. macFUSE's kernel backend needs Reduced Security in Recovery | Like A | None |
| Verdict | **Build** | Defer | Not for this goal: Finder doesn't show an SD card. Possible later for "Flipper files while connected" | Rejected | Not used: no third-party app (decision 3) | Recommend for large copies and backups |

**A0, an existing app that does A:** sd-mounter (fact 13). Not used: the owner wants no third-party app, and no code is taken from it (decision 3). Its only release doesn't load on 1.5.1 anyway.

Why WebDAV for C: RPC moves only whole files, and a WebDAV GET or PUT is one whole file with a clear end. NFS version 3 has no open or close (RFC 1813), so a server couldn't tell when a file is complete and would have to upload after a quiet period. NFS (go-nfs, Apache-2.0) remains the fallback if macOS's WebDAV client proves too slow. SMB needs an AGPL server. FSKit needs a paid developer account. File Provider is a Swift sync extension.

## Decisions

1. **Build option A.** On official firmware it is the only option where Finder shows the card itself as a removable disk.
2. **The app lives in this repository, in `flipper-app/`, under the repository's MIT licence.**
   - The separate GPL-3.0 repository is dropped. It was needed only for GPL code from another app, and no other app's code is used (decision 3).
   - The app only calls the firmware's API. MIT is compatible with the firmware's GPL-3.0, so the compiled app can run with it.
   - One set of commit checks covers the manager and the app from the app's first commit.
   - The app is built with `ufbt` and needs a rebuild for each firmware API major version (fact 11). No built app is committed. `make fap` builds a copy of the app inside `flipper-app/build/`, so ufbt's `dist` folder lands there too, and `.gitignore` ignores that folder.
   - The MIT LICENSE file was added on 2026-12-17 (commit 0201a75).
3. **Clean-room: every line of the app is written for this project.**
   - No code is copied or adapted from other apps: not the official Mass Storage app, not sd-mounter, not f0-mtp, nor any other. Some of their sources were read for the first version of this plan. Since the owner asked for an app from scratch, they are not read again, locally or online, and no code was taken from them.
   - No third-party app is installed on the owner's Flipper. The spikes S1 and S2 are dropped.
   - The app is written from these sources only: USB 2.0, the whole specification (chapter 9, and section 5.8.3 for the bulk packet sizes); USB Mass Storage Class Bulk-Only Transport 1.0 (BOT); the USB Mass Storage Class Specification Overview; SCSI Primary Commands (SPC-4) and SCSI Block Commands (SBC-3), or a public reference manual that describes them, such as Seagate's SCSI Commands Reference Manual; and the Flipper SDK's public headers and Flipper's developer documentation. For the card's name and its clean-shutdown bit (U4b) only, it also follows Microsoft's FAT32 File System Specification, version 1.03 (fatgen103), and section 5.2.1 of the UEFI Specification, version 2.10 ("Legacy Master Boot Record (MBR)"), to find the volume behind a partition table. The tests' exFAT boot sector follows section 3.1 of Microsoft's exFAT file system specification; the app itself has no exFAT code. The coordinator added these sources on 2026-12-17 (technical questions).
   - The firmware's source code may be read to understand how an API behaves. Its code is never copied or adapted, in particular not its USB class drivers (CDC, HID, U2F). The descriptors and the class logic are written from the specifications.
   - Apple's published open-source code, for example IOSCSIArchitectureModelFamily, the USB mass storage driver, DiskArbitration and msdosfs, may be read to learn how macOS behaves as the host (facts 14-17, `mac_session_test`). It is never copied.
   - The USB UFI specification isn't a source. READ FORMAT CAPACITIES, a UFI command, is answered like any other unsupported command (the command table).
   - Tools are fine: ufbt (Flipper's official build tool), Apple clang and llvm-cov, and Homebrew's LLVM clang where Xcode's sanitizers don't work (decision 9). The test harness is our own small C code, with no third-party test framework.
4. **The manager's part stays small.** It knows the app, starts it with the argument `lend`, shows the lent state, finds the disk with `diskutil` for Open and Eject, and connects again afterwards. Installing from the page comes later (M6).
5. **The app keeps these safety rules.** Each one is a requirement below.
   - Only one side mounts the card: unmount first, and stop at once if the card leaves the Flipper.
   - Write through: a WRITE (10) gets its status only after its blocks are on the card. There is no write cache.
   - Accept PREVENT ALLOW MEDIUM REMOVAL and remember its PREVENT field, which SBC-3 puts in byte 4. A Finder eject then arrives as START STOP UNIT (fact 15).
   - Report "medium not present" after the eject.
   - Keep lending while the Mac sleeps.
   - Never give the card to the Flipper unchecked when the Mac may have left it half-written. After an unplug without eject, a card pulled out and put back, or another interface taking over USB, the app offers the card to the Mac again, and macOS checks a dirty FAT before it mounts it (fact 17). The app itself gives the card to the Flipper unchecked only on a held OK or a held Back. After every lend, it reads the card's clean-shutdown bit. If the bit is clear, the screen asks to lend the card to the Mac again, so that macOS checks it (Unchecked card, under Technical Approach). Where the card goes back to the Flipper unchecked, after a returned card that can't be unmounted again, which the app mounts once it has settled (D9), or after a crash, the screen or the guide says to lend it to the Mac soon.
   - Warn before Back while the Mac holds the card: from its first read or write after the card is offered, or a PREVENT lock, until an eject or an unplug. Holding Back stops anyway.
   - Lock USB while lending, and check every second that the lock and the app's own USB interface still hold. The old RPC session unlocks USB when it ends, perhaps after the app's lock (fact 3).
   - Touch the card only from the app's worker thread, never in interrupt context. USB callbacks only signal the worker (the interrupt rules under "The glue").
6. **Privacy.**
   - The USB strings are fixed: manufacturer "Flipper Devices Inc.", product "SD Card Reader", and the serial number `000000000001`, with no hardware ID or name in it. The SCSI INQUIRY strings are fixed too: vendor "Flipper", product "SD Card Reader", revision "0.1". The app serves no vital product data pages, so it has no SCSI serial number either.
   - No string anywhere holds the Flipper's name or IDs, or the card's serial number.
   - The volume name appears only in the page, never in logs or technical details. The app never shows or logs the label it replaces. Its own name for the card, "Flipper_SD", is a constant in the core (decision 10).
   - The manager runs only `diskutil` and `open`, with fixed arguments and no shell.
7. **The first device test is careful.** The owner has no spare card (owner question 5, answered on 2026-12-17), so it runs on the owner's card. A verified file backup was made on 2026-12-17 (Before Building), and it is made again right before the first lend. The test lends read-only first and read-write after that (U6). The checklist with the owner (M7) comes only after U6 has passed. Until the rework of 2026-12-17, this decision asked for a spare card first, and lent the main card only after the device checklist had passed.
   - On 2026-12-17 the owner approved these device steps, for the coordinator only, never for helper sessions: install the app on the Flipper and start it; lend the card read-only, then read-write; write the name (decision 10) onto the card; and, only if a test damages the card, format it and restore the backup.
   - Steps that the approval doesn't name still wait for the owner's separate OK: U6's restore drill, and U6's step 5 (Back, an unplug without eject, a card removal).
8. **Not built:**
   - B: deferred.
   - C and D: they don't show an SD card in Finder.
   - E: not used, because the owner wants no third-party app (decision 3).
   - F: in the setup guide as the fast way for large copies.
9. **Tests from the very beginning.**
   - The app's core is written test-first. Each behaviour gets a failing test before its code, and each cycle is logged.
   - The core keeps 100% line, function, region and branch coverage (llvm-cov). Code that can't be reached is removed or reshaped, not excused.
   - `make -C flipper-app check` runs the host tests, built once with AddressSanitizer and UndefinedBehaviorSanitizer together, then again for coverage, and enforces the coverage. From U2 it also compiles the core for the Flipper's 32-bit processor and runs the mutation checks: deliberate mistakes in the core that the tests must catch. The commit checks run it whenever the committed tree has a `flipper-app/` folder, from the app's first commit. They give make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables, so the developer's own settings can't switch a check off. They refuse a commit if that folder has no `Makefile`, or has a `GNUmakefile` or `makefile` in any case, which make may read instead. They go by the names in Git, because a Mac's disk keeps only one of two names that differ only in case. A commit fails if a test fails, a mistake goes uncaught, or coverage drops.
   - AddressSanitizer: Xcode 17's sanitizer runtime hangs before `main` on macOS 26. Measured with an empty program, it stops in `__asan::InitializeShadowMemory`, in `__sanitizer::MemoryRangeIsAvailable`, right after "FindDynamicShadowStart". So the sanitized build uses Xcode's clang when its sanitizers work, and otherwise Homebrew's LLVM clang. They work when each reports its probe and stops it: AddressSanitizer a read past an array, UndefinedBehaviorSanitizer a signed overflow. Each build's coverage tools match its compiler: the coverage build uses Xcode's clang, with the `llvm-profdata` and `llvm-cov` in that compiler's own folder. When no compiler gives working sanitizers, `make check` fails with a message that says how to install one. ASan is never skipped.
   - The glue is tested on the Mac too (decision D10): it builds against fakes of the SDK's headers, written by hand, and its tests run in `make check` with the sanitizers, for coverage, in the 32-bit check and under mutation, with the core's 100%. What only the Flipper can show is covered by a device checklist on the Flipper (U6), run only by the coordinator: the session that leads this work.
   - `make -C flipper-app fap` runs before every commit that touches `flipper-app/`, and the commit message says that it passed. A clean merge runs no pre-commit hook, so a merged tree is checked by hand before it is pushed (Test and Coverage Strategy).
   - The details are under Test and Coverage Strategy.
10. **The card's name in Finder is "Flipper_SD".**
    - The owner asked for "Flipper_SD_card" on 2026-12-17. FAT32 and exFAT names hold at most 11 characters, so the name is "Flipper_SD" (10 characters), unless the owner chooses another of at most 11 (owner question 11). It is one constant in the core.
    - The app writes the name itself, as one entry in the card's root directory, because no other route keeps the mixed case (U4b). It writes only in a read-write lend, after the Flipper has unmounted the card and before the Mac sees it. A read-only lend writes nothing, the name included.
    - The same core module reads the card's clean-shutdown bit after every lend (decision 5).
    - The name that the Mac gives the reader device itself comes from the INQUIRY strings and stays as it is (Names and USB identity).

## Requirements (SR ids, so they don't clash with V1's R1-R17)

- **SR1.** In the page, "Show SD card in Finder" makes the Flipper's microSD card appear in Finder as a removable disk, with its own name and files.
- **SR2.** The same works without the manager, from the app on the Flipper.
- **SR3.** Before lending, the page asks and says what stops until the eject: the live screen and the Flipper's apps. Cancel has the initial focus.
- **SR4.** The Flipper and the Mac never have the card mounted at the same time.
- **SR5.** Each write from the Mac is on the card before the Flipper reports it done.
- **SR6.** Eject in Finder, or Eject in the page, gives the card back to the Flipper. The page then connects again and lists the apps without a click. Target: within 10 s of the eject (our choice; measured in U6 and M7).
- **SR7.** The card stays lent and mounted while the Mac sleeps and after it wakes (to be verified in U6).
- **SR8.** An unplug without eject, a card pulled out, or Back on the Flipper never leaves the card with both sides. The Flipper's screen and the page say what to do next. Back asks first while the Mac holds the card.
- **SR9.** While the card is lent, the page says "Your SD card is in Finder" and offers Open in Finder and Eject. It never says "No Flipper found" then, also not after the manager restarts.
- **SR10.** Read-only lending is a choice on the app's start screen. Read-write is the default (owner question 2).
- **SR11.** If the app is missing, or was built for other firmware, the page says so and how to fix it.
- **SR12.** No card serial number, Flipper name or volume name read from a card goes into USB strings, logs, technical details or the repository. The app's own name for the card, "Flipper_SD" (SR16), is the one name in the code.
- **SR13.** `docs/setup.md` covers the speed, "eject first", what macOS writes to the card, the hidden settings folder, the card's name, the warning that the Mac didn't finish with the card, and when to use the Mac's SD slot instead.
- **SR14 (later).** The page can install or update the app. The manager checks its API version and its MD5 after the upload.
- **SR15.** The app is our own. It is written from scratch for this project, with no code from other apps, and its core is covered by tests from its first commit (decisions 3 and 9).
- **SR16.** Finder shows the card as "Flipper_SD" from its first read-write lend on. The app writes the name itself, and a read-only lend writes nothing to the card, the name included (decision 10).

## Scope Boundaries

- **In:** the card inside the Flipper, lent to this Mac over the USB cable, read-write and read-only. Naming the card "Flipper_SD" (decision 10). The manager's button, lent state, Open, Eject and reconnect. Installing from the page later.
- **Out:**
  - Using the Flipper as a reader for other cards (the app stops when its card leaves)
  - Keeping the live screen while the card is lent (B)
  - A served volume (C) and FUSE (D)
  - Formatting, repairing or partitioning cards, and GPT cards (the Flipper can't mount them)
  - SD commands of our own over SPI (CMD18, CMD25), until measurements justify them. Multi-block calls through the SDK are in
  - Code from any other app, and any third-party app on the Flipper (decision 3)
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
  App->>App: name the card Flipper_SD (read-write lends only)
  App->>Mac: USB switches from serial to mass storage
  Manager->>Tab: state "lent"
  Mac->>App: INQUIRY, TEST UNIT READY, PREVENT (lock), READ CAPACITY, MODE SENSE, READ ...
  Manager->>Tab: disk found: Open in Finder, Eject
  Mac->>App: on Eject: PREVENT (allow), START STOP UNIT (eject)
  App->>Mac: no medium, then USB switches back to serial
  App->>App: read the clean-shutdown bit, mount the card on the Flipper, show the result, exit
  Manager->>App: connect as usual
  Manager->>Tab: state "ready", apps listed once the card is mounted
```

### The Flipper app

**Where it lives.**

- `flipper-app/core/`: the core. Portable C11 that includes no Flipper header and never blocks. It is tested on the Mac.
- `flipper-app/flipper/`: the glue. It is kept as thin as possible, builds for the Flipper with ufbt, and for its tests on the Mac against the fakes in `tests/fake_sdk/` (D10).
- `flipper-app/tests/`: our own test harness, the test doubles and the tests.
- `flipper-app/Makefile`, `flipper-app/application.fam` and `flipper-app/README.md`.

**Names and USB identity.**

- App id `sd_card_reader`, shown as "SD Card Reader", in the category "USB". It installs to `/ext/apps/USB/sd_card_reader.fap`.
- USB: VID 0x0483, PID 0x5720. The public USB ID list (linux-usb.org `usb.ids`) names vendor 0x0483 STMicroelectronics and its product 0x5720 "Mass Storage Device". It also names 0x5740 "Virtual COM Port", the IDs that the Flipper's own serial port uses (this repository's `internal/machost/machost.go:46`). That public list is the recorded source of the product ID, so the choice is settled.
- Strings: manufacturer "Flipper Devices Inc." (the hardware's maker, as the firmware's own USB modes say), product "SD Card Reader", and the serial number `000000000001`. BOT 4.1.1 and 4.1.2 ask for at least 12 characters from 0-9 and A-F, unique for each vendor and product ID. A fixed serial keeps hardware IDs out, but it is the same on every Flipper, so two Flippers lent to one Mac at once would look like one device.
- The descriptors and strings are bytes that the core makes and tests (U2). The glue only hands them to the SDK.
- SCSI INQUIRY: vendor "Flipper", product "SD Card Reader", revision "0.1". All are padded with spaces.

**The core: events in, actions out.** The core holds the logic as pure state machines. The glue turns what happens into events: Bulk-Out data waiting, a Bulk-In packet sent, a class request, a Clear Feature HALT on a bulk endpoint, a bus reset, a new configuration, a finished card read or write, a storage result, a clock tick, the card's presence, USB power, suspend and resume, and a button. The core answers with actions: read or arm one packet on an endpoint, stall it, read or write blocks, unmount or mount the card, switch or lock USB, show a text, exit. The glue carries out each action and reports its result as a later event. The core never waits, so the tests can run every step on the Mac with a clock of their own. It has five parts:

- **BOT:** the command block wrapper (CBW) checks, the command status wrapper (CSW), the thirteen host and device cases (BOT 6.7), invalid CBWs stalled until reset recovery, and the class requests Bulk-Only Mass Storage Reset and Get Max LUN (0).
- **SCSI:** the commands in the table below, the range checks and the errors.
- **Lending:** the seven steps below.
- **FAT32:** one module that finds the card's FAT32 volume, writes the card's name and reads its clean-shutdown bit (decision 10, U4b).
- **Screen texts:** what the Flipper's screen says in each state.

**Command ids.** Each card action carries the id of the command it serves. A Bulk-Only Mass Storage Reset, a bus reset or a new configuration starts a new id, and the core drops a late result whose id isn't current. So a read that was under way during a reset never answers the next command. The host couldn't notice that, because Data-In has no tag: it checks tags only in the CSW (BOT 6.3.1). No further card call is made for a command that a reset ended.

**Start.** The argument `lend` lends at once, read-write, and `lend-ro` lends read-only. Without an argument, the start screen asks "Show this SD card on the computer?" and offers read-write, the default, or read-only. OK lends, Back exits.

**The seven lending steps.**

1. Check the card. If no card is present, show "No SD card" and wait for Back.
2. Unmount the card on the Flipper.
   - First, for a read-write lend and with the owner's OK (question 4), create the empty files `/.metadata_never_index` and `/.fseventsd/no_log` if they are missing, so that Spotlight and FSEvents leave the card alone (likely; checked in U6). A read-only lend writes nothing to the card.
   - Then call `storage_sd_unmount`. Denied: try again for up to 2 s, because an RPC request can hold a folder open for a moment, and open folders count as open files (`storage_processing.c:275,456`). Then show "The Flipper is using a file on the card. Try again in a moment, or restart the Flipper." Back exits.
   - Not ready while a card is present: refuse, in the first version, with "The card isn't ready. Take it out, put it back, then try again." "Not ready" means that the card is already unmounted (`storage_processing.c:446-466`). The storage service mounts a card by itself only after it sees it inserted (`storage_ext.c:317-345,713-728`), so it would leave most such cards alone. But one pulled out while the Flipper was mounting it, and put back, is mounted again at the service's next check, and the app can't tell the two apart.
   - A card that the Flipper couldn't mount is a different case. Its status isn't "not ready" (`storage_ext.c:30-77`), so its unmount succeeds and the app lends it, and the Mac can check it.
   - The app doesn't suspend the storage service's thread. Fact 5 shows that the service leaves an unmounted card alone while it stays in place, and a suspended thread would block every service that touches storage.
   - Last, on a read-write lend, write the card's name if its root-directory label isn't "Flipper_SD" yet (decision 10, U4b). This comes after the unmount and before the USB switch, so neither the Flipper nor the Mac has the card mounted. A read-only lend writes nothing, the name included. If the name can't be written, the card is still lent, and the screen says why.
3. Save the USB mode, unlock USB, switch to our device, and lock USB.
4. Serve the card. Every second, check that USB is still locked and still runs our interface, and lock again if the old session cleared the lock (fact 3). If another interface took over, the Mac has lost the card as if it was unplugged. The app switches back to its own device and locks USB again, so that the Mac sees the card again and checks it (fact 17). If the switch fails, it waits as after an unplug (step 5).
5. The lend ends after an eject or a Back press on the Flipper. A cable pull doesn't end it: the app waits, and offers the card to the Mac again when the cable returns, so that macOS checks it (fact 17). A held button gives the card back to the Flipper unchecked, after a warning: OK after a pull, or Back while the Mac holds the card (Back, below). Then, as after every lend, the clean-shutdown bit decides whether the screen asks for the Mac's check (Unchecked card, below).
6. Give the USB mode back: unlock USB and restore the saved mode. After an eject, this waits until the eject's CSW has been sent (its Bulk-In packet done), so that the Mac sees the eject complete.
7. Read the card's clean-shutdown bit (Unchecked card, below), then mount the card again and report the result. After a good mount the app exits, unless the bit asks for the Mac's check: then its screen says so until Back. After a failed mount it offers to lend the card again, so that the Mac can check it: OK lends, Back exits. Once the app exits, it can't be started again until the card mounts, because it lives on that card.

**SCSI commands while lending.** One logical unit, 512-byte blocks, Get Max LUN 0.

| Command | Answer | Specification |
|---|---|---|
| INQUIRY | Direct-access, removable. Vendor "Flipper", product "SD Card Reader", revision "0.1". Standard data only: EVPD set, or a page code without EVPD, gets ILLEGAL REQUEST, INVALID FIELD IN CDB (24/00), the correct refusal. So no vital product data pages are served | SPC-4 |
| TEST UNIT READY | GOOD while lent. After an eject, a card removal or an unplug: NOT READY, MEDIUM NOT PRESENT (3A/00). When a removed card is back and offered again: UNIT ATTENTION, NOT READY TO READY CHANGE, MEDIUM MAY HAVE CHANGED (28/00), once, as SPC-4 describes | SPC-4 |
| REQUEST SENSE | Fixed-format sense of the last error, then cleared | SPC-4 |
| READ CAPACITY (10) and (16) | Last block and 512. (16) is SERVICE ACTION IN (16) with service action 10h; other service actions get INVALID FIELD IN CDB (24/00) | SBC-3 |
| MODE SENSE (6) and (10) | The header without mode pages, for page 0x3F (all pages) or any other page. The write-protect bit is set in read-only mode. Never fails, because a failure makes macOS mount read-only (fact 16) | SPC-4; the write-protect bit: SBC-3 |
| PREVENT ALLOW MEDIUM REMOVAL | GOOD. Remember the PREVENT field from byte 4, for the Back warning | SBC-3 |
| START STOP UNIT | POWER CONDITION 0, LoEj=1 and Start=0: medium gone, and the lend ends once this command's CSW has been sent. A non-zero POWER CONDITION makes LoEj ignored: GOOD, and no eject. Others: GOOD | SBC-3 |
| READ (10), WRITE (10) | Range checked, with the end computed in 64 bits, so that LBA 0xFFFFFFFF with a length of 2 is out of range instead of wrapping to block 0. Out of range gives ILLEGAL REQUEST, LOGICAL BLOCK ADDRESS OUT OF RANGE (21/00). Card errors give MEDIUM ERROR: UNRECOVERED READ ERROR (11/00) or WRITE ERROR (0C/00). A card removal gives NOT READY, MEDIUM NOT PRESENT. In read-only mode, writes give DATA PROTECT, WRITE PROTECTED (27/00), and the card sees no write call. Several blocks move per card call, up to the buffer's size. A write returns GOOD only after its blocks are on the card. A write that fails part way makes no further card write, and its residue counts only the blocks of card calls that succeeded | SBC-3; the sense codes: SPC-4 |
| SYNCHRONIZE CACHE (10) | GOOD, whatever the fields say (writes go straight to the card) | SBC-3 |
| VERIFY (10) | BYTCHK 00b: GOOD, whatever the other fields say. Any other BYTCHK asks to compare the Mac's data with the card (01b, 11b) or is reserved (10b): CHECK CONDITION, ILLEGAL REQUEST, INVALID FIELD IN CDB (24/00), so the app never reports a comparison it didn't make. The Data-Out the Mac meant to send is handled as BOT 6.7 says for a command that fails before its data. The card sees no call either way | SBC-3 |
| Anything else | ILLEGAL REQUEST, INVALID COMMAND OPERATION CODE (20/00). This includes READ FORMAT CAPACITIES, a command of the USB UFI specification, which isn't a source (decision 3) | SPC-4 |

The transport follows the USB Bulk-Only Transport rules: it checks each 31-byte command block, answers with a 13-byte status, handles the 13 host and device mismatch cases with residue or phase error, and recovers after a reset. Where BOT leaves a choice, the app chooses:

- A CBW that isn't valid (BOT 6.6.1), or that is valid but not meaningful (BOT 6.4 leaves that answer to the device): both bulk endpoints stall until the reset recovery.
- An internal error, such as a signal that the glue couldn't post (BOT 6.6.2): the same, and the medium is reported gone.
- A command that fails (BOT 6.6.4): status 01h, with sense data for REQUEST SENSE.
- Otherwise no bulk endpoint stalls. The app pads Data-In with zero bytes up to the host's length, and accepts and drops Data-Out beyond what it uses (BOT 6.7.2 and 6.7.3 allow both).
- A phase error (status 02h) never touches the card.

| Case | Host and device | Data | CSW | Card |
|---|---|---|---|---|
| 1 | Hn = Dn | none | 00h or 01h, residue 0 | as the command says |
| 2, 3 | Hn < Di, Hn < Do | none | 02h | no read, no write |
| 4 | Hi > Dn, also a READ (10) refused before its data | zero bytes up to the host's length | 00h or 01h, residue = the host's length | no read |
| 5 | Hi > Di, also a READ (10) that fails part way | the data, then zero bytes up to the host's length | 00h or 01h, residue = the host's length minus the data | reads only |
| 6 | Hi = Di | the data | 00h or 01h, residue 0 | reads only |
| 7, 8 | Hi < Di, Hi <> Do | zero bytes up to the host's length | 02h | no read, no write |
| 9 | Ho > Dn, also a WRITE (10) refused before its data | accepted and dropped | 00h or 01h, residue = the host's length | no write |
| 10 | Ho <> Di | accepted and dropped | 02h | no read, no write |
| 11 | Ho > Do | the command's blocks, then the rest accepted and dropped | 00h or 01h, residue = the rest | the command's blocks only |
| 12 | Ho = Do | the command's blocks | 00h or 01h, residue 0 | the command's blocks only |
| 13 | Ho < Do | accepted and dropped | 02h | no write, so a partial block never reaches the card |

**Durability.** macOS never sends SYNCHRONIZE CACHE to removable media (fact 16). So a WRITE (10) gets its CSW only after its blocks are on the card. There is no write cache. "On the card" means that `furi_hal_sd_write_blocks` has returned. It writes one block per SD command, and after each block it waits until the card stops signalling busy, that is, until the card has finished programming it (`targets/f7/furi_hal/furi_hal_sd.c:404-428,742-802`).

**Back.** Back while the Mac holds the card warns first. The Mac holds the card from its first read or write after the card is offered, or from a PREVENT lock, until an eject or an unplug. A Mac that has gone quiet still holds it: it may keep file and FAT changes in memory until the eject, and the Flipper would mount a half-written FAT without a check (fact 9). The lock alone isn't enough, because macOS 26's lock is only likely (fact 15). The warning says: "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what it is writing." When the Mac read or wrote in the last few seconds, it adds: "The Mac is using the card right now." That span is a constant in the core, set in U4 and checked in U6. Holding Back stops anyway. The clean-shutdown bit then decides whether the screen asks to lend the card to the Mac again (Unchecked card). Back before the Mac's first read, write or PREVENT lock, or after an eject, gives the card back at once. After an unplug, the unplug's own rule applies: only a held OK gives the card to the Flipper.

**Unchecked card.** After every lend, the app reads the FAT32 volume's clean-shutdown bit: bit 27 of FAT entry 1 (U4b). It reads it before the mount, so only the app touches the card. macOS is expected to clear the bit while it has the volume and to set it again on eject; U6 checks this. That holds for a read-write lend; a read-only lend leaves the bit as it was, because nothing reaches the card. If the bit is clear, the screen says: "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks it." A read error counts as a clear bit. A card that isn't FAT32 has no bit that the app reads, so there the screen says the same after a held Back or a held OK.

**Events while lending**

| Event | The app does |
|---|---|
| Eject from the Mac (START STOP UNIT, LoEj=1, Start=0) | Medium gone. Once the command's CSW has been sent, give USB back, mount the card, exit |
| USB suspended while USB power stays (Mac asleep) | Keep lending. Screen: "Computer asleep" |
| USB power gone (cable out) | Medium gone. Screen: "Unplugged without ejecting. Plug the Flipper into the Mac again and eject the card there. Hold OK to give it to the Flipper now." When the cable returns, offer the card again, so that macOS checks it (fact 17). A held OK gives the card back, and the clean-shutdown bit then decides the text (Unchecked card) |
| Card leaves the Flipper | Stop all card access at once and report medium gone. Screen: "Card removed. Put it back." The app stays open. A returned card settles first: the app makes no storage call until the card has been back for 1.5 s with none of its own. By then the storage service has mounted it if its check saw it gone, and it won't later while the card stays in (fact 5; D9). A card that comes back on the start screen or while the lend begins settles the same way before step 2's first storage call. The app then unmounts it again. Done: it offers the card to the Mac as a new medium, so that macOS checks it (fact 17). Refused: it retries for 2 s, as in step 2. "Not ready", a swap that the service didn't see, or the cable out: the lend ends, as with a held Back. At the end of every lend with the card in, the card is mounted: a returned card that the Mac hasn't had since it came back once it has settled, without its clean-shutdown bit, and the screen says: "Check the card on a Mac before you trust it." With no card in at the end, nothing is mounted, and Back exits only once the card has been out for 1.5 s with no storage call of the app's: the service's check has then seen it gone, and mounts it when it comes back. A card that comes back before then is mounted by the app once it has settled. A storage call that waits for a card call of the transport is never made once the card left or came back. A card call whose check finds no card counts as a poll that found none, so the next poll that finds the card counts as its return. So do the card check of step 1 and the check of the card-detect pin that the app makes right before each storage call: with no card, it makes no call. An answer to a storage call that comes after the card left or came back starts the 1.5 s again, as the service was busy until then |
| Another USB interface took over | For the Mac, an unplug. Switch back to our device and lock USB, so that the Mac sees the card again and checks it (fact 17). If the switch fails, wait as after an unplug |
| Back while the Mac holds the card: from its first read or write, or a PREVENT lock, until an eject or an unplug | "Eject it in Finder first. Hold Back for 2 s to take it back anyway. The Mac may lose what it is writing." After recent access, also "The Mac is using the card right now." |
| Back held for 2 s | Give the card back anyway. The clean-shutdown bit then decides the text. If it is clear: "The Mac didn't finish with this card. Lend it to the Mac again, so that macOS checks it." Exit on Back |
| Back before the Mac's first read, write or PREVENT lock, or after an eject | Give the card back, exit |
| Card read or write error | MEDIUM ERROR to the Mac, counted on the screen |
| Mount fails when the card comes back | "The Flipper couldn't read the card. Press OK to lend it to the Mac, which checks it." OK lends again: the unmount of a card that failed to mount succeeds (step 2). Back exits |

**The glue.**

- USB descriptors and endpoints go through the SDK's USB API. There is one interface of class 08h, subclass 06h (SCSI transparent command set) and protocol 50h (Bulk-Only), with one bulk endpoint each way (Mass Storage Class Overview; USB 2.0 9.6). Their packet size, 64 bytes at full speed, waits for a source: section 5.8.3 of USB 2.0, which sets it, is outside chapter 9 (technical questions).
- One worker thread does all card access, runs the core and carries out its actions. The interrupt rules:
  - A USB callback runs in interrupt context. It only signals the worker, through a queue, as the decisions ask. The queue is built as one pending flag per source, such as a Bulk-Out packet that waits, a Bulk-In packet sent, or a reset. So it can't fill up, and two signals from one source before the worker runs ask for the same work as one: a Bulk-Out endpoint answers NAK until the worker reads its packet, and the worker arms one Bulk-In packet at a time. A signal that can't be posted is an internal error (BOT 6.6.2), never a silent drop.
  - The worker reads each Bulk-Out packet itself. Until it does, the endpoint answers NAK, so no packet is lost however slow the card is.
  - The worker arms one Bulk-In packet at a time, and the next one after the "packet sent" signal.
  - Class requests need their answer inside the control transfer. As the first exception to the rule, the callback may call one pure core function, with no state and no lock: it checks the request's fields and says stall, answer Get Max LUN with 0, reset, or clear a halt. As the second (added 2026-12-18, after the glue's review), a Clear Feature HALT of a bulk endpoint is carried out in its own request: the callback takes the halt off with usbd_ep_unstall, as the library does when the callback leaves the request to it, unless a reset recovery of this session still waits for its Bulk-Only reset. It reads one word that the worker sets at each halt and the reset's request clears. That call is a register write with no wait. For the reset, the callback signals the worker and holds the status stage (NAK) until the worker has reset the core, as BOT 3.1 asks. If U1 finds that the firmware's USB library can't hold it, the callback answers at once and the worker handles the reset before any other signal. The command ids keep a late result out of the next command either way.
  - On a reset, a bus reset or a new configuration, the glue drops Bulk-In data that is armed but not yet sent.
  - The draw callback runs in the GUI's thread. It draws a copy of the core's screen text, which the worker updates under a mutex.
- Raw card access uses `furi_hal_sd_*`. Unmount and mount go through the storage API.
- The glue draws the screen and reads the buttons. The screen is redrawn at most twice a second, because the display shares the SD card's SPI bus (`furi_hal_spi_config.c:400-432`; the effect on speed is measured in U6).
- Card presence is checked before every command and every 100 ms, faster than the storage service's 1 s check.
- The app has no files of its own on the card while it runs, and it writes none after the card is back: its icons are compiled in, and the debug build's SCSI log stays in memory.
- The core writes each SCSI command into a log whose size the glue chooses: 256 entries of 12 bytes, about 3 KB, in debug builds, and none in release builds. The log is never written to the card, so a read-only lend still writes nothing. After the card is back, a debug build shows the log on its screen, one command per line, and Up and Down page through it until Back. U6 reads it there, through the page's live screen once the manager is connected again. The log holds command codes, block numbers and lengths, never names.

**Buffers and memory.** One block buffer of 4 KB (8 blocks), allocated once, when the app starts. Multi-block reads and writes are used where the SDK allows them: `furi_hal_sd_read_blocks` and `furi_hal_sd_write_blocks` take a block count, although the driver still moves one block per SD command (fact 6). With one buffer, card and USB transfers take turns (Overview). The memory budget, checked in U5 and U6:

| Item | Budget | Measured in U5, from the release build's ELF |
|---|---|---|
| The app's code and data, as loaded | 31 KB | 21,296 B: .text 18,920, .rodata 2,236, .data 36, and 104 B of .bss outside the app's state |
| The app's thread stack (`application.fam`) and the worker's stack | 2 KB and 3 KB | as set; U6 reads how much of each is used |
| The block buffer | 4 KB | 4,096 B |
| Signals, the core's state and the screen text | 2 KB | 1,140 B: the app's state of 5,236 B less the block buffer |
| The SCSI log, debug builds only | 3 KB | 3,072 B, 256 entries of 12 |
| In all | 45 KB | 31,652 B in a release build, 34,733 B in a debug build |

That fits the roughly 120 KB that the Flipper has free, an estimate that U6 measures. U5's review moved 1 KB of the code's budget to the state's, which the glue's state had outgrown; the total is unchanged.

**Giving the card back.** Report no medium, and after an eject, wait until its CSW has been sent. Then give the USB mode back: unlock USB and restore the saved configuration. Then read the clean-shutdown bit, call `storage_sd_mount`, report the result and exit. After a swap, or for a returned card that the Mac hasn't had since it came back, the app waits until the card has settled, skips the bit, mounts it and ends with "Check the card on a Mac before you trust it." (D9). The mount asks the card's status first and mounts only a card that isn't mounted, as the storage service may have mounted it already. USB goes back first, so the manager can connect again while the card mounts. If the manager reads the app list before the mount ends, the page says "There is no SD card in the Flipper" for a moment. It then shows the apps by itself, as S0.2 saw. A mount at idle took about 0.3 s (S0.2). After a failure, up to 10 tries follow, 1 s apart (`furi_hal_sd.c:919-934`, `storage_ext.c:30-97`). If the Mac left the FAT32 free-cluster count unknown, the mount also reads the whole FAT, about 4 MiB on a 32 GB card (`lib/fatfs/ff.c:3179-3180,4388-4460`; size an estimate).

### The manager

- **Knowing the app:** `USB/sd_card_reader.fap` joins the known apps as "SD Card Reader", marked as taking the USB connection and as lending the card. The button appears when the app is listed.
- **Starting it:** the launcher's checks run as today: the Flipper must be unlocked, and an open app is closed only after a confirmation. Then the lend confirmation, then `StartApp(path, "lend")`.
  - The lost port is the expected result, as for Remote (USB).
  - If the port is still there 10 s later and the app is open, the app refused, and its screen in the page says why.
  - "Can't start" means the app doesn't match the firmware.
- **Lent state:** a new phase `lent`. Every 2 s, with a 3 s limit like the other Mac checks, `diskutil list -plist external physical` and `diskutil info -plist` find the whole disk whose media name matches the app's INQUIRY strings (vendor "Flipper", product "SD Card Reader"), and its mount points.
  - **Open in Finder** runs `/usr/bin/open -- <mount point>`.
  - **Eject** runs `/usr/sbin/diskutil eject <disk>`.
  - Both accept only values from the latest scan, as the launcher accepts only listed paths.
- **Return:** when the serial port is back, the manager connects as usual and reads the app list again. The app gives USB back before it mounts the card, so the first list may come before the card is mounted. The page then shows the apps by itself once the card is back (S0.2).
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

Every unit is test first: write the test, watch it fail, then write the code. The app's units are U1-U6, with U4b between U4 and U5. The manager's units are M1-M6, and M7 is the checklist with the owner. In the first version of this plan the manager's units were U1-U7.

### Phase 0: measure, no new code (done)

**S0. Measurements**
- Goal: know the card's format, whether unmounting works at idle, and the card's own speed.
- Files: none. Results are added to this plan without IDs.
- Steps: S0.1-S0.4 under "Before Building".
- Verification: each result is recorded. The card is FAT32, and the unmount works at idle, so nothing had to be reported before building.

**S1 and S2: dropped on 2026-12-17,** because the owner wants no third-party app. The Mass Storage app and its test image were installed for S1 and removed again before it ran. Their questions move to the first device test of our own app (U6): how macOS mounts and ejects it, whether an accessory prompt appears, the hidden files, and the speed.

### Phase 1: the Flipper app, in `flipper-app/`, test-first

**U1. Foundation, with the wrapper codec as the first real code**
- Goal: the app's folder, our own test harness, `make check` with sanitizers and 100% coverage, the commit-check hookup, and a ufbt build of a skeleton. Then the first real code, test-first: the codec for the command block wrapper (CBW) and the command status wrapper (CSW). Before U2 starts, U1 also answers the firmware questions below.
- Files:
  - `flipper-app/README.md`: what the app is, its state, and how to test and build it
  - `flipper-app/Makefile`:
    - `test` builds the tests once, with `-std=c11 -Wall -Wextra -Werror -Wundef -Wdouble-promotion`, AddressSanitizer and UndefinedBehaviorSanitizer, and runs them. It takes both sanitizers from Xcode's clang when they work, and otherwise from Homebrew's LLVM clang. To decide, it builds two probes with both sanitizers and runs them, with 5 seconds for each step: `tests/asan_probe.c` reads past an array, and `tests/ubsan_probe.c` adds 1 to the largest int. A compiler counts only if each report comes and stops its probe. With neither, it fails, runs no test, and says how to install one (decision 9). The Makefile sets the sanitizers' options itself, so a report always fails the run. A test program gets 20 seconds, and passes only with exit code 0 and the runner's count of passed tests as its last line
    - `coverage` builds the tests again with Xcode's clang, and fails unless every file under `flipper-app/core/` has 100% of lines, functions, regions and branches. Its `llvm-profdata` and `llvm-cov` come from that compiler's own folder, never from `PATH`
    - `check` runs both; `fap` builds with ufbt; `clean` removes the output. The 32-bit check of the core waits for U2
    - `fap` builds a copy of the app inside `flipper-app/build/`, so that ufbt's `dist` folder and its other output land there. Before it builds, it checks that ufbt's SDK has API 88.2, and it refuses another SDK and says how to get the right one
    - All output goes to `flipper-app/build/`. The commit checks refuse binary files, but text output, such as a compile database, can hold absolute paths. No absolute paths in the Makefile, so it also works from a copy of the tree
  - `.gitignore`: the line `/flipper-app/build/`
  - `flipper-app/tests/`: the harness (assertions that report the file, the line and both values; a runner that counts and fails) and the tests
  - `flipper-app/core/bot.c`, `flipper-app/core/bot.h`, `flipper-app/tests/bot_test.c`: the codec, the first part of the BOT layer
  - `flipper-app/application.fam` (app id `sd_card_reader`, name "SD Card Reader", category "USB", an external app) and `flipper-app/flipper/sd_card_reader.c`: a skeleton that shows the app's name and ends on Back. It compiles in the core, so the core is also built with the SDK's ARM flags
  - `internal/gate/code.go`, `internal/gate/gate.go` and their tests: the hookup. It runs `make check` whenever the committed tree has a `flipper-app/` folder, and refuses the commit if that folder has no `Makefile`, or has a `GNUmakefile` or `makefile` in any case. It takes the folder's names from Git (`git ls-tree`), because the copy on a Mac's disk keeps only one of two names that differ only in case. It gives make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables. It lands in the same commit as the app's first file, or before it. `make check` runs under the gate's time limit for other programs, one minute (`limits` in `internal/gate/gate.go`, unchanged in U1). U2 gives `make` a limit of its own
  - `docs/development.md`: a section on the C toolchain (Xcode Command Line Tools, Homebrew's LLVM for the sanitizers where Xcode's AddressSanitizer doesn't work, installing ufbt with pip or pipx, the SDK, and the make targets)
- Test scenarios:
  - The harness: a test that fails on purpose prints its file, line and both values, and the runner exits with an error.
  - The sanitizers: a probe with a deliberate out-of-bounds read, and one with a signed overflow, must each be reported, and each report must stop its probe. A compiler whose sanitizers miss either isn't used.
  - The compiler choice: when Xcode's clang can't build and run both probes that way, also when a probe hangs, `make` uses Homebrew's LLVM clang. When neither can, `make check` fails with the install message and runs no test. The tests never run without both sanitizers.
  - A run: a test program that ends with exit code 0 but without the runner's count as its last line fails, and so does one that can't start or takes longer than 20 seconds. The developer's own sanitizer options change none of this.
  - The coverage check: sample llvm-cov reports must each fail it, with one region, function, line or branch untested in a file under `core/`, with columns it doesn't know, or with no file under `core/`.
  - A valid CBW: exactly 31 bytes with the signature 0x43425355. Every field decodes.
  - Not valid: 30 or 32 bytes; a wrong signature, also one with its bytes in the wrong order.
  - Not meaningful: LUN 1; a command block length of 0 or 17; a reserved bit set. The codec only tells these apart. U2 answers them as it answers a CBW that isn't valid (Technical Approach).
  - The CSW: 13 bytes, the signature 0x53425355, the tag copied, the residue, and status 0, 1 or 2. No other status can be built.
  - Byte order: fields with a different value in every byte read and write the same on any host, because they are handled byte by byte.
  - The hookup: a tree whose `make -C flipper-app check` fails is refused with a short, clear message. A tree without a `flipper-app/` folder is checked as before. A `flipper-app/` folder without a `Makefile`, or with a `GNUmakefile` or `makefile` in any case, is refused, also when the copy on the Mac's disk lost the name. The developer's settings, such as `MAKEFLAGS`, `LSAN_OPTIONS` or `CCC_OVERRIDE_OPTIONS`, don't reach make. A `make` that hangs is stopped at its time limit.
- Firmware questions, answered before U2 from the firmware 1.5.1 sources, which decision 3 allows reading for how an API behaves:
  - Does the loader keep the app's `.fap` file open while the app runs? A yes would make every unmount fail (fact 4). Then the work stops and reports before U2.
  - In the USB library (`lib/libusb_stm32`, a submodule of the firmware): can a class-request callback hold the status stage (NAK) until the worker answers? Does the glue see a Clear Feature HALT on a bulk endpoint before the library acts on it? Does a bulk OUT endpoint answer NAK until its packet is read? U2's reset handling and its stall until reset recovery are built on the answers.
- Follows: BOT 5.1 (CBW), 5.2 (CSW) and 6.2 (valid and meaningful CBW).
- Verification:
  - `make -C flipper-app check` passes: no warning, no sanitizer report, and 100% of lines, functions, regions and branches. It also passes from a copy of the tree in another folder, as the commit checks run it in one (`preCommit` in `internal/gate/gate.go`).
  - A commit with a failing core test, or with lower coverage, is refused.
  - `make -C flipper-app fap` builds the skeleton with ufbt against SDK 1.5.1, target f7, API 88.2. ufbt gets that SDK by its address (`ufbt update --hw-target f7 --url`, as `docs/development.md` says), because on its first run it would otherwise fetch the latest release. `make fap` checks the SDK's API version before it builds, so an SDK that moved fails the build instead of making an app that won't load (fact 11). The skeleton isn't installed or run.
  - The pinned SDK exports every call that U5 will use: those in fact 2, and the USB endpoint calls. If one is missing, stop and report.
  - The firmware questions above have answers, with file and line, in this plan's technical questions.
  - `internal/gate` keeps its coverage, and `go test -race ./...`, `gofmt`, `go vet` and the page tests stay green.

**U2. Bulk-Only Transport**
- Goal: the transport's state machine. It covers the command, data and status stages, the thirteen host and device cases with residue and phase error as the table in Technical Approach chooses, invalid CBWs stalled until reset recovery, the class requests Bulk-Only Mass Storage Reset and Get Max LUN, which returns 0, and the USB descriptors and strings as bytes. This unit also adds two checks to `make check`: the mutation check, `make mutants`, for U1's codec and every unit after it, and the 32-bit check, `make arm`. That one compiles the core for the Flipper's 32-bit Cortex-M4 with Apple clang (`--target=thumbv7em-none-eabi -ffreestanding -Wconversion -Werror`, syntax only), with a stand-in `string.h` under `flipper-app/tests/`, so that a core change that breaks the 32-bit build fails the commit checks, even without ufbt. It was tried on U1's codec on 2026-12-17, but U1's Makefile doesn't have it.
- Files: `flipper-app/core/bot.c`, `flipper-app/core/bot.h` and `flipper-app/tests/bot_test.c`, extended from U1's codec; `flipper-app/core/descriptors.c`, `flipper-app/core/descriptors.h` and `flipper-app/tests/descriptors_test.c`; the USB recorder for packets and stalls under `flipper-app/tests/`; `flipper-app/tests/mutants/` with one small patch per deliberate mistake; and `internal/gate/gate.go` with its tests, where `make` gets its own entry in `limits`: 5 minutes, as Go and the page have.
- Test scenarios:
  - The thirteen cases, one table row each, with the choices in Technical Approach: the expected data, stalls, residue, status and card calls.
  - A CBW that isn't valid: both bulk endpoints stall and stay stalled until the reset recovery: the reset, then Clear Feature HALT on each endpoint. A Clear Feature HALT without the reset first doesn't end it.
  - A valid CBW that isn't meaningful: LUN 1, a command block length of 0 or 17, a reserved bit set. Each is answered as a CBW that isn't valid.
  - Bulk-Only Mass Storage Reset and Get Max LUN. Both with wrong fields get a stall.
  - The Bulk-Only Mass Storage Reset leaves stalls and data toggles as they were (BOT 3.1). Only the Clear Feature HALTs that follow clear them.
  - A CBW is valid only after the CSW was sent, or after a reset (BOT 6.2.1): the core reads no Bulk-Out for a CBW before then. Data-Out that looks like a CBW is still data.
  - Resets: a Bulk-Only reset during Data-In, during Data-Out, while a card write is pending, and while the CSW is pending; a bus reset and a new configuration in the middle of a command. Each time, the old command's late card result is dropped, none of its data reaches the host, no further card call is made for it, and the next CBW is served normally.
  - Packets: a CBW is one short packet of exactly 31 bytes, and the CSW is 13 bytes. Data moves in packets of the endpoint's size, 64 bytes at full speed (USB 2.0, 5.8.3).
  - The descriptors and strings, field by field against USB 2.0 9.6 and BOT 4: class 08h, subclass 06h, protocol 50h, two bulk endpoints, whose packet size of 64 bytes waits for the same source, and string descriptors in UTF-16LE. The serial has at least 12 characters, all from 0-9 and A-F (BOT 4.1.1, 4.1.2). Every string equals its fixed text, so none can hold a name or an ID.
  - A seeded random test: random bytes as command blocks never crash, and each gets a valid answer or a stall.
  - The 32-bit check, `make arm`: a core file that narrows a 64-bit value to 32 bits without a cast must fail it.
- Follows: BOT 3.1 and 3.2 (the class requests), 4 (descriptors), 5.1-5.3 (with 5.3.4, reset recovery), 6.2, 6.4 (device errors), 6.6.1 (CBW not valid), 6.6.2 (internal errors), 6.6.4 (command failure) and 6.7 (the thirteen cases); USB 2.0 5.8.3 (bulk packet sizes), 9.2.7 (request errors), 9.4.1 (Clear Feature) and 9.6 (descriptors). The packet-size rules wait for a source: section 5.8.3 of USB 2.0 is outside chapter 9 (technical questions).
- Verification: `make check` passes at 100%, and every mistake in `flipper-app/tests/mutants/` builds and then makes a test fail, within the time budget (Test and Coverage Strategy).

**U3. SCSI commands**
- Goal: the command table above, with sense data, medium states, range checks, read-only mode, the eject, multi-block reads and writes, and durability.
- Files: `flipper-app/core/scsi.c`, `flipper-app/core/scsi.h`, `flipper-app/tests/scsi_test.c`, `flipper-app/tests/mac_session_test.c`, and the memory-backed card with chosen failing blocks and removal.
- Test scenarios:
  - One table row per command and answer in the command table, with the bytes that SPC-4 and SBC-3 define: the standard INQUIRY data and the refusal of EVPD and of a page code without it, fixed-format sense data, READ CAPACITY (10) and (16), and the mode parameter header with its write-protect bit.
  - Every operation code that isn't in the table, READ FORMAT CAPACITIES included, gets ILLEGAL REQUEST, INVALID COMMAND OPERATION CODE. SERVICE ACTION IN (16) with a service action other than 10h gets INVALID FIELD IN CDB.
  - An allocation length shorter than the data cuts the data short. Fields in a command block are big-endian.
  - READ (10) and WRITE (10): the first and the last block, one block past the end, LBA 0xFFFFFFFF with lengths 1 and 2, the last LBA with length 2, a length of 65535, a transfer length of 0 (no data, GOOD), several blocks per card call, a failing block, the card removed in the middle, and writes in read-only mode.
  - A WRITE (10) that fails part way: the rest of its Data-Out accepted and dropped, no further card write, status 01h with MEDIUM ERROR, and a residue for the blocks not written. A multi-block card call that fails counts none of its blocks as written.
  - What reaches the card, checked against a model of the card after every step: no block outside the command's range is touched. Each block holds its old content or exactly the host's data for that block, never part of a block or another command's bytes. GOOD comes only after every block matches. In read-only mode the card sees no write call at all.
  - Durability: the CSW of a WRITE (10) waits for the event that says its blocks are written. A test fails if it comes earlier.
  - REQUEST SENSE reports the last error once, then NO SENSE.
  - PREVENT ALLOW MEDIUM REMOVAL keeps the PREVENT field from byte 4. START STOP UNIT with LoEj=1 and Start=0 ends the lend, but only after its CSW has been sent; with a non-zero POWER CONDITION it doesn't eject. An eject while PREVENT is set gets the answer that SBC-3 gives.
  - VERIFY (10): GOOD with BYTCHK 00b. Any other BYTCHK: CHECK CONDITION, ILLEGAL REQUEST, INVALID FIELD IN CDB, with the Data-Out handled as for any command that fails before its data (U2, BOT 6.7). The card sees no call.
  - A removed card that is back: UNIT ATTENTION, MEDIUM MAY HAVE CHANGED (28/00), once.
  - The log keeps the last N commands for any size that the glue chooses, 0 included, and gives each as one line of screen text for the debug build's log screen.
  - `mac_session_test` replays the order of Apple's published driver through U2's transport and the memory card: TEST UNIT READY, PREVENT (lock), READ CAPACITY, MODE SENSE page 0x3F, reads and writes, PREVENT (allow), START STOP UNIT, then TEST UNIT READY every second (facts 15, 16). No MODE SENSE fails. It uses a made-up capacity and made-up block numbers, also after U6 updates its order.
- Follows:
  - SPC-4: INQUIRY (the standard data, and the refusal of EVPD), REQUEST SENSE and the fixed sense format, TEST UNIT READY, MODE SENSE (6) and (10), unit attention, and the sense keys and additional sense codes.
  - SBC-3: READ CAPACITY (10) and (16), READ (10), WRITE (10), VERIFY (10), SYNCHRONIZE CACHE (10), START STOP UNIT, PREVENT ALLOW MEDIUM REMOVAL, and the write-protect bit.
  - READ FORMAT CAPACITIES is a command of the USB UFI specification, which isn't a source (decision 3). It gets INVALID COMMAND OPERATION CODE, like every command that isn't in the table.
- Verification: `make check` passes at 100%. Every mistake in the list is caught. The replay passes.

**U4. Lending state machine and screen texts**
- Goal: the seven lending steps, the events table, the Back rule, the lock check, the unchecked-card rule and the screen texts, with no firmware calls. Two steps call U4b's FAT32 module: on a read-write lend, the name write between the unmount and the USB switch, and after every lend, the clean-shutdown read. U4 tests their place in the steps with a stand-in that answers as that module will.
- Files: `flipper-app/core/lend.c`, `flipper-app/core/lend.h`, `flipper-app/core/texts.c`, `flipper-app/core/texts.h`, `flipper-app/tests/lend_test.c`, and the test doubles for the clock and for storage that refuses to unmount N times or fails to mount.
- Test scenarios:
  - Start: no card; `lend`, `lend-ro`, and the start screen's two choices.
  - Unmount: refused N times within 2 s, then done; refused for 2 s, with its message; "not ready" with a card present, refused with its message; a card that the Flipper couldn't mount, lent. The two empty files are made before the unmount, never after, and only for a read-write lend: `lend-ro` asks storage for no write at all.
  - USB: saved, unlocked, switched and locked, in that order. The switch to our device fails: the saved mode restored, the card mounted again, and the screen says so. The lock lost and taken again. Another interface took over: our device switched back and locked, or, if that fails, the wait as after an unplug. The card never goes back to the Flipper this way.
  - One test per row of the events table. These include Back with PREVENT set; Back after recent access; Back after a read, then 10 s without access, which still warns; Back held for 2 s, with its text; Back before any read, write or lock; Back after an unplug, which doesn't give the card back; a pulled cable followed by its return or by a held OK; the Mac asleep; a card removed and put back, which the app unmounts again and offers to the Mac; the same with that unmount refused; and a mount that fails, followed by OK, which lends again.
  - Giving the card back: USB goes back before the mount, and after an eject only once the eject's CSW has been sent. A mount that fails.
  - The name: a read-write lend asks for it after the unmount and before the USB switch. It lends the card whatever the answer, and the screen says why if the name was left alone. `lend-ro` never asks.
  - The clean-shutdown bit: read after every lend, whether it ended by an eject, a Back, a held Back or a held OK, after USB goes back and before the mount. A clear bit, or a read error, gives the unchecked-card text, and a set bit gives none. On a card that isn't FAT32, a held Back or a held OK gives that text.
  - Every state has its screen text, and every text fits the 128x64 screen: a limit of lines and of characters per line, which U5 sets from the screen's font and U6 checks.
  - After every step of every test: the card is never mounted while it is lent, and no card call follows a card removal.
- Follows: the lending steps, the events table and the unchecked-card rule in this plan, and facts 3, 4, 5 and 17 on how firmware 1.5.1 and macOS behave.
- Verification: `make check` passes at 100%, and every mistake in the list is caught.

**U4b. The card's name and clean-shutdown check**
- Sources: the rules below follow fatgen103, and the partition table rule follows section 5.2.1 of UEFI 2.10 (decision 3, as the coordinator added on 2026-12-17).
- Goal: one FAT32 module in the core that finds the card's FAT32 volume, writes the card's name and reads its clean-shutdown bit (decision 10, Unchecked card). Like the rest of the core, it never waits: it asks for block reads and writes as actions, and takes their results as events. Why the app writes the name itself, as measured on macOS 26 with throwaway disk images on 2026-12-17:
  - FAT32 and exFAT names hold at most 11 characters. macOS refuses longer names: `newfs_msdos`, `diskutil rename` and `newfs_exfat` all refuse them.
  - Finder shows the volume label entry in the card's root directory exactly as stored, mixed case included. With no such entry it shows the boot sector's label, and with neither "NO NAME".
  - macOS's own format and rename store capitals only ("FLIPPER_SD"). Right after a rename the name still shows as typed, but from the next mount on it shows in capitals. The firmware's FatFs stores capitals too (fact 10).
  - macOS's disk checker (`fsck_msdos -n`) finds no problem with a mixed-case label.
  - Firmware 1.5.1 gives apps no label call. FatFs's `f_setlabel` isn't exported, only `furi_hal_sd_read_blocks`, `furi_hal_sd_write_blocks` and `storage_sd_*`.
- The rules:
  - The name is one constant in the core: "Flipper_SD", unless the owner chooses another (owner question 11).
  - On a read-write lend whose root-directory label isn't that name, the module writes that one 32-byte entry. It writes after the Flipper has unmounted the card and before the Mac sees it (step 2).
  - It updates the existing label entry, or adds one in a free slot of the root directory's first cluster. It never uses a free slot that directly follows a long-file-name entry.
  - It writes, whether it updates an entry or adds one, only if the first cluster also holds the directory's end: an entry whose first byte is 0, after which no entry is in use (fatgen103). Otherwise a label could sit further on, and the volume would have two. If the first cluster already holds two labels, it leaves the name alone.
  - A label entry is an entry in use with `(attr & 0x18) == 0x08` and `attr != 0x0F`, not `attr == 0x08`, because `newfs_msdos` writes its label with attribute 0x28 (volume and archive).
  - An entry is in use unless its first byte is 0, the directory's end, or 0xE5, a deleted entry. A first byte of 0x05 stands for a name that starts with 0xE5, so that entry is in use (fatgen103).
  - The root directory's first cluster can be larger than the 4 KB buffer: the owner's card uses 32 KiB clusters (Before Building). The module reads the whole cluster, one buffer at a time, before it chooses a slot, and it writes only the block that holds the entry.
  - Before it writes anything, it checks the boot sector and the volume against the card: the signature 0x55AA at the end of the sector, 512 bytes per sector, a number of sectors per cluster that is a power of two up to 128, at least one FAT, a FAT size above 0, a root directory cluster from 2 up to the volume's last cluster, and a volume that ends within the card's capacity. A card that fails any of these is left alone, as a card that isn't FAT32 is: no name, and no clean-shutdown bit.
  - A partition table: if the first block passes those checks, the volume starts at block 0. Otherwise, if the first block ends with 0x55AA, it is read as a legacy MBR (UEFI 2.10, 5.2.1). The volume is used only if exactly one of its four partition records is in use (a type other than 0), that record starts after block 0 and ends within the card, and the block where it starts passes the same checks, with a volume that ends within the partition. The type byte isn't trusted, just as the FAT type comes from the count of clusters. Every block number of the volume is then counted from the partition's start. Anything else is left alone in the same way. The owner's card may well have a partition table (U6, step 2).
  - It never writes the boot sector.
  - It reads back what it wrote. If anything doesn't match, or the card isn't FAT32, it leaves the name alone, still lends the card, and says why on its screen.
  - A read-only lend writes nothing, the name included.
  - After every lend, it reads the clean-shutdown bit, bit 27 of FAT entry 1 (step 7). fatgen103 calls it ClnShutBitMask: 1 means clean, 0 means dirty.
  - The one departure from fatgen103 is the mixed case. The specification allows no lower-case letters in a directory entry's name. Finder shows them and macOS's checker accepts them (measured above), so the name keeps them.
- Files:
  - `flipper-app/core/fat32.c`, `flipper-app/core/fat32.h` and `flipper-app/tests/fat32_test.c`
  - the test image builder, `flipper-app/tests/fat_image.c` and `flipper-app/tests/fat_image.h`: it builds the FAT32, FAT16 and exFAT images that the tests need, with or without a partition table in front, on the memory-backed card
  - `flipper-app/core/lend.c`, `flipper-app/core/texts.c` and `flipper-app/tests/lend_test.c`, where the module takes the place of U4's stand-in
- Test scenarios, each on an image that the tests build, with the card compared with a model after every step:
  - No label entry yet: a new entry in the first free slot. It holds the name, padded with a space to 11 bytes, attribute 0x08, first cluster 0, as fatgen103 asks of a label, and size 0.
  - An entry to update, with attribute 0x08 or 0x28: only its 11-byte name changes. A label in capitals, such as "FLIPPER_SD", is updated too.
  - A deleted slot: the new entry goes there.
  - Long file name entries next to a free slot: that slot is skipped.
  - A full first cluster, and a first cluster without the directory's end, also with a label to update: the name is left alone.
  - A damaged or inconsistent boot sector, one field at a time: no 0x55AA; a sector size other than 512; a number of sectors per cluster that isn't a power of two up to 128; no FAT; a FAT size of 0; a root cluster outside the volume; a volume that runs past the card. Each is left alone, with no write and no clean-shutdown bit read.
  - A partition table with one FAT32 partition that starts at block 8192: the name is written in that volume's root directory, block 0 and the boot sector stay unchanged, and the clean-shutdown bit is read from that volume's FAT.
  - Partition tables that are left alone, with no write and no clean-shutdown bit read: two records in use; a record that starts at block 0 or runs past the card; a partition without a FAT32 boot sector, such as exFAT; a protective MBR for a GPT card (type 0xEE); a volume larger than its partition; a first block that ends with 0x55AA and holds neither a boot sector nor a record in use.
  - A first cluster of 32 KiB, larger than the buffer, with the label, the first free slot or the directory's end in a later block than the first: the module finds each, and writes only the block that holds the entry.
  - An entry whose first byte is 0x05: in use, never taken for a free slot.
  - Two labels in the first cluster: the name is left alone.
  - FAT16 and exFAT cards: left alone. The FAT type comes from the count of clusters, as fatgen103 says, never from a name in the boot sector.
  - A read or a write that fails, and a read-back that differs: no further write.
  - A name that is already right: no write at all.
  - Wherever the name is left alone, the card is still lent, and the screen says why, without the card's old label.
  - Every write: only the block that holds the entry is written, and only the entry's 32 bytes change. The boot sector is never written.
  - A read-only lend: the card sees no write call at all, the name included.
  - The clean-shutdown bit: set, clear, and a read error, which counts as clear. With FAT mirroring off, the active FAT's entry 1 is read (fatgen103, BPB_ExtFlags).
  - With U4's state machine and the memory card: the name is written after the unmount and before the USB switch, only in a read-write lend, and the bit is read after every lend, before the mount.
- Follows: Microsoft's FAT32 File System Specification, version 1.03 (fatgen103): "Boot Sector and BPB", "FAT Data Structure" (FAT entry 1 and its clean-shutdown bit), "FAT Type Determination", "FAT Directory Structure" (the 32-byte entry, its attributes and the volume label) and "FAT Long Directory Entries". The UEFI Specification, version 2.10, section 5.2.1 ("Legacy Master Boot Record (MBR)"), for the partition table; and Microsoft's exFAT file system specification, section 3.1, for the exFAT boot sector that the tests build.
- Verification: `make check` passes at 100%, and every mistake in the list is caught. Every image comes from the test image builder; none is copied from a real card.

**U5. Device glue and the FAP build**
- Goal: connect the core to firmware 1.5.1, as thinly as possible, and build the app.
- Files, all under `flipper-app/flipper/`:
  - `usb.c`: hands the core's descriptors and strings to the SDK's USB API, sets up the endpoints, and has callbacks that follow the interrupt rules (The glue)
  - `worker.c`: the worker thread and its signals. It runs the core and carries out its actions
  - `card.c`: raw blocks and presence with `furi_hal_sd_*`
  - `sd_card_reader.c`: the start, the arguments and the start screen, unmount and mount through the storage API, USB power, the screen and the buttons
- Test scenarios: the glue runs on the Mac against fakes of the SDK (D10), test-first like the core, at 100% coverage and under mutation; the fakes refuse what the firmware notes forbid. Each of its paths is first written down as a line of the U6 checklist, then built, because the fakes prove it only against the notes. The glue makes no decision that the core could make. The checklist includes the interrupt rules: no packet lost while the card is slow, a reset during a read, and armed Bulk-In data dropped on a reset.
- Follows: USB 2.0 9.4 and 9.6 (requests and descriptors), BOT 4 (descriptors), the Mass Storage Class Overview (subclass 06h, protocol 50h), and the SDK headers under Sources.
- Verification: `make -C flipper-app fap` builds without warnings, with the core compiled in, and the app's size fits the memory budget. It runs before every commit that touches `flipper-app/` (Test and Coverage Strategy). Every path of the glue has its line in the U6 checklist.

**U6. First device test, by the coordinator**
- Goal: check the glue and macOS on the owner's Flipper: mounting, the eject, an accessory prompt, hidden files, speed, memory, the return, the card's name and the clean-shutdown bit. Most of these are the questions that S1 would have answered.
- Who: only the coordinator. Helper sessions never touch the Flipper. When a step needs a hand on the Flipper, the cable or the card, the coordinator asks the owner to do it.
- Before:
  - The owner's approval of 2026-12-17 (decision 7). U1-U5, U4b included, are done, and `make check` and `make fap` pass.
  - The backup (Before Building) is made again right before the first lend. It holds every file, dot folders such as `/ext/.int` included, and a manifest with each file's path, size and the MD5 that the Flipper computed. The backup tool is the coordinator's own console script, kept with the backup and not in the repository, so the commit checks don't cover it. The Flipper's own MD5 of each file is what proves each copy.
  - A restore drill, with the owner's separate OK (decision 7): one file from the backup is written to a scratch folder on the card with the console's `storage write_chunk`, its MD5 is checked against the manifest, and the folder is deleted.
  - A comparison without a lend: the card is listed twice, a few minutes apart, and compared with the manifest. Files that change by themselves, such as the Flipper's own state, are noted, so that later comparisons expect them.
  - The owner has no spare card, so the owner's card is used (decision 7). Step 5 needs the owner's separate OK.
  - The manager opens the serial port exclusively (`internal/usb/usb.go:60`). It is stopped whenever ufbt or a console script needs the port, and started again afterwards.
- Steps:
  1. Restart the Flipper, start the manager and leave it idle. Note the free memory with the console's `free`. Stop the manager, install the debug build with ufbt (owner question 8), and start the manager again.
  2. Read-only first: start the app from the console with `loader open /ext/apps/USB/sd_card_reader.fap lend-ro`. The loader takes a path and an argument (`loader.c:662-670`). The console doesn't lock USB (fact 3), and its port vanishes when the app takes USB. Record the time until Finder shows the card, and any accessory prompt. Finder must show the card's old name, not yet "Flipper_SD", because a read-only lend writes nothing, the name included. The old name is "NO NAME", or the label in the card's boot sector if it has one: S0.1 found no label, so "NO NAME" is likely. Don't record which one Finder shows. Record the USB identity and strings that `system_profiler` lists; they must hold no hardware ID. Record the media name that `diskutil` shows for our INQUIRY strings. Time a raw read: first `diskutil info diskN` must show that media name and the card's size, then the owner runs `sudo dd if=/dev/rdiskN of=/dev/null ibs=1m count=64`. It reads 64 MiB and writes nothing, because its output is `/dev/null`. Check that Finder refuses writes. While the card is lent, the owner also reads the card's first block and the FAT's first block with read-only `dd` commands that the coordinator gives. The first block shows whether the card starts with its boot sector or with a partition table, which decides what step 4 expects, and the coordinator notes the clean-shutdown bit in FAT entry 1. Then check that the read-only lend changed nothing on the card: after the eject, the app's screen must agree with that bit (the unchecked-card text only if it was clear), and the card must match the manifest except the files noted before.
  3. Eject in Finder. Time how long it takes until the Flipper has its card back, its apps open, and the manager is connected again. Read the SCSI log on the Flipper's screen, through the page's live screen once the manager is connected again. The app wrote nothing to the card. Check in it whether macOS 26 holds PREVENT for the whole mount, and whether it sends READ FORMAT CAPACITIES or INQUIRY with EVPD, which the app refuses. After step 5, the log also shows whether macOS noticed the card that came back. Update `mac_session_test` where the order differs, with a made-up capacity and made-up block numbers.
  4. Read-write: start the app from the page's app list. The list already shows apps that the manager doesn't know, by their file name, so this is an RPC start without an argument. The page doesn't know the app yet (M1), so it shows the Flipper as gone until the eject. The owner chooses read-write on the start screen. This answers the RPC start question for a start without an argument. This first read-write lend writes the name: Finder must show "Flipper_SD". If step 2 found a partition table with one FAT32 partition, the name is written in that partition's volume in the same way (U4b). With any other layout, the app leaves the name alone and says so on its screen, and Finder keeps the old name. That is the expected result, not a failure. While the card is lent, the same read-only `dd` of the FAT's first block must show the clean-shutdown bit clear. Copy files each way and time it. After the eject, compare their MD5 checksums on both sides, and compare the card with the manifest. Expected differences: the copied test files, the two opt-out files, macOS's hidden files (`.fseventsd`, `.Spotlight-V100`, `._` files, `.DS_Store`, `.Trashes`), and the files noted before. List the hidden files that macOS wrote, and check `.metadata_never_index` and `.fseventsd/no_log`. After each eject, the app's screen must show no unchecked-card text: the bit is set again. Then lend the card read-write once more, delete the test files on the Mac with Finder's Delete Immediately (Option-Command-Delete), so that none goes to the card's `.Trashes`, and eject this time with `diskutil eject`. Compare the card with the manifest again: the test files must be gone. No console command deletes anything.
  5. With the owner's hands, the owner's separate OK, and a fresh backup: Back briefly, which must warn, also after 10 s without access; Back held during a read-write lend, after which the screen must show the unchecked-card text; the Mac asleep and awake; an unplug without eject, only while the card is idle, then the cable back, after which macOS checks the card; a second such unplug, then a held OK, after which the screen must show the unchecked-card text, because the bit is still clear after the pull; the card pulled out, only during a read-only lend and while it is idle, then put back, after which the app offers it to the Mac again. After a held Back or a held OK, lend the card to the Mac again, so that macOS checks it, and eject it: the screen must then show no unchecked-card text. After each, compare the card with the manifest.
  6. Free memory after the app ends, with the manager connected and idle again, must equal the value from step 1. The lowest free memory while the app ran, read as the NFC check did, must stay above 20,000 B, near the NFC app's 23,160 B (measured 2026-12-17). The app's own use must stay within the 45 KB budget.
- Glue checklist (U5, decision D10). Each path of the glue got its line here before its code was written. The tests on the Mac drive each path against fakes of the SDK (`flipper-app/tests/fake_sdk/`); a line says what only the Flipper can show:
  - The control callback: Get Max LUN answers one byte 0; a Bulk-Only Mass Storage Reset is acked by the glue and reaches the worker; a Clear Feature HALT of either bulk endpoint is acked by the glue and carried out in its own request: while the transport's halt for a reset recovery waits for its Bulk-Only reset, the endpoint stays halted (BOT 5.3.4, 6.6.1), and any other clear takes the halt off and resets the data toggle at once, an unread Bulk-Out packet going with it, before the host's next packet (notes Q1, B5); either way it reaches the worker; Get Interface answers 0 once configured; Get Descriptor and every other request go to the library and the HAL. On the Flipper: `system_profiler` lists the device with its strings, no request stalls during enumeration, and the HAL's watchdog doesn't re-init USB about 2.5 s after each reset (notes A6, open point 7); after an aborted copy, the CBW that follows macOS's reset recovery is served at once, with no second timeout and no port reset.
  - The mode's init, deinit and configuration: init registers the control, config and both endpoint callbacks, clears the endpoint slots it doesn't use and the SOF and error events, and attaches the device itself; SET_CONFIGURATION 1 frees and then configures Bulk-In 0x81 and Bulk-Out 0x02, single-buffered bulk of 64 bytes, and tells the worker; 0 frees them and counts as a bus reset; any other value is stalled; deinit clears every callback it registered and counts as a bus reset (notes A2, B2, B3, B7). On the Flipper: the Mac enumerates the device after the switch, after a cable pull and after a watchdog re-init, and Get Interface answers 0.
  - The other callbacks only raise flags, with at most a word each: the state callback's Reset is a bus reset, Suspend and Wakeup set whether USB sleeps, the last one counting, as the HAL calls it with each, connected or not (furi_hal_usb.c), a Descriptor Request does nothing; the endpoint callback marks a Bulk-Out packet waiting, or counts a Bulk-In packet sent; the mode's own suspend and wakeup do nothing. None calls `furi_hal_usb_*`, the card, storage, the GUI or `FURI_LOG` (brief, part 2; notes A8). On the Flipper: no crash or "ViewPort lockup" in the log while the Mac copies, and the Mac's sleep and wake show on the screen; at the first attach and after a re-init of the HAL's watchdog, the suspend of the idle bus before the Mac's reset leaves no "Computer asleep" once the Mac has configured the device (record whether the reset's wakeup comes before or after the reset; open point 3).
  - The worker's endpoint calls: each, with its check of the session and of the Bulk-Only resets, inside a critical section (notes B8). Receive reads a packet only after its endpoint callback marked it, into the glue's own 64-byte packet, and reports its whole length; Send writes at most 64 bytes, and a refused or longer packet is ReaderEventLost; Stall, and the clear of Bulk-In at a Bulk-Only reset, drop a queued Bulk-In or unread Bulk-Out packet; a Stall of Bulk-In also ends the armed packet, so that the reset keeps the halt (BOT 5.3.4). From a bus reset, a configuration or deinit until the worker gives that session to the reader, and from a Bulk-Only reset in the control callback until the worker gives it, every Send, Receive and Stall is dropped and no endpoint is touched (brief, part 2; reader.h): a halt, a packet or a read asked for before belongs to the command that the reset ended. A call so dropped leaves the armed packet for the reset's clear. On the Flipper: copies of 100 MB each way end with the right MD5, and a cable pull or a re-init during a copy leaves no hang.
  - The worker and the way out (notes D, F2): the entry point opens the records, allocates the screen and a worker of 3 KB at normal priority, starts it and joins it. The worker shows the screen, starts the reader with the app's argument as it is, and waits on its flags for at most 100 ms, the reader's Tick. Before it ends, on every way out, it clears the state callback, unlocks USB and restores the saved mode if USB is still the app's, and takes the screen away, so that no key raises a flag on a thread that ended. Only then does the main thread free it, mount the card unless the storage service has it mounted, and free the screen. On the Flipper: leave the app in every state (the start screen, serving, after a pull, after a re-init) and check that the console and the manager come back, and that the next USB event doesn't crash (open point 9); start it from the console with and without an argument.
  - The card and the storage service (notes C1-C3; D9 rule 6; reader.h): a read or write checks the card-detect pin first, and with no card makes no call and answers BotCardRemoved; a call that fails is BotCardFailed with the card in, BotCardRemoved with it gone; one HAL call per action, on the 32-bit aligned block buffer. CheckCard answers the pin. Right before each storage call (the status, the unmount, the mount, each check, folder and file of the empty files) the pin is checked again, and with no card the answer is `.no_card` and no further call is made; a file that was opened is always closed, and every file is freed, which also closes one whose open failed, as the service lists it before FatFs opens it (notes C3). Unmount maps FSE_OK, FSE_DENIED and FSE_NOT_READY, any other answer as not ready, and answers the card's capacity from `furi_hal_sd_info`, whose logical blocks are 512 bytes for every card; a card whose capacity can't be read is not ready. Mount asks the status, mounts unless mounted, and asks the status again after a refused mount: ok if the card ends up mounted. On the Flipper: `/.metadata_never_index` and `/.fseventsd/no_log` exist after a read-write lend; READ CAPACITY gives the card's size; a pull during a read ends that command failed and "Card removed" shows; the card is mounted after every lend with it in (open point 8).
  - USB's mode (notes A3-A6), every `furi_hal_usb_*` call in the worker: Save keeps the mode, unless it is the app's own; Switch builds the string descriptors, switches, and only once the switch has returned sets the state callback, so that the old mode's suspend never counts; Lock and Unlock as asked; Check answers ours and locked, ours but unlocked, or another's; Restore clears the state callback, switches back to the saved mode, and if the switch is refused unlocks and tries once more. On the Flipper: the console and the manager come back after each lend; a second lend in one session switches without a new save; the RPC session's unlock is re-locked within a second (open point 2).
  - The worker's order (reader.h): at each wake it gives a bus reset or deinit first, then a configuration that still holds, then a Bulk-Only reset and the Clear Feature HALTs, then a Bulk-In packet sent and USB's sleep or wake, then the buttons, a press and a release of one key in one wake in the order that leaves the reader with the key as it is now (a tap ends up, a key released and pressed again ends down), and every 100 ms the card's pin, USB power and the Tick. A Bulk-Out packet is read last, after the halts were cleared, with the pin polled right before ReaderEventReceived. Each event's actions are carried out in order, and their answers come back as later events, in order, from a queue of 8; an answer that finds the queue full is lost, and the reader hears ReaderEventLost. A bus reset, a configuration, deinit and a Bulk-Only reset drop the armed Bulk-In packet, the last by clearing the endpoint, so that it never reaches the host. A Clear Feature HALT, carried out in its request, comes to the reader, and the worker halts the endpoint again only if the transport asks; the worker itself never takes a halt off, so it can't drop a packet that came after the clear, in this session or the next. On the Flipper: an aborted copy ends in macOS's reset recovery, after which the next command is served; no packet is lost while the card is slow; the SCSI log shows no command twice; Back released and pressed again quickly during a lend, then held, still gives the card back.
  - The polls (notes A6, A7; open point 3): every 100 ms the worker reads the card's pin and USB power, as VBUS above 1 V from `furi_hal_power_get_usb_voltage`, which takes an I2C lock and so is read only in the worker. Whether a pulled cable shows as a suspend is open: the glue reports each as it comes. On the Flipper: record what a pull gives (Suspend with VBUS at 0, or a reset), and that the unplugged text shows within a second; a card pulled while idle shows "Card removed" within a second.
  - The screen (notes E): the worker copies the reader's text under a mutex and asks for a draw; the draw callback, in the GUI thread, which holds the ViewPort's mutex, only tries the mutex, never waits for it, and leaves the frame blank if the worker is copying, as the worker's update right after brings the next frame; holding it, it wraps the text at its spaces by the canvas's own glyph widths into rows of at most 128 pixels, a line's leading spaces kept, and draws up to `TEXTS_LINES` rows of FontSecondary on baselines 9 pixels apart. `TEXTS_LINE_CHARS` is 27, from FontSecondary's average of 4.7 pixels a character. The SCSI log's page, in debug builds, is drawn in the glue's own font of 3 by 5 dots, 4 pixels a character, so that a line of 26 fits with room to spare: six lines, 10 pixels apart. The input callback raises a flag for a press or a release of OK, Back, Up or Down, and nothing for other keys or kinds, and before the flag marks the key down or up in one word for the worker. On the Flipper: every screen of the lend readable with nothing cut at the right or the bottom, and no blank flash while the screen changes; the log's page legible, Up and Down page through it.
- Gate: if macOS doesn't mount the card, or an eject doesn't give the card back, stop and report. If, in a read-write lend, the clean-shutdown bit isn't clear while the Mac has the card, or isn't set after an eject, stop and report: the unchecked-card text then needs another trigger. If a comparison finds a difference that isn't expected, stop and restore:
  - If the Flipper mounts the card: write each changed or missing file back from the backup with the console's `storage write_chunk`, and check its MD5 against the manifest.
  - If it doesn't: format the card on the Flipper (Settings → Storage → Format SD Card), which names it "FLIPPER SD" (fact 10). Then write every file back and check every MD5. The owner approved this only for a card that a test damaged (decision 7). The next read-write lend names the card "Flipper_SD" again.
  - 5.1 MiB at about 120 KiB/s is under a minute of data; with 1,089 files, a full restore takes a few minutes.
- Verification: every line of the checklist is ticked. Results go into this plan without IDs, and without volume names other than the app's own "Flipper_SD", as in Before Building.
- Results of steps 1-4 and 6 (2026-12-18, firmware 1.5.1, macOS 26, the owner's 32 GB card with one FAT32 partition in an MBR). Steps 1-4 and 6 passed; step 5 and the restore drill wait for the owner's OK:
  - The backup, made again right before the first lend: 1,089 files, 5.1 MiB, each checked against the MD5 the Flipper computed. The comparison without a lend found one file in `/ext/.int` that changes by itself.
  - The debug build, 41,412 B, was sent with the SDK's `storage.py`. The Flipper's MD5 of it equals the build's.
  - Read-only lend from the console (`lend-ro`). macOS mounted the card after 18.7 to 26.3 s: read-only medium and volume, FAT32 through FSKit, with the old name. All 1,089 files read through the Mac have the MD5 that the Flipper computed. Small files read at 187 KiB/s. The mount never needed a click on the Mac.
  - The mount time is mostly macOS reading the whole FAT: the log shows READ(10)s of 24 blocks in sequence, and at 190 to 250 KiB/s that takes most of the 18 s. Two buffers, so that card and USB transfers overlap, would shorten it.
  - The eject. `diskutil eject` takes 0.5 to 0.7 s, and the console is back 1.3 to 1.7 s after it. The Flipper has its card mounted 3.3 s after it. The manager is connected again with its app list within about 5 s (SR6: met).
  - macOS ejects with PREVENT ALLOW MEDIUM REMOVAL (allow), then START STOP UNIT with LoEj, both answered GOOD. Every logged command was answered GOOD. While the card sat unused for 8 s, macOS sent no TEST UNIT READY. The mount's first commands (INQUIRY, the first PREVENT, READ FORMAT CAPACITIES, any VERIFY) fall outside the log, which keeps the last 256 commands, because the FAT read alone is longer.
  - Read-write lend from the page's app list, an RPC start without an argument. The start screen asks "Show this SD card on the computer?" with "Read and write" chosen, and OK starts the lend. macOS mounted the card after 18.4 to 18.6 s as "Flipper_SD", writable; the name was written in the partition's volume. The manager's RPC session didn't stop the lend.
  - Copying both ways. Writing a 4 MiB file took 24.8 s (165 KiB/s with sync), and 20 files of 16 KiB went at 57 KiB/s. Reading them back cold went at 253 and 245 KiB/s. All 21 test files have the same MD5 on the Mac and on the Flipper.
  - Hidden files. macOS wrote none. The root holds only `.fseventsd` with `no_log`, `.metadata_never_index`, and the Flipper's own `.int`: no `.Spotlight-V100`, `.Trashes`, `.DS_Store` or `._` files.
  - The clean-shutdown bit. After every eject, the app showed no unchecked-card text, so the bit was set again. The raw read of the FAT while the card was lent wasn't possible, because only root and the operator group may read the raw device.
  - The second read-write lend deleted the test files. After it, the card equals the manifest apart from the app and the two opt-out files.
  - Memory, with the manager stopped:
    - Free heap after the app ends is 112,248 B, against 112,528 B before. About 200 to 280 B are held once by the firmware, and the amount doesn't grow over runs.
    - The lowest free heap during the lends was 63,048 B, above 20,000 B.
    - The worker uses at most about 2,090 B of its 3,068 B stack (lowest free: 980 B read-only, 996 B read-write).
    - The app's thread uses about 250 B of its 2,044 B.

### Phase 2: the manager

**M1. Know the app and start it with an argument**
- Goal: SR1 and SR11, basics.
- Files:
  - `internal/device/apps.go`, `internal/device/state.go` (`App.Lends`)
  - `internal/session/requests.go` (`StartApp` takes an argument; today it sends only the path, `requests.go:94`)
  - `internal/fakeflipper/storage.go`, `internal/fakeflipper/screen.go` (a lending app that takes USB when started with `lend`, or refuses on request. Like the real app, it gives USB back before its card is mounted)
  - `cmd/devfake/control.go` (controls: eject, unplug, refuse)
- Test first:
  - The app is listed with its label, and a `._` copy is skipped.
  - The argument reaches the Flipper.
  - The fake app takes USB and gives it back.
- Verification: `go run ./cmd/gate pre-commit`, the command that Git's pre-commit hook runs (`internal/gate/hook.sh`), passes on the staged change: at least 98% for each package, and the race detector is clean.

**M2. Lend flow and lent state**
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
  - The Flipper comes back before its card is mounted: "There is no SD card in the Flipper" first, then the apps without a click.
  - A second tab sees the same state.
- Verification: the gate passes, and so does the race detector.

**M3. Find, open and eject the lent card on the Mac**
- Goal: SR6 (Eject from the page), SR9.
- Files:
  - `internal/machost/disks.go` (new) and its tests
  - the Mac interface in `internal/usb/usb.go`
  - `internal/device/lend.go`
  - `testdata/diskutil/*.plist` with made-up names
- Approach:
  - Use the existing injectable `run` with fixed program paths, and pass arguments after `--` where the tool accepts it.
  - Match the media name of the whole disk, and read mount points from its partitions. The name comes from the INQUIRY strings "Flipper" and "SD Card Reader". Its exact form is recorded in U6.
  - If an answer can't be understood, hide the buttons. Lending still works.
- Test scenarios:
  - Answers: no disk, one, two, a partition without a mount point, a name with spaces and non-ASCII characters.
  - Failures: `diskutil` fails, times out or prints nonsense. The eject is refused because a file is in use.
  - A test checks that the volume name never appears in logs or technical details.
- Verification: the gate passes.

**M4. Page**
- Goal: SR1, SR3, SR9.
- Files: `web/src/lend.ts` (new), `web/src/protocol.ts`, `web/src/page.ts`, `web/browser/lend.test.ts`, `docs/protocol.md` (messages `lend`, `open_card`, `eject_card`, and the phase `lent`).
- Test first: a vitest test for each state.
- Playwright, on Chromium and WebKit, with `cmd/devfake`:
  - lend, confirm, the lent panel, devfake "eject", and the live screen again
  - Cancel has the focus
  - the volume name is shown as text, never as HTML
- Verification: `npm test` keeps 98%, and `npm run test:browser` passes.

**M5. Documents**
- Goal: SR13.
- Files: `docs/setup.md` (a section "See the SD card in Finder"), `docs/protocol.md`.
- Content:
  - The speed, and "eject before unplugging".
  - Never erase or initialize the card on the Mac. Choose Eject if macOS calls it unreadable.
  - Plain ASCII names for files copied onto the card: the Flipper reads names in code page 850, and the manager's RPC hides other names (`targets/f7/fatfs/ffconf.h:89`; `lib/toolbox/path.c:109-134`; `rpc_storage.c:242`).
  - Delete Immediately, or empty the Trash before ejecting, because files moved to the Trash stay in `.Trashes` on the card and keep their space (likely).
  - What macOS writes, and `dot_clean`.
  - The hidden settings folder.
  - Read-only lending, chosen on the app's start screen.
  - The card's name, "Flipper_SD", which the app writes on the first read-write lend, and what to do when the Flipper says that the Mac didn't finish with the card.
  - The Mac's SD slot or a USB reader for large copies.
  - Building the app with `make -C flipper-app fap`, as `docs/development.md` says, and rebuilding it after a firmware update.
- Verification: the owner follows the section from scratch in M7.

**M6 (later). Install or update the app from the page**
- Goal: SR14.
- Files:
  - `internal/session/storage.go` (`WriteFile`, `MD5`)
  - `internal/console/console.go` (read `firmware_api_major` and `firmware_api_minor` from `device_info`)
  - `internal/device/install.go`
  - `internal/web/socket.go` (uploads in parts, because a message from the page may have at most 4 KiB, `socket.go:21-23`)
  - `web/src/install.ts`
  - a model of writes in the fake Flipper, including its 1 KB input buffer and 3 s wait (fact 20 and the RPC research)
- Approach:
  - The file comes from `make -C flipper-app fap`.
  - Check the file before writing it: the `.fapmeta` API major must equal the Flipper's.
  - Send 512-byte chunks under one command ID, with a ping after every 8 chunks. The window is measured in M7.
  - Stop at the first error and delete the partial file. Compare the MD5 afterwards. Read the app list again.
- Test scenarios: success. An error in the middle. MD5 mismatch. Wrong API. Not an app file. Too large. No card.
- Verification: the gate passes. On the device, the installed app's MD5 matches and the app starts.

### Phase 3: together on the device

**M7. Device checklist with the owner** (after U6, on the owner's card, with a fresh backup first)
- Status on 2026-12-18:
  - U6 passed steps 1-4 and 6, and the restore drill, with the owner's OK: a firmware resource file from the backup was written to a scratch folder, its MD5 on the Flipper equalled the manifest, and the folder was deleted. The owner chose to skip step 5.
  - The release build is installed. A dry run of this checklist through the manager, as the page drives it, passed:
    - Show SD card in Finder asks first, and Flipper_SD is mounted 18.5 s after the yes.
    - Open in Finder is accepted. The test build of the manager opens nothing.
    - A copy there and back is equal.
    - Eject in the page: the apps are listed again 3.4 s after the eject. Eject in Finder: 2.8 s after it (SR6).
    - A manager restarted while the card is lent shows the lent text, and the card stays mounted. The apps are listed 3.1 s after the eject.
  - Not run: sleep and unplug while lent, which the owner skipped with step 5. Also not run on the device: "app missing" and "built for other firmware", which would delete or replace the app. The manager's tests cover both.
  - Follow-up, by the owner's choice: two buffers, so that card and USB transfers overlap. They should cut the mount's 18 s, which is mostly macOS reading the whole FAT, and speed up copies.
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

**Flipper app (C), from its first commit**
- Test-first: each behaviour gets a failing test before its code, and each red-green cycle is logged.
- The core under `flipper-app/core/` keeps 100% of lines, functions, regions and branches, measured with llvm-cov. Code that can't be reached is removed or reshaped, not excused.
- The host tests run twice: built with `-Wall -Wextra -Werror` and AddressSanitizer plus UndefinedBehaviorSanitizer, and again for coverage.
- The sanitized build takes both sanitizers from Xcode's clang when its probes show that they work, and otherwise from Homebrew's LLVM clang, because Xcode 17's ASan runtime hangs before `main` on macOS 26 (decision 9). Each build's coverage tools match its compiler: the coverage build uses Xcode's clang and the tools in that compiler's own folder. When no compiler gives working sanitizers, `make check` fails and says how to install one. ASan is never skipped. The Makefile sets the sanitizers' options, and a test program passes only with exit code 0 and the runner's count as its last line.
- The harness is our own small C code, with no third-party test framework.
- Test doubles:
  - a memory-backed card with chosen failing blocks and removal;
  - a USB recorder for packets and stalls;
  - storage that refuses to unmount N times or fails to mount;
  - a clock.

  U4b adds card images that the tests build themselves: FAT32, FAT16 and exFAT. No image comes from a real card.

  The tests drive the core through a small loop that carries out its actions against these doubles, as the glue does against the firmware. The loop can also hold a card result back and deliver other events first, in every order: a Bulk-Only reset, a bus reset, Back, a card removal, the cable out, a clock tick. After every step in U2 and U3, the memory card is compared with a model of what it must hold.
- Table-driven tests follow the specifications: every SCSI command and the thirteen BOT cases.
- Mutation checks, from U2: `make -C flipper-app mutants` applies one deliberate mistake at a time to a copy of the core, builds it without sanitizers, and runs the tests. A mistake counts as caught only if it builds and a test then fails. A mistake that survives fails the check. So do a patch that no longer applies and a mistake that stops the build; its patch is then rewritten. The mistakes run within 2 minutes on the owner's Mac, and `make check` as a whole within 3. The gate stops `make` after 5 minutes (U2). Each unit adds its own mistakes, for example:
  - U1: accept a 30-byte CBW; skip the signature or the LUN check; read a little-endian field big-endian. A field read in the host's byte order would survive, because the Mac and the Flipper are both little-endian.
  - U2: report no residue when the device sends less than the host asked for; end a stall without the reset recovery; clear the stalls on the Bulk-Only reset itself; answer Get Max LUN with 1; let a card result from before a reset answer the next command.
  - U3: accept the block after the last one; compute a command's end in 32 bits; write the partial last block in case 13; send a write's CSW before its blocks are written; leave the write-protect bit clear in read-only mode; let a MODE SENSE fail; read the PREVENT field from the wrong byte; keep the sense data after REQUEST SENSE; eject on START STOP UNIT with a non-zero POWER CONDITION.
  - U4: give the card back on a short Back while PREVENT is set; give it back on a short Back once the last access is a few seconds old; mount the card before the lend ends; skip the lock check; retry the unmount for ever; give a removed and returned card to the Flipper without offering it to the Mac; write the opt-out files in a read-only lend; ask for the name in a read-only lend; mount before the clean-shutdown bit is read; give no unchecked-card text for a clear bit.
  - U4b: ignore the partition's start; accept two partition records; skip the partition's bounds check; match labels by `attr == 0x08`; use a free slot right after a long-file-name entry; add a label where the first cluster doesn't hold the directory's end; skip the read-back; write the boot sector; read bit 26 instead of bit 27; count a read error as a set bit; skip the 0x55AA check; accept a sector size other than 512; accept a volume that runs past the card; look only at the first 4 KB of a larger first cluster; take an entry that starts with 0x05 for a free slot; update the first of two labels; write to a card whose first block is a partition table.
- `make -C flipper-app check` runs the sanitized tests and the coverage, and from U2 also the 32-bit check of the core and the mutation checks. The commit checks run it whenever the committed tree has a `flipper-app/` folder, and give make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables. They refuse a commit if that folder has no `Makefile`, or has a `GNUmakefile` or `makefile` in any case, which make may read instead, going by the names in Git. A failing test, a surviving mistake or lower coverage fails the commit.
- The gap: a clean merge runs no pre-commit hook, and a push is checked only for private data. The gate has no command that checks a finished merge. So before a merge is pushed, the coordinator runs `make -C flipper-app check`, `go test -race ./...` and the page's tests on the merged tree. Closing the gap in the gate is outside this plan.
- `make -C flipper-app fap` builds the app with ufbt against SDK 1.5.1, API 88.2. It isn't part of the commit checks, because ufbt and the SDK aren't always present. Instead it runs before every commit that touches `flipper-app/`, the core included, and the commit message says that it passed.
- The glue under `flipper-app/flipper/` is tested on the Mac against fakes of the SDK (D10), and the device checklist (U6), run only by the coordinator, covers each of its paths on the Flipper.
- `mac_session_test` replays Apple's published command order. After U6, it follows the order that the device's SCSI log shows, with a made-up capacity and made-up block numbers.
- The first device test starts from a checked backup, compares the card with its manifest after each step, and lends read-only before read-write (U6).

## Risks

| Risk | Response |
|---|---|
| Our own USB and SCSI code can lose data: a write reported done before it is on the card, a wrong block, or a missed error | Durability: a WRITE (10) gets its status only after its blocks are on the card, and there is no write cache. Table tests for every command and the thirteen BOT cases, 100% coverage, and mutation checks. U6 makes a backup first and lends read-only before read-write |
| macOS behaviour is unverified until U6: the lock, the eject and no cache flush (facts 15, 16), an accessory prompt (fact 19), hidden files, speed, and the clean-shutdown bit (Unchecked card) | The replay test follows Apple's published driver. U6 checks each point, and the device's SCSI log updates the replay. U6 reads the bit while the Mac has the card, after an eject and after a pull, and stops if it doesn't behave as expected. The setup guide covers an accessory prompt |
| The USB lock race: the old RPC session's unlock can clear the app's lock (fact 3) | The app checks the lock and its own interface every second and locks again. If another interface took over, it reports medium gone and gives the card back. U4 tests both with the clock |
| The card shares its SPI bus with the display (`furi_hal_spi_config.c:400-432`) | The screen is redrawn at most twice a second, and all card access runs in the one worker thread. U6 measures the speed |
| An unplug without eject, a card pulled out, a held Back, or a crash while the Mac writes, leaves a damaged FAT (facts 9, 17) | "Eject first" in the app, the page and the guide. After an unplug or another interface taking over, the app waits for the Mac to check the card. After a card removal, it offers the returned card to the Mac again. After every lend, it reads the clean-shutdown bit, and if the bit is clear, its screen asks to lend the card to the Mac again. The guide says the same after a crash or a restart while the card was lent. U6 tries the unplug and the card removal only while the card is idle, the removal only in a read-only lend, and after a fresh backup |
| The Flipper never checks or repairs the card's file system. It mounts whatever it finds (fact 9) | Where the app can arrange it, a card that may be damaged goes back to the Mac first, which repairs a dirty FAT before it mounts it (fact 17). Where it can't, a clear clean-shutdown bit makes the app ask to lend the card to the Mac again, and after a crash or a restart the guide says so. The backup restores the files |
| The app writes the card's root directory itself, to name it, and a mistake there could damage the directory | One 32-byte entry, only in a read-write lend, after the unmount and before the Mac sees the card. Never the boot sector, never a slot right after a long-file-name entry, and a read-back after the write. Anything unexpected leaves the name alone. Written test-first against images that the tests build, with a model of the card (U4b). The backup restores the files |
| The mixed-case name departs from fatgen103, which allows no lower-case letters in a directory entry's name | Finder shows the name as stored, and macOS's checker accepts it (U4b). This plan checks only the Mac and the Flipper (Scope Boundaries); how other systems treat the name isn't checked |
| Memory: the app runs beside the firmware's services | A budget of 45 KB in all, of the roughly 120 KB free (an estimate), with the block buffer allocated once at the start and the SCSI log only in debug builds. U6 compares free memory before and after in the same state, and the lowest must stay above 20,000 B |
| The Mac erases or repartitions the lent card: in Disk Utility, or with Initialize when macOS can't read it. Any erase removes the Flipper's apps, databases and settings. A GUID partition map or a Mac format also makes the card unreadable to the Flipper, which reads only a card without a partition table or with an MBR, until it is formatted on the Flipper and the firmware is installed again (likely; `lib/fatfs/ff.c:3048-3064`, `targets/f7/fatfs/ffconf.h:175`) | The guide says: never erase or initialize the card on the Mac, and choose Eject if macOS calls it unreadable. Read-only lending prevents it. The backup restores it |
| Finder previews and Spotlight copy card contents, such as text files of captured keys, into caches on the Mac (likely; eclecticlight.co 2026-05-18 and 2024-11-29) | `/.metadata_never_index` (owner question 4). The guide names the preview caches. It stays on the owner's own Mac |
| The unmount is refused because something holds a file open, perhaps the app's own file | S0.2: the unmount works at idle. The app tries again for 2 s, then shows a clear message. U1 reads the firmware's loader before U2 to learn whether it keeps the app's own `.fap` open, and U6 checks (technical questions) |
| Slower than expected | At best about 320 and 220 KB/s in the first version, in the page and the guide, and the Mac's SD slot for large copies. Two buffers, and our own SD commands, only after measuring |
| The Mac sees `/.int` with the Bluetooth keys | Owner question 3. Read-only lending as a choice. Finder hides dot folders |
| Clutter from macOS (`._` files, `.fseventsd`, `.Spotlight-V100`) | The two opt-out files (owner question 4) and `dot_clean` in the guide. The manager already skips `._` apps |
| An exFAT card on 1.5.1 (0-byte file bug) | S0.1: the owner's card is FAT32. Advise FAT32, which the Flipper chooses for this size, or a newer firmware once tested |
| A firmware update changes the API, and the app stops loading | Rebuild with `make -C flipper-app fap` for each firmware. The manager names the mismatch. M6 checks before it installs |
| Code from another app, or from the firmware's own USB class drivers (CDC, HID, U2F), slips into ours. Those drivers are the nearest examples that U5 will see | Decision 3: only the specifications and the SDK's headers are used, and each unit names the sections it follows. The descriptors and the class logic come from the specifications and are tested in the core. Reviews check new code against them |
| A card pulled out and put back is mounted by the Flipper while the app still serves it | The app checks presence before every command and every 100 ms, faster than the Flipper's 1 s check, and stops all access at once. It makes no storage call for a returned card until the card has settled, 1.5 s with no storage call of its own, so the service's check has run by then, and it offers the card to the Mac again only after it has unmounted it on the Flipper. A storage call that waited for the transport's card call is never made once the card left or came back (D9). Storage calls by other parts of the firmware during the settle could delay the service's check; the tests model only the app's |
| Settings the Flipper changes while the card is lent are lost (for example the dolphin's progress) | Minor. Mentioned in the guide |
| `diskutil` output changes after a macOS update | Read plist keys only. If an answer is unknown, the Open and Eject buttons are hidden, and lending still works |
| Any program with permission for removable volumes can read the card while it is lent | Same as any SD card in this Mac. Mentioned in the guide |

## Open Questions

### For the owner (a default applies if there is no answer)

1. Should the card appear only when you ask for it, or every time the Flipper is plugged in? Default: only when asked. You start the app on the Flipper, or later click "Show SD card in Finder" in the page.
2. Read-write or read-only lending? Default: read-write, with read-only as a choice on the app's start screen.
3. Is it fine that your Mac sees the card's hidden `.int` folder, which holds Bluetooth keys and settings? Default: yes, it's your own Mac, and Finder hides it.
4. May the app create two empty hidden files at the card's root, `.metadata_never_index` and `.fseventsd/no_log`, so that Spotlight and FSEvents don't write to it? Default: yes, before a read-write lend, if they are missing. A read-only lend writes nothing.

Question 5, about a spare card, was answered on 2026-12-17: you have none, so the first device tests run on your card, after a fresh backup (decision 7). The other questions keep their numbers.

6. May the backup of the main card stay on your Mac? It was made on 2026-12-17: a copy of every file, 5.1 MiB, kept outside the repository. It includes the hidden settings folder with the Bluetooth keys, and any captured files, such as NFC, RFID, Sub-GHz and infrared recordings. Default: yes. If no, it is deleted, and in every test the main card is then lent read-only only, never read-write.
7. Does your Mac have an SD slot, or do you have a USB card reader? Default: use it for anything above about 50 MB.
8. Install the app with `ufbt` first, and add installing from the page later? Default: yes.
9. Are at best about 320 KB/s for reading and 220 KB/s for writing acceptable, and likely less until U6 has measured it? Default: yes, with the Mac's SD slot for large copies.
10. Do you need the live screen while the card is lent (option B, weeks of extra work)? Default: no.
11. You asked for the name "Flipper_SD_card", but FAT32 names hold at most 11 characters. Is "Flipper_SD" fine? Default: yes. You may choose another name of at most 11 characters (decision 10).

### Technical, to settle during the work

- Does macOS 26's driver still lock with PREVENT, eject with START STOP UNIT, skip SYNCHRONIZE CACHE, and poll TEST UNIT READY after an eject? Does it send READ FORMAT CAPACITIES, which the app refuses? (U6)
- In a read-write lend, does macOS 26 clear the clean-shutdown bit while it has the volume, and set it again on eject? The unchecked-card text relies on it. (U6)
- Does the new USB identity bring an accessory prompt, and each time? (U6)
- Does the Mac keep USB power to the Flipper while it sleeps, on battery and on the charger? This decides whether the app can tell sleep from an unplug. (U6)
- Does the firmware keep the app's own `.fap` file open while the app runs? Then the unmount would be refused. (U1 reads the firmware's loader, before U2; U6 checks.)
- Can the glue see a Clear Feature HALT before the firmware's USB code acts on it? The core needs it to keep a stall until the reset recovery (BOT 6.6.1). Can a class-request callback hold the status stage until the worker has reset the core (BOT 3.1)? Does a bulk OUT endpoint answer NAK until its packet is read? (U1 reads the firmware's USB library, before U2.)
- **Answered by the coordinator on 2026-12-17, sources:** decision 3 now allows the whole USB 2.0 specification, so U2 follows 5.8.3 for the bulk packet sizes. U4b follows fatgen103 for FAT32, section 5.2.1 of UEFI 2.10 for the partition table, and, for the tests' exFAT boot sector only, section 3.1 of Microsoft's exFAT file system specification. U4b and U2's packet-size rules are no longer blocked. A card with one FAT32 partition is named like a card without a partition table; any other layout is left alone.
- **Answered by the coordinator on 2026-12-17, VERIFY (10):** with BYTCHK 01b or 11b it asks the device to compare the Mac's data with the card. The app refuses such a VERIFY with INVALID FIELD IN CDB (24/00), so it never reports a comparison it didn't make; SBC-3 lets a device refuse a BYTCHK value it doesn't support. BYTCHK 00b still answers GOOD. U6's log shows whether macOS sends VERIFY at all.
- How long is "right now" for the Back warning's extra line? A constant in U4, checked in U6. Does macOS 26 hold PREVENT for the whole mount? (U6)
- Does macOS 26 notice a removed card that is back (UNIT ATTENTION, 28/00), and check it before it mounts it? (U6)
- How long does mounting take after the Mac wrote to the card? Does macOS leave the FAT32 free-cluster count valid, or does the Flipper read the whole FAT, about 4 MiB, each time (`lib/fatfs/ff.c:3179-3180,4388-4460`)? That decides whether SR6's 10 s hold. Does each mount's power cycle matter? (U6)
- What media name does `diskutil` show for the app's INQUIRY strings? (U6)
- Does `/.metadata_never_index` at the root still work on macOS 26? Does `.fseventsd/no_log`? (U6)
- How many write chunks can be in flight before the Flipper's 1 KB input buffer overflows? (M6)
- The app passes several blocks per call to `furi_hal_sd_read_blocks` and `furi_hal_sd_write_blocks`, but the driver still sends one SD command per block (fact 6). Would our own multi-block SD commands (CMD18, CMD25) through the exported SPI calls be worth their risk? Only after U6's numbers.
- After the app takes USB, does the firmware's app-start bookkeeping end cleanly when it was started over RPC? Remote (USB) is started without an argument today. (U6 for a start without an argument, from the page's app list; M7 with the argument, once M1 sends it.)

## Alternatives Considered

- **B, a composite device:** likely possible (fact 24). But while the card is lent, the Flipper can't open apps anyway, so the kept link would show only the lending screen and the battery. It needs its own CDC-ACM and RPC session in the app and a connect path without the console in the manager, almost all of it testable only on the device.
- **C, a WebDAV or NFS volume served by the manager:** no Flipper code, MIT, and the Flipper keeps its card. But Finder shows a server, not an SD card, at 129-139 KB/s, with whole-file transfers, ASCII names, no dates and copy-based renames.
- **D, FUSE:** an admin install, Reduced Security for the macFUSE kernel backend, cgo in a project that has none, and licences that don't fit MIT.
- **E, the official Mass Storage app:** only an image file, never the card's own files. And the owner wants no third-party app.
- **A disk image on the Mac mirrored by the manager over RPC:** it would look like a disk, but every change becomes a two-way sync at about 130 KB/s with conflicts. Copying a full card first would take hours, and a copy of `/.int` would sit on the Mac.
- **A read-only disk image that the manager builds from RPC reads and serves to `hdiutil attach` over HTTP (`man hdiutil` on macOS 26 lists HTTP images):** it keeps the Flipper usable, but it needs a virtual FAT layer, Finder shows a disk image rather than the card, nothing can be written, and reads stay at about 130 KB/s (guess, not tried).
- **sd-mounter as it is:** see A0 under Options Compared.

## Sources

- **Specifications. The app is written from these only (decision 3):**
  - USB 2.0 specification: chapter 9 (the device framework)
  - [USB Mass Storage Class Bulk-Only Transport 1.0](https://www.usb.org/sites/default/files/usbmassbulk_10.pdf)
  - USB Mass Storage Class Specification Overview (the subclass and protocol codes)
  - SCSI Primary Commands (SPC-4) and SCSI Block Commands (SBC-3), or a public reference manual that describes them, such as Seagate's SCSI Commands Reference Manual
- **Added by the coordinator on 2026-12-17 (decision 3):** Microsoft Extensible Firmware Initiative FAT32 File System Specification, "FAT: General Overview of On-Disk Format", version 1.03, December 6, 2000 (fatgen103), for U4b; the UEFI Specification, version 2.10, section 5.2.1, "Legacy Master Boot Record (MBR)", for U4b's partition tables; Microsoft's exFAT file system specification, section 3.1, only for the exFAT boot sector in U4b's tests; and section 5.8.3 of the USB 2.0 specification (bulk packet sizes), for U2.
- **Not a source:** the USB UFI command specification (decision 3).
- **For the speed estimate only, not a source of the app:** USB 2.0 specification, Table 5-9 (bulk bandwidth), in fact 22.
- **Flipper SDK 1.5.1 (API 88.2): the headers that the glue will use.** U1 confirms each one in the pinned SDK:
  - USB: `furi_hal_usb.h` (configuration, lock, unlock, state callback) and the USB device headers it relies on
  - the card: `furi_hal_sd.h` (raw blocks, presence)
  - storage: `storage/storage.h` (unmount, mount, the two empty files)
  - USB power: `furi_hal_power.h`
  - the screen and the buttons: `gui/gui.h`, `gui/view_port.h`, `input/input.h`
  - the worker thread, its signals and the screen text's mutex: `furi.h`
- **Flipper's tools and documentation:** [ufbt](https://github.com/flipperdevices/flipperzero-ufbt), Flipper's developer documentation, and [SD card](https://docs.flipper.net/zero/basics/sd-card)
- **Firmware 1.5.1, read only to learn how an API behaves (decision 3):** [flipperzero-firmware/1.5.1](https://github.com/flipperdevices/flipperzero-firmware/tree/1.5.1). Files named above are under these folders:
  - `applications/services/storage`, `applications/services/rpc`, `applications/services/cli`, `applications/services/desktop`
  - `targets/f7/furi_hal`, `targets/f7/api_symbols.csv`
  - `lib/fatfs`, `lib/flipper_application`
- **exFAT bug:** [issue #4464](https://github.com/flipperdevices/flipperzero-firmware/issues/4464), [PR #4477](https://github.com/flipperdevices/flipperzero-firmware/pull/4477)
- **USB IDs:** [the public USB ID list](http://www.linux-usb.org/usb.ids) (0x0483:0x5720 "Mass Storage Device", 0x0483:0x5740 "Virtual COM Port")
- **macOS block driver, a reference for how macOS behaves as the host, never copied (decision 3):** [IOSCSIArchitectureModelFamily-139.0.2](https://github.com/apple-oss-distributions/IOSCSIArchitectureModelFamily/tree/IOSCSIArchitectureModelFamily-139.0.2)
- **macOS disk handling, also a reference only (decision 3):** [DiskArbitration-535.120.1.0.1](https://github.com/apple-oss-distributions/DiskArbitration), `man diskutil`
- **The card's name, measured on macOS 26 with throwaway disk images, 2026-12-17:** `newfs_msdos`, `diskutil rename`, `newfs_exfat`, `fsck_msdos -n` and Finder (U4b)
- **Accessory security:** [Apple support 102282](https://support.apple.com/102282)
- **macOS hidden files:** [Eclectic Light, file systems in macOS 26](https://eclecticlight.co/2025/11/18/which-local-file-systems-does-macos-26-support/), [.DS_Store explainer](https://eclecticlight.co/2025/11/15/explainer-ds_store-files-2/), [FSEvents opt-out](https://developer.apple.com/library/archive/documentation/Darwin/Conceptual/FSEvents_ProgGuide/FileSystemEventSecurity/FileSystemEventSecurity.html)
- **Served volumes and FUSE:**
  - [golang.org/x/net/webdav](https://pkg.go.dev/golang.org/x/net/webdav), [willscott/go-nfs](https://github.com/willscott/go-nfs), [RFC 1813](https://www.rfc-editor.org/rfc/rfc1813)
  - [macFUSE Getting Started](https://github.com/macfuse/macfuse/wiki/Getting-Started), [FUSE-T](https://github.com/macos-fuse-t/fuse-t)
- **Composite drive and serial:** [CircuitPython workflows](https://docs.circuitpython.org/en/latest/docs/workflows.html)
- **This repository:**
  - `docs/plans/2026-12-17-001-feat-flipper-live-remote-plan.md`
  - `internal/device/launch.go`, `internal/device/apps.go`, `internal/session/requests.go`, `internal/web/socket.go`
  - `internal/gate/code.go`, `internal/gate/gate.go` (the commit checks that U1 extends), and `internal/gate/hook.sh`, which runs `go run ./cmd/gate` with the hook's name, such as `pre-commit`
  - `testdata/flipper-1.5.1/device_info.bin`
- **Measured on the owner's Flipper, 2026-12-17:** RPC read speed (fact 21), S0.1-S0.4, uploads through the console at about 120 KiB/s, and free memory around the NFC change (23,160 B at its lowest)
- **Earlier research, products only.** These apps exist: the official Mass Storage app (Apps Catalog) and sd-mounter (aaronjamt/flipperzero-sd-mounter, v0.1.0). Some of their sources were read for the first version of this plan. Since the owner asked for an app from scratch, they are not read again, and no code was taken from them (decision 3).

## Changes

### 2026-12-18: a card that leaves and comes back during a lend (D9)

1. The storage service checks the card only once a full second passes with no storage call, and only a check that follows one which saw the card missing mounts it, power-cycling it whatever its state. The first review's random driver of whole lends found 2,578 of 20,000 that ended with the card in but unmounted, and the property test below, as the second review ran it on that code, 634 of 20,000: the lend left a returned card to the Flipper, its retries every 100 ms kept the service's check from running, and an unmount that waited for a card call of the transport was made on the card that came back, which the service had just mounted.
2. Decision D9 replaces the rule that a card which left during a lend isn't the app's to mount: a returned card settles first (1.5 s with no storage call of the app's); during the lend its unmount, once settled, is offered when done, retried for 2 s when refused, and ends the lend when "not ready"; at the end of every lend with the card in, the card is mounted, after a swap without its clean-shutdown bit and with the distrust text; the mount asks the status first; with no card in at the end, nothing is mounted; and a storage call that waited for a card call is never made once the card left or came back, which a card call that finds no card says too. Events table, Giving the card back, fact 5, decision 5's unchecked cases and the risks say so.
3. The tests' worlds model the service's check as the firmware runs it. A property test in the reader's tests runs random lends, 200 in make check and any number with make property SEEDS=n, and counts each rule broken. Mutants plant each D9 rule's mistake.
4. After the second review: a card that comes back before the lend begins settles before step 2 too; a returned card that the Mac hasn't had since it came back ends the lend as after a swap; with the card out, Back exits only once the service's check has seen it gone; the card check of step 1, and a check of the card-detect pin right before each storage call, count as polls, and with no card the app makes no storage call; a storage call's late answer starts the settle again. The worlds answer storage calls from the service's state, not from the card-detect pin. The property test now also changes the card on the start screen, while answers wait and faster than one poll, and runs the service's check before or after the poll of the same moment: a 1 s settle breaks its rules, and 20,000 lends of the code break none.

### 2026-12-17: the manager's side, as built (M1 to M5)

1. A lend that works sends no message: the lent phase is the answer. A lend that fails ends with one message: not_lent, launch_interrupted, locked, app_missing or start_failed (docs/protocol.md).
2. When the port vanishes while an app that may be the reader is open, the page shows a neutral "Connecting to the Flipper" for up to 20 s while the manager looks for the reader's disk, instead of "No Flipper found". M7 checks the 20 s on the device, also for a lend started on the Flipper itself.
3. With another app open, a lend asks one question that covers closing that app and lending the card, not two.

### 2026-12-17: the coordinator's answers on sources, partition tables and VERIFY

1. Sources: decision 3 now allows the whole USB 2.0 specification, so U2's packets follow 5.8.3. U4b follows fatgen103, and section 5.2.1 of UEFI 2.10 for partition tables. The tests' exFAT boot sector follows section 3.1 of Microsoft's exFAT specification. U4b and U2's packet-size rules are no longer blocked.
2. Partition tables: a card whose first block is a legacy MBR with exactly one partition record in use, inside the card and holding a FAT32 volume, is named in that volume. Any other layout is left alone. U4b has new rules, scenarios and mutants, and U6 step 4 expects the name on such a card.
3. VERIFY (10): BYTCHK 00b answers GOOD. Any other BYTCHK is refused with INVALID FIELD IN CDB, so the app never reports a comparison it didn't make (command table, U3).

### 2026-12-17: after the review of U1's checks

U1's checks and this plan were checked against the decisions. These points changed:

1. The SCSI log stays in memory. A debug build shows it on its screen after the card is back and writes no file, so a read-only lend writes nothing and the app has no files on the card (The glue, U3, U6 step 3).
2. U6 step 4 deletes its test files on the Mac, during a second read-write lend, instead of through the console, which the owner's approval doesn't name.
3. VERIFY (10) answers GOOD whatever BYTCHK says, as the decisions ask. Refusing it with BYTCHK 01b or 11b is now a question for the coordinator (command table, U3, technical questions).
4. Sources: fatgen103 and section 5.8.3 of USB 2.0 aren't on decision 3's list. They move into the coordinator's question on sources, and U4b and U2's packet-size rules are blocked until it is answered. Table 5-9 stays only for the speed estimate (decision 3, The glue, U2, U4b, Sources).
5. U4b checks the boot sector and the volume's size against the card before any write, reads a first cluster that is larger than its buffer, keeps entries that start with 0x05, and leaves alone a card with two labels or with a partition table. New scenarios and mistakes cover each (U4b, Test and Coverage Strategy). U6 step 4 expects a card with a partition table to keep its old name.
6. U6 step 2: Finder shows "NO NAME" or the boot sector's label, and which one isn't recorded. The raw read uses `ibs=1m count=64`.
7. U1, decision 9 and Test and Coverage Strategy describe the Makefile as it is: one sanitized build with both sanitizers, from the first compiler whose two probes are reported; a coverage build with Xcode's clang and the tools in that compiler's own folder; the sanitizers' options set by the Makefile; and a test program that passes only with exit code 0 and the runner's count as its last line. The 32-bit check, which U1's Makefile doesn't have, moves to U2. The skeleton's file is `flipper/sd_card_reader.c` (U1, U5).
8. The commit checks give make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables, and refuse a `GNUmakefile` or `makefile` in any case, by the names in Git (decision 9, U1, Test and Coverage Strategy).
9. The glue's pending flags are how the queue from the USB callbacks to the worker is built: one slot per source (The glue).

### 2026-12-17: after the decisions on the card's name, the clean-shutdown bit and the sources

The decisions were updated after this plan's last edit, and they are binding. These points changed:

1. The card's name: decision 10 and the new unit U4b. The app names the card "Flipper_SD" on its first read-write lend, after the unmount and before the USB switch. A read-only lend writes nothing, the name included. "NO NAME" is no longer the expected name (Problem Frame, S0.1, options table, step 2, SR12, SR16, owner question 11).
2. Unchecked card: after every lend, the app reads the FAT32 clean-shutdown bit, and the warning comes from that bit, not from the button that was held (decision 5, Back, Unchecked card, events table, steps 5 and 7, U4, risks).
3. Step 5: a cable pull no longer ends the lend. The app waits, and a held button gives the card back after a warning.
4. Back: the warning still runs from the Mac's first read, write or PREVENT lock until an eject or an unplug. The texts now say so the same way everywhere.
5. READ FORMAT CAPACITIES: answered as unsupported. The USB UFI specification isn't a source (decision 3, command table, U3, technical questions).
6. Sources: Apple's published open-source code is a reference for how macOS behaves, never copied. fatgen103 is added for U4b only. The product ID's source, the public usb.ids list, is settled. A new technical question asks which sources cover the MBR and the exFAT boot sector (decision 3, facts, names, sources).
7. Commit checks: `make check` runs whenever a `flipper-app/` folder is committed. A folder without a `Makefile`, or with a `GNUmakefile` or `makefile`, is refused. `make fap` still runs before every commit that touches `flipper-app/` (decision 9, U1, Test and Coverage Strategy).
8. AddressSanitizer: Xcode's clang when its ASan starts, and otherwise Homebrew's LLVM clang, because Xcode 17's ASan runtime hangs before `main` on macOS 26. ASan is never skipped (decision 9, U1, Test and Coverage Strategy).
9. Owner question 5 is answered: there is no spare card. The backup of 2026-12-17 is made again right before the first lend. The owner's approval of the device steps is recorded. Steps that it doesn't name, the restore drill and U6's step 5, still need a separate OK (Before Building, decision 7, U6, M7, owner questions).
10. U6 checks the name ("NO NAME" in the read-only lend, "Flipper_SD" after the first read-write lend), the clean-shutdown bit while the Mac has the card, after an eject and after a pull, and that a read-only lend changes nothing on the card.
11. M1: its check is `go run ./cmd/gate pre-commit`, the command that the pre-commit hook runs. Without an argument, the gate prints its usage and exits with 2.

### 2026-12-17: after the review of the rework

The rework was checked against the specifications, the firmware 1.5.1 sources and this repository. These points changed:

1. Back: the warning again covers any Mac access since the card was offered, until an eject or an unplug, as it did after the challenge. The rework had narrowed it to the last few seconds, which now only adds a line to the warning (decision 5, Back, events table, U4, U6).
2. Unchecked cards: after a card removal, another interface taking over, or a held Back, the card goes to the Mac first where the app can arrange it, and the screen or the guide says so where it can't (decision 5, steps 4, 5 and 7, events table, risks). Step 5 refines the rule that the lend ends when the cable is pulled.
3. Interrupt rules: callbacks only signal; the worker reads and arms packets itself; one pure core function answers class requests; the screen text is copied under a mutex (The glue, U5).
4. Command ids: a late card result after a reset is dropped. New events: bus reset, new configuration, Bulk-In packet sent, Clear Feature HALT. The eject's CSW goes out before USB is given back (the core, step 6, U2-U5).
5. What reaches the card: a model of the card is checked after every step, with new range rows and mistakes (U3, Test and Coverage Strategy).
6. The thirteen cases and the CBWs that aren't meaningful: the app's choices are written down (Technical Approach, U1, U2).
7. Backup: the backup of 2026-12-17 is recorded, with its manifest. U6 adds a restore drill, a comparison after each step, and the restore steps (Before Building, U6).
8. A read-only lend writes nothing (step 2, U4, U6, owner question 4).
9. Mutation checks: a mistake counts only if it builds and a test then fails; the mistake that can't fail on little-endian processors is replaced; a time budget (Test and Coverage Strategy, U2).
10. Commit checks: a 32-bit check of the core, `make fap` before every commit that touches `flipper-app/`, the hookup in or before the app's first commit, a self-test of the coverage check, `make`'s own time limit from U2, and the merge gap stated (decision 9, U1, U2).
11. ufbt: its output stays under `flipper-app/build/`, which `.gitignore` ignores. The SDK is fetched by its address, and its API version is checked before each build (decision 2, U1).
12. USB identity: the descriptors are core code with tests, the serial number is `000000000001`, the product ID's source is recorded, and INQUIRY serves no vital product data pages (decision 6, names, command table, U2).
13. READ FORMAT CAPACITIES: its source is the coordinator's decision before U3 (command table, technical questions).
14. Clean-room record: the other apps' sources were read for the first version of this plan; Apple's sources wait for the coordinator's word; the firmware's USB class drivers are added to the risk (decision 3, facts, risks, sources).
15. Firmware: the loader and USB library questions move to U1, before U2. Durability and the "not ready" case cite the driver and the storage service, and a card that isn't ready is refused in the first version (U1, step 2, durability).
16. Memory: a budget per item and in all, the SCSI log in debug builds only again, as before the rework, and a floor for the lowest free memory (buffers and memory, U6, risks).
17. Speed: at best about 320 and 220 KB/s in the first version, because card and USB transfers take turns (Overview, options, owner question 9).
18. U6: the manager stopped for ufbt, the app started from the console and from the page, a read-only `dd` after a disk check, the debug build and its log file, and made-up numbers in the replay.
19. Scenarios added: a sanitizer self-test (U1); reset and CBW timing rules (U2); a write that fails part way, VERIFY with BYTCHK, START STOP UNIT with a power condition, other service actions (U3); a failed switch, and texts that fit the screen (U4).
20. Owner questions 5, 6 and 9 updated, and the rework's change to decision 7 recorded in its entry.

### 2026-12-17: our own app, written from scratch, with tests from the start

The owner asked for an app written from scratch and covered by tests from the very beginning, instead of an app that someone else developed. These points changed:

1. Status `active`, and the owner's words added to the origin.
2. Overview and the answer to the owner: the app is our own, written from scratch in `flipper-app/` in this repository, under MIT, with tests from its first commit. The expected speed now comes from the card's own benchmark (S0.4), not from another app.
3. Decisions: 2 keeps the app here under MIT, 3 is the clean-room rule, and 9 (tests from the very beginning) is new. Decisions 5-8 follow: the Back rule, the USB and INQUIRY strings, a careful first device test, and option E not used. Decision 7 no longer asks for a spare card first, or for the device checklist to pass before the main card is lent. The first device test may run on the main card, after a backup, read-only first. That is the biggest change in the owner's risk.
4. Before Building: S0.2 and S0.4 done, and the upload speed added. S1 and S2 dropped; their questions move to U6.
5. Facts 12 and 13 keep only what those apps are. Fact 10 notes the owner's card.
6. Technical Approach: the core and the glue, events and actions, the worker thread, durability, the Back rule, the names and the USB identity. USB goes back before the card is mounted. Multi-block calls go through the SDK.
7. Implementation Units: Phase 1 is now U1-U6, each test-first. The manager's units are renamed M1-M6, and the checklist with the owner is M7.
8. Test and Coverage Strategy: the app's rules from its first commit, plus mutation checks.
9. Risks: rewritten for our own USB and SCSI code.
10. Owner questions: the separate repository (old 8) and the glue's coverage (old 12) are settled by decisions 2 and 9. The rest are renumbered, each with its default.
11. Requirements: SR10 moves the read-only choice to the app's start screen. SR15 is new.
12. Sources: the specifications and the SDK headers. Other apps stay only as products that exist; no code is taken from them.

### 2026-12-17: after the challenge

The draft was checked again against the primary sources. Unit, step and question numbers in this entry are those of that version. These points changed:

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
