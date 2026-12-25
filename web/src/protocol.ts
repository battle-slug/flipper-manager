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

/** What Signal Scanner has recorded, as the manager reads it from the SD card. Or why it can't. */
export type Answer<T> = T | { message: Message }

/** One start of the app. */
export interface Folder {
  /** When it began, by the Flipper's clock, as 2026-12-25_104207. */
  name: string
  /** The app still adds to it. */
  listening: boolean
  /** Null in the first minute, or while they have yet to be read. */
  totals: Totals | null
}

/** How the listening went. The app adds this every minute and at the end. */
export interface Totals {
  /** Since the app's start. */
  ms: number
  /** Visits to all bands. */
  rounds: number
  /** The time that all signals together took, in ms. */
  stopped: number
  /** The longest change of the band, in us. */
  tune: number
  saved: number
  lost: number
  /** Bytes of memory, now and at the lowest. */
  free: number
  least: number
  /** The silence of 315, 345, 390, 433.92, 868.35 and 915 MHz in dBm. */
  quiet: number[]
}

/** What has yet to be read, and which rtl_433 there is. */
interface Progress {
  /** Folders or recordings that have yet to be read. Ask again until it is 0. */
  left: number
  /** The version of rtl_433, or empty without it. */
  decoder: string
  /** Why rtl_433 doesn't work. */
  problem: string
}

export interface Folders extends Progress {
  /** The newest first. */
  folders: Folder[]
}

export interface Contents extends Folder, Progress {
  /** The newest first. */
  signals: Signal[]
  /** How many more there are than these. */
  older: number
  /** Lines of the tables that make no sense. */
  bad: number
}

export interface Signal {
  /** Of day, as 10:42:08. */
  time: string
  /** Since the app's start. */
  ms: number
  /** In MHz, as 433.92. */
  band: string
  fm: boolean
  /** The strongest, and the band's silence, in dBm. */
  strength: number
  quiet: number
  /** In ms. */
  length: number
  /** How many readings had a sign of it. */
  strong: number
  /** Pulses and pauses. */
  lengths: number
  /** The name of the recording, as 00001. Empty if nothing followed. */
  file: string
  state: 'waiting' | 'read' | 'broken' | ''
  /** Null until the recording is read. */
  shape: Shape | null
  devices: Device[]
}

/** What the pulses of a recording have in common. */
export interface Shape {
  packets: number
  /** How many of them say the same. */
  same: number
  /** The shortest length of the pattern in us, or 0 without one. */
  step: number
  /** Where the bits are: in the length of the pauses or pulses, in the changes, or in on and off. */
  coding: 'none' | 'pauses' | 'pulses' | 'changes' | 'levels'
  /** In one packet, about. */
  bits: number
}

/** A device whose message rtl_433 has recognised, or the manager itself. */
export interface Device {
  model: string
  /** What is known about the devices with this kind of message. */
  decoder: string
  /** Whether the manager has read it, without rtl_433. */
  own?: boolean
  /** How often the same message was in the recording. */
  times: number
  values: { name: string; value: unknown }[]
}

export interface Recording {
  /** In Hz. */
  frequency: number
  fm: boolean
  /** In us, negative for off. */
  lengths: number[]
  /** Parts of the lengths, from and to. */
  packets: [number, number][]
  shape: Shape
  devices: Device[]
}
