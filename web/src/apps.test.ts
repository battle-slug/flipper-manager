import { assert, beforeEach, expect, test } from 'vitest'
import type { App } from './protocol'
import { button, type FakeManager, get, openPage, seen } from './testing'

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.accept()
})

const app = (path: string, name: string, category: string, more: Partial<App> = {}): App => ({
  path: `/ext/apps/${path}`, name, category, unavailable: '', hint: '', takesUSB: false, lends: false, ...more,
})

const bluetooth = app('Bluetooth/hid_ble.fap', 'Remote', 'Bluetooth')

const gpio = app('GPIO/gpio.fap', 'GPIO', 'GPIO', { hint: 'Its USB-UART bridge only works with the manager stopped' })
const badUSB = app('USB/bad_usb.fap', 'Bad USB', 'USB', {
  unavailable: 'Needs the USB connection. Use it on the Flipper with the manager stopped',
})
const usb = app('USB/hid_usb.fap', 'Remote', 'USB', { takesUSB: true })

/** The names of the groups in the list, each with what its rows say. */
const list = () =>
  [...get('#apps').querySelectorAll('h3')].map((heading) => [
    heading.textContent,
    ...[...(heading.parentElement?.querySelectorAll('li') ?? [])].map((row) => seen(row)),
  ])

test('lists the apps by category, with what there is to know about each', () => {
  manager.state({ apps: [badUSB, bluetooth, gpio, usb] })
  expect(list()).toEqual([
    ['USB', 'Bad USB Needs the USB connection. Use it on the Flipper with the manager stopped', 'Remote'],
    ['Bluetooth', 'Remote'],
    ['GPIO', 'GPIO Its USB-UART bridge only works with the manager stopped'],
  ])
})

test('gives the reason why an app is unavailable before any hint', () => {
  manager.state({ apps: [{ ...badUSB, hint: 'Types like a keyboard' }] })
  expect(list()).toEqual([['USB', 'Bad USB Needs the USB connection. Use it on the Flipper with the manager stopped']])
})

/** The row with this name in the group with this heading. */
const row = (category: string, name: string): HTMLButtonElement => {
  const group = [...get('#apps').querySelectorAll('h3')].find(({ textContent }) => textContent === category)?.parentElement
  const found = [...(group?.querySelectorAll('button') ?? [])].find((element) => seen(element).startsWith(name))
  assert(found, `no row ${name} under ${category}`)
  return found
}

test('launches an app with one click on its row', () => {
  manager.state({ apps: [bluetooth, usb] })
  row('USB', 'Remote').click()
  expect(manager.received()).toEqual([{ type: 'launch', path: '/ext/apps/USB/hid_usb.fap' }])
})

test('does not launch an app that is unavailable', () => {
  manager.state({ apps: [badUSB, usb] })
  row('USB', 'Bad USB').click()
  expect(manager.received()).toEqual([])
  expect(row('USB', 'Bad USB').getAttribute('aria-disabled')).toBe('true')
  expect(row('USB', 'Remote').getAttribute('aria-disabled')).toBe('false')
})

test('shows progress in the row that is being launched and ignores further clicks', () => {
  const apps = [bluetooth, gpio, usb]
  manager.state({ apps, appOpen: true, appName: 'Sub-GHz', launch: { path: usb.path, name: 'Remote', step: 'closing' } })
  expect(list()).toEqual([
    ['Bluetooth', 'Remote'],
    ['GPIO', 'GPIO Its USB-UART bridge only works with the manager stopped'],
    ['USB', 'Remote Closing Sub-GHz'],
  ])
  row('USB', 'Remote').click()
  row('GPIO', 'GPIO').click()
  expect(manager.received()).toEqual([])
  expect(row('GPIO', 'GPIO').getAttribute('aria-disabled')).toBe('true')
  manager.state({ apps })
  expect(seen(row('USB', 'Remote'))).toBe('Remote')
  row('GPIO', 'GPIO').click()
  expect(manager.received()).toEqual([{ type: 'launch', path: '/ext/apps/GPIO/gpio.fap' }])
})

test('goes on to the start once the open app has closed', () => {
  manager.state({ apps: [usb], appOpen: false, launch: { path: usb.path, name: 'Remote', step: 'closing' } })
  expect(list()).toEqual([['USB', 'Remote Starting Remote']])
})

test('leaves the hint in its place while the row shows progress, so that the rows below stay where they are', () => {
  manager.state({ apps: [gpio], launch: { path: gpio.path, name: 'GPIO', step: 'starting' } })
  const texts = [...row('GPIO', 'GPIO').children].map(({ textContent }) => textContent)
  expect(texts).toEqual(['GPIO', 'Its USB-UART bridge only works with the manager stopped', 'Starting GPIO'])
})

test('changes nothing in the page when the same state comes again', () => {
  const invisible = { ...gpio, hint: 'Its USB-UART\u200b bridge' }
  const state = { apps: [badUSB, bluetooth, invisible, usb], appOpen: true, appName: 'Sub-GHz', locked: true }
  manager.state(state)
  const changes = new MutationObserver(() => {})
  changes.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true })
  manager.state(state)
  expect(changes.takeRecords()).toEqual([])
})

test('keeps the keyboard on a row while other apps come and go', () => {
  const games = app('Games/snake_game.fap', 'Snake Game', 'Games')
  manager.state({ apps: [bluetooth, gpio, usb] })
  const focused = row('USB', 'Remote')
  focused.focus()
  manager.state({ apps: [games, badUSB, usb] })
  expect(document.activeElement).toBe(focused)
  expect(list()).toEqual([
    ['Games', 'Snake Game'],
    ['USB', 'Bad USB Needs the USB connection. Use it on the Flipper with the manager stopped', 'Remote'],
  ])
})

test.each([
  ['the next row', [bluetooth, usb], () => row('USB', 'Remote')],
  ['the row before, if there is no next one', [bluetooth], () => row('Bluetooth', 'Remote')],
  ['Refresh, if no row is left', [], () => button('Refresh')],
])('when the row with the keyboard disappears, moves it to %s, so that nobody loses the place', (_, apps, next) => {
  manager.state({ apps: [bluetooth, gpio, usb] })
  row('GPIO', 'GPIO').focus()
  manager.state({ apps })
  expect(document.activeElement).toBe(next())
})

test('launches once when a row is clicked twice before the manager answers', () => {
  manager.state({ apps: [gpio, usb] })
  row('GPIO', 'GPIO').click()
  row('GPIO', 'GPIO').click()
  row('USB', 'Remote').click()
  expect(manager.received()).toEqual([{ type: 'launch', path: '/ext/apps/GPIO/gpio.fap' }])
  manager.state({ apps: [gpio, usb] })
  row('USB', 'Remote').click()
  expect(manager.received()).toEqual([{ type: 'launch', path: '/ext/apps/USB/hid_usb.fap' }])
})

test.each([
  ['only a message', () => manager.send({ type: 'message', message: { code: 'start_failed', text: "GPIO couldn't start.", next: '', detail: '' } })],
  [
    'only a question, which is cancelled',
    () => {
      manager.send({ type: 'confirm', confirm: { id: 'q1', target: 'GPIO', closeApp: true, openName: '', takesUSB: false, lends: false } })
      button('Cancel').click()
    },
  ],
  ['only the news that the app was open already', () => manager.send({ type: 'focus_remote' })],
])('launches again after an answer that brings no new state: %s', (_, answer) => {
  manager.state({ apps: [gpio, usb] })
  row('GPIO', 'GPIO').click()
  answer()
  manager.received()
  row('USB', 'Remote').click()
  expect(manager.received()).toEqual([{ type: 'launch', path: '/ext/apps/USB/hid_usb.fap' }])
})

test('ignores clicks while something is being launched from another tab', () => {
  manager.state({ apps: [gpio, usb] })
  manager.state({ apps: [gpio, usb], launch: { path: usb.path, name: 'Remote', step: 'checking' } })
  row('GPIO', 'GPIO').click()
  expect(manager.received()).toEqual([])
  expect(row('GPIO', 'GPIO').getAttribute('aria-disabled')).toBe('true')
})

test('reads the list again on request', () => {
  manager.state({ apps: [gpio] })
  button('Refresh').click()
  expect(manager.received()).toEqual([{ type: 'refresh_apps' }])
})

test('shows on the button that the list is being read', () => {
  manager.state({ apps: [gpio], appsLoading: true })
  expect(button('Refresh').getAttribute('aria-busy')).toBe('true')
  manager.state({ apps: [gpio] })
  expect(button('Refresh').getAttribute('aria-busy')).toBe('false')
})

test('gives the reason and the next step when there is no list', () => {
  const appsProblem = { code: 'no_sd_card', text: 'No SD card found.', next: 'Insert the SD card to see your apps.', detail: 'storage info /ext: not ready' }
  manager.state({ appsProblem })
  expect(seen(get('#apps'))).toContain('No SD card found. Insert the SD card to see your apps. Technical details')
  manager.state({ apps: [gpio] })
  expect(seen(get('#apps'))).not.toContain('SD card')
})

test('says that it is reading the apps until there is a list, or a reason why there is none', () => {
  manager.state()
  expect(seen(get('#apps'))).toBe('Apps Refresh No app is open Reading your apps')
  manager.state({ apps: [gpio] })
  expect(seen(get('#apps'))).not.toContain('Reading')
  manager.state({ appsProblem: { code: 'no_card', text: 'There is no SD card in the Flipper.', next: 'Insert the SD card to see your apps.', detail: '' } })
  expect(seen(get('#apps'))).not.toContain('Reading')
})

test.each([
  ['Sub-GHz is open', { appOpen: true, appName: 'Sub-GHz' }],
  ['An app is open', { appOpen: true }],
  ['No app is open', {}],
])('says above the list: %s', (text, state) => {
  manager.state({ ...state, apps: [gpio] })
  expect(seen(get('#apps'))).toContain(text)
})

test('offers nothing to launch or refresh while the Flipper is not ready', () => {
  manager.state({ phase: 'searching', screen: 'off' })
  expect(seen(get('#apps'))).toBe('Apps Your apps appear here once the Flipper is connected.')
  manager.state({ phase: 'connecting', screen: 'off', apps: [gpio] })
  row('GPIO', 'GPIO').click()
  expect(manager.received()).toEqual([])
  manager.state({ apps: [gpio] })
  expect(seen(get('#apps'))).not.toContain('Your apps appear here')
  expect(seen(get('#apps'))).toContain('Refresh')
})

test('shows names from the Flipper as text, never as HTML', () => {
  const name = '<img src=x onerror=alert(1)>'
  manager.state({ apps: [app('Games/a.fap', name, '<b>Games</b>')], appOpen: true, appName: name, device: { name, firmware: name } })
  expect(list()).toEqual([['<b>Games</b>', name]])
  expect(document.querySelectorAll('img, b')).toHaveLength(0)
  expect(seen(get('header'))).toContain(name)
})

test.each([
  ['empty', ''],
  ['only spaces', '   '],
  ['invisible', '\u200b\u202e\u0007'],
  ['only fillers', '\u3164\u2800 \u115f\u1160\uffa0\ufe0f'],
])('gives a name that is %s something to read', (_, name) => {
  manager.state({ apps: [app('Games/.fap', name, name)], device: { name, firmware: '1.5.1' }, appOpen: true, appName: name })
  expect(list()).toEqual([['Other', 'Unnamed app']])
  expect(seen(get('#device'))).toBe('Flipper')
  expect(seen(get('#open-app'))).toBe('An app is open')
})

test('takes characters out of a name that would turn the text around it', () => {
  manager.state({ apps: [gpio], appOpen: true, appName: 'a\u202eb\u2069c' })
  expect(get('#open-app').textContent).toBe('abc is open')
})

test('tells two apps of the same name apart for a screen reader, by the name of their list', () => {
  manager.state({ apps: [bluetooth, usb] })
  const listName = (category: string) => row(category, 'Remote').closest('[role=list]')?.getAttribute('aria-label')
  expect([listName('Bluetooth'), listName('USB')]).toEqual(['Bluetooth', 'USB'])
})

test('marks only the row that is being launched as busy', () => {
  const apps = [bluetooth, usb]
  const busy = () => [...get('#apps').querySelectorAll('[aria-busy=true]')]
  manager.state({ apps })
  expect(busy()).toEqual([])
  manager.state({ apps, launch: { path: usb.path, name: 'Remote', step: 'checking' } })
  expect(busy()).toEqual([row('USB', 'Remote')])
  manager.state({ apps })
  expect(busy()).toEqual([])
})
