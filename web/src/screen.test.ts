import { beforeEach, describe, expect, test, vi } from 'vitest'
import { drawPicture } from './screen'
import { get, openPage, picture, readableCanvas, seen } from './testing'

let darkPixels: ReturnType<typeof readableCanvas>

beforeEach(() => {
  darkPixels = readableCanvas()
})

// Panel pixels (0,0) (1,0) (2,0) (0,1) and (5,10). Byte 0 holds the first and
// the fourth as bits 0 and 1. (5,10) is bit 2 of byte 1 * 128 + 5.
const panel = { 0: 0b11, 1: 0b1, 2: 0b1, 133: 0b100 }

test('draws a horizontal picture as it is on the panel', () => {
  const canvas = document.createElement('canvas')
  drawPicture(canvas, picture(0, panel))
  expect([canvas.width, canvas.height]).toEqual([128, 64])
  expect(darkPixels(canvas)).toEqual(['0,0', '1,0', '2,0', '0,1', '5,10'])
})

test('turns a flipped horizontal picture the right way up', () => {
  const canvas = document.createElement('canvas')
  drawPicture(canvas, picture(1, panel))
  expect([canvas.width, canvas.height]).toEqual([128, 64])
  expect(darkPixels(canvas)).toEqual(['122,53', '127,62', '125,63', '126,63', '127,63'])
})

test('draws a vertical picture upright', () => {
  const canvas = document.createElement('canvas')
  drawPicture(canvas, picture(2, panel))
  expect([canvas.width, canvas.height]).toEqual([64, 128])
  expect(darkPixels(canvas)).toEqual(['62,0', '63,0', '63,1', '63,2', '53,5'])
})

test('draws a flipped vertical picture upright', () => {
  const canvas = document.createElement('canvas')
  drawPicture(canvas, picture(3, panel))
  expect([canvas.width, canvas.height]).toEqual([64, 128])
  expect(darkPixels(canvas)).toEqual(['10,122', '0,125', '0,126', '0,127', '1,127'])
})

test.each([
  ['too short', picture(0, {}, 1024)],
  ['too long', picture(0, {}, 1026)],
  ['empty', new ArrayBuffer(0)],
  ['turned in an unknown way', picture(4, {})],
])('keeps the last picture when the next one is %s', (_, broken) => {
  const canvas = document.createElement('canvas')
  drawPicture(canvas, picture(0, { 5: 1 }))
  drawPicture(canvas, broken)
  expect(darkPixels(canvas)).toEqual(['5,0'])
})

test('shows each picture the manager sends', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state()
  manager.send(picture(0, { 5: 1 }))
  const canvas = get('canvas') as HTMLCanvasElement
  expect(darkPixels(canvas)).toEqual(['5,0'])
  manager.send(picture(0, { 6: 1 }))
  expect(darkPixels(canvas)).toEqual(['6,0'])
})

describe('while the picture is paused', () => {
  const launch = { path: '/ext/apps/NFC/nfc.fap', name: 'NFC' }

  test.each([
    ['Checking which app is open', { launch: { ...launch, step: 'checking' } }],
    ['Checking which app is open', { appOpen: true }],
    ['Closing Sub-GHz', { appOpen: true, appName: 'Sub-GHz', launch: { ...launch, step: 'closing' } }],
    ['Closing the open app', { appOpen: true, launch: { ...launch, step: 'closing' } }],
    ['Starting NFC', { launch: { ...launch, step: 'starting' } }],
  ] as const)('labels it "%s"', async (label, state) => {
    const manager = await openPage()
    manager.accept()
    manager.state({ ...state, screen: 'paused' })
    expect(seen(get('#pause'))).toBe(label)
    expect(get('[role=application]').matches('[data-paused]')).toBe(true)
    manager.state()
    expect(seen(get('#pause'))).toBe('')
    expect(get('[role=application]').matches('[data-paused]')).toBe(false)
  })
})

test('wipes the last picture when the Flipper goes away', async () => {
  const manager = await openPage()
  const canvas = get('canvas') as HTMLCanvasElement
  manager.accept()
  manager.state()
  manager.send(picture(0, { 5: 1 }))
  manager.state({ phase: 'searching', screen: 'off' })
  manager.state()
  expect(darkPixels(canvas)).toEqual([])
})

test('keeps a picture that comes just before the Flipper is ready', async () => {
  const manager = await openPage()
  manager.accept()
  manager.state({ phase: 'connecting', screen: 'off' })
  manager.send(picture(0, { 5: 1 }))
  manager.state()
  expect(darkPixels(get('canvas') as HTMLCanvasElement)).toEqual(['5,0'])
})

test('tells the style sheet how large a device pixel is, also after a move to another display', async () => {
  const queries: { query: string; list: EventTarget }[] = []
  vi.stubGlobal('matchMedia', (query: string) => {
    const list = new EventTarget()
    queries.push({ query, list })
    return list
  })
  const moveTo = (pixelRatio: number) => {
    const changed = [devicePixelRatio, pixelRatio].map((ratio) => `(resolution: ${ratio}dppx)`)
    vi.stubGlobal('devicePixelRatio', pixelRatio)
    // Every query with a new answer says so, also those from earlier moves.
    for (const { query, list } of [...queries]) if (changed.includes(query)) list.dispatchEvent(new Event('change'))
  }
  const devicePixel = () => document.documentElement.style.getPropertyValue('--device-pixel')

  vi.stubGlobal('devicePixelRatio', 2)
  await openPage()
  expect(devicePixel()).toBe('0.5px')
  moveTo(1)
  expect(devicePixel()).toBe('1px')
  moveTo(4)
  expect(devicePixel()).toBe('0.25px')
  moveTo(2)
  expect(devicePixel()).toBe('0.5px')
  expect(queries, 'one query for the start and one for each move').toHaveLength(4)
})

test('names the screen and explains its keys to a screen reader', async () => {
  await openPage()
  const screen = get('[role=application]')
  expect(screen.getAttribute('aria-label')).toBe('Flipper screen')
  expect(get(`#${screen.getAttribute('aria-describedby')}`).textContent).toBe(
    'Arrow keys, Enter for OK, Escape or Backspace for Back. Tab leaves the screen.',
  )
})

test('can be reached with the Tab key', async () => {
  await openPage()
  expect(get('[role=application]').tabIndex).toBe(0)
})
