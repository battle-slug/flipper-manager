import { beforeEach, expect, test } from 'vitest'
import type { App, Message, State } from './protocol'
import { button, type FakeManager, get, openPage, seen } from './testing'

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.accept()
})

const nfc: App = {
  path: '/ext/apps/NFC/nfc.fap', name: 'NFC', category: 'NFC', unavailable: '', hint: '', takesUSB: false, lends: false,
}
const reader: App = {
  path: '/ext/apps/USB/sd_card_reader.fap', name: 'SD Card Reader', category: 'USB', unavailable: '', hint: '', takesUSB: true, lends: true,
}

test('offers to show the SD card in Finder while an app that lends it is listed', () => {
  manager.state({ apps: [nfc] })
  expect(seen()).not.toContain('Show SD card in Finder')
  manager.state({ apps: [nfc, reader] })
  expect(seen(get('#apps'))).toContain('Show SD card in Finder')
  manager.state({ apps: [nfc] })
  expect(seen()).not.toContain('Show SD card in Finder')
})

test('asks the manager once to lend the card, and takes the last message away', () => {
  manager.state({ apps: [nfc, reader] })
  manager.send({ type: 'message', message: { code: 'busy', text: "The Flipper is busy and can't open NFC now.", next: 'Wait a moment, then try again.', detail: '' } })
  button('Show SD card in Finder').click()
  button('Show SD card in Finder').click()
  expect(manager.received()).toEqual([{ type: 'lend' }])
  expect(seen()).not.toContain('The Flipper is busy')
})

test('lends nothing while the Flipper is busy or not ready, and shows while it is lending', () => {
  const lend = () => button('Show SD card in Finder')
  manager.state({ apps: [nfc, reader], launch: { path: nfc.path, name: 'NFC', step: 'starting' } })
  lend().click()
  expect(lend().getAttribute('aria-disabled')).toBe('true')
  expect(lend().getAttribute('aria-busy')).toBe('false')
  manager.state({ apps: [nfc, reader], launch: { path: reader.path, name: 'SD Card Reader', step: 'checking' } })
  lend().click()
  expect(lend().getAttribute('aria-busy')).toBe('true')
  manager.state({ phase: 'connecting', apps: [nfc, reader] })
  lend().click()
  expect(manager.received()).toEqual([])
  manager.state({ apps: [nfc, reader] })
  expect(lend().getAttribute('aria-disabled')).toBe('false')
  expect(lend().getAttribute('aria-busy')).toBe('false')
})

test('can lend again after a question that changed nothing in the state', () => {
  manager.state({ apps: [nfc, reader] })
  button('Show SD card in Finder').click()
  manager.send({ type: 'confirm', confirm: { id: 'q1', target: 'SD Card Reader', closeApp: false, openName: '', takesUSB: true, lends: true } })
  button('Cancel').click()
  button('Show SD card in Finder').click()
  expect(manager.received()).toEqual([{ type: 'lend' }, { type: 'answer', id: 'q1', accept: false }, { type: 'lend' }])
})

const lending: Message = { code: 'lending', text: 'Your Flipper is handing its SD card to your Mac.', next: 'This takes a few seconds.', detail: '' }

/** The state while the card is lent: no connection, so nothing about the Flipper. */
const lent = (problem: Message, card: State['card'] = null): Partial<State> => ({
  phase: 'lent', problem, card, device: null, battery: null, storage: null, screen: 'off',
})

test('says in place of the screen how far the lend is, and that the apps come back with the card', () => {
  manager.state(lent(lending))
  expect(seen(get('header'))).toBe('Flipper Manager SD card lent')
  expect(seen(get('#stage'))).toBe('Your Flipper is handing its SD card to your Mac. This takes a few seconds.')
  expect(seen(get('#apps'))).toBe('Apps Your apps appear here once the Flipper has its SD card back.')
})

const inFinder: Message = {
  code: 'in_finder',
  text: "Your Flipper's SD card is in Finder as Flipper_SD.",
  next: "Eject it in Finder or here when you're done. The Flipper takes it back, and this page connects again by itself.",
  detail: '',
}
const notMounted: Message = {
  code: 'not_mounted',
  text: "Your Mac has the card but doesn't show its files.",
  next: "If your Mac says that it can't read the card, choose Eject, never Initialize.",
  detail: '',
}

/** The buttons that the stage offers now. */
const offered = () => [...get('#stage').querySelectorAll('button')].filter((element) => !element.hidden).map(({ textContent }) => textContent)

test('offers Open in Finder and Eject while the Mac shows the card, and Open only if Finder can show its files', () => {
  manager.state(lent(lending))
  expect(offered()).toEqual([])
  manager.state(lent(inFinder, { open: true }))
  expect(seen(get('#stage'))).toBe(`${inFinder.text} ${inFinder.next} Open in Finder Eject`)
  manager.state(lent(notMounted, { open: false }))
  expect(offered()).toEqual(['Eject'])
  manager.state(lent(inFinder)) // the Mac's last answer made no sense
  expect(offered()).toEqual([])
  manager.state()
  expect(offered()).toEqual([])
})

test('asks the manager to show the card in Finder, as often as asked, or to eject it', () => {
  manager.state(lent(inFinder, { open: true }))
  button('Open in Finder').click()
  button('Open in Finder').click() // Finder may have been closed since; a working open gets no answer
  button('Eject').click()
  expect(manager.received()).toEqual([{ type: 'open_card' }, { type: 'open_card' }, { type: 'eject_card' }])
})

const refused: Message = {
  code: 'eject_refused',
  text: "Your Mac can't eject the card while a program uses a file on it.",
  next: 'Close that file, then try again.',
  detail: 'diskutil eject failed',
}

test('ejects once, and shows it at work until the Mac has said no or the card has left', () => {
  const eject = () => button('Eject')
  manager.state(lent(inFinder, { open: true }))
  eject().click()
  eject().click()
  expect(manager.received()).toEqual([{ type: 'eject_card' }])
  expect(eject().getAttribute('aria-busy')).toBe('true')
  manager.send({ type: 'message', message: refused })
  expect(seen()).toContain(`${refused.text} ${refused.next}`)
  expect(eject().getAttribute('aria-busy')).toBe('false')
  eject().click()
  expect(manager.received()).toEqual([{ type: 'eject_card' }])
  expect(seen()).not.toContain(refused.text)
  manager.state(lent({ ...lending, code: 'returning', text: 'Your Flipper is taking its SD card back.' }))
  manager.state(lent(inFinder, { open: true })) // plugged in again before it was back
  expect(eject().getAttribute('aria-busy')).toBe('false')
})

const returning: Message = { code: 'returning', text: 'Your Flipper is taking its SD card back.', next: 'This takes a few seconds.', detail: '' }
const leftFinder: Message = {
  code: 'left_finder',
  text: 'The card left Finder without being ejected.',
  next: 'Plug the Flipper in again. If the card shows up in Finder, eject it there.',
  detail: '',
}
const openFailed: Message = { code: 'open_failed', text: "Finder didn't show the card.", next: 'Look for it in the Finder sidebar, under Locations.', detail: '' }

test.each([
  ['an eject that the Mac refused', refused, lent(returning)],
  ['an eject that the Mac refused', refused, {}],
  ['Finder that failed to show the card', openFailed, lent(leftFinder)],
])('takes back what it said about %s once the card has left the Mac', (_, message, after) => {
  manager.state(lent(inFinder, { open: true }))
  manager.send({ type: 'message', message })
  manager.state(lent(inFinder)) // the Mac's last answer made no sense, so the card may still be there
  expect(seen()).toContain(message.text)
  manager.state(after)
  expect(seen()).not.toContain(message.text)
  expect(seen()).not.toContain('Dismiss')
})

const notLent = (next: string): Message => ({ code: 'not_lent', text: "The Flipper didn't hand over its SD card.", next, detail: '' })
const readerOpen: Partial<State> = { apps: [nfc, reader], appOpen: true, appName: 'SD Card Reader' }

test('puts the keyboard on the screen when the reader that did not lend the card is open, where its screen says why', () => {
  manager.state(readerOpen)
  button('Show SD card in Finder').focus()
  manager.send({ type: 'message', message: notLent('Its screen says why. Press Back there, then try again.') })
  expect(document.activeElement).toBe(get('[role=application]'))
})

test('leaves the keyboard where it is when the reader that did not lend the card has closed', () => {
  manager.state({ apps: [nfc, reader] })
  button('Show SD card in Finder').focus()
  manager.send({ type: 'message', message: notLent('Try again.') })
  expect(document.activeElement).toBe(button('Show SD card in Finder'))
})

test('takes back that the Flipper did not lend the card once it has', () => {
  manager.state(readerOpen)
  manager.send({ type: 'message', message: notLent('Its screen says why. Press Back there, then try again.') })
  manager.state(readerOpen)
  expect(seen()).toContain("The Flipper didn't hand over its SD card.")
  manager.state(lent(lending)) // OK on the reader's screen
  expect(seen()).not.toContain("didn't hand over")
  expect(seen()).not.toContain('Dismiss')
})

test('gives the keyboard to the screen once the Flipper is back, if Show SD card in Finder had it when the card was lent', () => {
  manager.state({ apps: [nfc, reader] })
  button('Show SD card in Finder').focus()
  manager.state(lent(lending))
  expect(document.activeElement).toBe(document.body)
  manager.state({ apps: [nfc, reader] })
  expect(document.activeElement).toBe(get('[role=application]'))
})

test('gives the keyboard to the screen once the Flipper is back, if Eject had it', () => {
  manager.state(lent(inFinder, { open: true }))
  button('Eject').focus()
  button('Eject').click()
  manager.state(lent(returning))
  expect(document.activeElement).toBe(document.body)
  manager.state({ apps: [nfc, reader] })
  expect(document.activeElement).toBe(get('[role=application]'))
})

test("shows the card's name as text, never as part of the page", () => {
  const name = '<b>Zebra</b> & <img src=x onerror=alert(1)>'
  manager.state(lent({ ...inFinder, text: `Your Flipper's SD card is in Finder as ${name}.` }, { open: true }))
  expect(seen(get('#stage'))).toContain(`in Finder as ${name}.`)
  expect(get('#stage').querySelector('b, img')).toBeNull()
})
