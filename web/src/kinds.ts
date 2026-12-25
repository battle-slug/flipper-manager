import { type Link, links, wiki } from './links'
import type { Shape, Signal } from './protocol'

export type Kind = 'tyre' | 'key' | 'meter' | 'security' | 'weather' | 'remote' | 'other'

interface About {
  /** For one, with its article, and for many. */
  one: string
  many: string
  name: string
  about: string
  links: Link[]
  /** What rtl_433 calls such devices. */
  words: RegExp
}

/** From how many ms on somebody has probably kept a button pressed. Sensors are done after about a second. */
export const pressed = 1500

/** The kinds of devices. The first whose words fit counts. */
export const kinds: Record<Kind, About> = {
  tyre: {
    name: 'Tyre sensor',
    one: 'a tyre sensor',
    many: 'tyre sensors',
    about: 'A sensor in the wheel of a car. It tells the car the pressure and the temperature of the tyre, mostly while the wheel turns. Each has a number that never changes, so whoever listens at a road can recognise a car by its tyres.',
    links: [wiki('Tire-pressure monitoring system')],
    words: /tpms|tire/i,
  },
  key: {
    name: 'Key with a changing code',
    one: 'a key with a changing code',
    many: 'keys with a changing code',
    about: 'A car key, or a remote control for a garage, a gate or an alarm system. It sends another code with every press, so that an old one does not open anything.',
    links: [wiki('Rolling code'), wiki('KeeLoq'), wiki('Remote keyless system')],
    words: /car key|car remote|keeloq|hcs200|keyfob|key fob/i,
  },
  meter: {
    name: 'Meter',
    one: 'a meter',
    many: 'meters',
    about: 'A device that measures electricity, gas, water, heat or oil. It sends its reading so that nobody has to come in: a car that drives by, a box on a pole or a display in the house receives it. Many also send the number that is printed on them.',
    links: [wiki('Automatic meter reading'), wiki('Smart meter')],
    words: /meter\b|energy|power|current|\boil\b|tank|\bert\b|electric|watt|consum|encoder|idm|scm\b|gas\b|counter|m-bus|efergy|neptune|heat cost|silver spring|solar|tekelek|em 1000/i,
  },
  security: {
    name: 'Alarm sensor',
    one: 'an alarm sensor',
    many: 'alarm sensors',
    about: 'A sensor of an alarm system, for doors, windows, movement, smoke or water. It sends when something happens, and once in a while to show that it still works.',
    links: [wiki('Security alarm')],
    words: /security|contact|motion|alarm|leak|flood|pir\b|door sensor|window|dsc\b|visonic|water sensor|burglar|smoke|siren/i,
  },
  weather: {
    name: 'Weather sensor',
    one: 'a weather sensor',
    many: 'weather sensors',
    about: 'A sensor that measures the weather, or the air in a room, and sends it to a display, usually about once a minute. Such sensors do not encrypt, so every receiver nearby can read them. This one may as well belong to a neighbour.',
    links: [wiki('Weather station'), links.devices],
    words: /temp|weather|thermo|rain|wind|hygro|pool|soil|bbq|lightning|air quality|sensor suite|barometer|uv|moisture|pm2|ws 2000|mebus|calibeur|gt-wt|tfa|wt450|esperanza|lacrosse|et73|klimalogg|en8822|arexx|t\/h|davis|leaf wetness/i,
  },
  remote: {
    name: 'Remote control or switch',
    one: 'a remote control',
    many: 'remote controls',
    about: 'A remote control, a switch without wires, or a door bell. It sends when somebody presses a button: its own number and that of the button, usually the same every time.',
    links: [wiki('Remote control'), wiki('Home automation')],
    words: /remote|bell|switch|opener|chime|blind|\bfan\b|light|button|on-off|garage|shutter|dimmer|outlet|sc226x|ev1527|pt22|hs1527|socket|intertechno|cardin|x10|brennenstuhl|quhwa|blyss|nexa|fs20|norgo|insteon|somfy|enocean|funkbus|deltadore|quinetic|elsner/i,
  },
  other: {
    name: 'Device of another kind',
    one: 'something else',
    many: 'something else',
    about: 'rtl_433 knows this message, but the manager cannot tell from its words what kind of device sends it. The words are above, and the source of the decoder says more.',
    links: [links.devices],
    words: /./,
  },
}

/** What kind of device rtl_433 means with these words. */
export const kindFrom = (decoder: string): Kind => (Object.keys(kinds) as Kind[]).find((kind) => kinds[kind].words.test(decoder))!

/**
 * How many models of each kind send in a certain way, the most frequent kind
 * first. Counted once in the public recordings of rtl_433 25.12, each model once
 * per way. Such a way is the modulation, the range of frequencies in MHz, where
 * the bits are, and about how many there are in a packet.
 */
const collection: Record<string, [Kind, number][]> = {
  'AM 300 changes 73': [['weather', 18], ['meter', 5], ['key', 4], ['tyre', 3], ['security', 2], ['remote', 1], ['other', 1]],
  'AM 300 changes 49': [['remote', 4], ['security', 4], ['tyre', 2], ['meter', 2], ['weather', 1], ['key', 1]],
  'AM 300 changes 33': [['weather', 1], ['remote', 1], ['meter', 1]],
  'AM 300 changes 20': [['remote', 2]],
  'AM 300 pauses 73': [['weather', 3], ['key', 1]],
  'AM 300 pauses 49': [['meter', 1], ['key', 1], ['security', 1], ['remote', 1]],
  'AM 300 pauses 33': [['weather', 14], ['meter', 1], ['security', 1]],
  'AM 300 pauses 20': [['weather', 5], ['security', 1], ['meter', 1], ['remote', 1]],
  'AM 300 pulses 73': [['weather', 5], ['other', 2]],
  'AM 300 pulses 49': [['weather', 7], ['security', 1], ['key', 1], ['meter', 1]],
  'AM 300 pulses 33': [['weather', 6], ['security', 1], ['remote', 1]],
  'AM 300 pulses 20': [['remote', 2], ['weather', 1], ['security', 1]],
  'AM 300 levels': [['tyre', 2], ['meter', 1], ['security', 1], ['key', 1]],
  'AM 300 none': [['meter', 1], ['weather', 1]],
  'AM 800 levels': [['meter', 4], ['weather', 1]],
  'AM 800 none': [['meter', 1]],
  'FM 300 changes 73': [['meter', 5], ['weather', 3], ['key', 1]],
  'FM 300 changes 49': [['tyre', 1], ['meter', 1]],
  'FM 300 changes 33': [['other', 1], ['meter', 1]],
  'FM 300 changes 20': [['remote', 1]],
  'FM 300 pauses 73': [['tyre', 1], ['weather', 1]],
  'FM 300 pauses 49': [['tyre', 2], ['meter', 1]],
  'FM 300 pauses 33': [['meter', 1]],
  'FM 300 pulses 73': [['tyre', 2], ['meter', 2]],
  'FM 300 pulses 20': [['meter', 2]],
  'FM 300 levels': [['tyre', 11], ['meter', 8], ['weather', 3], ['remote', 2], ['key', 1]],
  'FM 300 none': [['weather', 2], ['remote', 1], ['tyre', 1]],
  'FM 800 changes 73': [['meter', 7], ['weather', 3], ['security', 2], ['remote', 2]],
  'FM 800 changes 49': [['meter', 1]],
  'FM 800 changes 33': [['weather', 1]],
  'FM 800 pauses 73': [['remote', 1]],
  'FM 800 pauses 49': [['meter', 1]],
  'FM 800 pauses 33': [['weather', 2]],
  'FM 800 pulses 33': [['weather', 1]],
  'FM 800 levels': [['meter', 14], ['weather', 11], ['other', 1], ['remote', 1], ['security', 1]],
  'FM 800 none': [['meter', 9], ['weather', 2], ['other', 1]],
}

/** The known devices that send in the same way as this signal, the most frequent kind first. */
export function alike({ fm, band }: Signal, { coding, bits }: Shape): [Kind, number][] {
  const least = [73, 49, 33, 20, 0].find((least) => bits >= least)
  const size = coding === 'levels' || coding === 'none' ? '' : ` ${least}`
  return collection[`${fm ? 'FM' : 'AM'} ${Number(band) > 800 ? 800 : 300} ${coding}${size}`] ?? []
}
