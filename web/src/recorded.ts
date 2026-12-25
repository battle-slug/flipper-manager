import type { Contents, Device, Recording, Shape, Signal } from './protocol'

// Made-up recordings for tests.

const pauses: Shape = { packets: 12, same: 12, step: 500, coding: 'pauses', bits: 36 }

export const thermometer: Device = {
  model: 'Nexus-TH',
  decoder: 'Nexus, FreeTec NC-7345, NX-3980, Solight TE82S, TFA 30.3209 temperature/humidity sensor',
  times: 12,
  values: [
    { name: 'id', value: 165 },
    { name: 'channel', value: 1 },
    { name: 'battery_ok', value: 1 },
    { name: 'temperature_C', value: 21.5 },
    { name: 'humidity', value: 45 },
  ],
}

/** The remote control of a garage, which the manager reads without rtl_433. */
export const garage: Device = {
  model: 'KeeLoq remote',
  decoder: 'remote controls with a KeeLoq chip, such as Microchip HCS200, HCS300 and HCS301',
  own: true,
  times: 20,
  values: [
    { name: 'id', value: '1234567' },
    { name: 'battery_ok', value: 1 },
    { name: 'button', value: 5 },
    { name: 'repeat', value: 0 },
    { name: 'encrypted', value: '9A3C51E6' },
  ],
}

/** A thermometer that rtl_433 knows, except for these changes. */
export const signal = (changes: Partial<Signal> = {}): Signal => ({
  time: '10:51:37',
  ms: 570_000,
  band: '433.92',
  fm: false,
  strength: -59,
  quiet: -100,
  length: 1296,
  strong: 348,
  lengths: 888,
  file: '00007',
  state: 'read',
  shape: pauses,
  devices: [thermometer],
  ...changes,
})

/** One that it doesn't know. */
export const unknown = (changes: Partial<Shape> = {}, others: Partial<Signal> = {}): Signal =>
  signal({ file: '00002', time: '10:44:02', ms: 115_000, devices: [], shape: { ...pauses, ...changes }, ...others })

/** A stop after which nothing followed. */
export const nothing = (changes: Partial<Signal> = {}): Signal =>
  signal({ file: '', state: '', shape: null, devices: [], time: '10:43:20', ms: 73_000, band: '315.00', strength: -88, strong: 0, lengths: 0, length: 12, ...changes })

export const contents = (changes: Partial<Contents> = {}): Contents => ({
  name: '2026-12-25_104207',
  listening: false,
  totals: { ms: 600_000, rounds: 49_500, stopped: 6000, tune: 861, saved: 2, lost: 0, free: 61_000, least: 51_200, quiet: [-101, -99, -99, -98, -101, -100] },
  signals: [signal(), unknown(), nothing()],
  older: 0,
  bad: 0,
  left: 0,
  decoder: '25.12',
  problem: '',
  ...changes,
})

/** Two equal packets of three pulses, whose pauses carry the bits. */
export const recording = (changes: Partial<Recording> = {}): Recording => ({
  frequency: 433_920_000,
  fm: false,
  lengths: [500, -1000, 500, -2000, 500, -4000, 500, -1000, 500, -2000, 500, -4000],
  packets: [[0, 6], [6, 12]],
  shape: { ...pauses, packets: 2, same: 2, bits: 2 },
  devices: [thermometer],
  ...changes,
})
