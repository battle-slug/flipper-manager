# Set My Watch

An app for the Flipper Zero that sets a radio-controlled watch. It sends the US time signal, WWVB, from the Flipper's coil, with the time that your Mac gave it.

## How to use it

1. Connect the Flipper by USB and start "Set my watch" on the manager's page on your Mac. That sends the Mac's time to the Flipper and opens the app. From the Flipper's own menu, the app only says to start it from the manager.
2. The Flipper shows the time it received from the Mac, running, and how to receive on the watch:

   ```
   GW-9400J Mac=10:02:37
    /--\   /--\  L1=weak
   |R/C | |RC  | L3=best
   |    | |Hold| wait...
   1\--/   \--/2 GET=set
   1:tap 2:hold ERR=fail
   <  5 min >    OK=send
   ```

   Compare the time with your Mac's. Left and Right choose how long to send, from 1 to 20 minutes. It starts at 5.
3. Place the watch as described below, and press OK. The last row changes to `ON AIR` and counts down.
4. Start a receive on the watch. The pictures are of a Casio GW-9400J: press the button at the lower left until R/C appears, then hold the one at the lower right until RC Hold appears and disappears. For another watch, its manual says what to press.
5. The watch shows how well it hears the signal, from L1, which is weak, to L3, the best. Then wait. GET with the date means that the watch has set itself, and ERR that it failed. After ERR, try another place or more minutes.
6. Sending stops by itself when the time is over. Back stops it at once. Back then leaves the app.

## About the watch

- **Its home city must be a US city.** With another one, the watch listens for another country's station.
- A receive takes 2-10 minutes, and sometimes 20. If 5 minutes are too short, choose more.
- Lay the Flipper flat, and stand the watch on its side about 25 cm from it, with 3 or 9 o'clock up. If the watch shows no signal, try 10 cm, and then 12 o'clock up. A watch that lies flat, right over, under or beside the coil, probably hears nothing, because of the direction of the coil's field.
- Put both on something that isn't metal.
- The battery must be well charged.
- Don't move the watch or press its buttons until the receive is over.

## How it works

- **The start argument** is `wwvb1,D`. D is the Flipper's clock minus UTC in ms, such as `wwvb1,20700004`. The app takes no other.
- **The time.** The app waits for the Flipper's clock to change its second and then counts the ticks of the processor. The screen shows UTC plus D rounded to a quarter of an hour, which is the Mac's time even if the Flipper's clock is up to a second off.
- **The signal** is the frame of NIST SP 432: 60 seconds that hold the UTC minute, hour, day of the year and year, the leap year and US daylight time. It always gives DUT1 as +0.0 and no leap second.
- **The carrier** comes from the coil's own timer at 59,981 Hz, the closest it can get to WWVB's 60,000 Hz. It is on only between OK and the end.

The code is in two parts: `core/` holds the time code and the session, without any call to the Flipper, and `flipper/` holds the calls.

## Test and build

- `make check` runs the tests on the Mac with AddressSanitizer and UndefinedBehaviorSanitizer, and fails unless they cover all of `core/` and `flipper/`. The harness and some of the fakes are those of the [SD Card Reader](../sd_card_reader/README.md).
- `make fap` builds `build/fap/dist/set_my_watch.fap`. It needs [ufbt](https://pypi.org/project/ufbt/) with the SDK of firmware 1.5.1.

The tests' receiver reads the frames that the app sends on its own terms, and reads NIST's published examples too.

## What only the Flipper can show

- From where the coil reaches a watch. That it can is known: on 2026-12-25, a watch showed its strongest signal and set itself.
- The carrier itself: its frequency, its strength, and whether it is really off between OK and the end.
- The screen as it looks. The tests check only what each row says and that it fits.
