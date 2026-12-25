import { beforeEach, expect, test } from 'vitest'
import type { App } from './protocol'
import { button, type FakeManager, get, openPage, seen } from './testing'

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.accept()
})

const nfc: App = {
  path: '/ext/apps/NFC/nfc.fap', name: 'NFC', category: 'NFC', unavailable: '', hint: '', takesUSB: false, lends: false,
}
const watch = '/ext/apps/Tools/set_my_watch.fap'
const what = "Sends your Mac's time to the Flipper and opens Set My Watch there. Check the time and press OK, then start a receive on the watch."
const set = () => button('Set my watch')

test('offers to set the watch while apps are listed, whatever they are, and says what happens', () => {
  manager.state({ apps: [] })
  expect(seen()).not.toContain('Set my watch')
  manager.state({ apps: [nfc] })
  expect(seen(get('#apps'))).toContain(`Set my watch ${what}`)
  expect(get(`#${set().getAttribute('aria-describedby')}`).textContent).toBe(what)
  manager.state({ apps: [] })
  expect(seen()).not.toContain('Set my watch')
  expect(seen()).not.toContain(what)
})

test('asks the manager once to set the watch, and takes the last message away', () => {
  manager.state({ apps: [nfc] })
  manager.send({ type: 'message', message: { code: 'busy', text: "The Flipper is busy and can't open NFC now.", next: 'Wait a moment, then try again.', detail: '' } })
  set().click()
  set().click()
  expect(manager.received()).toEqual([{ type: 'set_watch' }])
  expect(seen()).not.toContain('The Flipper is busy')
})

test('sets nothing while the Flipper is busy or not ready, and shows while it is at work', () => {
  manager.state({ apps: [nfc], launch: { path: nfc.path, name: 'NFC', step: 'starting' } })
  set().click()
  expect(set().getAttribute('aria-disabled')).toBe('true')
  expect(set().getAttribute('aria-busy')).toBe('false')
  manager.state({ apps: [nfc], launch: { path: watch, name: 'Set My Watch', step: 'starting' } })
  set().click()
  expect(set().getAttribute('aria-busy')).toBe('true')
  manager.state({ phase: 'connecting', apps: [nfc] })
  set().click()
  expect(manager.received()).toEqual([])
  manager.state({ apps: [nfc] })
  expect(set().getAttribute('aria-disabled')).toBe('false')
  expect(set().getAttribute('aria-busy')).toBe('false')
})

test('says what went wrong, and can then try again', () => {
  manager.state({ apps: [nfc] })
  set().click()
  manager.send({ type: 'message', message: { code: 'app_missing', text: "The Set My Watch app isn't on the Flipper's SD card.", next: 'Install it as the setup guide (docs/setup.md) says, then try again.', detail: '' } })
  expect(seen(get('#message'))).toContain("The Set My Watch app isn't on the Flipper's SD card. Install it as the setup guide (docs/setup.md) says, then try again.")
  set().click()
  expect(manager.received()).toEqual([{ type: 'set_watch' }, { type: 'set_watch' }])
})

test('gives the keyboard to the screen once the app is open, and keeps it on the page when the Flipper goes', () => {
  manager.state({ apps: [nfc] })
  set().focus()
  manager.send({ type: 'focus_remote' })
  expect(document.activeElement).toBe(get('#screen'))
  set().focus()
  manager.state({ phase: 'connecting' })
  manager.state({ apps: [nfc] })
  expect(document.activeElement).toBe(get('#screen'))
})
