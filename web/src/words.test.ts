import { expect, test } from 'vitest'
import { began, count, listing, minus, ms, short, spell } from './words'

test.each([
  [0, '0 ms'], [999, '1 second'], [400, '0.4 seconds'], [40, '40 ms'], [1296, '1.3 seconds'], [59_400, '59 seconds'], [60_000, '1 minute'],
  [90_000, '1 minute 30 seconds'], [600_000, '10 minutes'], [3_600_000, '1 hour'], [5_460_000, '1 hour 31 minutes'], [28_800_000, '8 hours'],
])('spells %i ms as "%s"', (time, words) => expect(spell(time)).toBe(words))

test.each([[52, '0.05'], [250, '0.25'], [500, '0.5'], [1004, '1'], [1960, '2'], [4060, '4.1'], [31_200, '31']])('writes %i us as %s ms', (us, text) => {
  expect(ms(us)).toBe(`${text} ms`)
})

test('says when a folder began', () => {
  expect(began('2026-12-25_104207')).toBe('Friday 25 December 2026, 10:42')
  expect(began('2027-01-01_000001')).toBe('Friday 1 January 2027, 00:00')
  expect(began('something else')).toBe('something else')
})

test('counts and lists', () => {
  expect([count(1, 'signal'), count(0, 'signal'), count(1234, 'signal')]).toEqual(['1 signal', '0 signals', '1,234 signals'])
  expect([listing(['a']), listing(['a', 'b']), listing(['a', 'b', 'c'])]).toEqual(['a', 'a and b', 'a, b and c'])
  expect([minus(-59), minus(3)]).toEqual(['−59', '3'])
})

test('gives a time in a list one unit', () => {
  expect([47, 99, 100, 930, 1000, 2950].map(short)).toEqual(['47 ms', '99 ms', '0.1 s', '0.9 s', '1.0 s', '3.0 s'])
})
