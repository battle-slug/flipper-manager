import { beforeEach, describe, expect, test, vi } from 'vitest'
import { button, type FakeManager, get, openPage, seen } from './testing'

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.accept()
  manager.state()
})

const screen = () => get('[role=application]')

const pointer = (type: string, name: string, more: PointerEventInit = {}) =>
  button(name).dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, pointerId: 1, ...more }))

const down = (key: string) => ({ type: 'key', key, down: true })
const up = (key: string) => ({ type: 'key', key, down: false })

test.each([
  ['Up', 'up'],
  ['Down', 'down'],
  ['Left', 'left'],
  ['Right', 'right'],
  ['OK', 'ok'],
  ['Back', 'back'],
])('holds %s for as long as the pointer does', (name, key) => {
  pointer('pointerdown', name)
  expect(manager.received()).toEqual([down(key)])
  pointer('pointerup', name)
  expect(manager.received()).toEqual([up(key)])
})

test.each(['pointerleave', 'pointercancel'])('lets go once on %s', (type) => {
  pointer('pointerdown', 'OK')
  pointer(type, 'OK')
  expect(manager.received()).toEqual([down('ok'), up('ok')])
  pointer('pointerup', 'OK')
  expect(manager.received()).toEqual([])
})

test('keeps two fingers on two buttons apart', () => {
  pointer('pointerdown', 'Up', { pointerId: 1 })
  pointer('pointerdown', 'OK', { pointerId: 2 })
  pointer('pointerup', 'OK', { pointerId: 2 })
  pointer('pointerup', 'Up', { pointerId: 1 })
  expect(manager.received()).toEqual([down('up'), down('ok'), up('ok'), up('up')])
})

test('lets go when the left mouse button comes up while another one is still down', () => {
  pointer('pointerdown', 'OK', { buttons: 1 })
  // Browsers report this as a movement. A pointerup only comes with the last button.
  pointer('pointermove', 'OK', { buttons: 0b101 })
  expect(manager.received()).toEqual([down('ok')])
  pointer('pointermove', 'OK', { buttons: 0b100 })
  expect(manager.received()).toEqual([up('ok')])
})

test.each([
  ['the right mouse button', { button: 2 }],
  ['Control, which opens a menu', { ctrlKey: true }],
  ['Command', { metaKey: true }],
  ['Option', { altKey: true }],
])('does not press with %s', (_, more) => {
  pointer('pointerdown', 'OK', more)
  expect(manager.received()).toEqual([])
})

test('puts the keyboard on the screen when a button is pressed', () => {
  pointer('pointerdown', 'OK')
  expect(document.activeElement).toBe(screen())
})

test('puts the keyboard on the screen also while the picture is paused', () => {
  manager.state({ screen: 'paused' })
  pointer('pointerdown', 'OK')
  expect(document.activeElement).toBe(screen())
})

test('leaves the keyboard where it is when the right mouse button opens a menu', () => {
  pointer('pointerdown', 'OK', { button: 2 })
  expect(document.activeElement).toBe(document.body)
})

test('keeps the browser from moving the keyboard to the button', () => {
  const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
  button('OK').dispatchEvent(press)
  expect(press.defaultPrevented).toBe(true)
})

/** A key on the keyboard, while the keyboard is on the screen. Returns whether the browser may act on it too. */
const keyboard = (type: 'keydown' | 'keyup', key: string, more: KeyboardEventInit = {}) =>
  screen().dispatchEvent(new KeyboardEvent(type, { bubbles: true, cancelable: true, key, code: key, ...more }))

test.each([
  ['ArrowUp', 'up'],
  ['ArrowDown', 'down'],
  ['ArrowLeft', 'left'],
  ['ArrowRight', 'right'],
  ['Enter', 'ok'],
  ['Escape', 'back'],
  ['Backspace', 'back'],
])('holds the button for %s for as long as the key is down', (name, key) => {
  screen().focus()
  keyboard('keydown', name)
  expect(manager.received()).toEqual([down(key)])
  keyboard('keyup', name)
  expect(manager.received()).toEqual([up(key)])
})

test.each([
  ['it is held', () => keyboard('keydown', 'ArrowDown'), [down('down')]],
  ['it was pressed before the screen had the keyboard', () => {}, []],
  [
    'Command made the page let go of it',
    () => {
      keyboard('keydown', 'ArrowDown')
      keyboard('keydown', 'Meta')
      keyboard('keyup', 'Meta')
    },
    [down('down'), { type: 'release_keys' }],
  ],
])('ignores that a key repeats while %s', (_, happens, expected) => {
  happens()
  keyboard('keydown', 'ArrowDown', { repeat: true })
  keyboard('keydown', 'ArrowDown', { repeat: true })
  expect(manager.received()).toEqual(expected)
})

test.each([
  ['Command', { metaKey: true }],
  ['Control', { ctrlKey: true }],
  ['Option', { altKey: true }],
])('leaves shortcuts with %s to the browser', (_, more) => {
  expect(keyboard('keydown', 'ArrowLeft', more)).toBe(true)
  expect(manager.received()).toEqual([])
})

test('keeps the page from scrolling or going back, but lets Tab and other keys through', () => {
  expect(keyboard('keydown', 'ArrowDown')).toBe(false)
  expect(keyboard('keydown', 'ArrowDown', { repeat: true })).toBe(false)
  expect(keyboard('keydown', 'Tab')).toBe(true)
  expect(keyboard('keydown', 'f')).toBe(true)
})

test('holds Back until both Escape and Backspace are up', () => {
  keyboard('keydown', 'Escape')
  keyboard('keydown', 'Backspace')
  keyboard('keyup', 'Escape')
  expect(manager.received()).toEqual([down('back')])
  keyboard('keyup', 'Backspace')
  expect(manager.received()).toEqual([up('back')])
})

test('holds a button until both the pointer and the keyboard let go of it', () => {
  pointer('pointerdown', 'Up')
  keyboard('keydown', 'ArrowUp')
  pointer('pointerup', 'Up')
  expect(manager.received()).toEqual([down('up')])
  keyboard('keyup', 'ArrowUp')
  expect(manager.received()).toEqual([up('up')])
})

test('holds several buttons at once and lets go of each on its own', () => {
  keyboard('keydown', 'ArrowLeft')
  pointer('pointerdown', 'OK')
  keyboard('keyup', 'ArrowLeft')
  pointer('pointerup', 'OK')
  expect(manager.received()).toEqual([down('left'), down('ok'), up('left'), up('ok')])
})

test.each(['Meta', 'Control', 'Alt'])('lets go of everything when %s goes down, because macOS may hide the key up', (modifier) => {
  keyboard('keydown', 'ArrowLeft')
  pointer('pointerdown', 'OK')
  manager.received()
  keyboard('keydown', modifier)
  expect(manager.received()).toEqual([{ type: 'release_keys' }])
  keyboard('keyup', 'ArrowLeft')
  pointer('pointerup', 'OK')
  expect(manager.received()).toEqual([])
})

test('keeps holding a key when Shift goes down', () => {
  keyboard('keydown', 'ArrowLeft')
  manager.received()
  keyboard('keydown', 'Shift')
  expect(manager.received()).toEqual([])
})

test('sends nothing when there is nothing to let go of', () => {
  keyboard('keydown', 'Meta')
  expect(manager.received()).toEqual([])
})

test.each([
  ['the keyboard leaves the screen', () => screen().blur()],
  ['the window loses the keyboard', () => window.dispatchEvent(new Event('blur'))],
  [
    'the page is hidden',
    () => {
      const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
      document.dispatchEvent(new Event('visibilitychange'))
      hidden.mockRestore()
    },
  ],
  ['the page is closed', () => window.dispatchEvent(new Event('pagehide'))],
  ['a menu opens, which hides the key up', () => get('main').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true }))],
])('lets go of everything when %s', (_, happens) => {
  screen().focus()
  keyboard('keydown', 'ArrowLeft')
  pointer('pointerdown', 'OK')
  manager.received()
  happens()
  expect(manager.received()).toEqual([{ type: 'release_keys' }])
  keyboard('keyup', 'ArrowLeft')
  pointer('pointerup', 'OK')
  expect(manager.received()).toEqual([])
})

test.each([
  ['the picture is paused', { screen: 'paused' }],
  ['the Flipper goes away', { phase: 'searching', screen: 'off' }],
] as const)('lets go of everything when %s, and ignores presses until it is live again', (_, state) => {
  keyboard('keydown', 'ArrowLeft')
  pointer('pointerdown', 'OK')
  manager.received()
  manager.state(state)
  expect(manager.received()).toEqual([{ type: 'release_keys' }])
  keyboard('keyup', 'ArrowLeft')
  keyboard('keydown', 'ArrowUp')
  pointer('pointerdown', 'Back')
  expect(manager.received()).toEqual([])
  manager.state()
  keyboard('keyup', 'ArrowUp')
  pointer('pointerup', 'Back')
  expect(manager.received()).toEqual([])
  keyboard('keydown', 'ArrowUp')
  expect(manager.received()).toEqual([down('up')])
})

const buttonsDown = () => ['Up', 'Down', 'Left', 'Right', 'OK', 'Back'].filter((name) => button(name).matches('[data-down]'))

test('shows which buttons are down', () => {
  keyboard('keydown', 'ArrowLeft')
  pointer('pointerdown', 'OK')
  expect(buttonsDown()).toEqual(['Left', 'OK'])
  keyboard('keyup', 'ArrowLeft')
  expect(buttonsDown()).toEqual(['OK'])
  manager.state({ screen: 'paused' })
  expect(buttonsDown()).toEqual([])
})

test('keeps holding a button when something else changes', () => {
  pointer('pointerdown', 'OK')
  manager.received()
  manager.state({ battery: { level: 83, state: 'charging' } })
  expect(manager.received()).toEqual([])
  expect(buttonsDown()).toEqual(['OK'])
})

test.each([
  ['Up', '↑', 'ArrowUp'],
  ['Down', '↓', 'ArrowDown'],
  ['Left', '←', 'ArrowLeft'],
  ['Right', '→', 'ArrowRight'],
  ['OK', 'Enter', 'Enter'],
  ['Back', 'Esc', 'Escape'],
])('shows on %s that %s presses it', (name, shown, key) => {
  expect(seen(button(name))).toBe(`${name} ${shown}`)
  keyboard('keydown', key)
  expect(buttonsDown()).toEqual([name])
})

test('makes one short press of a button that is used without a pointer', () => {
  button('OK').click()
  expect(manager.received()).toEqual([down('ok'), up('ok')])
})

test('does not press again for the click that follows a pointer', () => {
  pointer('pointerdown', 'OK')
  pointer('pointerup', 'OK')
  button('OK').dispatchEvent(new PointerEvent('click', { bubbles: true, detail: 1 }))
  expect(manager.received()).toEqual([down('ok'), up('ok')])
})

test('keeps Enter that is held down from using a button again and again, but lets other keys scroll and move on', () => {
  const browserMayAct = (key: string, repeat: boolean) =>
    button('OK').dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, key, repeat }))
  expect(browserMayAct('Enter', false)).toBe(true)
  expect(browserMayAct('Enter', true)).toBe(false)
  expect(browserMayAct('ArrowDown', true)).toBe(true)
  expect(browserMayAct('Tab', true)).toBe(true)
})

test('says in words whether the keyboard controls the Flipper', () => {
  expect(seen()).toContain('Click the screen to use your keyboard.')
  screen().focus()
  expect(seen()).toContain('Your keyboard controls the Flipper.')
  expect(seen()).not.toContain('Click the screen')
  screen().blur()
  expect(seen()).toContain('Click the screen to use your keyboard.')
  expect(seen()).not.toContain('Your keyboard')
})

test('says nothing about the keyboard while there is no screen to click', () => {
  manager.state({ phase: 'searching', screen: 'off' })
  expect(seen()).not.toContain('keyboard')
  manager.state()
  expect(seen()).toContain('Click the screen to use your keyboard.')
})

test('puts the keyboard on the screen when the launched app is open', () => {
  button('OK').focus()
  manager.send({ type: 'focus_remote' })
  expect(document.activeElement).toBe(screen())
})

test('holds OK until both Enter keys are up', () => {
  keyboard('keydown', 'Enter')
  keyboard('keydown', 'Enter', { code: 'NumpadEnter' })
  keyboard('keyup', 'Enter')
  expect(manager.received()).toEqual([down('ok')])
  keyboard('keyup', 'Enter', { code: 'NumpadEnter' })
  expect(manager.received()).toEqual([up('ok')])
})

test.each([
  ['there is no Flipper', { phase: 'searching', screen: 'off' }],
  ['the picture is paused', { screen: 'paused' }],
] as const)('marks the buttons as doing nothing while %s', (_, state) => {
  expect(button('OK').getAttribute('aria-disabled')).toBe('false')
  manager.state(state)
  expect(button('OK').getAttribute('aria-disabled')).toBe('true')
  manager.state()
  expect(button('OK').getAttribute('aria-disabled')).toBe('false')
})

test('does not promise any control while the picture is paused', () => {
  screen().focus()
  manager.state({ screen: 'paused' })
  expect(seen(get('#caption'))).toBe('Buttons and keys are off for a moment.')
  manager.state()
  expect(seen(get('#caption'))).toBe('Your keyboard controls the Flipper.')
  manager.state({ screen: 'paused' })
  screen().blur()
  expect(seen(get('#caption'))).toBe('Buttons and keys are off for a moment.')
  manager.state()
  expect(seen(get('#caption'))).toBe('Click the screen to use your keyboard.')
})

test('does not scroll to the screen while a button is being pressed', () => {
  const focus = vi.spyOn(screen(), 'focus')
  pointer('pointerdown', 'OK')
  expect(focus).toHaveBeenCalledExactlyOnceWith({ preventScroll: true })
})

const away = { phase: 'searching', screen: 'off' } as const

const tooOld = { code: 'old_firmware', text: 'Firmware 1.4.3 is too old.', next: 'Stop the manager.', detail: 'Tested with 1.5.1' }
const busy = { code: 'busy', text: "The Flipper is busy and can't open NFC now.", next: 'Wait a moment, then try again.', detail: '' }

/** Chrome takes the keyboard from something at the moment it is hidden, Safari a little later, happy-dom never. */
const takeKeyboardAtOnce = () => {
  const toggle = Element.prototype.toggleAttribute
  vi.spyOn(Element.prototype, 'toggleAttribute').mockImplementation(function (this: Element, ...change) {
    const on = toggle.apply(this, change)
    const active = document.activeElement
    if (active instanceof HTMLElement && active.closest('[hidden]')) active.blur()
    return on
  })
}

describe.each([
  ['Chrome', takeKeyboardAtOnce],
  ['Safari', () => {}],
])('when something that has the keyboard is hidden, in %s', (_, likeThisBrowser) => {
  beforeEach(likeThisBrowser)

  test('gives the keyboard back to the screen when the Flipper returns, but only once', () => {
    screen().focus()
    manager.state(away)
    expect(document.activeElement).toBe(document.body)
    manager.state()
    expect(document.activeElement).toBe(screen())
    screen().blur()
    manager.state({ locked: true })
    expect(document.activeElement).toBe(document.body)
  })

  test('leaves the keyboard where someone has put it in the meantime', () => {
    screen().focus()
    manager.state(away)
    button('OK').focus()
    manager.state()
    expect(document.activeElement).toBe(button('OK'))
  })

  test('does not take it after Refresh, because the next Enter would press OK on the Flipper', () => {
    button('Refresh').focus()
    manager.state(away)
    get('#refresh').blur() // at the latest now, in Safari
    manager.state()
    expect(document.activeElement).toBe(document.body)
  })

  test.each([
    ['"Check again"', () => button('Check again').focus()],
    ['"Check again", which was clicked', () => button('Check again').click()],
    ['the technical details of a problem', () => get('#problem summary').focus()],
    ['"Dismiss", which was used in the meantime', () => button('Dismiss').click()],
  ])('gives the keyboard to the screen when the Flipper returns and it was on %s', (_, happens) => {
    manager.send({ type: 'message', message: busy })
    manager.state({ ...away, phase: 'update_needed', problem: tooOld })
    happens()
    expect(document.activeElement?.closest('[hidden]')).toBeNull() // happy-dom would allow it, browsers don't
    manager.state({ ...away, phase: 'connecting' })
    manager.state()
    expect(document.activeElement).toBe(screen())
  })
})
