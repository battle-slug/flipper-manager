import { beforeEach, expect, test } from 'vitest'
import { type FakeManager, get, openPage, seen } from './testing'

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.accept()
})

const status = () => seen(get('header'))

test('shows the name, firmware, battery and SD card of the Flipper', () => {
  manager.state()
  expect(status()).toBe('Testname Firmware 1.5.1 Battery 84%, charging SD card 29.7 GB free of 31.9 GB Connected')
})

const problem = { code: 'x', text: 'Something is wrong.', next: '', detail: '' }

test.each([
  ['looks for the Flipper', { phase: 'searching', problem: null }, 'Connecting'],
  ['connects to it', { phase: 'connecting', problem: null }, 'Connecting'],
  ['finds none', { phase: 'searching', problem }, 'Not connected'],
  ['gets no answer from it', { phase: 'connecting', problem }, 'Not connected'],
  ['waits for another program', { phase: 'blocked', problem }, 'Not connected'],
  ['waits for a firmware update', { phase: 'update_needed', problem }, 'Needs an update'],
] as const)('says how the connection is while the manager %s', (_, state, text) => {
  manager.state({ ...state, device: null, battery: null, storage: null, screen: 'off' })
  expect(status()).toBe(`Flipper Manager ${text}`)
})

test.each([
  ['charged', 'Battery 100%, charged'],
  ['discharging', 'Battery 100%, not charging'],
  ['', 'Battery 100%'],
])('puts the battery state "%s" in plain words', (state, text) => {
  manager.state({ battery: { level: 100, state } })
  expect(seen(get('#battery'))).toBe(text)
})

test('shows a battery that is empty', () => {
  manager.state({ battery: { level: 0, state: 'charging' } })
  expect(seen(get('#battery'))).toBe('Battery 0%, charging')
})

test.each([
  [512_400_000, 1_900_000_000, 'SD card 512 MB free of 1.9 GB'],
  [0, 1_000_000_000, 'SD card 0 MB free of 1.0 GB'],
])('gives less than a gigabyte in megabytes: %i bytes free of %i', (free, total, text) => {
  manager.state({ storage: { free, total } })
  expect(seen(get('#storage'))).toBe(text)
})

test('marks the connection as ready only while it is', () => {
  manager.state()
  expect(get('#connection').matches('[data-ready]')).toBe(true)
  manager.state({ phase: 'connecting', screen: 'off' })
  expect(get('#connection').matches('[data-ready]')).toBe(false)
})
