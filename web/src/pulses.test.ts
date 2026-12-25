import { expect, test } from 'vitest'
import { drawPulses, sumUp } from './pulses'
import { recording } from './recorded'
import { seen } from './testing'

const lines = (figure: Element) => [...figure.querySelectorAll('path')].map((path) => path.getAttribute('d'))

test('draws equal packets below each other, on the same scale', () => {
  const figure = drawPulses(recording())
  expect(lines(figure)).toEqual([
    'M0 0h500v7h-500zM1500 0h500v7h-500zM4000 0h500v7h-500z',
    'M0 10h500v7h-500zM1500 10h500v7h-500zM4000 10h500v7h-500z',
  ])
  const svg = figure.querySelector('svg')!
  expect(svg.getAttribute('viewBox')).toBe('0 0 4500 20')
  expect(svg.getAttribute('height')).toBe('36')
  expect(svg.getAttribute('role')).toBe('img')
  expect(svg.getAttribute('aria-label')).toBe('Pulses of 2 packets below each other')
  expect(seen(figure)).toBe('0 4.5 ms Every line is a packet, from left to right. A bar means that the radio is on.')
})

test('says what a bar means in FM', () => {
  expect(seen(drawPulses(recording({ fm: true, packets: [[0, 6]] })))).toContain('A bar means that the sender is on the higher of its two frequencies.')
  expect(drawPulses(recording({ packets: [[0, 6]] })).querySelector('svg')!.getAttribute('aria-label')).toBe('Pulses of 1 packet')
})

test('breaks a long packet into lines, so that its pulses stay visible', () => {
  const lengths = Array.from({ length: 1000 }, (_, i) => (i % 2 ? -100 : 100))
  const figure = drawPulses(recording({ lengths, packets: [[0, 1000]] }))
  expect(lines(figure)).toHaveLength(4)
  expect(figure.querySelector('svg')!.getAttribute('viewBox')).toBe('0 0 29900 40')
  expect(seen(figure)).toContain('A packet that is longer than a line goes on in the next one.')
  // A long pause ends its line, because there would be nothing to see in the next ones.
  const gap = drawPulses(recording({ lengths: [...lengths, 100, -90_000, 100, -100], packets: [[0, 1004]] }))
  expect(lines(gap)).toHaveLength(5)
  expect(lines(gap)[4]).toBe('M0 40h100v7h-100z')
})

test('draws no more than 40 lines, and says so', () => {
  const lengths = Array.from({ length: 600 }, (_, i) => (i % 2 ? -100 : 100))
  const packets = Array.from({ length: 50 }, (_, i): [number, number] => [i * 12, i * 12 + 12])
  const figure = drawPulses(recording({ lengths, packets }))
  expect(lines(figure)).toHaveLength(40)
  expect(seen(figure)).toContain('10 more lines are not shown.')
})

test('sums up which lengths there are, the most frequent four', () => {
  expect(sumUp(recording())).toBe('Pulses: 6 of about 0.5 ms. Pauses: 2 of about 1 ms and 2 of about 2 ms. Between the packets: about 4 ms.')
  expect(sumUp(recording({ lengths: [500, -1000, 520, -1000], packets: [[0, 4]] }))).toBe('Pulses: 2 of about 0.51 ms. Pauses: 1 of about 1 ms.')
  expect(sumUp(recording({ lengths: [500], packets: [[0, 1]] }))).toBe('Pulses: 1 of about 0.5 ms.')
  expect(sumUp(recording({ lengths: [], packets: [] }))).toBe('')
  const lengths = [100, 100, 200, 200, 300, 300, 300, 500, 500, 900].flatMap((us) => [us, -1000])
  expect(sumUp(recording({ lengths, packets: [[0, 20]] }))).toBe(
    'Pulses: 2 of about 0.1 ms, 2 of about 0.2 ms, 3 of about 0.3 ms and 2 of about 0.5 ms. Pauses: 9 of about 1 ms.',
  )
})
