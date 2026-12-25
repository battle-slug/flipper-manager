import { beforeEach, describe, expect, test, vi } from 'vitest'
import type { Message } from './protocol'
import { button, type FakeManager, get, openPage, seen } from './testing'

const noFlipper: Message = {
  code: 'no_flipper',
  text: 'No Flipper found.',
  next: 'Connect it with a data cable and unlock it.',
  detail: 'No USB device with ID 0483:5740',
}

test('says what is wrong and what to do while the Flipper is not ready', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: noFlipper, device: null, battery: null, storage: null, screen: 'off' })
  expect(seen()).toBe(
    'Flipper Manager Not connected No Flipper found. Connect it with a data cable and unlock it. Technical details ' +
      'Up ↑ Left ← OK Enter Right → Down ↓ Back Esc ' +
      'Signals Your recordings appear here once the Flipper is connected. Apps Your apps appear here once the Flipper is connected.',
  )
})

test('shows technical details only on request', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: noFlipper })
  expect(seen()).toContain('Technical details')
  expect(seen()).not.toContain('0483:5740')
  get('#problem summary').click()
  expect(seen()).toContain('No USB device with ID 0483:5740')
})

test('offers no technical details when there are none', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: { ...noFlipper, detail: '' } })
  expect(seen()).not.toContain('Technical details')
  manager.state()
  expect(seen()).not.toContain('Technical details')
})

test('changes nothing while the manager tries again and the problem stays', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: noFlipper })
  get('#problem summary').click()
  const changes = new MutationObserver(() => {})
  changes.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true })
  manager.state({ phase: 'connecting', problem: noFlipper })
  manager.state({ phase: 'searching', problem: noFlipper })
  expect(changes.takeRecords()).toEqual([])
  expect(seen()).toContain('No USB device with ID 0483:5740')
})

test('closes the technical details once the problem is over', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: noFlipper })
  get('#problem summary').click()
  manager.state()
  manager.state({ phase: 'searching', problem: noFlipper })
  expect(seen()).not.toContain('0483:5740')
})

const tooOld = { code: 'old_firmware', text: 'Firmware 0.99.1 is too old.', next: 'Stop the manager, update with qFlipper, then start it again.', detail: '' }

test('lets the user check again only when the firmware needs an update', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: noFlipper })
  expect(seen()).not.toContain('Check again')
  manager.state({ phase: 'update_needed', problem: tooOld })
  expect(seen()).toContain('Check again')
  button('Check again').click()
  expect(manager.received()).toEqual([{ type: 'retry' }])
})

test('keeps Check again, busy and with the keyboard, while it checks again', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'update_needed', problem: tooOld })
  button('Check again').focus()
  button('Check again').click()
  for (const phase of ['searching', 'connecting'] as const) {
    manager.state({ phase, problem: tooOld })
    expect(button('Check again').getAttribute('aria-busy')).toBe('true')
    expect(document.activeElement).toBe(button('Check again'))
  }
  manager.state({ phase: 'update_needed', problem: tooOld })
  expect(button('Check again').getAttribute('aria-busy')).toBe('false')
  expect(document.activeElement).toBe(button('Check again'))
})

test('says that it is connecting to the Flipper while nothing is wrong', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'connecting', screen: 'off' })
  expect(seen()).toContain('Connecting to the Flipper')
  manager.state()
  expect(seen()).not.toContain('Connecting')
})

test('puts the problem in the place of the picture until the Flipper is back', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  expect(get('[role=application]').closest('[hidden]')).toBeNull()
  manager.state({ phase: 'searching', problem: noFlipper })
  expect(get('[role=application]').closest('[hidden]')).not.toBeNull()
  manager.state()
  expect(get('[role=application]').closest('[hidden]')).toBeNull()
})

test('says how to unlock a locked Flipper', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  expect(seen()).not.toContain('locked')
  manager.state({ locked: true })
  expect(seen()).toContain('The Flipper is locked. Press Back three times quickly to unlock it.')
  manager.state()
  expect(seen()).not.toContain('locked')
})

test('takes characters out of a message that would turn its text around', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'blocked', problem: { ...noFlipper, text: '\u202eqFlipper is open.', detail: 'one\ntwo' } })
  expect(get('#problem').textContent).toContain('qFlipper is open.')
  expect(get('#problem').textContent).not.toContain('\u202e')
  expect(get('#problem').textContent).toContain('one\ntwo')
})

test('reads out what happened and what to do, but not the technical details', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'searching', problem: noFlipper })
  expect(seen(get('#problem [role=status]'))).toBe('No Flipper found. Connect it with a data cable and unlock it.')
})

test('warns about untested firmware while the Flipper is ready', async () => {
  const manager = await openPage()
  manager.accept()
  const note = { code: 'firmware_untested', text: 'Not tested with firmware 1.6.0.', next: '', detail: 'Tested with 1.5.1' }
  manager.state({ note })
  expect(seen(get('header'))).toContain('Not tested with firmware 1.6.0. Technical details')
  manager.state()
  expect(seen(get('header'))).not.toContain('Not tested')
})

describe('a message about something this page asked for', () => {
  const cannotClose: Message = {
    code: 'cannot_close',
    text: "Snake Game can't be closed from here.",
    next: 'Press Back on the live screen until it closes.',
    detail: 'loader close: has to be closed manually',
  }
  const snake = { path: '/ext/apps/Games/snake_game.fap', name: 'Snake Game', category: 'Games', unavailable: '', hint: '', takesUSB: false, lends: false }
  const snakeOpen = { apps: [snake], appOpen: true, appName: 'Snake Game' }
  let manager: FakeManager

  beforeEach(async () => {
    manager = await openPage()
    manager.accept()
    manager.state(snakeOpen)
    manager.send({ type: 'message', message: cannotClose })
  })

  test('stays next to the screen until it is dismissed', () => {
    manager.state(snakeOpen)
    expect(seen()).toContain("Snake Game can't be closed from here. Press Back on the live screen until it closes. Technical details")
    button('Dismiss').click()
    expect(seen()).not.toContain("can't be closed")
    expect(seen()).not.toContain('Dismiss')
  })

  test('is gone as soon as this page launches something again', () => {
    button('Snake Game').click()
    expect(manager.received()).toEqual([{ type: 'launch', path: snake.path }])
    expect(seen()).not.toContain("can't be closed")
  })

  test('hands the keyboard to the screen when it is dismissed, because the button is gone', () => {
    button('Dismiss').focus()
    button('Dismiss').click()
    expect(document.activeElement).toBe(get('[role=application]'))
  })

  test.each([
    ['locked', 'Press Back three times quickly on the live screen, then open Snake Game again.'],
    ['cannot_close', 'Press Back on the live screen until it closes.'],
  ])('puts the keyboard on the screen for %s, where its advice is to be followed', (code, next) => {
    button('Snake Game').focus()
    manager.send({ type: 'message', message: { code, text: 'Something stands in the way.', next, detail: '' } })
    expect(document.activeElement).toBe(get('[role=application]'))
  })

  test('leaves the keyboard on the row for other messages', () => {
    button('Snake Game').focus()
    manager.send({ type: 'message', message: { code: 'busy', text: "The Flipper is busy and can't open Snake Game now.", next: 'Wait a moment, then try again.', detail: '' } })
    expect(document.activeElement).toBe(button('Snake Game'))
  })

  test('gives way to the next one', () => {
    manager.send({ type: 'message', message: { code: 'app_will_not_start', text: "NFC couldn't start.", next: 'It may not match your firmware.', detail: '' } })
    expect(seen()).toContain("NFC couldn't start. It may not match your firmware. Dismiss")
    expect(seen()).not.toContain("can't be closed")
  })

  test('is scrolled to, in case the window is too low to show its place, but only as far as needed', () => {
    const scrolled: unknown[] = []
    vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function (this: Element, how) {
      scrolled.push({ what: this.id, how })
    })
    manager.send({ type: 'message', message: cannotClose })
    button('Dismiss').click()
    expect(scrolled).toEqual([{ what: 'message', how: { block: 'nearest' } }])
  })

  const locked: Message = {
    code: 'locked',
    text: 'The Flipper is locked.',
    next: 'Press Back three times quickly on the live screen, then open Snake Game again.',
    detail: '',
  }

  test('goes away by itself if it was about the lock and the Flipper is unlocked', () => {
    manager.state({ locked: true })
    manager.send({ type: 'message', message: locked })
    manager.state({ locked: true, appOpen: true })
    expect(seen()).toContain('then open Snake Game again. Dismiss')
    manager.state()
    expect(seen()).not.toContain('locked')
    expect(seen()).not.toContain('Dismiss')
  })

  test('stays when the Flipper is unlocked if it is about something else', () => {
    manager.state({ ...snakeOpen, locked: true })
    manager.state(snakeOpen)
    expect(seen()).toContain("Snake Game can't be closed from here.")
  })

  test('goes away by itself once the app that could not be closed is closed', () => {
    manager.state({ ...snakeOpen, appName: '' }) // a key may have opened another one
    expect(seen()).toContain("Snake Game can't be closed from here.")
    manager.state({ apps: [snake] })
    expect(seen()).not.toContain("can't be closed")
    expect(seen()).not.toContain('Dismiss')
  })

  test('goes away by itself once the SD card is back', () => {
    const noCard = { code: 'no_card', text: 'There is no SD card in the Flipper.', next: 'Insert the SD card to see your apps.', detail: '' }
    manager.state({ appsProblem: noCard })
    manager.send({ type: 'message', message: noCard })
    manager.state({ appsProblem: noCard })
    expect(seen(get('#remote'))).toContain('There is no SD card in the Flipper.')
    manager.state({ apps: [snake] })
    expect(seen()).not.toContain('There is no SD card')
    expect(seen()).not.toContain('Dismiss')
  })

  test('stays if it is about a lock that the state does not show yet', () => {
    manager.send({ type: 'message', message: locked })
    manager.state({ appOpen: true })
    expect(seen()).toContain('then open Snake Game again. Dismiss')
  })

  test('says only once that the Flipper is locked, and again below the picture once it is dismissed', () => {
    manager.state({ locked: true })
    manager.send({ type: 'message', message: locked })
    expect(seen(get('#remote')).match(/locked/g)).toHaveLength(1)
    manager.state({ locked: true, appOpen: true })
    expect(seen(get('#remote')).match(/locked/g)).toHaveLength(1)
    button('Dismiss').click()
    expect(seen(get('#caption'))).toContain('The Flipper is locked. Press Back three times quickly to unlock it.')
  })
})
