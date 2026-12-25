import { expect, test } from 'vitest'
import { type Fact, folderFacts, signalFacts } from './facts'
import type { Shape, Signal } from './protocol'
import { contents, nothing, recording, signal, unknown } from './recorded'

const about = (facts: Fact[], name: string): Fact => {
  const found = facts.find((fact) => fact.name === name)
  if (!found) throw new Error(`no fact ${name} among ${facts.map((fact) => fact.name).join(', ')}`)
  return found
}
const facts = (changes: Partial<Signal> = {}) => signalFacts(signal(changes), contents())

test('tells everything that the app knows about a signal', () => {
  const all = signalFacts(signal(), contents(), recording())
  expect(all.map(({ name, value }) => `${name}: ${value}`)).toEqual([
    'Heard at: 10:51:37',
    'Frequency: 433.92 MHz',
    'Modulation: AM',
    'Strength: −59 dBm',
    'Silence of the band: −100 dBm',
    'Length: 1.3 seconds',
    'Pulses and pauses: 888',
    'Packets: 12, all the same',
    'Where the bits are: in the pauses',
    'Shortest length: 0.5 ms',
    'Bits in a packet: about 36',
    'Recording: 00007.sub',
  ])
})

test('says nothing about a shape before the recording is read', () => {
  const names = signalFacts(signal({ state: 'waiting', shape: null, devices: [] }), contents()).map(({ name }) => name)
  expect(names).toEqual(['Heard at', 'Frequency', 'Modulation', 'Strength', 'Silence of the band', 'Length', 'Pulses and pauses', 'Recording'])
})

test.each([
  ['Strength', { strength: -81 }, 'Very weak. The sender is far away'],
  ['Strength', { strength: -80 }, 'Weak. The sender is probably outside'],
  ['Strength', { strength: -71 }, 'Weak. The sender is probably outside'],
  ['Strength', { strength: -70 }, 'Clear. The sender is probably in the same building'],
  ['Strength', { strength: -56 }, 'Clear. The sender is probably in the same building'],
  ['Strength', { strength: -55 }, 'Strong. The sender is probably in the same room'],
  ['Strength', { strength: -90 }, '10 dB above the silence of the band.'],
  ['Strength', { strength: -91 }, '9 dB above the silence of the band, so parts of it may be missing.'],
  // Another sender may be there all the time.
  ['Strength', { strength: -43, quiet: -50 }, 'Strong. The sender is probably in the same room or next door. That is 7 dB above'],
  ['Silence of the band', {}, 'Nothing weaker than about −93 dBm'],
  ['Length', { length: 19 }, 'very short'],
  ['Length', { length: 20 }, 'Usual for a sensor'],
  ['Length', { length: 1499 }, 'Usual for a sensor'],
  ['Length', { length: 1500 }, 'Long for a sensor'],
  ['Length', { length: 2899 }, 'kept a button pressed'],
  ['Length', { length: 2900 }, 'the longest that the app records'],
  ['Length', { strong: 348 }, 'in 348 of its readings'],
  ['Modulation', { fm: false }, 'had gaps in the first 3 ms, or because the strength came and went with the pulses'],
  ['Modulation', { fm: true }, 'had no gap in the first 3 ms, and the strength did not come and go'],
  ['Frequency', { band: '315.00' }, 'car keys'],
  ['Frequency', { band: '345.00' }, 'alarm systems'],
  ['Frequency', { band: '390.00' }, 'garage doors'],
  ['Frequency', { band: '433.92' }, 'weather stations'],
  ['Frequency', { band: '868.35' }, 'Europe'],
  ['Frequency', { band: '915.00' }, '902 to 928 MHz'],
  ['Frequency', { band: '300.00' }, ''],
])('says what this very value means: %s of %o', (name, changes, meaning) => {
  const fact = about(facts(changes), name)
  expect(`${fact.about} ${fact.meaning}`).toContain(meaning)
})

test.each<[string, Partial<Shape>, string, string]>([
  ['Packets', { packets: 1, same: 1 }, '1', 'Only one'],
  ['Packets', { packets: 5, same: 1 }, '5, all different', 'No two of them are the same'],
  ['Packets', { packets: 5, same: 3 }, '5, of which 3 are the same', '3 packets say the same'],
  ['Where the bits are', { coding: 'pulses' }, 'in the pulses', 'Pulse-width modulation'],
  ['Where the bits are', { coding: 'changes' }, 'in the changes', 'Manchester code'],
  ['Where the bits are', { coding: 'levels' }, 'in on and off', 'Non-return-to-zero'],
  ['Where the bits are', { coding: 'none', step: 0, bits: 0 }, 'no pattern found', 'noise'],
  ['Shortest length', { step: 52 }, '0.05 ms', '19,000 steps a second'],
  ['Bits in a packet', { bits: 8 }, 'about 8', 'a few buttons'],
  ['Bits in a packet', { bits: 24 }, 'about 24', 'simple remote controls'],
  ['Bits in a packet', { bits: 36 }, 'about 36', 'a temperature'],
  ['Bits in a packet', { bits: 66 }, 'about 66', 'a new code with every press'],
  ['Bits in a packet', { bits: 78 }, 'about 78', 'KeeLoq'],
  ['Bits in a packet', { bits: 120 }, 'about 120', 'many values'],
])('explains the shape: %s of %o', (name, shape, value, meaning) => {
  const fact = about(signalFacts(unknown(shape), contents()), name)
  expect(fact.value).toBe(value)
  expect(JSON.stringify(fact)).toContain(meaning)
})

test('has no length or bits to tell without a pattern', () => {
  const names = signalFacts(unknown({ coding: 'none', step: 0, bits: 0 }), contents()).map(({ name }) => name)
  expect(names).not.toContain('Shortest length')
  expect(names).not.toContain('Bits in a packet')
})

test.each([
  ['pauses', 'the two lengths of the pauses'],
  ['pulses', 'the two lengths of the pulses'],
  ['changes', 'this length'],
  ['levels', 'this length'],
] as const)('says which lengths rtl_433 needs, with the bits in the %s', (coding, lengths) => {
  const fact = about(signalFacts(unknown({ coding }), contents()), 'Shortest length')
  expect(fact.about).toContain(`To teach rtl_433 a device that it does not know, give it ${lengths}.`)
})

test('finds signals of the same form in the folder, because sensors come back', () => {
  const first = unknown({}, { file: '00001', time: '10:43:00' })
  const second = unknown({ bits: 37, step: 520 }, { file: '00002', time: '10:44:00' })
  const third = unknown({}, { file: '00003', time: '10:45:00' })
  const others = [
    unknown({ bits: 38 }), unknown({ step: 600 }), unknown({ coding: 'pulses' }), unknown({}, { band: '868.35' }),
    unknown({}, { fm: true }), signal({ shape: null }), nothing(),
  ]
  const meaning = (signals: Signal[]) => about(signalFacts(first, contents({ signals })), 'Heard at').meaning
  expect(meaning([third, second, first, ...others])).toContain('The same form was heard 2 more times in this folder: at 10:44:00 and 10:45:00.')
  expect(meaning([second, first, ...others])).toContain('The same form was heard 1 more time in this folder: at 10:44:00.')
  const many = Array.from({ length: 9 }, (_, i) => unknown({}, { file: `1000${i}`, time: `10:5${i}:00` })).reverse()
  expect(meaning([...many, first])).toContain('heard 9 more times in this folder, the first ones at 10:50:00, 10:51:00, 10:52:00, 10:53:00 and 10:54:00.')
  expect(meaning([first, ...others])).toBe('No other signal in this folder has the same form.')
  // Without a pattern, being alike means nothing.
  const noise = unknown({ coding: 'none', step: 0, bits: 0 })
  expect(about(signalFacts(noise, contents({ signals: [noise, { ...noise, file: '00009' }] })), 'Heard at').meaning).not.toContain('same form')
})

test('sums up the pulses and pauses of a recording', () => {
  const fact = about(signalFacts(signal(), contents(), recording()), 'Pulses and pauses')
  expect(fact.meaning).toBe('Pulses: 6 of about 0.5 ms. Pauses: 2 of about 1 ms and 2 of about 2 ms. Between the packets: about 4 ms.')
  expect(about(facts(), 'Pulses and pauses').meaning).toBe('')
})

const totals = contents().totals!

test('tells how the listening went', () => {
  expect(folderFacts(contents()).map(({ name, value }) => `${name}: ${value}`)).toEqual([
    'Listened for: 10 minutes',
    'Rounds: 49,500, each of 12 ms',
    'Time spent on signals: 1%',
    'Longest change of the band: 0.86 ms',
    'Recordings: 2',
    'Lost signals: 0',
    'Free memory: 61 KB, at the lowest 51 KB',
    'Silence of the bands: −101 dBm at 315 MHz, −99 at 345, −99 at 390, −98 at 433.92, −101 at 868.35 and −100 at 915',
  ])
  expect(folderFacts(contents({ totals: null }))).toEqual([])
  expect(about(folderFacts(contents({ totals: { ...totals, stopped: 1200 } })), 'Time spent on signals').value).toBe('0.2%')
})


test.each([
  ['Rounds', { rounds: 49_500 }, 'Quick enough'],
  ['Rounds', { rounds: 29_700 }, 'Slower than it should be'],
  ['Time spent on signals', { stopped: 59_999 }, 'Little'],
  ['Time spent on signals', { stopped: 60_000 }, 'A lot'],
  ['Lost signals', { lost: 0 }, 'None'],
  ['Lost signals', { lost: 3 }, 'The SD card was too slow'],
  ['Free memory', { least: 24_000 }, 'Enough'],
  ['Free memory', { least: 23_999 }, 'Tight'],
  ['Recordings', { saved: 2999 }, 'It stops saving at 3,000'],
  ['Recordings', { saved: 3000 }, 'The folder is full'],
])('says what a number of the listening means: %s with %o', (name, changes, meaning) => {
  expect(about(folderFacts(contents({ totals: { ...totals, ...changes } })), name).meaning).toContain(meaning)
})

test('says how much the app can keep while the SD card is slow', () => {
  expect(about(folderFacts(contents()), 'Lost signals').about).toContain('room for three recordings')
})

test('mentions what is missing from the folder', () => {
  const facts = folderFacts(contents({ older: 1200, bad: 1 }))
  expect(about(facts, 'Older signals').value).toBe('1,200')
  expect(about(facts, 'Unreadable lines').value).toBe('1')
})

test('explains everything, with links that contain nothing recorded', () => {
  const secret = signal({ time: '23:59:58', strength: -77, quiet: -111, length: 1234, lengths: 4321, strong: 987, file: '02718' })
  const all = [
    ...signalFacts(secret, contents({ name: '2031-07-08_091011', older: 5, bad: 6 }), recording()),
    ...signalFacts(unknown({ coding: 'none' }), contents()),
    ...folderFacts(contents({ older: 5, bad: 6 })),
  ]
  for (const { name, about, links } of all) {
    expect(about.length, name).toBeGreaterThan(80)
    expect(links.length, name).toBeGreaterThan(0)
    for (const { text, href } of links) {
      expect(text, name).toMatch(/\S/)
      expect(href, name).toMatch(/^https:\/\/[a-z0-9.]+\.(org|com|net|int|edu|zero)\//)
      expect(href, name).not.toMatch(/23:59|02718|2718|1234|4321|987|0910|2031/)
    }
  }
})

test('claims nothing about the sender where it has found only noise', () => {
  const noise = signalFacts(unknown({ packets: 1, same: 1, coding: 'none', step: 0, bits: 0 }), contents())
  expect(about(noise, 'Length').meaning).toBe('')
  expect(about(noise, 'Packets').meaning).toBe('')
})
