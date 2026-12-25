# Flipper apps

The apps of this project that run on the Flipper. Each has a folder of its own:

| Folder | App |
|---|---|
| [`sd_card_reader/`](sd_card_reader/README.md) | SD Card Reader lends the Flipper's SD card to your Mac over USB |
| [`set_my_watch/`](set_my_watch/README.md) | Set My Watch sends the US time signal to a radio-controlled watch |
| [`signal_scanner/`](signal_scanner/README.md) | Signal Scanner listens to what sends around the Flipper. So far an early build that records |

## What this folder may hold

The checks before a commit run `make check` in every app's folder. So that no app gets past them, they refuse a commit in which this folder holds anything else than:

- **A folder for each app.** Its name is the app's appid, in `a-z`, `0-9` and `_`. It holds at least:
  - `application.fam`, in these small letters, with the folder's name as `appid`. ufbt runs this file as a Python program, so the checks accept only plain lines in it, such as `name="SD Card Reader",`, and refuse any line they don't know.
  - `Makefile`, whose target `check` runs all the app's tests. A `GNUmakefile` or `makefile`, in any case, is refused, because make may read it instead.
- **One file beside them:** this `README.md`.

Symlinks and submodules are refused at any depth, because the commit doesn't hold what they lead to. So are two names that differ only in case, because a Mac's disk keeps only one of them. An `application.fam` anywhere else in the repository is refused too.

[The development guide](../docs/development.md#the-flipper-apps) says which tools the apps need and how the checks run their tests.
