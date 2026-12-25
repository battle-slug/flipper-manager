# Signals: what sends around you

Signal Scanner, an app that comes with this project, listens on the Flipper and records what it hears. The manager's page then names the devices it can, and explains every number. Neither of them sends anything.

[The setup guide](setup.md#see-what-sends-around-you) says how to install the app, and rtl_433, the program that knows most of the names.

- [Record](#record)
- [Read the page](#read-the-page)
- [Remote controls with a changing code](#remote-controls-with-a-changing-code)
- [Find out more about an unknown signal](#find-out-more-about-an-unknown-signal)
- [What the app hears, and what it can't](#what-the-app-hears-and-what-it-cant)
- [The files](#the-files)
- [If something doesn't work](#if-something-doesnt-work)
- [Privacy](#privacy)

## Record

1. Start the manager, and choose **Signal Scanner** in the page's list of apps, under Sub-GHz. You can also open it on the Flipper without the manager, take it with you, and look at the recordings later.
2. Leave it alone. Many sensors send every minute or every few minutes, so half an hour shows those. Others send only when something happens, or once in hours.
3. To see a remote control of your own, hold its button for about two seconds near the Flipper. What it controls reacts too, if it's in range.
4. Press **Back** to end.

The battery doesn't charge while the app listens, and nothing else can use the Flipper's radio.

## Read the page

**Signals** is below the Flipper's screen, and has three levels:

| Level | What it shows |
|---|---|
| All folders | A folder for every start of the app: when, for how long, and how many recordings. "Listening now" marks the one that still grows |
| A folder | First the devices with a name, and what they said last. Then all recordings, the newest first. **Show stops without a recording** adds what was too short to record, and noise. **How the listening went** says how fast the app was and what it missed |
| A signal | All about one recording. Every row has a value, what it means here, an explanation, and links for further research |

You can read while the app listens. An open folder grows by itself: what the app hears is there after up to 20 seconds. Your browser's Back button goes back, as on every website.

![A folder on the page: "Friday 25 December 2026, 10:42, 10 minutes, 7 recordings". Two devices with a name, a weather sensor with 21.5 °C and 45%, and an alarm sensor that says "open". Below them all seven recordings, with time, frequency, strength and length](images/signals-folder.png)

### What it says

If the signal has a name, this part comes first:

- **Device** is the model, as rtl_433 calls it. Makers sell the same electronics under many names, so yours may say something else.
- **Kind** says what such a device is: a weather sensor, an alarm sensor, a remote control or switch, a key with a changing code, a tyre sensor, a meter, or something else.
- **Number of the device** tells it from others of the same kind.
- Every value that the device sends has a row too, such as the temperature, an open door, the button or the battery.

The first row also says how sure the name is. If the same message was there several times, or its checksum is right, it's hardly a coincidence. A single message without a checksum can be one, because noise looks like a message now and then. Wait and see whether it comes again.

A signal without a name has **What it could be** instead. That is a guess: the page compares the signal with how the devices in a public collection of recordings send.

### What the Flipper heard

![The lower part of a signal: a picture of 12 packets, each a line of bars, all alike. Below it the rows "Heard at 10:51:37" and "Frequency 433.92 MHz", each with what it means, an explanation, and links](images/signals-pulses.png)

In the picture, every line is one packet, from left to right, and a bar means that the radio is on. If the lines are alike, it's a real sender: noise doesn't say the same twice.

| Row | What you can see from it |
|---|---|
| Heard at | Whether the same form came before, and when. Regular distances mean a sensor. The time is that of the Flipper's clock |
| Frequency | Which devices usually send there, see [below](#what-the-app-hears-and-what-it-cant) |
| Modulation | AM: the sender turns its radio on and off. FM: the radio stays on and shifts its frequency |
| Strength | How near it probably is. Above −55 dBm: the same room or next door. Down to −70: the same building, or just outside. Down to −80: some houses away, or behind several walls. Below that: far away |
| Silence of the band | What the receiver hears while nobody sends. The app notices what is 7 dB stronger |
| Length | Some tenths of a second are usual for a sensor or a short press. From 1.5 seconds on, somebody has probably kept a button pressed |
| Pulses and pauses, Packets, Where the bits are, Shortest length, Bits in a packet | The form of the message. You need it to [find out more](#find-out-more-about-an-unknown-signal) |
| Recording | The file on the SD card |

## Remote controls with a changing code

Most remote controls for cars, and many for garages and gates, send [another code with every press](https://en.wikipedia.org/wiki/Rolling_code). Their receiver refuses a code that it has had already, so that nobody can record one and use it again.

If the remote control has a KeeLoq chip, a common one, the manager reads what isn't encrypted: its number, the button, and whether its battery is low. It does that without rtl_433. The rest is encrypted, and stays so.

**Don't share such a recording.** Its number tells this remote control from all others. And if the receiver didn't hear the press, because you were too far away, it hasn't had that code yet. Use the remote control there once, and the receiver refuses the older ones.

## Find out more about an unknown signal

Most unknown recordings are noise, or pieces of a message that was too weak. Look for one with several equal packets, then:

1. **See when it comes.** Every minute means a sensor. If it comes only when you press or open something, it's yours.
2. **Walk with the Flipper.** The nearer you are, the stronger the signal. In the open, half the distance adds 6 dB.
3. **Compare two recordings** of the same sender. What stays the same is its number. What changes is a value, a counter or a code.
4. **Open the recording in another program.** [Copy it to your Mac](#the-files), and open it with [Universal Radio Hacker](https://github.com/jopohl/urh), version 2.9.4 or newer. It shows the pulses, and lets you mark bits and compare packets.
5. **Teach it to rtl_433.** With a radio receiver for your Mac, such as an [RTL-SDR stick](https://www.rtl-sdr.com/about-rtl-sdr/), rtl_433 listens itself, and can learn a new device from a few numbers. [Its guide](https://triq.org/rtl_433/ANALYZE.html) says how. The page has these numbers:

| Where the bits are | Modulation in AM | in FM | `short` | `long` |
|---|---|---|---|---|
| in the pauses | `OOK_PPM` | none | the shorter pause | the longer pause |
| in the pulses | `OOK_PWM` | `FSK_PWM` | the shorter pulse | the longer pulse |
| in the changes | `OOK_MC_ZEROBIT` | `FSK_MC_ZEROBIT` | the shortest length | not needed |
| in on and off | `OOK_PCM` | `FSK_PCM` | the shortest length | the same again |

## What the app hears, and what it can't

| Band | Who usually sends there |
|---|---|
| 315 MHz | In North America: car keys, garage doors, the sensors in tyres |
| 345 MHz | In North America: the door, window and motion sensors of some alarm systems |
| 390 MHz | In North America: remote controls for garage doors and gates |
| 433.92 MHz | In Europe, and almost everywhere: thermometers, weather stations, sockets with a remote control, door bells, car keys |
| 868.35 MHz | In Europe: alarm systems, smoke alarms, radiator valves, smart homes, meters |
| 915 MHz | In the Americas: weather stations, meters, smart homes, LoRa |

It can't hear everything on them:

- **Short messages.** There is one receiver for six bands, and a round through all of them takes 13 ms. A shorter message can fall between two visits, and the beginning of a longer one is usually missing. Most devices send the same message several times, so one whole copy is still there.
- **Two at once.** While it records on one band, it's deaf on the others.
- **Beside the bands.** It takes in 0.65 MHz around each of the six frequencies.
- **Devices that jump from channel to channel,** and LoRa. Only pieces of them are heard.
- **What is encrypted.** The page shows when it was sent, and how, but not what it says.

And some things use other radios altogether: Wi-Fi, Bluetooth, and the cards and tags for NFC and RFID. Cards and tags are [planned](plans/2026-12-25-002-feat-signal-scanner-plan.md).

## The files

Each start of the app makes a folder on the SD card, such as `apps_data/signal_scanner/2026-12-25_104207`. In it are two tables and a `.sub` file for every recording. [The app's page](../flipper-apps/signal_scanner/README.md#what-it-saves) says what they hold. They are small: 29 recordings of half an hour took 160 KB.

The manager only reads these files. To copy or delete them, [show the SD card in Finder](setup.md#see-the-sd-card-in-finder), or stop the manager and use qFlipper.

For a summary of a folder that you have copied, run `go run ./cmd/signals ~/Desktop/2026-12-25_104207` in the folder of this project.

## If something doesn't work

| The page says | What to do |
|---|---|
| Nothing has been recorded yet | Open Signal Scanner on the Flipper and let it listen |
| All signals are unknown, and a line about `brew install rtl_433` | Install rtl_433 with that command in Terminal, then open a folder again |
| rtl_433 does not work on your Mac | Run `rtl_433 -V` in Terminal. If that shows a problem too, install it again: `brew reinstall rtl_433` |
| Unknown, though you know the device | It may be too far away, so go nearer. Not every maker says how its devices send, so rtl_433 doesn't know them all |
| Damaged recording, or: This recording isn't whole | The Flipper stopped while it saved this one. The others are fine |
| Another version of Signal Scanner has written this folder | Build the manager and the app from the same version of this project, and install the app again |
| This table is longer than the manager can show | Copy the folder to your Mac and sum it up, as [above](#the-files) |
| There is no SD card in the Flipper | Put it in. The recordings are on it |

If the app itself says `No SD card`, the card is missing, full or broken.

## Privacy

- **Nothing leaves your Mac.** The recordings stay on the SD card, and the manager saves nothing. It gives a recording to rtl_433 on your Mac, which sends nothing either. The links on the page open only when you click them, and carry no number or value from a recording.
- **Keep the recordings to yourself.** They hold what your neighbours' devices send, too.
- **Look at a screenshot before you share it.** The page shows the numbers of devices, also those of your own remote controls.
- **The law.** What you may listen to, and what you may do with it, depends on your country.
