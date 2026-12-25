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

## See the SD card in Finder

SD Card Reader, an app that comes with this project, lends the Flipper's SD card to your Mac. Finder then shows the card like a USB stick, and you can copy files to it and from it.

### Install SD Card Reader

You do this once, and again after every update of the Flipper's firmware, because the app runs only on the firmware it was built for. You need ufbt and the SDK it builds with, as [the development guide](development.md#the-flipper-apps) says.

1. Build it: `make -C flipper-apps/sd_card_reader fap`
2. Stop the manager, because ufbt uses the Flipper's USB connection.
3. Install it: `cd flipper-apps/sd_card_reader/build/fap && ufbt launch`. ufbt puts it on the Flipper's SD card, under Apps → USB, and opens it. Press Back on the Flipper to close it.
4. Start the manager again. The page now offers **Show SD card in Finder**.

SD Card Reader is built for firmware 1.5.1. After a firmware update, build it for the new firmware and install it again, as above. Until then the page says that it doesn't match the Flipper's firmware.

### Lend the card

1. Choose **Show SD card in Finder** on the page. The page asks first, because the live screen and the Flipper's apps stop until you eject the card: the apps live on it.
2. Choose **Show it**. About 20 seconds later Finder shows the card as **Flipper_SD**, and the page offers **Open in Finder** and **Eject**. The wait is macOS reading the card's whole file table before it shows the card: on a 32 GB card that takes about 18 seconds.
3. When you're done, **eject the card before you unplug the Flipper**: in Finder, or with **Eject** on the page. The Flipper takes its card back, and the page connects again by itself and lists your apps.

The first time, a Mac laptop may ask whether to allow the accessory. Choose **Allow**.

You can also open SD Card Reader on the Flipper, under Apps → USB, or from the page's list. Its screen asks whether to show the card on the computer: press OK. There you can also choose to lend it read-only, so that your Mac can read the card but change nothing on it. The page shows the card as soon as your Mac does. This works without the manager too.

### Good to know

- **It's slow.** At best, reading 100 MB takes about 5 minutes, and writing it 7 to 8. For large copies and backups, put the card in your Mac's SD slot, with an adapter, or in a USB card reader.
- **Never erase or initialize the card on your Mac.** If macOS says that it can't read the card, choose **Eject**.
- **Give files plain names:** English letters, digits, spaces, hyphens and underscores. The Flipper shows other characters wrongly, and the manager can't see some of those files.
- **Empty the Trash before you eject**, or delete files at once with Option-Command-Delete. Files in the Trash can stay on the card, in a hidden folder, and keep their space.
- **macOS adds hidden files** to the card, such as `.fseventsd`, `.Spotlight-V100`, `.Trashes`, `.DS_Store`, and a `._` file next to each file you copy. They do no harm. To delete the `._` files before you eject, run `dot_clean -m /Volumes/Flipper_SD`.
- **Your Mac sees the hidden folder `.int`**, where the Flipper keeps its settings and Bluetooth keys. Finder hides it. Leave it as it is.
- **The card's name:** SD Card Reader names the card Flipper_SD the first time it lends it read-write. Until then Finder shows the card's old name, often NO NAME. A read-only lend writes nothing to the card, not even its name. On a card whose layout it doesn't know, the app leaves the name as it is and says so on its screen.
- **If the Flipper says that your Mac didn't finish with the card,** for example because you unplugged it without ejecting, lend the card to your Mac again and eject it. macOS checks the card before Finder shows it.

| The page says | What to do |
|---|---|
| The SD Card Reader app isn't on the Flipper's SD card | Install it as described above |
| SD Card Reader doesn't match the Flipper's firmware | Build it for the firmware on your Flipper and install it again, as described above |
| The Flipper didn't hand over its SD card | Its screen says why. Press Back there, then try again |
| SD Card Reader is already open on the Flipper | If its screen asks whether to show the card on the computer, press OK there. If not, press Back there, then try again |
| Your Mac hasn't shown the card yet | If your Mac asks whether to allow the accessory, choose Allow. If not, press Back on the Flipper |
| Your Mac has the card but doesn't show its files | If your Mac says that it can't read the card, choose Eject, never Initialize |
| Your Mac can't eject the card while a program uses a file on it | Close that file, then try again |
| The card left Finder without being ejected | Plug the Flipper in again. If the card shows up in Finder, eject it there |

## Set a radio-controlled watch

Set My Watch, an app that comes with this project, sends the time to a watch as the US time signal (WWVB) does. The time comes from your Mac.

1. Install the app once, and again after every update of the Flipper's firmware. Stop the manager, build it with `make -C flipper-apps/set_my_watch fap`, and install it with `cd flipper-apps/set_my_watch/build/fap && ufbt launch`. ufbt puts it on the Flipper's SD card, under Apps → Tools, and opens it. Press Back on the Flipper to close it, then start the manager again. This needs ufbt, as [the development guide](development.md#the-flipper-apps) says.
2. Choose **Set my watch** on the page. This sets the Flipper's clock to your Mac's time and opens the app on the Flipper.
3. Check the time on the Flipper. The last row says for how many minutes it will send. Left and Right change that.
4. Lay the Flipper flat, and stand the watch on its side about 25 cm from it, with 3 or 9 o'clock up. Keep both away from metal. Press OK on the Flipper, or on the page, to start sending.
5. Start a receive on the watch. The Flipper shows which buttons to press on a Casio GW-9400J, and what the watch says if it worked. For another watch, see its manual. The Flipper stops by itself when the minutes are over, or at once when you press Back. If the watch hears nothing, [the app's page](../flipper-apps/set_my_watch/README.md#about-the-watch) says what to try.

## See what sends around you

Signal Scanner, an app that comes with this project, listens on six radio bands and records what it hears, such as weather sensors and remote controls. It never sends. The app is an early build: it names nothing by itself, but the page does.

1. Install the app once, and again after every update of the Flipper's firmware. Stop the manager, build it with `make -C flipper-apps/signal_scanner fap`, and install it with `cd flipper-apps/signal_scanner/build/fap && ufbt launch`. ufbt puts it on the Flipper's SD card, under Apps → Sub-GHz, and opens it. Press Back on the Flipper to close it, then start the manager again. This needs ufbt, as [the development guide](development.md#the-flipper-apps) says.
2. To get names and values, install [rtl_433](https://github.com/merbanan/rtl_433) once: `brew install rtl_433`. This free program knows several hundred kinds of devices. The manager gives it the recordings on your Mac, and rtl_433 sends nothing either. Without it, the page shows everything else. The remote controls that many garages and gates have, those with a KeeLoq chip, the manager reads itself.
3. Open Signal Scanner, on the page or on the Flipper. It listens and records until you press Back. The battery doesn't charge meanwhile, and nothing else can use the Flipper's radio.
4. Look below the Flipper's screen, under **Signals**. Every start of the app has a folder there, and an open folder grows while the app listens. A signal opens with all that is known about it: what the device says, a picture of the pulses, and what each number means, with links for further research.

Many signals stay unknown: noise, parts of a longer message, and devices whose makers keep secret how they send. Then the page says which devices usually send like that. This is a guess.

[The guide to the signals](signals.md) explains the page row by row. It also says how to find out more about an unknown signal, what the app can't hear, and what to do if something doesn't work.

**Keep the recordings to yourself.** They hold what your neighbours' devices send, too.

## What doesn't work from the browser

Some apps need the USB connection for themselves:

- **Bad USB** and **U2F:** use them on the Flipper with the manager stopped.
- **Remote (USB):** the page loses the Flipper while this app is open, and connects again when you close it on the Flipper.
- **GPIO:** its USB-UART bridge only works with the manager stopped. Everything else in this app works.
- **SD Card Reader:** while it lends the card, the page has no live screen and no apps. It connects again by itself after the eject.

## Privacy

Everything stays on this Mac. The manager sends nothing to the internet and saves nothing. Other computers can't open the page, and websites can't use it. The links under Signals open a web page only when you click them, and carry no number or value from a recording.
