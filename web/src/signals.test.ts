import { beforeEach, expect, test, vi } from 'vitest'
import type { Contents, Folder } from './protocol'
import { contents, nothing, recording, signal, thermometer, unknown } from './recorded'
import { button, type FakeManager, get, openPage, seen, settle, visit } from './testing'

const today = '2026-12-25_104207'
const night = '2026-12-24_220000'
const folder = `/api/signals/${today}`

let manager: FakeManager

beforeEach(async () => {
  manager = await openPage()
  manager.answers.set('/api/signals', folders())
  manager.answers.set(folder, contents())
  manager.answers.set(`${folder}/00007`, recording())
  manager.answers.set(`${folder}/00002`, recording({ devices: [], shape: unknown().shape! }))
  manager.accept()
})

const brief = ({ name, listening, totals }: Contents): Folder => ({ name, listening, totals })
const folders = (changes = {}) => ({
  folders: [brief(contents()), brief(contents({ name: night, totals: { ...contents().totals!, ms: 28_800_000, saved: 1 } }))],
  left: 0, decoder: '25.12', problem: '', ...changes,
})

const section = () => seen(get('#signals'))
const link = (text: string) => {
  const found = [...get('#signals').querySelectorAll('a')].find((a) => seen(a).includes(text))
  if (!found) throw new Error(`no link ${text} in ${section()}`)
  return found
}
const rows = () => [...get('#signals').querySelectorAll('.signals li')].map((row) => seen(row))

test('waits for the Flipper, and asks for nothing before', async () => {
  expect(section()).toBe('Signals')
  manager.state({ phase: 'connecting' })
  expect(section()).toBe('Signals Your recordings appear here once the Flipper is connected.')
  await settle(60_000)
  expect(manager.asked()).toEqual([])
  manager.state({ phase: 'lent' })
  expect(section()).toContain('Your recordings are on the SD card, which is lent to your Mac. Eject it, and they come back.')
})

test('lists the folders, the newest first, in words', async () => {
  manager.state()
  await settle()
  expect(manager.asked()).toEqual(['/api/signals'])
  expect(seen(link('Friday'))).toBe('Friday 25 December 2026, 10:42 10 minutes, 2 recordings')
  expect(seen(link('Thursday'))).toBe('Thursday 24 December 2026, 22:00 8 hours, 1 recording')
  expect(link('Friday').getAttribute('href')).toBe(`#signals/${today}`)
  expect(section()).toContain('Most names and values come from rtl_433 25.12 on your Mac.')
  expect(section()).not.toContain('connected')
  await settle(60_000)
  expect(manager.asked()).toEqual([]) // nothing is listening, so nothing changes
})

test('says what a folder without totals is', async () => {
  const none = { name: today, listening: false, totals: null }
  const text = async (changes: object) => {
    manager.answers.set('/api/signals', folders(changes))
    manager.state({ phase: 'searching' })
    manager.state()
    await settle()
    return seen(link('Friday'))
  }
  expect(await text({ folders: [none] })).toContain('Less than a minute')
  expect(await text({ folders: [{ ...none, listening: true }] })).toContain('Listening now, since less than a minute')
  expect(await text({ folders: [{ ...brief(contents()), listening: true }] })).toContain('Listening now, 10 minutes so far, 2 recordings')
  manager.answers.set('/api/signals', () => new Promise(() => {}))
  await settle(20_000)
})

test('says how to get recordings if there are none', async () => {
  manager.answers.set('/api/signals', folders({ folders: [] }))
  manager.state()
  await settle()
  expect(section()).toContain('Nothing has been recorded yet.')
  expect(section()).toContain('Open Signal Scanner on the Flipper')
})

test('says what rtl_433 adds and how to get it, or why it fails', async () => {
  manager.answers.set('/api/signals', folders({ decoder: '' }))
  manager.state()
  await settle()
  expect(section()).toContain('brew install rtl_433')
  expect(link('rtl_433').getAttribute('target')).toBe('_blank')
  manager.answers.set('/api/signals', folders({ decoder: '', problem: 'a library is missing' }))
  manager.state({ appOpen: true })
  await settle()
  expect(section()).toContain('rtl_433 does not work on your Mac: a library is missing')
})

test('asks again at once while something is left', async () => {
  let left = 3
  manager.answers.set('/api/signals', () => folders({ left: --left, folders: [{ name: today, listening: false, totals: null }] }))
  manager.state()
  await settle(100)
  expect(manager.asked()).toHaveLength(3)
})

test('says that it is reading, but not aloud, because nobody has asked', async () => {
  let answer = () => {}
  manager.answers.set(folder, () => new Promise((done) => (answer = () => done(contents()))))
  manager.state()
  await settle()
  await visit(`#signals/${today}`)
  expect(section()).toContain('10:42 Reading the SD card')
  expect(seen(get('#signals [role=status]'))).toBe('')
  answer()
  await settle()
  expect(section()).not.toContain('Reading the SD card')
  manager.answers.set(`${folder}/00007`, () => new Promise((done) => (answer = () => done(recording()))))
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain('What the Flipper heard Reading its pulses')
  manager.state({ phase: 'searching' })
  expect(section()).not.toContain('Reading')
})

test('asks for the pulses again after a failure', async () => {
  manager.answers.set(`${folder}/00007`, { message: { code: 'unexpected', text: "The SD card couldn't be read.", next: 'The page tries again by itself.', detail: 'odd' } })
  manager.state()
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain("The SD card couldn't be read.")
  manager.answers.set(`${folder}/00007`, recording())
  await settle(10_000)
  expect(section()).toContain('Every line is a packet')
  expect(section()).not.toContain("couldn't be read")
  manager.asked()
  await settle(60_000)
  expect(manager.asked()).toEqual([])
})

test('leaves the Flipper alone while another app is open', async () => {
  manager.state()
  await settle()
  expect(manager.asked()).toHaveLength(1)
  manager.state({ appOpen: true, appName: 'NFC' })
  await settle(60_000)
  manager.state()
  await settle(60_000)
  expect(manager.asked()).toEqual([])
  manager.state({ appOpen: true, appName: 'Signal Scanner' })
  await settle(10_000)
  expect(manager.asked()).toHaveLength(2)
})

test('looks every 10 s while an app is open that may be Signal Scanner, and once more when it closes', async () => {
  manager.state({ appOpen: true })
  await settle()
  expect(manager.asked()).toHaveLength(1)
  await settle(9999)
  manager.state({ appOpen: true, battery: { level: 83, state: 'charging' } }) // nothing that matters here
  expect(manager.asked()).toHaveLength(0)
  await settle(1)
  expect(manager.asked()).toHaveLength(1)
  manager.state({ appOpen: false })
  await settle(30_000)
  expect(manager.asked()).toHaveLength(1)
})

test('opens a folder with its devices, its signals and how the listening went', async () => {
  manager.state()
  await visit(`#signals/${today}`)
  expect(section()).toContain('Friday 25 December 2026, 10:42')
  expect(section()).toContain('10 minutes, 2 recordings')
  expect(section()).toContain('Recordings, the newest first')
  expect(section()).toContain('Devices with a name Nexus-TH Weather sensor 21.5 °C, 45% heard once, at 10:51:37')
  expect(rows()).toEqual([
    '10:51:37 Nexus-TH 21.5 °C, 45% 433.92 MHz AM −59 dBm 1.3 s',
    '10:44:02 Unknown 12 packets of about 36 bits 433.92 MHz AM −59 dBm 1.3 s',
  ])
  expect(link('Unknown').getAttribute('href')).toBe(`#signals/${today}/00002`)
  const details = get('#signals-view details') as HTMLDetailsElement
  expect(seen(details)).toBe('How the listening went')
  details.open = true
  expect(seen(details)).toContain('Rounds 49,500, each of 12 ms')
  expect(link('All folders').getAttribute('href')).toBe('#signals/')
})

test('counts the stops without a recording, and shows them on request', async () => {
  manager.answers.set(folder, contents({ signals: [signal(), nothing(), nothing({ time: '10:43:00' })] }))
  manager.state()
  await visit(`#signals/${today}`)
  expect(rows()).toHaveLength(1)
  const show = button('Show 2 stops without a recording')
  show.focus()
  show.click()
  expect(rows()).toEqual([
    expect.stringContaining('Nexus-TH'),
    '10:43:20 Nothing followed 315.00 MHz AM −88 dBm 12 ms',
    '10:43:00 Nothing followed 315.00 MHz AM −88 dBm 12 ms',
  ])
  expect(section()).toContain('something was strong enough to stop the app')
  expect(document.activeElement).toBe(button('Hide the stops without a recording'))
  button('Hide the stops without a recording').click()
  expect(rows()).toHaveLength(1)
  await visit('#signals/')
  await visit(`#signals/${today}`)
  expect(rows()).toHaveLength(1)
  // But a look at a signal in between changes nothing.
  button('Show 2 stops without a recording').click()
  await visit(`#signals/${today}/00007`)
  await visit(`#signals/${today}`)
  expect(rows()).toHaveLength(3)
})

test('shows a folder of which hardly anything is known', async () => {
  manager.answers.set(folder, contents({ totals: null, left: 2, signals: [unknown({}, { fm: true, band: '868.35' })] }))
  manager.state()
  await visit(`#signals/${today}`)
  expect(section()).toContain('10:42 Less than a minute')
  expect(section()).toContain('2 recordings have yet to be read.')
  expect(rows()).toEqual([expect.stringContaining('868.35 MHz FM')])
  expect(get('#signals').querySelector('details:not([hidden])')).toBeNull()
})

test('says what is not known of a signal yet, or never will be', async () => {
  manager.answers.set(folder, contents({
    signals: [
      signal({ file: '00005', state: 'waiting', shape: null, devices: [] }), signal({ file: '00004', state: 'broken', shape: null, devices: [] }),
      unknown({ coding: 'none', step: 0, bits: 0 }), unknown({ packets: 1, bits: 24 }, { file: '00001' }),
    ],
    left: 1,
  }))
  manager.state()
  await visit(`#signals/${today}`)
  expect(rows().map((row) => row.split(' 433')[0])).toEqual(['10:51:37 Not read yet', '10:51:37 Damaged recording', '10:44:02 Unknown no pattern', '10:44:02 Unknown 1 packet of about 24 bits'])
  expect(section()).toContain('1 recording has yet to be read')
  manager.answers.set(folder, contents({ signals: [nothing()] }))
  await settle(10)
  expect(section()).toContain('No recordings in this folder.')
})

test('shows 100 signals, and more on request', async () => {
  const many = Array.from({ length: 250 }, (_, i) => signal({ file: String(10_250 - i) }))
  manager.answers.set(folder, contents({ signals: many }))
  manager.state()
  await visit(`#signals/${today}`)
  expect(rows()).toHaveLength(100)
  button('Show 100 more').click()
  expect(rows()).toHaveLength(200)
  expect(document.activeElement).toBe(get('#signals').querySelectorAll('.signals a')[100])
  button('Show 50 more').click()
  expect(rows()).toHaveLength(250)
  get('#signals-view').click() // beside every button
  expect(rows()).toHaveLength(250)
  expect(document.activeElement).toBe(get('#signals').querySelectorAll('.signals a')[200])
  expect(section()).not.toContain('more')
})

test('says so if there are more signals than the page gets', async () => {
  manager.answers.set(folder, contents({ older: 1200 }))
  manager.state()
  await visit(`#signals/${today}`)
  expect(section()).toContain('1,200 older signals are not shown. Look into the table stops.csv on the SD card.')
  manager.answers.set(folder, contents())
  await visit('#signals/')
  await visit(`#signals/${today}`)
  expect(section()).not.toContain('not shown')
})

test('stays as it is while the state says nothing about recordings', async () => {
  manager.state()
  await settle()
  const words = link('Friday').firstElementChild!
  words.textContent = 'untouched'
  manager.state({ battery: { level: 12, state: 'charging' } })
  expect(words.textContent).toBe('untouched')
})

test('groups what a device has sent, with its newest values', async () => {
  const at = (time: string, celsius: number, id = 165) =>
    signal({ time, file: `1${time.slice(-2)}`, devices: [{ ...signal().devices[0]!, values: [{ name: 'id', value: id }, { name: 'temperature_C', value: celsius }] }] })
  manager.answers.set(folder, contents({ signals: [at('10:51:37', 21.5), at('10:50:36', 21.4), at('10:49:35', 4, 77)] }))
  manager.state()
  await visit(`#signals/${today}`)
  const devices = [...get('#signals').querySelectorAll('.devices li')].map((row) => seen(row))
  expect(devices).toEqual([
    'Nexus-TH Weather sensor 21.5 °C heard 2 times, last at 10:51:37',
    'Nexus-TH Weather sensor 4 °C heard once, at 10:49:35',
  ])
})

test('grows while the app listens, and leaves the keyboard where it is', async () => {
  manager.answers.set(folder, contents({ listening: true }))
  manager.state({ appOpen: true })
  await visit(`#signals/${today}`)
  const focused = link('Unknown')
  focused.focus()
  manager.answers.set(folder, contents({ listening: true, signals: [signal({ file: '00008', time: '10:52:37' }), ...contents().signals] }))
  await settle(10_000)
  expect(rows()).toHaveLength(3)
  expect(rows()[0]).toContain('10:52:37')
  expect(document.activeElement).toBe(focused)
})

test('opens a signal with everything that is known about it', async () => {
  manager.state()
  await visit(`#signals/${today}/00007`)
  const text = section()
  expect(text).toContain('Nexus-TH 21.5 °C, 45% Weather sensor, heard at 10:51:37 What it says Device')
  expect(text).toContain('Temperature 21.5 °C That is 70.7 °F: a heated room, or a warm day outside. What the thermometer')
  expect(text).toContain('Humidity 45% Most people find 30 to 60% comfortable.')
  expect(text).toContain('Strength −59 dBm Clear. The sender is probably in the same building or just outside. That is 41 dB above the silence of the band.')
  expect(text).toContain('Every line is a packet')
  expect(text).toContain('Between the packets: about 4 ms.')
  expect(text).not.toContain('What it could be')
  for (const a of get('#signals').querySelectorAll('.links a')) {
    expect(a.getAttribute('href')).toMatch(/^https:/)
    expect(a.getAttribute('target')).toBe('_blank')
    expect(a.getAttribute('rel')).toBe('noopener noreferrer')
  }
  for (const fact of get('#signals').querySelectorAll('.facts > div')) expect(fact.querySelector('.links a'), seen(fact)).not.toBeNull()
  await settle(60_000)
  expect(manager.asked()).toEqual(['/api/signals', folder, `${folder}/00007`])
})

test('takes many equal packets for a proof, even if rtl_433 reports them as one message', async () => {
  manager.answers.set(`${folder}/00007`, recording({ devices: [{ ...thermometer, times: 1 }] }))
  manager.state()
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain('2 packets in this recording say the same')
})

test('explains a signal without a name by what usually sends like that', async () => {
  manager.answers.set(folder, contents({ decoder: '' }))
  manager.state()
  await visit(`#signals/${today}/00002`)
  expect(section()).toContain('Unknown signal 433.92 MHz, heard at 10:44:02')
  expect(section()).toContain('What it could be probably a weather sensor')
  expect(section()).toContain('brew install rtl_433')
})

test('goes to the earlier and the later signal, past stops without a recording', async () => {
  manager.answers.set(folder, contents({ signals: [signal(), nothing(), unknown(), nothing(), signal({ file: '00001' })] }))
  manager.state()
  await visit(`#signals/${today}/00002`)
  expect(link('Earlier').getAttribute('href')).toBe(`#signals/${today}/00001`)
  expect(link('Later').getAttribute('href')).toBe(`#signals/${today}/00007`)
  expect(link('Friday').getAttribute('href')).toBe(`#signals/${today}`)
  await visit(`#signals/${today}/00007`)
  expect(() => link('Later')).toThrow()
  await visit(`#signals/${today}/00001`)
  expect(() => link('Earlier')).toThrow()
})

test('takes the name that comes with the pulses, before the folder knows it', async () => {
  manager.answers.set(folder, contents({ signals: [signal({ state: 'waiting', shape: null, devices: [] })], left: 1 }))
  let named = () => {}
  manager.answers.set(`${folder}/00007`, () => new Promise((done) => (named = () => done(recording()))))
  manager.state()
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain('Signal 433.92 MHz, heard at 10:51:37')
  manager.answers.set(folder, () => new Promise(() => {}))
  named()
  await settle()
  expect(section()).toContain('Nexus-TH 21.5 °C, 45% Weather sensor, heard at 10:51:37')
  expect(section()).toContain('Packets 2, all the same')
})

test('takes the name that the folder knows, if there was no rtl_433 when the pulses came', async () => {
  manager.answers.set(`${folder}/00007`, recording({ devices: [] }))
  manager.answers.set(folder, contents({ signals: [signal({ devices: [] })], decoder: '' }))
  manager.state()
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain('Unknown signal')
  manager.answers.set(folder, contents())
  await visit(`#signals/${today}`)
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain('Nexus-TH 21.5 °C, 45%')
})

test('shows what the table says about a damaged recording', async () => {
  manager.answers.set(folder, contents({ signals: [signal({ state: 'broken', shape: null, devices: [] })] }))
  manager.answers.set(`${folder}/00007`, { message: { code: 'broken', text: "This recording isn't whole.", next: 'The Flipper probably stopped.', detail: '' } })
  manager.state()
  await visit(`#signals/${today}/00007`)
  expect(section()).toContain("Damaged recording 433.92 MHz, heard at 10:51:37 This recording isn't whole. The Flipper probably stopped.")
  expect(section()).toContain('Strength −59 dBm')
  await settle(60_000)
  expect(manager.asked().filter((address) => address.endsWith('00007'))).toHaveLength(1)
})

test('says when a signal or folder is not there', async () => {
  const gone = { message: { code: 'gone', text: "This isn't on the SD card any more.", next: 'Go back to the list of folders.', detail: '' } }
  manager.state()
  manager.answers.set(`${folder}/00055`, gone)
  await visit(`#signals/${today}/00055`)
  expect(section()).toBe('Signals Friday 25 December 2026, 10:42 Signal There is no such signal in this folder.')
  manager.answers.set('/api/signals/elsewhere', gone)
  await visit('#signals/elsewhere')
  expect(section()).toContain("This isn't on the SD card any more. Go back to the list of folders.")
  expect(link('All folders').getAttribute('href')).toBe('#signals/')
  await settle(60_000)
  expect(manager.asked().filter((address) => address.endsWith('elsewhere'))).toHaveLength(1)
  await visit('#signals/')
  expect(section()).not.toContain('any more')
})

test('tries again after a failure, and keeps what it has shown', async () => {
  manager.state()
  await settle()
  manager.answers.delete('/api/signals')
  manager.state({ appOpen: true })
  await settle()
  expect(section()).toContain('The manager does not answer. The page tries again by itself.')
  expect(section()).toContain('Friday 25 December')
  manager.answers.set('/api/signals', { message: { code: 'unexpected', text: "The SD card couldn't be read.", next: 'The page tries again by itself.', detail: 'odd' } })
  await settle(10_000)
  expect(section()).toContain("The SD card couldn't be read.")
  manager.answers.set('/api/signals', folders())
  await settle(10_000)
  expect(section()).not.toContain('again by itself')
  manager.drop()
  manager.drop() // the page has tried again at once
  expect(section()).toContain('once the Flipper is connected')
  expect(section()).toContain('Friday 25 December')
})

test('forgets an answer for a place that a person has left', async () => {
  let late = () => {}
  manager.answers.set(folder, () => new Promise((done) => (late = () => done({ message: { code: 'gone', text: 'Too late.', next: '', detail: '' } }))))
  manager.state()
  await visit(`#signals/${today}`)
  await visit('#signals/')
  late()
  await settle()
  expect(section()).not.toContain('Too late.')
  expect(section()).toContain('Thursday')
})

test('moves the keyboard to the new heading, and on the way up to the row that was open', async () => {
  manager.state()
  await settle()
  await visit(`#signals/${today}`)
  await visit(`#signals/${today}/00007`)
  expect(seen(document.activeElement!)).toBe('Nexus-TH')
  await visit(`#signals/${today}`)
  expect(document.activeElement).toBe(get('.signals a'))
  await visit('#signals/')
  expect(document.activeElement).toBe(link('Friday'))
  await visit(`#signals/${night}`)
  expect(seen(document.activeElement!)).toBe('Thursday 24 December 2026, 22:00')
  await visit(`#signals/${today}`)
  expect(seen(document.activeElement!)).toBe('Friday 25 December 2026, 10:42')
  manager.answers.set('/api/signals', folders({ folders: [] }))
  await settle(1000)
  manager.state({ appOpen: true })
  await visit('#signals/')
  await visit(`#signals/${today}`)
  await visit('#signals/')
  expect(seen(document.activeElement!)).toBe('Signals')
})

test('rests while nobody can see the page', async () => {
  manager.state({ appOpen: true })
  await settle()
  const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
  document.dispatchEvent(new Event('visibilitychange'))
  manager.asked()
  await settle(60_000)
  expect(manager.asked()).toEqual([])
  hidden.mockReturnValue(false)
  document.dispatchEvent(new Event('visibilitychange'))
  await settle()
  expect(manager.asked()).toEqual(['/api/signals'])
})

test('opens the place in the address, also after a reload', async () => {
  manager = await openPage(`#signals/${today}`)
  manager.answers.set(folder, contents())
  manager.accept()
  manager.state()
  await settle()
  expect(manager.asked()).toEqual([folder])
  expect(rows()).toHaveLength(2)
  expect(document.activeElement).toBe(document.body) // it takes the keyboard from nobody
})

test('opens a signal from its address, and reads the folder first', async () => {
  manager = await openPage(`#signals/${today}/00007`)
  manager.answers.set(folder, () => new Promise(() => {}))
  manager.answers.set(`${folder}/00007`, recording())
  manager.accept()
  manager.state()
  await settle()
  expect(section()).toBe('Signals Friday 25 December 2026, 10:42 Signal Reading the SD card')
  manager.state({ phase: 'searching' })
  expect(section()).toBe('Signals Your recordings appear here once the Flipper is connected. Friday 25 December 2026, 10:42 Signal')
})

test('says quietly when the recordings come back if there is no SD card, because the list of apps says the rest', async () => {
  manager.answers.set('/api/signals', { message: { code: 'no_card', text: 'There is no SD card in the Flipper.', next: 'Insert it.', detail: '' } })
  manager.state()
  await settle()
  expect(section()).toBe('Signals Your recordings appear here once there is an SD card in the Flipper.')
  expect(seen(get('#signals [role=status]'))).toBe('')
  manager.answers.set('/api/signals', folders())
  await settle(10_000)
  expect(section()).toContain('Friday')
  expect(section()).not.toContain('Your recordings appear')
})
