# SD Card Reader

A Flipper Zero app that will lend the Flipper's SD card to a Mac over USB, so that Finder shows it like a card reader. It will speak USB Mass Storage: Bulk-Only Transport and the SCSI commands that macOS sends.

It is written from scratch for this project, from the USB and SCSI specifications and the Flipper SDK's public headers, with tests from its first line. It uses no other app's code. Like the rest of the repository, it is under the MIT licence.

## State

The core and the glue are written and tested on the Mac. The app hasn't run on a Flipper yet: that is the plan's U6, and until then it is unproven.

- `core/`: portable C11 that includes no Flipper header and is tested on the Mac. So far it reads and writes the wrappers of Bulk-Only Transport 1.0: the command block wrapper (CBW, sections 5.1 and 6.2) and the command status wrapper (CSW, 5.2).
  - `bot.c`: also the transport of Bulk-Only Transport 1.0 (5.3 and 6): the thirteen cases of 6.7, stalls until the reset recovery (5.3.4, 6.6.1), the class requests Bulk-Only Mass Storage Reset and Get Max LUN (3.1, 3.2), data in packets of 64 bytes (USB 2.0 5.8.3), and a small interface to the command layer in `bot.h`. `descriptors.c`: the USB descriptors and strings (USB 2.0 9.6, BOT 4).
  - `scsi.c`: the command layer (SPC-4, SBC-3): the plan's command table with fixed-format sense data, range checks, read-only mode, writes answered only once the card wrote them, the lock and the eject as notices for the lend, and a log of the last commands for debug builds, one row of the screen each.
  - `fat32.c`: finds the card's FAT32 volume, from block 0 or behind a legacy MBR with one partition, writes the name `Flipper_SD` into its root directory's label entry, and reads its clean-shutdown bit. It follows Microsoft's FAT32 specification 1.03 and UEFI 2.10 section 5.2.1. Its tests build their own card images (`tests/fat_image.c`); none comes from a real card.
  - `lend.c` and `texts.c`: the lending state machine (events in, actions out) and its screen texts, not used on the Flipper yet. The machine runs `fat32.c` for the card's name and its clean-shutdown bit: the module's block reads and its one write, of the label's block, go out as the machine's actions, and use only the block buffer that the caller hands in: reads go into it, and the write comes from it.
  - `reader.c`: the core in one piece, for the glue: it owns the transport with its command layer and the SCSI log, and the lending machine, and routes between them. The glue gives it USB's events, the card's results, the storage and USB answers, the buttons, the polls of the card and USB power, and the clock; it gives back the packets, stalls and card calls to make, the storage and USB steps, the screen to draw at most twice a second, and the exit. It keeps one card call under way at a time, and makes none for a command that a reset ended or for a card that left; it sends a card result to whoever asked for it, gives the lend the command layer's notices for the medium the lend offered only, and drops answers that nobody asked for. `reader_setup` sorts the setup packets for the glue's control callback. `reader.h` also lists what the glue does that the reader can't.
- `flipper/`: the glue, the code that runs only on the Flipper (plan U5). `glue.h` holds the app's state and the plain functions that the tests call.
  - `sd_card_reader.c`: the entry point, which sets the app up, runs the worker and cleans up after it in the order of the firmware notes' exit checklist; the screen, wrapped by FontSecondary's real widths, with the SCSI log's page in a small font of its own; the buttons; and the storage calls, each after a check of the card-detect pin.
  - `worker.c`: the one thread that runs the reader. It waits on its flags for at most 100 ms, the reader's Tick, gives the reader USB's signals in the order `reader.h` sets, the buttons and the polls of the card, USB power and the clock, carries out the actions in order, and feeds each answer back through a queue.
  - `usb.c`: the app's USB mode for the HAL: its interface with the descriptors, the callbacks, which only raise flags, the control callback that answers the class requests, the endpoint calls of the worker in critical sections, and the switch to the mode and back.
  - `card.c`: the raw card calls of `furi_hal_sd`, after a check of the card-detect pin.
- `tests/`: our own small test harness (`check.h`, `run.c`), the tests of the core, the USB recorder (`usb_recorder.c`), a test double of the glue and the host, and the memory card (`mem_card.c`), a test double of the SD card with failing blocks and removal. `mac_session_test.c` runs whole sessions in the order of Apple's published driver; `reader_test.c` runs whole lends through the reader onto the memory card, in a world that plays the glue, the Flipper's storage and USB, and the Mac.
  - `fake_sdk/`: fakes of the SDK's headers that the glue includes, written by hand to the SDK's signatures (decision D10), and `fake_sdk.c`, which plays the Flipper's side: the USB HAL and its library, the card, the storage service, the GUI, threads and their flags, with a clock that moves only when a wait times out or a switch of USB's mode takes its 0.5 s, and two hooks that play the USB interrupt in the middle of the worker's work: right before its next critical section, and during its next card call. `glue_world.c` plays the Mac on top of it. `glue_*_test.c` are the glue's tests.

### How the glue is tested

The glue builds on the Mac against `tests/fake_sdk/`, with the SCSI log of a debug build, and its tests run in `make check` like the core's: with both sanitizers, for coverage, in the 32-bit check and under mutation. Most of its decisions are plain functions that the tests call one at a time: the control callback's answers, the endpoint calls of a session, the card and storage calls, USB's mode, the queue, the wrap of the screen. Tests drive the worker one wake at a time (`world_run`), and whole runs of the app through `sd_card_reader_app`, in which the world plays the Mac at each wait: it enumerates the device, sends commands and their data, takes their data and status, and ejects.

The fakes refuse what the firmware notes forbid and count each refusal, and every test checks that there was none: a blocking call or a call of `furi_hal_usb_*`, the card, storage or the GUI from a callback's context; an endpoint call of the worker outside a critical section, or one that writes more than 64 bytes; a storage call with no card in; a raw card call while the card is mounted; an endpoint configured on top of itself; a flag on a thread that has ended; a screen freed while shown; a wait for a mutex in the GUI thread; a Data-In answer of the control callback that leaves its length at the library's 120; a second file while one is allocated, or a file never freed; a wait other than the 100 ms Tick; and a worker that waits on after its wait failed.

### What only the Flipper can show

The fakes play the SDK as the firmware notes describe it, so the tests prove the glue against those notes and nothing more. Only the Flipper can show: that the Mac enumerates the device and mounts the card; the speed; the real timing of USB's callbacks and of the HAL's watchdog; whether a pulled cable comes as a suspend; how long a failing card blocks its calls; that the storage service mounts the card back after the lend; that every screen reads well and the log's page is legible; and the free memory with the app running. The plan's U6 lists these, one checklist line for each path of the glue.

## Test

You need the Xcode Command Line Tools: `xcode-select --install`. On macOS 26 with Xcode 17, you also need Homebrew's LLVM for the sanitizers: `brew install llvm`

| Command | Does |
|---|---|
| `make -C flipper-app test` | Builds the core and its tests, and the glue with its tests against the fakes of the SDK, with `-std=c11 -Wall -Wextra -Werror -Wundef -Wdouble-promotion` and both AddressSanitizer and UndefinedBehaviorSanitizer, and runs them. First it checks that the harness reports failures and fails, and that a run without tests fails. It shows the first 20 failed checks and counts all. It stops a test program after 20 seconds, and fails unless the program ends with exit code 0 and its last line is the runner's count of passed tests. |
| `make -C flipper-app coverage` | Builds and runs all the tests again with coverage, in one program, and fails unless they run every line, function, region and branch of each file in `core/` and `flipper/`. Nothing is left out of it. `build/coverage/core.txt` shows what they miss. It refuses folders in `core/` and `flipper/`, which neither the tests nor the app would build. |
| `make -C flipper-app arm` | Compiles the core, and the glue against the fakes of the SDK, for the Flipper's 32-bit Cortex-M4 (`--target=thumbv7em-none-eabi -ffreestanding`, syntax only, with `-Wconversion -Wsign-conversion`), so that a change that breaks the 32-bit build fails without ufbt. `tests/arm/string.h` stands in for the C library. It first checks that it refuses `tests/arm_sample.c`, which narrows a 64-bit value to a 32-bit `size_t`. |
| `make -C flipper-app mutants` | Plants each deliberate mistake of `tests/mutants/`, one patch each, in a copy of the core, the glue and the tests under `build/mutants/`, builds it without sanitizers and runs the tests, four at a time. A patch named `glue-*` builds the glue with its tests and fakes, any other the core with its tests. It fails unless every mistake builds and a test then fails: a mistake that survives, a patch that no longer applies and one that stops the build all fail it, and the patch is then rewritten. It first checks that it tells these apart on the sample app in `tests/mutant_samples/`. |
| `make -C flipper-app check` | All four. The commit checks run this whenever the committed tree has a `flipper-app` folder. They refuse a commit whose `flipper-app` has no Makefile, or has a `GNUmakefile` or `makefile` in any case, which make may read instead. |
| `make -C flipper-app clean` | Removes `build/`, where all output goes. |

Write each test before its code, and watch it fail first. Code that no test can reach is removed, not left out of the coverage.

### Which compiler

Xcode 17's AddressSanitizer hangs before `main` on macOS 26. So `make test` takes both sanitizers from the first of two compilers whose own work: `CC_SANITIZE`, Xcode's clang, then `CC_LLVM`, Homebrew's LLVM clang, which it finds with `brew --prefix llvm`. To decide, it builds two probes with both sanitizers and runs them, with 5 seconds for each step. `tests/asan_probe.c` reads one byte past an array, and `tests/ubsan_probe.c` adds 1 to the largest int. A compiler counts only if AddressSanitizer reports the read, UndefinedBehaviorSanitizer reports the overflow, and each report stops its probe with a failure. `make test` says which compiler it took. With neither, it fails, runs no test, and says to install Homebrew's LLVM: `brew install llvm`.

The Makefile sets the sanitizers' options itself: `ASAN_OPTIONS` and `UBSAN_OPTIONS` to `abort_on_error=1:halt_on_error=1`, and `LSAN_OPTIONS` to nothing. So a report stops the program and fails the run, whatever your own options say.

The coverage uses Xcode's clang, `CC`. Only that compiler's own `llvm-profdata` and `llvm-cov` read the coverage, because another version could misread it. `make coverage` takes them from the folder that `$(CC) --version` names as `InstalledDir`, never from `PATH`, and fails if they aren't there.

The commit checks give make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables. Your other settings can change what make, the compilers and the sanitizers do: `MAKEFLAGS=n` runs nothing, and `CCC_OVERRIDE_OPTIONS` changes every call of clang. When you run `make check` yourself, it still reads them, and so do the compilers' own configuration files.

## Build

`make -C flipper-app fap` builds `build/fap/dist/sd_card_reader.fap` with ufbt, against the SDK of firmware 1.5.1 for the f7, API 88.2. It refuses another SDK and says how to get the right one. It neither installs nor starts the app. `make -C flipper-app fap LOG=1` makes the debug build, which keeps a log of the last 256 SCSI commands in memory and shows it on the screen after the card is back. [docs/development.md](../docs/development.md#the-flipper-apps-c-code) says how to install ufbt.

The commit checks don't build the app, because ufbt and its SDK aren't always installed. So run `make -C flipper-app fap` yourself before every commit that touches `flipper-app/`: the SDK compiles the core with its own flags too.
