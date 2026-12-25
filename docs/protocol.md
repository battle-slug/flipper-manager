# Messages between the page and the manager

The page and the manager talk over one WebSocket at `/ws`. Text messages are JSON. Binary messages are pictures.

## Manager to page

| Message | Meaning |
|---|---|
| `{"type":"state","state":{...}}` | Everything the page shows except the picture. Always complete, and the first message on every connection |
| `{"type":"confirm","confirm":{"id","target","closeApp","openName","takesUSB","lends"}}` | Ask the user before launching `target`. `target` and `openName` are names to show. `openName` is empty if the Flipper doesn't say which app is open. `takesUSB` is true if the launch drops the connection at once. An app that lends the card does that only for a `lend`: launched from the list, it shows its start screen, and only OK there lends the card. `lends` is true before a `lend`: the live screen and the Flipper's apps stop until the card is ejected. One question covers them all: with `closeApp` and `lends` both true, a yes closes the open app and lends the card, as with `closeApp` and `takesUSB` for an app such as Remote (USB) |
| `{"type":"confirm_closed","id":"..."}` | That question no longer applies. Take it away without an answer |
| `{"type":"message","message":{"code","text","next","detail"}}` | Something this tab asked for didn't work |
| `{"type":"focus_remote"}` | The app this tab asked for is open now, or already was. Put the keyboard on the live screen |
| `{"type":"stopping"}` | The manager is shutting down on purpose |

A `message` that ends a launch has one of these codes: `locked`, `cannot_close`, `busy`, `app_missing`, `no_card`, `start_failed`, `no_memory`, `launch_interrupted` or `unexpected`. `no_memory` means that the Flipper said it has no free block of memory large enough for the app, or that the app, once open, left too little memory for the live screen. Then the manager tries to close it again, and if it can't, `detail` says that the app may still be open. A restart of the Flipper frees memory, and `next` says how. `start_failed` means that the app's file didn't load, or that the manager couldn't learn why the app can't start. If an app was closed for the launch, `text` says so at its end.

A `lend` is a launch of the SD Card Reader with the argument `lend`, and ends in the same ways, or with `not_lent`: the reader is still there 10 seconds after its start, so it didn't take the card, and its screen says why if it is still open; or the reader was open already, so the manager couldn't start it with `lend`, and its screen decides. A lend that works ends with no `message` event: the Flipper's port goes away, and the next `state` has the phase `lent`.

A `set_watch` is a launch of Set My Watch, which need not be in the list. A `launch` of it from the list does the same. Before the start, the manager sets the Flipper's clock to the Mac's local time and waits until its second changes. The launch ends in the same ways as the others, or with `clock_failed`: the Flipper refused the time, its second didn't change within 3 seconds, or it took longer than 200 ms to answer. Then the app doesn't start. The app gets the argument `wwvb1,D`, where D is how many milliseconds the Flipper's clock is ahead of UTC.

`open_card` and `eject_card` get a `message` only if they fail: `open_failed` if Finder didn't show the card, and `eject_refused` if the Mac kept it, usually because a program uses a file on it, or because the eject took longer than 2 minutes. An eject that works ends with no message: the state shows the card leaving, then the Flipper coming back.

The state is `device.State` in `internal/device/state.go`. Show apps in the order of its list. If the Flipper isn't ready and there is no `problem`, the manager is still looking for it or connecting to it. While `appsLoading` is true, the list is being read. After that, an empty list always comes with `appsProblem`. While the phase is `lent`, the Flipper has lent its SD card to the Mac, and `problem` says how far that is, with one of these codes: `lending` while the Flipper hands the card over, `not_shown` if the Mac hasn't shown it 20 seconds after the lend began, `in_finder` while it is in Finder, `not_mounted` if the Mac has had it for 20 seconds without showing its files, `returning` for 5 seconds after it left the Mac, and `left_finder` if it left without coming back to the Flipper since. Only the text of `in_finder` names the card. A manager that starts while the card is in Finder shows `lent` too. The reader can also lend the card when someone opens it on the Flipper and presses OK there. If the port goes while an app is open that may be the reader, the manager shows no `problem` for up to 20 seconds, because only the Mac can tell such a lend from a pulled cable: once the Mac shows the card, the phase is `lent`, and if it doesn't, `problem` is `not_found`. While the Mac shows the card, `card` is there: offer Eject, and Open in Finder if `card.open` is true. Without `card`, offer neither, because the Mac doesn't show the card or its answer made no sense. An app in the list whose `lends` is true can lend the card.

A picture is 1,025 bytes: the orientation, then the 1,024 bytes of the Flipper's 128x64 panel. Pixel (x, y) of the panel is bit `y % 8` of byte `(y / 8) * 128 + x`. A set bit is dark. Apps can draw upright, so turn the picture before showing it:

| Orientation | Size | Pixel (u, v) of the upright picture is panel pixel |
|---|---|---|
| 0, horizontal | 128x64 | (u, v) |
| 1, horizontal flipped | 128x64 | (127 - u, 63 - v) |
| 2, vertical | 64x128 | (v, 63 - u) |
| 3, vertical flipped | 64x128 | (127 - v, u) |

## Page to manager

| Message | Meaning |
|---|---|
| `{"type":"key","key":"up\|down\|left\|right\|ok\|back","down":true\|false}` | A button went down or came up |
| `{"type":"release_keys"}` | Let go of everything this tab holds |
| `{"type":"launch","path":"/ext/apps/NFC/nfc.fap"}` | Launch an app from the list in the state |
| `{"type":"answer","id":"...","accept":true\|false}` | The answer to `confirm` |
| `{"type":"retry"}` | Check again after a firmware update |
| `{"type":"refresh_apps"}` | Read the app list again |
| `{"type":"lend"}` | Lend the SD card to the Mac with the app in the list whose `lends` is true. The manager asks first |
| `{"type":"set_watch"}` | Set the Flipper's clock to the Mac's time and start Set My Watch with it |
| `{"type":"open_card"}` | Show the lent card's files in Finder, while the state's `card.open` is true |
| `{"type":"eject_card"}` | Eject the lent card, while the state has a `card`. The Flipper takes it back |

At least one message from the manager follows every `launch`, `lend` and `set_watch`: a `confirm`, a `message`, a `focus_remote`, or, for a lend that works, the `state` whose phase is `lent`. The manager ignores one of them only if it doesn't fit the newest state, and then that state is still on its way to the page.

The manager closes the connection after anything else.

## Plain requests

`GET /api/identity` returns `{"app":"flipper-manager"}`, so a second start can recognise the first. Nothing on the Flipper can be changed with a plain request.

Three more return what [Signal Scanner](../flipper-apps/signal_scanner/README.md) has recorded on the SD card. The manager reads it when a page asks, and only while the Flipper is ready:

| Request | Returns |
|---|---|
| `GET /api/signals` | The folders, one per start of the app, the newest first |
| `GET /api/signals/<folder>` | One of them: its totals and its signals, the newest first, with the devices that rtl_433 has recognised in each, or the manager itself |
| `GET /api/signals/<folder>/<recording>` | One recording: its pulses and pauses, where its packets begin and end, and its devices. It is named at once, before those that wait |

- The fields are described where they are defined: `Folders`, `Contents` and `RecordingContents` in `internal/signals/library.go`, `Signal` and `Totals` in `tables.go`, `Shape` in `shape.go`, and `Device` in `decoder.go`.
- Reading many recordings takes long. So an answer comes after about a second with what is known by then, and `left` says how much isn't yet. Ask again until it is 0. What has been read isn't read again.
- `decoder` is the version of rtl_433, or empty if it isn't installed. `problem` says why it doesn't work.
- If something can't be shown, the answer is `{"message":{"code":…,"text":…,"next":…,"detail":…}}` instead, with the same fields as a message on the WebSocket. The codes are `not_ready`, `no_card`, `gone`, `other_version`, `broken`, `too_long` and `unexpected`. The status is 200 all the same, because browsers report anything else as an error of the page.

The manager refuses every request, `/ws` included, that a browser marks as coming from another website: a `Sec-Fetch-Site` header other than `none` or `same-origin`.
