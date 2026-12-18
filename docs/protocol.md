# Messages between the page and the manager

The page and the manager talk over one WebSocket at `/ws`. Text messages are JSON. Binary messages are pictures.

## Manager to page

| Message | Meaning |
|---|---|
| `{"type":"state","state":{...}}` | Everything the page shows except the picture. Always complete, and the first message on every connection |
| `{"type":"confirm","confirm":{"id","target","closeApp","openName","takesUSB"}}` | Ask the user before launching `target`. `target` and `openName` are names to show. `openName` is empty if the Flipper doesn't say which app is open |
| `{"type":"confirm_closed","id":"..."}` | That question no longer applies. Take it away without an answer |
| `{"type":"message","message":{"code","text","next","detail"}}` | Something this tab asked for didn't work |
| `{"type":"focus_remote"}` | The app this tab asked for is open now, or already was. Put the keyboard on the live screen |
| `{"type":"stopping"}` | The manager is shutting down on purpose |

A `message` that ends a launch has one of these codes: `locked`, `cannot_close`, `busy`, `app_missing`, `no_card`, `start_failed`, `no_memory`, `launch_interrupted` or `unexpected`. `no_memory` means that the Flipper said it has no free block of memory large enough for the app, or that the app, once open, left too little memory for the live screen. Then the manager tries to close it again, and if it can't, `detail` says that the app may still be open. A restart of the Flipper frees memory, and `next` says how. `start_failed` means that the app's file didn't load, or that the manager couldn't learn why the app can't start. If an app was closed for the launch, `text` says so at its end.

The state is `device.State` in `internal/device/state.go`. Show apps in the order of its list. If the Flipper isn't ready and there is no `problem`, the manager is still looking for it or connecting to it. While `appsLoading` is true, the list is being read. After that, an empty list always comes with `appsProblem`.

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

At least one message follows every `launch`. The manager ignores a `launch` only if it doesn't fit the newest state, and then that state is still on its way to the page.

The manager closes the connection after anything else.

## Plain requests

`GET /api/identity` returns `{"app":"flipper-manager"}`, so a second start can recognise the first. Nothing on the Flipper can be changed with a plain request.

The manager refuses every request, `/ws` included, that a browser marks as coming from another website: a `Sec-Fetch-Site` header other than `none` or `same-origin`.
