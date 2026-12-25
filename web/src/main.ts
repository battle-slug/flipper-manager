import { createApps, progress } from './apps'
import { connect } from './connection'
import { createDialog } from './dialog'
import { createKeys } from './keys'
import { createLend } from './lend'
import { createNotice } from './messages'
import { find, mark, setText } from './page'
import type { Message, State, ToManager } from './protocol'
import { drawPicture, followDevicePixels } from './screen'
import { createSignals } from './signals'
import { createStatus } from './status'
import { createWatch } from './watch'

const screen = find('#screen', HTMLElement)
const canvas = find('canvas', HTMLCanvasElement)
const showStatus = createStatus()
const pause = find('#pause', HTMLElement)
const spokenProgress = find('#progress', HTMLElement)
const showProblem = createNotice(find('#problem', HTMLElement))
const lock = find('#lock', HTMLElement)
const retry = find('#retry', HTMLButtonElement)
const messageBox = find('#message', HTMLElement)
const showMessage = createNotice(find('#message-text', HTMLElement))
const dismiss = find('#dismiss', HTMLButtonElement)

/** A picture without a dark pixel. */
const blank = new ArrayBuffer(1025)

/** What the page knows without a manager. */
const nothing: State = {
  phase: 'searching',
  problem: null,
  note: null,
  device: null,
  battery: null,
  storage: null,
  apps: [],
  appsProblem: null,
  appsLoading: false,
  appOpen: false,
  appName: '',
  locked: false,
  screen: 'off',
  launch: null,
  card: null,
}

const stopped: State = {
  ...nothing,
  problem: { code: '', text: 'The manager has stopped.', next: 'Start it again on your Mac.', detail: '' },
}

let latest = nothing
let told: Message | null = null
let keyboardLost = false

const slowStart = setTimeout(() => show(nothing, 'manager'), 500)

const send = connect({
  message(message) {
    if (message.type === 'state') show(message.state)
    else waitNoLonger() // an answer ends the wait after a click, also one that changes nothing in the state
    if (message.type === 'confirm') dialog.ask(message.confirm)
    if (message.type === 'confirm_closed') dialog.withdraw(message.id)
    if (message.type === 'message') tell(message.message)
    if (message.type === 'focus_remote' || (message.type === 'message' && pressBackThere(message.message))) screen.focus()
    if (message.type === 'stopping') stop()
  },
  picture: (picture) => drawPicture(canvas, picture),
  lost: stop,
})

const showKeys = createKeys(screen, send)
const showApps = createApps(launch, () => send({ type: 'refresh_apps' }))
const start = (message: ToManager) => {
  tell(null)
  send(message)
}
const showLend = createLend(start)
const showWatch = createWatch(start)
const showSignals = createSignals()
const dialog = createDialog(send)
// Both buttons go away, Check again once the Flipper is ready. Then the screen gets the keyboard, also in Safari, where a click does not give it to the button.
for (const button of [retry, dismiss]) button.addEventListener('click', () => (keyboardLost = true))
retry.addEventListener('click', () => send({ type: 'retry' }))
dismiss.addEventListener('click', () => tell(null))

followDevicePixels()

// A browser uses a button again and again while Enter is held down on it.
addEventListener('keydown', (event) => {
  if (event.key === 'Enter' && event.repeat) event.preventDefault()
})

function waitNoLonger(): void {
  showApps(latest)
  showLend(latest)
  showWatch(latest)
}

function stop(): void {
  dialog.close()
  show(stopped)
}

function launch(path: string): void {
  tell(null)
  send({ type: 'launch', path })
}

/** Shows what became of something this page asked for, until it is dismissed or replaced. */
function tell(message: Message | null): void {
  const focused = document.activeElement
  told = message
  showMessage(message)
  dismiss.toggleAttribute('hidden', !message)
  // A low window may not show the place for it.
  if (message) messageBox.scrollIntoView({ block: 'nearest' })
  showLock()
  passKeyboardOn(focused)
}

/** Says how to unlock, unless the message next to it does. */
function showLock(): void {
  const needed = latest.locked && told?.code !== 'locked'
  setText(lock, needed ? 'The Flipper is locked. Press Back three times quickly to unlock it.' : '')
}

function show(state: State, connectingTo = 'Flipper'): void {
  const focused = document.activeElement
  clearTimeout(slowStart)
  if (told && untrue(told, state)) tell(null)
  latest = state
  const ready = state.phase === 'ready'
  const paused = state.screen === 'paused'
  showStatus(state)
  showApps(state)
  showLend(state)
  showWatch(state)
  showSignals(state)
  showKeys(state)
  if (!ready && !screen.hidden) drawPicture(canvas, blank)
  screen.toggleAttribute('hidden', !ready)
  screen.toggleAttribute('data-paused', paused)
  setText(pause, paused ? progress(state) : '')
  setText(spokenProgress, paused || state.launch ? progress(state) : '')
  showLock()
  showProblem(ready ? null : (state.problem ?? { code: '', text: `Connecting to the ${connectingTo}`, next: '', detail: '' }))
  // The manager keeps the problem while it checks again.
  const tooOld = state.problem?.code === 'old_firmware'
  retry.toggleAttribute('hidden', !tooOld)
  mark(retry, 'aria-busy', tooOld && state.phase !== 'update_needed')
  passKeyboardOn(focused)
}

/** Whether a message says to press Back on the live screen. Once the reader has closed, not_lent only says to try again. */
const pressBackThere = ({ code }: Message) =>
  code === 'locked' || code === 'cannot_close' || (code === 'not_lent' && latest.appOpen)

/** Whether the new state has made a message untrue. */
function untrue({ code }: Message, state: State): boolean {
  if (code === 'locked') return latest.locked && !state.locked
  if (code === 'no_card') return state.apps.length > 0
  if (code === 'cannot_close') return !state.appOpen
  if (code === 'eject_refused' || code === 'open_failed') return cardLeft(state)
  if (code === 'not_lent') return state.phase === 'lent'
  return false
}

/** Whether the lent card has left the Mac. Without a card in the state, it may still be there. */
const cardLeft = ({ phase, problem }: State) =>
  phase !== 'lent' || problem?.code === 'returning' || problem?.code === 'left_finder'

/**
 * If what had the keyboard is hidden now, the screen gets it, as soon as there is one.
 * Show SD card in Finder goes once the card is lent, and the screen comes back with it.
 */
function passKeyboardOn(focused: Element | null): void {
  if (focused instanceof HTMLElement && focused.closest('#remote [hidden], #lend[hidden], #watch[hidden]')) {
    focused.blur() // Chrome has done this already, Safari would do it later
    keyboardLost = true
  }
  if (!keyboardLost || screen.hidden) return
  keyboardLost = false
  if (document.activeElement === document.body) screen.focus()
}
