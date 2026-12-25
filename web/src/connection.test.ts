import { expect, test, vi } from 'vitest'
import { button, get, openPage, seen } from './testing'

test('connects to the manager that served the page', async () => {
  const manager = await openPage()
  expect(manager.connections.map(({ url }) => url)).toEqual(['ws://localhost:3000/ws'])
})

test('offers nothing that does not work yet before the first state', async () => {
  const manager = await openPage()
  manager.accept()
  expect(seen()).toBe('Flipper Manager Up ↑ Left ← OK Enter Right → Down ↓ Back Esc Signals Apps')
  expect(get('[role=application]').closest('[hidden]')).not.toBeNull()
  const names = ['Up', 'Left', 'OK', 'Right', 'Down', 'Back']
  expect(names.filter((name) => button(name).getAttribute('aria-disabled') !== 'true')).toEqual([])
  button('OK').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
  expect(manager.received()).toEqual([])
})

test('says that it is connecting only after half a second', async () => {
  await openPage()
  vi.advanceTimersByTime(499)
  expect(seen()).not.toContain('Connecting')
  vi.advanceTimersByTime(1)
  expect(seen()).toContain('Connecting to the manager')
  expect(seen(get('header'))).toBe('Flipper Manager Connecting')
})

test('never says that it is connecting when the first state comes in time', async () => {
  const manager = await openPage()
  vi.advanceTimersByTime(499)
  manager.accept()
  manager.state()
  vi.advanceTimersByTime(10_000)
  expect(seen()).not.toContain('Connecting')
})

test('stops saying that it is connecting once the first state is there', async () => {
  const manager = await openPage()
  vi.advanceTimersByTime(500)
  manager.accept()
  manager.state()
  expect(seen()).not.toContain('Connecting')
})

test('says only that the manager has stopped when the connection drops, and keeps an open message', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ appOpen: true, appName: 'Sub-GHz' })
  manager.send({ type: 'message', message: { code: 'busy', text: 'The Flipper is busy.', next: 'Wait a moment.', detail: '' } })
  manager.drop()
  manager.drop() // the page tries again at once
  expect(seen()).toBe(
    'Flipper Manager Not connected The manager has stopped. Start it again on your Mac. ' +
      'Up ↑ Left ← OK Enter Right → Down ↓ Back Esc The Flipper is busy. Wait a moment. Dismiss ' +
      'Signals Your recordings appear here once the Flipper is connected. Apps Your apps appear here once the Flipper is connected.',
  )
  expect(get('[role=application]').closest('[hidden]')).not.toBeNull()
})

test('says so too, and tries again, when there is no manager to begin with', async () => {
  const manager = await openPage()
  manager.drop()
  manager.drop()
  expect(seen(get('#problem'))).toBe('The manager has stopped. Start it again on your Mac.')
  vi.advanceTimersByTime(2000)
  expect(manager.connections).toHaveLength(3)
})

test('tries again at once before it says that the manager has stopped', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  manager.drop()
  expect(manager.connections).toHaveLength(2)
  expect(seen()).not.toContain('stopped')
  manager.drop()
  expect(seen()).toContain('The manager has stopped.')
})

test('loads the page again at once if the manager is still there, as after the browser froze the tab', async () => {
  const reload = vi.spyOn(location, 'reload').mockImplementation(() => {})
  const manager = await openPage()
  manager.accept()
  manager.state()
  manager.drop()
  manager.accept()
  expect(reload).toHaveBeenCalledOnce()
  expect(seen()).not.toContain('stopped')
})

test('says so as soon as the manager announces that it is stopping', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  manager.send({ type: 'stopping' })
  expect(seen()).toContain('The manager has stopped. Start it again on your Mac.')
})

test('then tries to connect again every two seconds', async () => {
  const manager = await openPage()
  manager.accept()
  manager.drop()
  manager.drop()
  vi.advanceTimersByTime(1999)
  expect(manager.connections).toHaveLength(2)
  vi.advanceTimersByTime(1)
  expect(manager.connections).toHaveLength(3)
  manager.drop()
  vi.advanceTimersByTime(2000)
  expect(manager.connections).toHaveLength(4)
  expect(seen()).toContain('The manager has stopped.')
})

test('loads the page again once the manager is back', async () => {
  const reload = vi.spyOn(location, 'reload').mockImplementation(() => {})
  const manager = await openPage()
  manager.accept()
  manager.drop()
  manager.drop()
  vi.advanceTimersByTime(2000)
  expect(reload).not.toHaveBeenCalled()
  manager.accept()
  expect(reload).toHaveBeenCalledOnce()
})

test('sends nothing more once the manager is gone', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  get('[data-key=ok]').dispatchEvent(new PointerEvent('pointerdown', { pointerId: 1 }))
  manager.received()
  manager.drop()
  manager.drop()
  expect(manager.received()).toEqual([])
  expect(get('[data-key=ok]').matches('[data-down]')).toBe(false)
})

test('ignores messages it does not know', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ locked: true })
  const before = seen()
  manager.send({ type: 'unknown' })
  expect(seen()).toBe(before)
})

test('takes a question away as soon as the manager announces that it is stopping', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  manager.send({ type: 'confirm', confirm: { id: 'q1', target: 'NFC', closeApp: true, openName: '', takesUSB: false, lends: false } })
  manager.send({ type: 'stopping' })
  expect(document.querySelector('dialog')).toBeNull()
})
