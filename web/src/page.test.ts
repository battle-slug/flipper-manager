import { expect, test } from 'vitest'
import { find } from './page'
import { get, openPage, seen } from './testing'

test('finds an element of the page', () => {
  document.body.innerHTML = '<p>one</p><button id="b">two</button>'
  expect(find('#b', HTMLButtonElement).textContent).toBe('two')
})

test.each([['#missing'], ['p']])('names %s when it is missing or something else', (selector) => {
  document.body.innerHTML = '<p>one</p>'
  expect(() => find(selector, HTMLButtonElement)).toThrow(`index.html has no such element: ${selector}`)
})

test('has a heading for each part, for people who move from heading to heading', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ apps: [{ path: '/ext/apps/NFC/nfc.fap', name: 'NFC', category: 'NFC', unavailable: '', hint: '', takesUSB: false, lends: false }] })
  const headings = [...document.querySelectorAll('h1, h2, h3')].map(({ tagName, textContent }) => `${tagName} ${textContent}`)
  expect(headings).toEqual(['H1 Testname', 'H2 Screen and buttons', 'H2 Apps', 'H3 NFC'])
})

test('gives its parts a name, for people who move from part to part', async () => {
  await openPage()
  const named = [...document.querySelectorAll('section, [role=group]')].map(
    (part) => part.getAttribute('aria-label') ?? document.getElementById(part.getAttribute('aria-labelledby') ?? '')?.textContent,
  )
  expect(named).toEqual(['Screen and buttons', 'Flipper buttons', 'Apps'])
})

/** What a screen reader says by itself when it changes. */
const spoken = () => [...document.querySelectorAll('[role=status]')].map(({ textContent }) => textContent).filter(Boolean)

test('reads out the connection, a launch, the lock and the open app when they change', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ screen: 'paused', locked: true, appOpen: true, appName: 'Sub-GHz' })
  expect(spoken()).toEqual([
    'Connected',
    'Checking which app is open',
    'The Flipper is locked. Press Back three times quickly to unlock it.',
    'Sub-GHz is open',
  ])
})

test('reads out a launch while the picture is live, too, without covering the picture', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ launch: { path: '/ext/apps/NFC/nfc.fap', name: 'NFC', step: 'starting' } })
  expect(spoken()).toEqual(['Connected', 'Starting NFC', 'No app is open'])
  expect(seen(get('#stage'))).toBe('')
})
