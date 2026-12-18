# Set up Flipper Manager

Flipper Manager shows your Flipper Zero's screen in the browser and lets you press its buttons and open its apps.

## What you need

- A Mac with Apple silicon
- A Flipper Zero with an SD card and firmware 1.5.1. Newer firmware should work, but hasn't been tested. Older firmware doesn't work
- A USB cable that carries data. Some cables only charge

## Build it

You do this once, and again after every change to the code. Run these in the folder of this project:

```sh
brew install go node
npm ci --prefix web --ignore-scripts
npm run build --prefix web
go build -trimpath -buildvcs=false -o bin/flipper-manager ./cmd/flipper-manager
```

## Start it

1. Quit qFlipper if it's open.
2. Connect the Flipper and unlock it.
3. Run `bin/flipper-manager`.

Your browser opens the page at `http://127.0.0.1:47800`, and the Flipper's screen appears after about a second.

The first time, a Mac laptop asks whether the accessory may connect. Choose **Allow**. If you missed the question, unplug the Flipper, unlock your Mac and plug it back in. The setting is in System Settings → Privacy & Security → Accessories.

To stop, press Control-C in the Terminal window or close it. The app that is open on the Flipper stays open.

## Update the Flipper's firmware

**Stop the manager before every update**, whichever updater you use. Two programs on the same port can disturb the update.

1. Press Control-C in the manager's Terminal window.
2. Update with qFlipper.
3. Quit qFlipper and start the manager again.

## If something doesn't work

| The page says | What to do |
|---|---|
| No Flipper found | Connect it with a data cable and unlock it. If Remote (USB), Bad USB or U2F is open on it, close that app |
| qFlipper is open | Quit qFlipper. The page then connects by itself |
| Another program is using the Flipper | Quit that program, such as a Terminal window with a serial connection, or a browser tab with another Flipper tool |
| The Flipper isn't answering | Unlock it if it's locked, and press a button if it shows a message. If the page doesn't connect a few seconds later, unplug the Flipper and plug it back in |
| The Flipper is locked | Press Back three times quickly on the live screen |
| The Flipper doesn't have enough working memory | Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds, or choose Settings → Power → Reboot → Reboot Flipper. Then open the app again. Large apps such as NFC need a lot of working memory at once, and after hours of use the Flipper may not have it |
| Firmware is too old | Update it as described above |

If the manager says that another program uses its port, start it with another number: `bin/flipper-manager --port 47801`.

## What doesn't work from the browser

Some apps need the USB connection for themselves:

- **Bad USB** and **U2F:** use them on the Flipper with the manager stopped.
- **Remote (USB):** the page loses the Flipper while this app is open, and connects again when you close it on the Flipper.
- **GPIO:** its USB-UART bridge only works with the manager stopped. Everything else in this app works.

## Privacy

Everything stays on this Mac. The manager sends nothing to the internet and saves nothing. Other computers can't open the page, and websites can't use it.
