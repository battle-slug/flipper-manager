import { expect, test } from 'vitest'
import { become, find, make } from './page'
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
  expect(headings).toEqual(['H1 Testname', 'H2 Screen and buttons', 'H2 Signals', 'H2 Apps', 'H3 NFC'])
})

test('gives its parts a name, for people who move from part to part', async () => {
  await openPage()
  const named = [...document.querySelectorAll('section, [role=group]')].map(
    (part) => part.getAttribute('aria-label') ?? document.getElementById(part.getAttribute('aria-labelledby') ?? '')?.textContent,
  )
  expect(named).toEqual(['Screen and buttons', 'Flipper buttons', 'Signals', 'Apps'])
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

test('makes elements, without characters that nobody can see', () => {
  const link = make('a', { href: '#there', class: 'row' }, 'Go\u202e there', make('b', {}, '!'))
  expect(link.outerHTML).toBe('<a href="#there" class="row">Go there<b>!</b></a>')
})

test('updates an element, and keeps every part that is still there', () => {
  const list = (...items: string[]) =>
    make('div', { class: String(items.length) }, ...items.map((item) => make('p', { 'data-key': item }, make('a', { href: `#${item}` }, item))))
  const element = list('a', 'b', 'c')
  document.body.append(element)
  const [a, b, c] = element.children
  const link = b!.querySelector('a')!
  link.focus()
  become(element, list('new', 'a', 'b', 'd'))
  expect(element.outerHTML).toBe(list('new', 'a', 'b', 'd').outerHTML)
  expect([...element.children].slice(1, 3)).toEqual([a, b])
  expect(c!.isConnected).toBe(false)
  expect(document.activeElement).toBe(link)
  become(element, list('b', 'a'))
  expect([...element.children]).toEqual([b, a])
})

test('updates texts and attributes in place, and leaves open what a person has opened', () => {
  const show = (text: string, attributes: Record<string, string>) =>
    make('div', attributes, make('details', {}, make('summary', {}, 'More'), text), 'end')
  const element = show('one', { class: 'x', title: 'y' })
  const details = element.querySelector('details')!
  const words = details.lastChild!
  details.open = true
  become(element, show('two', { class: 'z' }))
  expect(details.open).toBe(true)
  expect(details.lastChild).toBe(words)
  expect(words.textContent).toBe('two')
  expect(element.getAttributeNames()).toEqual(['class'])
  expect(element.className).toBe('z')
  become(element, make('div', {}, make('b', {}, 'other')))
  expect(element.outerHTML).toBe('<div><b>other</b></div>')
})
