import { deviceFacts, guess, kindOf, reading } from './devices'
import { type Fact, folderFacts, signalFacts } from './facts'
import { type Link, links } from './links'
import { make } from './page'
import type { Contents, Device, Folder, Folders, Message, Recording, Signal } from './protocol'
import { drawPulses } from './pulses'
import { began, count, minus, short, spell } from './words'

/** What an address after # names: a folder and a recording in it, or nothing for the list of folders. */
export interface Place {
  folder: string
  file: string
}

/** The address of a place. The last stroke matters: at #signals itself, the browser would scroll to the section with that name. */
export const hash = (folder = '', file = ''): string => `#signals/${[folder, file].filter(Boolean).join('/')}`

/** A page of the internet opens beside this one, and learns nothing from it. */
const outside = ({ text, href }: Link) => make('a', { href, target: '_blank', rel: 'noopener noreferrer' }, text)

const heading = (text: string) => make('h3', { tabindex: '-1' }, text)

const factList = (facts: Fact[]) =>
  make('dl', { class: 'facts' }, ...facts.map(({ name, value, about, meaning, links }) =>
    make('div', { 'data-key': name },
      make('dt', {}, name),
      ' ',
      make('dd', { class: 'value' }, value),
      ' ',
      make('dd', {},
        ...(meaning ? [make('p', { class: 'meaning' }, meaning), ' '] : []),
        make('p', {}, about),
        ' ',
        make('p', { class: 'links' }, ...links.flatMap((link) => [outside(link), ' ']))))))

/** Says where names come from, or how to get them. */
function decoderNote({ decoder, problem }: { decoder: string; problem: string }): HTMLElement {
  if (problem) return make('p', { class: 'note' }, `rtl_433 does not work on your Mac: ${problem}`)
  if (decoder) return make('p', { class: 'note' }, `Most names and values come from rtl_433 ${decoder} on your Mac.`)
  return make('p', { class: 'note' },
    'With the free program ', outside(links.program), ' on your Mac, many devices get a name here and show their values. To install it with Homebrew, type ',
    make('code', {}, 'brew install rtl_433'), ' in Terminal, then open a folder again.')
}

function state({ listening, totals }: Folder): string {
  const so = totals && `${spell(totals.ms)}${listening ? ' so far' : ''}, ${count(totals.saved, 'recording')}`
  if (listening) return `Listening now, ${so ?? 'since less than a minute'}`
  return so ?? 'Less than a minute'
}

/** Stands where something will appear as soon as it has been read. */
const waitFor = (text: string) => make('p', { class: 'waiting', 'data-key': 'waiting' }, text)

/** All folders. loading: they are being read, and nobody knows them yet if known is undefined. */
export function foldersView(known: Folders | undefined, loading: boolean): HTMLElement {
  const view = make('article', { 'data-key': hash() })
  if (known || loading)
    view.append(make('p', {}, 'What Signal Scanner has heard around the Flipper, read from its SD card. Every folder is one start of the app.'))
  if (!known) {
    if (loading) view.append(' ', waitFor('Reading the SD card'))
    return view
  }
  if (known.folders.length === 0)
    view.append(make('p', {}, 'Nothing has been recorded yet. Open Signal Scanner on the Flipper, under Apps and Sub-GHz. It listens and records until you close it. Its README in this project says how to install it.'))
  const rows = known.folders.map((folder) =>
    make('li', { 'data-key': folder.name },
      make('a', { href: hash(folder.name) },
        make('span', {}, began(folder.name)), ' ',
        make('span', folder.listening ? { class: 'listening' } : {}, folder.totals || folder.listening || !known.left ? state(folder) : 'Not read yet'))))
  if (rows.length) view.append(make('ul', { class: 'folders', role: 'list' }, ...rows))
  view.append(decoderNote(known))
  return view
}

/** What a signal is, and some details, in a few words each. */
function describe({ state, shape, devices }: Signal): [what: string, details: string] {
  if (devices[0]) return [devices.map(({ model }) => model).join(', '), reading(devices[0])]
  if (state === '') return ['Nothing followed', '']
  if (state === 'broken') return ['Damaged recording', '']
  if (!shape) return ['Not read yet', '']
  return ['Unknown', shape.coding === 'none' ? 'no pattern' : `${count(shape.packets, 'packet')} of about ${shape.bits} bits`]
}

const frequency = ({ band, fm }: Signal) => `${band} MHz ${fm ? 'FM' : 'AM'}`

function signalRow(folder: string, signal: Signal): HTMLElement {
  const [what, details] = describe(signal)
  const cells = [
    make('span', { class: 'time' }, signal.time), ' ',
    make('span', { class: 'what' }, make('b', {}, what), ' ', make('span', {}, details)), ' ',
    make('span', {}, frequency(signal)), ' ',
    make('span', {}, `${minus(signal.strength)} dBm`), ' ',
    make('span', {}, short(signal.length)),
  ]
  return make('li', { 'data-key': signal.file || `at ${signal.ms}` },
    signal.file ? make('a', { href: hash(folder, signal.file) }, ...cells) : make('div', {}, ...cells))
}

/** Which device it is: its model and its number. */
const identity = ({ model, values }: Device) => JSON.stringify([model, values.filter(({ name }) => name === 'id' || name === 'channel')])

/** The devices with a name, each with its newest values. */
function devicesOf(folder: string, signals: Signal[]): HTMLElement[] {
  const heard = signals.flatMap((signal) => signal.devices.map((device) => ({ signal, device })))
  return [...Map.groupBy(heard, ({ device }) => identity(device))].map(([key, all]) => {
    const { signal, device } = all[0]!
    return make('li', { 'data-key': key },
      make('a', { href: hash(folder, signal.file) },
        make('b', {}, device.model), ' ',
        make('span', {}, kindOf(device)), ' ',
        make('span', { class: 'reading' }, reading(device)), ' ',
        make('span', {}, all.length > 1 ? `heard ${all.length} times, last at ${signal.time}` : `heard once, at ${signal.time}`)))
  })
}

/** One folder. most: how many signals to show. all: also those without a recording. */
export function folderView(name: string, known: Contents | undefined, loading: boolean, most: number, all: boolean): HTMLElement {
  const view = make('article', { 'data-key': hash(name) },
    make('nav', {}, make('a', { href: hash(), class: 'up' }, 'All folders')),
    heading(began(name)))
  if (!known) {
    if (loading) view.append(' ', waitFor('Reading the SD card'))
    return view
  }
  const { signals, left, older } = known
  const recorded = signals.filter(({ file }) => file)
  const empty = signals.length - recorded.length
  const wanted = all ? signals : recorded
  const devices = devicesOf(name, signals)
  view.append(make('p', known.listening ? { class: 'listening' } : {}, state(known)))
  if (left) view.append(make('p', { 'data-key': 'left' }, `${count(left, 'recording')} ${left === 1 ? 'has' : 'have'} yet to be read. The strongest come first.`))
  if (devices.length)
    view.append(make('h4', { 'data-key': 'devices' }, 'Devices with a name'), ' ', make('ul', { class: 'devices', role: 'list', 'data-key': 'devices' }, ...devices))
  view.append(make('h4', { 'data-key': 'signals' }, 'Recordings, the newest first'))
  if (all) view.append(make('p', { 'data-key': 'stops' }, 'Where nothing followed, something was strong enough to stop the app, but no message came after it: a click from a switch or a motor, or a device that had already jumped to another frequency.'))
  if (wanted.length)
    view.append(
      make('p', { class: 'columns', 'aria-hidden': 'true', 'data-key': 'columns' }, ...['Time', 'What it is', 'Frequency', 'Strength', 'Length'].map((text) => make('span', {}, text))),
      make('ul', { class: 'signals', role: 'list', 'data-key': 'signals' }, ...wanted.slice(0, most).map((signal) => signalRow(name, signal))))
  else view.append(make('p', { 'data-key': 'none' }, 'No recordings in this folder.'))
  const more = Math.min(wanted.length - most, 100)
  const buttons = [
    ...(more > 0 ? [make('button', { type: 'button', 'data-do': 'more', 'data-key': 'more' }, `Show ${more} more`)] : []),
    ...(empty ? [make('button', { type: 'button', 'data-do': 'all', 'data-key': 'all' }, all ? 'Hide the stops without a recording' : `Show ${count(empty, 'stop')} without a recording`)] : []),
  ]
  if (buttons.length) view.append(make('div', { class: 'actions' }, ...buttons))
  if (older) view.append(make('p', { class: 'note', 'data-key': 'older' }, `${count(older, 'older signal')} ${older === 1 ? 'is' : 'are'} not shown. Look into the table stops.csv on the SD card.`))
  const facts = folderFacts(known)
  if (facts.length) view.append(make('details', {}, make('summary', {}, 'How the listening went'), ' ', factList(facts)))
  view.append(decoderNote(known))
  return view
}

/** One signal, with all that is known about it. problem: why its recording can't be read. */
export function signalView(
  { folder, file }: Place, known: Contents | undefined, recording: Recording | undefined, loading: boolean, problem: Message | undefined,
): HTMLElement {
  const signals = known?.signals.filter(({ file }) => file) ?? []
  const at = signals.findIndex((signal) => signal.file === file)
  const step = (signal: Signal | undefined, text: string, rel: string) => (signal ? [make('a', { href: hash(folder, signal.file), rel, class: rel }, text), ' '] : [])
  const view = make('article', { 'data-key': hash(folder, file) },
    make('nav', {},
      make('a', { href: hash(folder), class: 'up' }, began(folder)), ' ',
      ...step(at < 0 ? undefined : signals[at + 1], 'Earlier signal', 'prev'),
      ...step(signals[at - 1], 'Later signal', 'next')))
  const row = signals[at]
  if (!known || !row) {
    view.append(heading('Signal'))
    if (known) view.append(make('p', {}, 'There is no such signal in this folder.'))
    else if (loading) view.append(' ', waitFor('Reading the SD card'))
    return view
  }
  // The recording comes with a name before the folder knows it. If rtl_433 was missing then, the folder may know it now.
  const signal: Signal = recording ? { ...row, state: 'read', shape: recording.shape, devices: recording.devices.length ? recording.devices : row.devices } : row
  const { devices, shape } = signal
  const title = devices.length ? devices.map(({ model }) => model).join(', ') : signal.state === 'broken' ? 'Damaged recording' : shape ? 'Unknown signal' : 'Signal'
  view.append(heading(title), ' ')
  if (devices[0]) view.append(make('p', { class: 'reading', 'data-key': 'reading' }, reading(devices[0])), ' ')
  view.append(make('p', {}, `${devices[0] ? kindOf(devices[0]) : `${signal.band} MHz`}, heard at ${signal.time}`))
  if (problem) view.append(' ', make('p', { class: 'meaning', 'data-key': 'problem' }, `${problem.text} ${problem.next}`))
  if (devices.length) view.append(make('h4', {}, 'What it says'), ' ', factList(devices.flatMap((device) => deviceFacts(device, signal.shape))))
  else if (shape) view.append(factList([guess(signal, shape)]))
  view.append(make('h4', {}, 'What the Flipper heard'), ' ')
  if (recording) view.append(drawPulses(recording), ' ')
  else if (loading) view.append(waitFor('Reading its pulses'), ' ')
  view.append(factList(signalFacts(signal, known, recording)), decoderNote(known))
  return view
}
