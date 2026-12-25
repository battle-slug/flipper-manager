/** The messages between the page and the manager. See docs/protocol.md. */

export type Key = 'up' | 'down' | 'left' | 'right' | 'ok' | 'back'

/** Tells the user what happened and what to do next. */
export interface Message {
  code: string
  text: string
  next: string
  detail: string
}

export interface App {
  path: string
  name: string
  category: string
  /** Why the app cannot be launched from here. Empty if it can. */
  unavailable: string
  hint: string
  takesUSB: boolean
  /** The app lends the SD card to the Mac. */
  lends: boolean
}

/** Everything the page shows except the picture. Always complete. */
export interface State {
  /** While lent, the Flipper has lent its SD card to the Mac, and problem says how far that is. */
  phase: 'searching' | 'blocked' | 'connecting' | 'update_needed' | 'ready' | 'lent'
  problem: Message | null
  note: Message | null
  device: { name: string; firmware: string } | null
  battery: { level: number; state: string } | null
  storage: { total: number; free: number } | null
  apps: App[]
  appsProblem: Message | null
  /** The list is out of date or not known yet, and is being read. */
  appsLoading: boolean
  appOpen: boolean
  /** Empty when the manager does not know which app is open. */
  appName: string
  locked: boolean
  screen: 'off' | 'live' | 'paused'
  launch: { path: string; name: string; step: 'checking' | 'closing' | 'starting' } | null
  /** The lent SD card while the Mac shows it. open: Finder can show its files. */
  card: { open: boolean } | null
}

/** Asks before a launch that closes an app or drops the connection. */
export interface Confirm {
  id: string
  target: string
  closeApp: boolean
  /** Empty when the Flipper doesn't say which app is open. */
  openName: string
  takesUSB: boolean
  /** The target lends the SD card: the live screen and the Flipper's apps stop until the eject. */
  lends: boolean
}

export type FromManager =
  | { type: 'state'; state: State }
  | { type: 'confirm'; confirm: Confirm }
  | { type: 'confirm_closed'; id: string }
  | { type: 'message'; message: Message }
  | { type: 'focus_remote' }
  | { type: 'stopping' }

export type ToManager =
  | { type: 'key'; key: Key; down: boolean }
  | { type: 'release_keys' }
  | { type: 'launch'; path: string }
  | { type: 'answer'; id: string; accept: boolean }
  | { type: 'retry' }
  | { type: 'refresh_apps' }
  | { type: 'lend' }
  | { type: 'set_watch' }
  | { type: 'open_card' }
  | { type: 'eject_card' }
