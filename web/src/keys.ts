import { find, mark, setText } from './page'
import type { Key, State, ToManager } from './protocol'

const keyboard = new Map<string, Key>([
  ['ArrowUp', 'up'],
  ['ArrowDown', 'down'],
  ['ArrowLeft', 'left'],
  ['ArrowRight', 'right'],
  ['Enter', 'ok'],
  ['Escape', 'back'],
  ['Backspace', 'back'],
])

const hasModifier = (event: MouseEvent | KeyboardEvent) => event.metaKey || event.ctrlKey || event.altKey

/**
 * Turns the buttons on the page, and the keyboard while it is on the screen,
 * into key presses. While the picture is not live the manager ignores presses,
 * so the page makes none and lets go of everything.
 */
export function createKeys(screen: HTMLElement, send: (message: ToManager) => void): (state: State) => void {
  let picture: State['screen'] = 'off'
  let focused = false
  const hint = find('#hint', HTMLElement)
  const keys: Key[] = ['up', 'down', 'left', 'right', 'ok', 'back']
  const buttons = keys.map((key) => ({ key, button: find(`[data-key=${key}]`, HTMLButtonElement) }))
  /** What holds a button down, and which: pointers by number, keys on the keyboard by place. */
  const held = new Map<number | string, Key>()
  const isHeld = (key: Key) => [...held.values()].includes(key)

  const showHeld = () => {
    for (const { key, button } of buttons) button.toggleAttribute('data-down', isHeld(key))
  }

  const press = (key: Key, holder: number | string) => {
    if (picture !== 'live') return
    if (!isHeld(key)) send({ type: 'key', key, down: true })
    held.set(holder, key)
    showHeld()
  }

  const release = (holder: number | string) => {
    const key = held.get(holder)
    if (!key) return
    held.delete(holder)
    if (!isHeld(key)) send({ type: 'key', key, down: false })
    showHeld()
  }

  const releaseAll = () => {
    if (held.size === 0) return
    held.clear()
    send({ type: 'release_keys' })
    showHeld()
  }

  const showHint = () => {
    const live = focused ? 'Your keyboard controls the Flipper.' : 'Click the screen to use your keyboard.'
    setText(hint, { off: '', paused: 'Buttons and keys are off for a moment.', live }[picture])
  }

  for (const { key, button } of buttons) {
    button.addEventListener('pointerdown', (event) => {
      if (event.button !== 0 || hasModifier(event)) return
      // Scrolling would move the button away from under the pointer.
      screen.focus({ preventScroll: true })
      press(key, event.pointerId)
    })
    // Otherwise the browser moves the keyboard from the screen to the button.
    button.addEventListener('mousedown', (event) => event.preventDefault())
    button.addEventListener('click', (event) => {
      // Only a click without a pointer, by Enter or a screen reader, counts 0.
      if (event.detail !== 0) return
      press(key, 'click')
      release('click')
    })
    for (const type of ['pointerup', 'pointerleave', 'pointercancel'] as const) {
      button.addEventListener(type, (event) => release(event.pointerId))
    }
    // While another mouse button is down, the left one coming up counts as a movement.
    button.addEventListener('pointermove', (event) => {
      if ((event.buttons & 1) === 0) release(event.pointerId)
    })
  }

  screen.addEventListener('keydown', (event) => {
    const key = keyboard.get(event.key)
    if (!key || hasModifier(event)) return
    event.preventDefault()
    if (!event.repeat) press(key, event.code)
  })
  screen.addEventListener('keyup', (event) => release(event.code))
  addEventListener('keydown', (event) => {
    if (['Meta', 'Control', 'Alt'].includes(event.key)) releaseAll()
  })
  screen.addEventListener('focus', () => {
    focused = true
    showHint()
  })
  screen.addEventListener('blur', () => {
    focused = false
    showHint()
    releaseAll()
  })
  document.addEventListener('visibilitychange', releaseAll)
  // While a menu is open, the browser doesn't tell the page that a key came up.
  for (const type of ['blur', 'pagehide', 'contextmenu']) addEventListener(type, releaseAll)

  return (state) => {
    picture = state.screen
    if (picture !== 'live') releaseAll()
    for (const { button } of buttons) mark(button, 'aria-disabled', picture !== 'live')
    showHint()
  }
}
