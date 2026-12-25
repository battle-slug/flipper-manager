# Working on Flipper Manager

## Before your first commit

1. Install the tools: `brew install go gitleaks node`, and Apple's compiler: `xcode-select --install`. On macOS 26 with Xcode 17, also Homebrew's LLVM, for [the sanitizers](#the-flipper-apps): `brew install llvm`
2. Install the page's tools: `npm ci --prefix web --ignore-scripts`
3. Switch the checks on: `go run ./cmd/gate install`
4. Add [your own private words](#your-own-private-words) to the list that step 3 names.
5. Commit with `TZ=UTC git commit`, so that commits don't show your time zone.

Git doesn't copy steps 2 to 4 with the repository, so repeat them in every new copy. Repeat step 3 after every change in `internal/gate`, on a branch that has it. `go test -count=1 -run ChecksAreOn ./internal/gate` fails while the checks are off.

Step 3 puts the hooks and a copy of the program into Git's own folder for hooks in `.git`, so that they also run in a second work folder, on a branch without code and after the folder is moved. It switches signing off for this repository, because a signature shows whose key made it.

## What is checked when

| When | Refused |
|---|---|
| Before a commit | Private data or keys in any file or file name, another identity than the one below, a local time zone, files such as `.env`, logs, keys and saved cards, and binary files other than recordings in the test data and [plain pictures](#pictures) |
| Before a commit | Go code that isn't formatted, `go vet` problems, type errors in the page, failing tests, data races, and tests that run less than 98% of a Go package or of the page |
| Before a commit | In each of the [Flipper apps](#the-flipper-apps): failing tests, errors that the sanitizers find, any line, function, region or branch of its `core/` and `flipper/` that the tests don't run, and a Mac without a compiler whose AddressSanitizer and UndefinedBehaviorSanitizer work |
| Before a commit | A Flipper app that the checks would miss, and anything else that [`flipper-apps/` may not hold](../flipper-apps/README.md) |
| Before a commit | Changes to the checks' own code that aren't staged: in `cmd/gate`, `internal/gate`, `go.mod` and `go.sum`, new files included. Git runs that code from your folder, so the commit would be checked with code that it doesn't hold |
| On the commit message | Private data and keys |
| Before a push | Private data, keys and other identities in everything that the push sends, including older commits, messages, and the names of branches and tags |

The check before a commit reads exactly what is staged. Git doesn't run it for `git merge` and `git pull` without conflicts, `git rebase`, `git cherry-pick`, `git revert`, `git am`, `git tag` and `git stash`. What these make is checked only at the push, and a stash never leaves your Mac.

Private data means names, logins, home folders, computer names, time zones, email and network addresses, serial numbers and hardware IDs. The checks ask your Mac for its own values every time, so none of them is written in the code. A refusal names the place and the kind of data, never the data itself.

The only identity allowed is the GitHub user name that made the first commit, with GitHub's no-reply address. Merge pull requests on your Mac and push the result: GitHub's merge button signs its commits and gives them your browser's time zone.

To check everything that the repository has ever held, run `go run ./cmd/gate history`.

## Tests in real browsers

`npm run test:browser --prefix web` runs the whole program with a simulated Flipper in Chromium and in WebKit, the engine of Safari. It takes about half a minute. The checks before a commit leave it out, so run it yourself after every change to the program.

Every Mac needs the browsers once: `web/node_modules/.bin/playwright install chromium webkit`

The tests are in `web/browser`. They change the simulated Flipper with the commands in `cmd/devfake/control.go`.

## The Flipper apps

Every Flipper app has a folder of its own in `flipper-apps`, named after its appid. [The README there](../flipper-apps/README.md) lists the apps and says what that folder may hold. The apps are written in C, and each has a README that says what it is and what its make targets do. They need:

- Apple's compiler: the Xcode Command Line Tools, `xcode-select --install`. They bring clang, make, `llvm-profdata` and `llvm-cov`.
- Homebrew's LLVM, for the sanitizers where Xcode's AddressSanitizer doesn't work, as on macOS 26 with Xcode 17: `brew install llvm`
- ufbt, Flipper's build tool, only to build an app: `brew install pipx && pipx install ufbt`. Or with pip, in a virtual environment: `python3 -m venv <folder>`, `<folder>/bin/pip install ufbt`, and `<folder>/bin` on your PATH.
- The SDK that the apps are built against, firmware 1.5.1 for the f7, API 88.2: `ufbt update --hw-target f7 --url https://update.flipperzero.one/builds/firmware/1.5.1/flipper-z-f7-sdk-1.5.1.zip`. ufbt remembers the address, so a later `ufbt update` fetches the same SDK. `make -C flipper-apps/sd_card_reader fap` refuses any other.

| Command | Does |
|---|---|
| `make -C flipper-apps/sd_card_reader check` | Runs the tests built with AddressSanitizer and UndefinedBehaviorSanitizer together, then again for coverage, which must reach every line, function, region and branch of the app's `core/` and `flipper/`. Then it checks the 32-bit build, and that the tests catch every deliberate mistake |
| `make -C flipper-apps/sd_card_reader fap` | Builds `flipper-apps/sd_card_reader/build/fap/dist/sd_card_reader.fap`. It never installs or starts the app |
| `make -C flipper-apps/sd_card_reader clean` | Removes `flipper-apps/sd_card_reader/build`, where all output goes |

The checks before a commit run `make check` for every app on the staged copy. The apps take turns, in the order of their names, because the tests of one use every core. Each app has 5 minutes, and the checks print how long it took. An app should finish in 2.5 minutes. SD Card Reader still takes about 3. After its 5 minutes, or when you press Ctrl-C, the checks stop make and all that it started.

The checks refuse the commit if an app's folder has no Makefile, or has a `GNUmakefile` or `makefile` in any case. make may read one of those instead of the Makefile, and a Mac's disk keeps only one of two names that differ only in case, so the checks go by the names in Git. They give make only `PATH`, `HOME`, `TMPDIR`, `DEVELOPER_DIR`, `LANG` and the `LC_` variables, because your other settings, such as `MAKEFLAGS`, `LSAN_OPTIONS` or `CCC_OVERRIDE_OPTIONS`, can change what make, the compilers and the sanitizers do. They don't build the apps, because ufbt and its SDK aren't on every Mac. So run `make fap` in an app's folder yourself before every commit that touches it: the SDK compiles the core with its own flags too.

Xcode 17's AddressSanitizer hangs before `main` on macOS 26. So `make check` takes both sanitizers from Xcode's clang only where they work, and otherwise from Homebrew's LLVM clang, which it finds with `brew --prefix llvm`. To decide, it builds two small programs with both sanitizers and runs them, with 5 seconds for each step: one reads past an array, the other adds 1 to the largest int. A compiler counts only if each sanitizer reports its error and stops the program. If neither compiler counts, `make check` fails, and so does every commit, with the message to install Homebrew's LLVM: `brew install llvm`. The Makefile sets the sanitizers' options itself, so that a report always fails the run. The coverage keeps Xcode's clang, and the `llvm-profdata` and `llvm-cov` in that compiler's own folder read it. [SD Card Reader's README](../flipper-apps/sd_card_reader/README.md#which-compiler) has the details.

## The signals

How a signal gets from the air to the page:

| Step | Where |
|---|---|
| Signal Scanner visits the bands, stops at a signal, tells AM from FM, and finds its end | `core/listen.c` of [the app](../flipper-apps/signal_scanner/README.md#how-it-works), with the calls to the radio in `flipper/radio.c` |
| It writes the recordings and tables | `core/recording.c`, `core/report.c`, `flipper/files.c` |
| The manager reads these files over USB, in turns with the keys and the picture | `internal/session`, `internal/device` |
| It remembers what it has read, and reads only what is new | `library.go` and `tables.go` in `internal/signals` |
| It takes splinters of noise out of a weak signal, and looks for packets and their pattern | `recording.go`, `shape.go` |
| It reads the message: KeeLoq by itself, everything else with rtl_433 | `keeloq.go`, `decoder.go` |
| It answers the page | `internal/web/signals.go`, see [the protocol](protocol.md) |
| The page explains it | `web/src`: `signals.ts` asks and `views.ts` lays out, `devices.ts`, `values.ts`, `kinds.ts` and `facts.ts` explain, `pulses.ts` draws |

`cmd/signals` uses the same code for a folder on your Mac.

| To change | Go to |
|---|---|
| What the page says about a value, such as the temperature | `web/src/values.ts`. A value that isn't there appears under rtl_433's name for it |
| The kinds of devices | `web/src/kinds.ts`. The first kind whose words fit counts |
| What the page says about a band, the strength or the pattern | `web/src/facts.ts` |
| A link | `web/src/links.ts`. Open it once before you commit it. Never put anything from a recording into a link |
| The version of rtl_433 that the links lead to | `web/src/decoders.ts`. It names the source file that knows each model, so change the version and the list together |
| The bands | `listen_bands` in `core/listen.c`, the columns in `core/report.c` and `internal/signals/tables.go`, and `web/src/facts.ts` |

For a device that rtl_433 doesn't know, write a reader such as `internal/signals/keeloq.go`, and call it in `library.go`. Work from the maker's papers. rtl_433 is under the GPL, and this project isn't, so copy nothing from it.

**Never test with your own recordings.** They hold what your neighbours' devices send. `internal/fakesignals` makes signals up and stands in for rtl_433, and `tests/street.c` does the same for the app. To see made-up signals on the page, start `go run ./cmd/devfake` and type `evening`, which records two folders full. Or type `listen`, and then `hear` with `thermometer`, `remote`, `garage`, `door`, `tyre`, `station`, `hiss` or `nothing`. `rtl_433 off` shows the page without rtl_433.

### What the Flipper's receiver really does

All of this was measured on a Flipper with firmware 1.5.1, and each point has once led to a mistake. The made-up receivers do the same, so that a test fails if the code forgets it.

- **The strength is slow in AM.** After its start, the receiver gives it right once. Then it follows the signal within about 10 ms, so it doesn't show the gaps between pulses. With the setting for FM it follows every pulse.
- **Some remote controls begin with a carrier** of about 10 ms. That has no gaps, so it looks like FM.
- **All lengths have steps:** 33 µs in AM, and 6.5 µs in FM as the app sets it. Noise has them too. So in AM, a pattern with a step under 40 µs is the receiver's and not a sender's.
- **A weak signal in AM is full of splinters** shorter than 150 µs. With them, rtl_433 finds nothing, or a message that nobody has sent.
- **A long signal raises the silence of its band.** Without a way back, the band stays deaf to weaker senders.
- **The firmware makes everybody wait for a file that is open.** So the app opens its tables only to add lines.
- **rtl_433 knows KeeLoq only after 12 pulses,** and some remote controls begin with 10. It reports the packets of some devices one by one, and those of others as one message.

## Your own private words

Your Mac can't know every word that is private to you. Add the others to `.git/info/private-terms`, one per line, and remarks on lines of their own that start with `#`. Git never commits that file. These belong there:

- the name of your Flipper, if it isn't always connected
- first names, also those of your family and friends
- phone numbers and postal addresses
- the names of your Wi-Fi networks
- every word with an accent, in both written forms

A Mac can store `é` as one letter, or as `e` and an accent. Both look the same. This adds the second form of every word on the list:

```sh
more=$(iconv -f UTF-8 -t UTF-8-MAC .git/info/private-terms) && { echo; echo "$more"; } >> .git/info/private-terms
```

## Made-up examples that are accepted

| Kind | Accepted |
|---|---|
| Flipper | the name `Testname`, a hardware ID or Bluetooth address of zeros |
| Home folder | `/Users/you`, `/home/you`, `C:\Users\you`, `/Users/Shared` |
| Email address | any name at `example.com`, `example.net` or `example.org`, or at a server ending in `.example`, `.invalid` or `.test` |
| Network address | `127.0.0.1`, and those starting with `192.0.2.`, `198.51.100.`, `203.0.113.` or `2001:db8:` |
| Hardware address | those starting with `00:00:5e:00:53:` |
| Time | in UTC, ending in `Z`, `+00:00` or `+0000` |

A test that needs an example which must be refused puts it together from parts, as `internal/gate/scan_test.go` does.

## Pictures

Pictures for the README go in `docs/images`, named `<name>.png`. Before a commit, before a push and in the history check, the checks accept a picture only if

- it is a PNG file of at most 512 KB and 32 million pixels
- it has only the chunks IHDR, PLTE, tRNS, sRGB, gAMA, IDAT and IEND, with IHDR first and right checksums
- PLTE and tRNS come only with a palette, and sRGB and gAMA only with the values for sRGB colours
- nothing comes after IEND, or after the compressed pixels in IDAT
- Go's `image/png` can read it
- its pixels use every colour of its palette, and the fully transparent ones are black

They don't read a picture as text, because compressed pixels can spell any word by chance. Other binary files are refused, also a picture in another folder or named `.PNG`.

Screenshot tools add chunks with the time, the software or the colour profile of your screen. A refusal names such a chunk. `pngquant --strip` removes them, but gives fully transparent pixels a colour, which is refused. Re-encoding with Go makes them black: read it with `png.Decode`, draw it into an `image.RGBA` with `draw.Draw`, and write that with `png.Encode`. `exiftool -all=` and `sips` leave or add chunks that are refused.

The checks can't see

- what a picture shows, so look at every picture at full size before you commit it
- text in colours that nobody reads as text, such as a strip of grey whose shades are letters, or in colours that are nearly transparent
- data in the way the pixels are stored: in the filters and the compression, in the sizes of the IDAT chunks, and in the bits after the last pixel of a row with 1, 2 or 4 bits per pixel

So they catch mistakes, but not a picture that was made to hide something. Commit only pictures whose making you know, such as screens of the made-up Flipper.

## Rules

- Write the test first, watch it fail, then write the code.
- Use made-up data, never your own.
- Look at every picture and recorded screen before you commit it. The checks can't see a name in a picture.
- Never use `--no-verify` to get past a check. If a check is wrong, fix it in `internal/gate`, with a test.
