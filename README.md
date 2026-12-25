# Flipper Manager

Flipper Manager shows the live screen of a Flipper Zero in your browser and lets you use the Flipper from your Mac. Connect it with a USB cable, and you can press its buttons with the mouse or the keyboard, see its firmware, battery and SD card, and open the apps on its SD card. With the SD Card Reader app that comes with it, the Flipper's SD card shows up in Finder as **Flipper_SD**, so you can copy files to it and from it. With the Set My Watch app, the Flipper sends your Mac's time to a [radio-controlled watch](docs/setup.md#set-a-radio-controlled-watch). With Signal Scanner, an early build, it records what sends around it, and the page [explains every signal](docs/signals.md). The manager asks before it closes an app that is open. It is one Go program with the page built in, and nothing leaves your Mac.

![Flipper Manager in a browser: the Flipper's name, firmware, battery and SD card at the top, the app list on the left, and the Flipper's main menu on the live screen with its six buttons below](docs/images/main.png)

<img src="docs/images/apps.png" width="352" alt="The app list, by folder on the SD card, with Infrared open. Bad USB and U2F are greyed out because they need the USB connection.">

![The question before switching apps: "Close Infrared? Infrared is open on the Flipper. Anything you haven't saved there will be lost." with the buttons Cancel and "Close it and continue"](docs/images/switch.png)

![A recorded signal on the page: "Nexus-TH, 21.5 °C, 45%, weather sensor, heard at 10:51:37". Below it, each value with what it means, an explanation, and links](docs/images/signals.png)

![The page without a Flipper: "No Flipper found. Connect it with a data cable and unlock it. If an app such as Remote (USB) is open on it, close that app."](docs/images/error.png)

The screenshots show the simulated Flipper that the tests use.

## Platform

- **Mac:** with Apple silicon. Intel Macs aren't supported.
- **macOS:** tested on macOS 26 Tahoe. Homebrew officially supports macOS 15 Sequoia or later, and the Go and Node.js it installs today (Go 1.27 and Node.js 26) need macOS 13.5 Ventura or later.
- **Flipper Zero:** with an SD card, over USB, one Flipper at a time. Bluetooth isn't supported. Tested with firmware 1.5.1. Newer firmware should work, but hasn't been tested. Older firmware doesn't work.
- **Browser:** tested in Chromium and in WebKit, the engine of Safari, with Playwright 1.65. Firefox hasn't been tested.

## Install and run

You need [Homebrew](https://brew.sh) and Apple's Command Line Tools, whose C compiler the build uses. If you don't have the Command Line Tools, install them with `xcode-select --install`. Then build the manager:

```sh
brew install go node
git clone https://github.com/battle-slug/flipper-manager.git
cd flipper-manager
npm ci --prefix web --ignore-scripts
npm run build --prefix web
go build -trimpath -buildvcs=false -o bin/flipper-manager ./cmd/flipper-manager
```

The build needs Go 1.26.12 or newer, as `go.mod` says. After every change to the code, run the last three commands again.

To start it:

1. Quit qFlipper if it's open.
2. Connect the Flipper with a USB cable that carries data, and unlock it.
3. Run `bin/flipper-manager` in the `flipper-manager` folder.

Your browser opens `http://127.0.0.1:47800`, and the Flipper's screen appears after about a second. If another program uses that port, choose another one: `bin/flipper-manager --port 47801`.

To stop it, press Control-C in its Terminal window, or close the window. The app that is open on the Flipper stays open. Stop the manager before you update the Flipper's firmware.

[docs/setup.md](docs/setup.md) explains the first start on a Mac laptop, firmware updates, how to [see the SD card in Finder](docs/setup.md#see-the-sd-card-in-finder) and [what sends around you](docs/setup.md#see-what-sends-around-you), and what to do when the page shows a problem. [docs/signals.md](docs/signals.md) is the guide to the recorded signals: how to read them, and how to find out more about an unknown one.

## Limits

Some Flipper apps need the USB connection for themselves:

- **GPIO:** its USB-UART bridge only works with the manager stopped. Everything else in GPIO works.
- **Bad USB** and **U2F** can't be opened from the page. Use them on the Flipper with the manager stopped.
- **Remote (USB)** takes over the USB connection. The page asks before it opens this app, loses the Flipper while it is open, and connects again when you close it on the Flipper.

### NFC

NFC opens from the page, but it needs more of the Flipper's working memory than any other app that comes with it: about 106 KB in one piece, more than half of all of it. Right after a restart, the Flipper has about 134 KB free, and NFC opens in under a second.

After hours of use, the free memory can be split into smaller pieces. Then NFC can't start, and the page says: "The Flipper doesn't have enough working memory to open NFC." To fix it, restart the Flipper. On the Flipper itself, either hold Left and Back for 5 seconds, or choose Settings → Power → Reboot → Reboot Flipper. After that, NFC opens again.

The live screen needs memory too. NFC may open but leave less than 24 KB free, or no free piece of 4 KB. Then the manager closes NFC again and shows the same message, because the Flipper restarts when it runs out of memory. With NFC open and the manager connected, about 23 KB normally stays free.

Reading cards with the manager connected hasn't been tested yet. On older firmware, NFC [ran out of memory while reading a card](https://github.com/flipperdevices/flipperzero-firmware/issues/4249) while a computer showed its screen. If the Flipper restarts while it reads a card, stop the manager and read the card on the Flipper.

## Privacy and security

Everything stays on your Mac: the manager sends nothing to the internet and saves nothing. It listens only on 127.0.0.1 and checks where each request comes from, so other computers and websites can neither see nor control your Flipper. The links that explain a signal open a web page only when you click them, and carry no number or value from a recording.

## Development

Install the tools, then switch on the commit checks. Repeat the last two commands in every new copy of the repository:

```sh
brew install go gitleaks node
npm ci --prefix web --ignore-scripts
go run ./cmd/gate install
```

Commit with `TZ=UTC git commit`, so that commits don't show your time zone. Before every commit, the checks refuse private data, keys, unformatted Go code, `go vet` problems, type errors in the page, failing tests, data races, and tests that run less than 98% of a Go package or of the page. Before every push, they check everything the push sends, including older commits, their messages and the names of branches and tags.

Run the tests yourself:

```sh
go test -race ./...                 # the program
npm test --prefix web               # the page
npm run test:browser --prefix web   # the whole program in Chromium and WebKit
```

The browser tests run the manager with a simulated Flipper. The commit checks leave them out, so run them after every change. They need the browsers once: `web/node_modules/.bin/playwright install chromium webkit`.

To work on the page without a Flipper, build it with `npm run build --prefix web`, then run `go run ./cmd/devfake`. It starts the manager with the simulated Flipper and prints the address. If the real manager is running, stop it first or add `--port 47801`. Type commands such as `open Sub-GHz` or `plug off` to change that Flipper.

See [docs/development.md](docs/development.md) for the rules, and [docs/protocol.md](docs/protocol.md) for the messages between the page and the manager.

## Licence

MIT, see [LICENSE](LICENSE). You can use the code for anything, as long as copies keep the copyright and licence notice, which names this project.

The licence doesn't cover these parts, which come from Flipper Devices Inc.:

- `proto/`, copied unchanged from [flipperzero-protobuf](https://github.com/flipperdevices/flipperzero-protobuf), and the Go code generated from it in `internal/flipperpb/`. That repository has no licence, so these files keep their owner's copyright. See [proto/README.md](proto/README.md).
- The recordings of Flipper Zero firmware 1.5.1 in `testdata/`, `internal/fakeflipper/frames/` and `internal/fakeflipper/recorded/`, and the Flipper's menu in the first screenshot. The [firmware](https://github.com/flipperdevices/flipperzero-firmware) is GPL-3.0.

Flipper Manager isn't affiliated with Flipper Devices Inc.
