import { beforeEach, expect, test, vi } from 'vitest'
import type { Confirm } from './protocol'
import { button, type FakeManager, get, openPage, seen } from './testing'

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.accept()
  manager.state()
})

const ask = (more: Partial<Confirm> = {}) =>
  manager.send({ type: 'confirm', confirm: { id: 'q1', target: 'NFC', closeApp: true, openName: 'Sub-GHz', takesUSB: false, lends: false, ...more } })

const closing = "Sub-GHz is open on the Flipper. Anything you haven't saved there will be lost."
const leaving = 'This disconnects the manager until you close Remote (USB) on the Flipper.'
const lend = { target: 'SD Card Reader', takesUSB: true, lends: true }
const stopping = "This stops the live screen and the Flipper's apps until you eject the card."

test.each([
  ['an open app with a name', {}, 'Close Sub-GHz?', closing, 'Close it and continue'],
  [
    'an open app without a name',
    { openName: '' },
    'Close the open app?',
    "An app is open on the Flipper, but it doesn't say which one. Anything you haven't saved there will be lost.",
    'Close it and continue',
  ],
  [
    "an open app with a name that can't be seen",
    { openName: '\u200b' },
    'Close the open app?',
    "An app is open on the Flipper, but it doesn't say which one. Anything you haven't saved there will be lost.",
    'Close it and continue',
  ],
  [
    'an open app with a name that looks empty',
    { openName: '\u3164' },
    'Close the open app?',
    "An app is open on the Flipper, but it doesn't say which one. Anything you haven't saved there will be lost.",
    'Close it and continue',
  ],
  [
    'an app without a name that takes USB',
    { target: '', closeApp: false, openName: '', takesUSB: true },
    'Open the app?',
    'This disconnects the manager until you close the app on the Flipper.',
    'Open it',
  ],
  ['an app that takes USB', { target: 'Remote (USB)', closeApp: false, openName: '', takesUSB: true }, 'Open Remote (USB)?', leaving, 'Open it'],
  [
    'both',
    { target: 'Remote (USB)', takesUSB: true },
    'Close Sub-GHz?',
    `${closing} Opening Remote (USB) disconnects the manager until you close it on the Flipper.`,
    'Close it and continue',
  ],
  ['a lend of the SD card', { ...lend, closeApp: false, openName: '' }, 'Show the SD card in Finder?', stopping, 'Show it'],
  [
    'a lend of the SD card while an app is open',
    lend,
    'Close Sub-GHz?',
    `${closing} Showing the SD card in Finder stops the live screen and the Flipper's apps until you eject the card.`,
    'Close it and continue',
  ],
])('asks before a launch that meets %s', (_, question, title, text, action) => {
  ask(question)
  expect(get('dialog').hasAttribute('open')).toBe(true)
  expect(seen(get('dialog h2'))).toBe(title)
  expect(seen(get('dialog'))).toBe(`${title} ${text} Cancel ${action}`)
})

test('gives Cancel the keyboard when it opens', () => {
  ask()
  expect(document.activeElement).toBe(button('Cancel'))
})

const answer = (accept: boolean, id = 'q1') => ({ type: 'answer', id, accept })

test.each([
  ['Close it and continue', true],
  ['Cancel', false],
])('answers once when "%s" is clicked, and goes away', (name, accept) => {
  ask()
  vi.advanceTimersByTime(500)
  const clicked = button(name)
  clicked.click()
  clicked.click()
  expect(manager.received()).toEqual([answer(accept)])
  expect(document.querySelector('dialog')).toBeNull()
})

test('cancels once when Escape closes it', () => {
  ask()
  // What a browser does with Escape: it closes the dialog by itself.
  const dialog = get('dialog') as HTMLDialogElement
  dialog.close()
  expect(manager.received()).toEqual([answer(false)])
  expect(document.querySelector('dialog')).toBeNull()
})

test('goes away without an answer when the manager takes the question back', () => {
  ask()
  manager.send({ type: 'confirm_closed', id: 'an older one' })
  expect(document.querySelectorAll('dialog')).toHaveLength(1)
  manager.send({ type: 'confirm_closed', id: 'q1' })
  expect(document.querySelectorAll('dialog')).toHaveLength(0)
  manager.send({ type: 'confirm_closed', id: 'q1' })
  expect(manager.received()).toEqual([])
})

test('replaces a question with a newer one, and answers only the newer one', () => {
  ask()
  const oldAccept = button('Close it and continue')
  ask({ id: 'q2', openName: 'NFC' })
  expect(document.querySelectorAll('dialog')).toHaveLength(1)
  expect(seen(get('dialog h2'))).toBe('Close NFC?')
  expect(document.activeElement).toBe(button('Cancel'))
  oldAccept.click()
  expect(manager.received()).toEqual([])
  vi.advanceTimersByTime(1000)
  button('Close it and continue').click()
  expect(manager.received()).toEqual([answer(true, 'q2')])
})

test.each([
  ['a first question', () => ask({ id: 'q2' })],
  [
    'a question that replaces another',
    () => {
      ask()
      ask({ id: 'q2' })
    },
  ],
  [
    'a question that follows a yes',
    () => {
      ask()
      vi.advanceTimersByTime(500)
      button('Close it and continue').click()
      manager.received()
      ask({ id: 'q2' })
    },
  ],
])('takes no yes for half a second on %s, because the click may be meant for what was there before', (_, happens) => {
  happens()
  vi.advanceTimersByTime(499)
  button('Close it and continue').click()
  expect(manager.received()).toEqual([])
  vi.advanceTimersByTime(1)
  button('Close it and continue').click()
  expect(manager.received()).toEqual([answer(true, 'q2')])
})

const nfc = { path: '/ext/apps/NFC/nfc.fap', name: 'NFC', category: 'NFC', unavailable: '', hint: '', takesUSB: false, lends: false }

test.each([
  ['an answer', () => button('Cancel').click()],
  ['the manager took the question back', () => manager.send({ type: 'confirm_closed', id: 'q1' })],
])('takes no click on the page for half a second after %s, because it may have been meant for the question', (_, goesAway) => {
  const clickBelow = () => {
    button('OK').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    button('NFC').dispatchEvent(new PointerEvent('click', { bubbles: true, detail: 2 }))
  }
  manager.state({ apps: [nfc] })
  ask()
  goesAway()
  manager.received()
  vi.advanceTimersByTime(499)
  clickBelow()
  expect(manager.received()).toEqual([])
  vi.advanceTimersByTime(1)
  clickBelow()
  expect(manager.received()).toEqual([{ type: 'key', key: 'ok', down: true }, { type: 'launch', path: nfc.path }])
})

test('takes Enter on an app at once after a question', () => {
  manager.state({ apps: [nfc] })
  ask()
  button('Cancel').click()
  manager.received()
  button('NFC').dispatchEvent(new PointerEvent('click', { bubbles: true, detail: 0 }))
  expect(manager.received()).toEqual([{ type: 'launch', path: nfc.path }])
})

test('goes away when the manager stops', () => {
  ask()
  manager.drop()
  manager.drop() // the page tries again at once
  expect(document.querySelector('dialog')).toBeNull()
})

test('takes Cancel at once, also on a question that has just replaced another', () => {
  ask()
  ask({ id: 'q2' })
  button('Cancel').dispatchEvent(new PointerEvent('click', { bubbles: true, detail: 1 }))
  expect(manager.received()).toEqual([answer(false, 'q2')])
})

// In happy-dom the page behind a question can always be used, and the keyboard
// never returns to where it was. So these two can only look at the calls.
test('blocks the page behind it', () => {
  const showModal = vi.spyOn(HTMLDialogElement.prototype, 'showModal')
  ask()
  expect(showModal).toHaveBeenCalledOnce()
})

test('is closed before it is removed, which gives the keyboard back to the app that was chosen', () => {
  const close = vi.spyOn(HTMLDialogElement.prototype, 'close')
  ask()
  button('Cancel').click()
  expect(close).toHaveBeenCalledOnce()
})

test('is named by its question and described by its text for a screen reader', () => {
  ask()
  const part = (attribute: string) => seen(get(`#${get('dialog').getAttribute(attribute)}`))
  expect(part('aria-labelledby')).toBe('Close Sub-GHz?')
  expect(part('aria-describedby')).toBe(closing)
})

test('is announced as a warning, not as any dialog', () => {
  ask()
  expect(get('dialog').getAttribute('role')).toBe('alertdialog')
})
