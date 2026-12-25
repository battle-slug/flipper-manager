# Signal Scanner

An app for the Flipper Zero that finds out what sends around it. It only listens and never sends.

This is an early build. It records what it hears on six radio bands, so that the recordings can show which devices are worth reading. It doesn't name anything yet, but [the manager's page](#who-sent-it) does. What the finished app will do is in [the plan](../../docs/plans/2026-12-25-002-feat-signal-scanner-plan.md).

## How to use it

1. Start Signal Scanner on the Flipper, in Apps, Sub-GHz. It listens at once, also while the screen is dark:

   ```
   Listening     0:12:34
   315     3   345     0
   390     1   433   412
   868   207   915     0
   Saved   575  Lost   2
   Round 12.1  Tune 1.27
   Free  61K  Back=leave
   ```

2. Leave it alone for as long as you like. An hour shows what is around, a night shows more. Nothing else can use the Flipper's radio meanwhile.
3. Press Back to leave.

| On the screen | What it says |
|---|---|
| 315 to 915 | How often each band, in MHz, had something strong enough to stop for |
| Saved | Recordings on the SD card |
| Lost | Signals that came while all three places for a recording were still full |
| Round | How long one round of all bands takes, in ms, without the stops |
| Tune | The longest change to another band, in ms |
| Free | Memory that is left |

If the row says `No SD card` instead of `Saved`, the card is missing, full or broken. The app goes on listening and counting, but saves nothing more until you start it again.

**The battery doesn't charge while the app listens,** because the charger disturbs the radio. The firmware's own Sub-GHz app does the same.

## What it saves

Each start makes a folder of its own, `apps_data/signal_scanner/2026-12-25_104207`, on the SD card:

- **`stops.csv`** has a line for every stop: time, ms since the start, band, AM or FM, the strength of the signal and of the band's silence in dBm, how long it lasted, how many readings had a sign of it, the number of lengths, and the recording. A stop without a recording was for nothing, or for something too short.
- **`minutes.csv`** has a line for every minute: how many rounds, how long the stops took, the longest change of band, recordings saved and lost, memory, and the silence of each band.
- **`00001.sub`** and so on, up to 3,000, are the recordings. They are in the Flipper's own format for raw signals.

A crash takes at most the last 10 seconds of the two tables. The app opens them only to add lines, because the firmware makes everybody else wait for a file that is open. So the manager can read them over USB while the app listens.

**Keep the recordings to yourself.** They hold what your neighbours' devices send too. They don't belong in this repository.

## Who sent it

[The manager's page](../../docs/setup.md#see-what-sends-around-you) shows what is in the folders, below the Flipper's screen, and explains every signal. If [rtl_433](https://github.com/merbanan/rtl_433) is on your Mac, it names the devices it knows, several hundred kinds: `brew install rtl_433`. Remote controls with a KeeLoq chip the manager reads itself.

For a summary of a whole folder, copy it to your Mac, outside this repository:

```
go run ./cmd/signals ~/Desktop/2026-12-25_104207
```

It prints how many recordings each band has, which models rtl_433 named, the strongest recordings that stay unknown, and how the listening went. It writes nothing to the disk.

## How it works

- **Rounds.** The radio visits 315, 345, 390, 433.92, 868.35 and 915 MHz in turns, 2 ms each, and reads the strength twice per visit. Changing the band takes most of that. The readings come at different times after the processor's tick, so that they don't keep step with a signal.
- **Stops.** 7 dB more than the band's silence stops the round. A band whose noise does that again and again needs more, up to 14 dB, until it stops for nothing only about every 12 s.
- **AM or FM.** After a stop, the app looks at the receiver's data 24 times within 3 ms. Without a single gap the signal is FM, otherwise AM. The strength can't tell: after its start, the receiver gives it right once, and then follows too slowly to show the gaps between pulses. Some remote controls begin with a carrier of about 10 ms, which has no gap either. But with the setting for FM, the strength follows each pulse. So if it goes away 6 times within 50 ms, the signal is AM after all, and the recording begins anew.
- **How long a signal lasts.** In AM, for as long as its pulses come evenly: 12 lengths in a row of at least 0.1 ms, or 24 of at most 0.15 ms. Noise has short and long ones side by side. Tried on [public recordings](https://github.com/merbanan/rtl_433_tests) of 121 models, this follows 118 to their end. In FM, for as long as the signal is strong. 40 ms without either end the recording.
- **FM** is recorded with the firmware's setting for it at 4 times the data rate, because short bits need finer steps: 6.5 µs, not 26. In AM the steps are 33 µs. What the setting doesn't hear counts as nothing.
- **The end of a stop** is 40 ms of silence, 12 ms if nothing came at all, or 3 s. What still sends after 3 s becomes part of the band's silence, so that it can't block the others. When it has been away for 0.4 s, the band has its old silence again.
- **Two threads.** The radio has one of its own, with a higher priority. The other one writes the files and the screen. Three places for recordings let the radio go on while the SD card is slow.

The code is in two parts: `core/` decides and writes texts, without any call to the Flipper, and `flipper/` holds the calls.

## Test and build

- `make check` first fails if the code names a call that sends. Then it runs the tests on the Mac with AddressSanitizer and UndefinedBehaviorSanitizer, and fails unless they cover all of `core/` and `flipper/`. The harness and some of the fakes are those of the [SD Card Reader](../sd_card_reader/README.md) and [Set My Watch](../set_my_watch/README.md).
- `make fap` builds `build/fap/dist/signal_scanner.fap`. It needs [ufbt](https://pypi.org/project/ufbt/) with the SDK of firmware 1.5.1.

The tests have a street of nine made-up senders, of which the rounds must catch at least 45%, and a fake Flipper with two threads on one clock, a receiver, an SD card that can be slow or fail at any call, and sounds on the air. All signals in them are made up.

## Measured on a Flipper

45 minutes in one place, with firmware 1.5.1 and the manager connected:

| | Measured | Planned |
|---|---|---|
| One round of all bands | 12.9 ms | at most 15 ms |
| Longest change of band | 1.33 ms | |
| Time at stops for nothing | 1.2% | under 10% |
| Lowest free memory | 49 KB | at least 24 KB |
| Signals lost, next to 43 recordings | 4 | |

The page had names for six of the recordings: a thermometer and a remote control. Reading the recordings over USB meanwhile made a round 1% longer.

Not tested yet: a whole night, and a remote control that begins with a carrier. The app's way to record those in AM has only met made-up signals so far.
