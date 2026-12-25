import type { Fact } from './facts'
import type { Kind } from './kinds'
import { type Link, links, wiki } from './links'
import { minus } from './words'

/** How rtl_433 ends the names of values that have a unit. */
const units: Record<string, string> = {
  C: ' °C', F: ' °F', kPa: ' kPa', hPa: ' hPa', PSI: ' psi', bar: ' bar', inHg: ' inHg', mm: ' mm', in: ' in', mm_h: ' mm/h', in_h: ' in/h',
  km_h: ' km/h', m_s: ' m/s', mi_h: ' mph', deg: '°', lux: ' lx', klx: ' klx', W_m2: ' W/m²', W: ' W', kW: ' kW', kWh: ' kWh', V: ' V', mV: ' mV',
  A: ' A', mA: ' mA', Hz: ' Hz', dB: ' dB', pct: '%', ppm: ' ppm', ppb: ' ppb', ug_m3: ' µg/m³', cm: ' cm', m: ' m', km: ' km', L: ' l', m3: ' m³',
}

/** A value as rtl_433 gives it, in parts. */
interface Value {
  /** Its name without the unit, such as temperature_2. */
  stem: string
  /** As in units, or empty. */
  unit: string
  /** NaN for text. */
  number: number
  /** The value with its unit. */
  text: string
}

function take(name: string, value: unknown): Value {
  const unit = Object.keys(units).filter((unit) => name.endsWith(`_${unit}`)).sort((a, b) => b.length - a.length)[0] ?? ''
  return {
    stem: unit ? name.slice(0, -unit.length - 1) : name,
    unit,
    number: typeof value === 'number' ? value : NaN,
    text: write(value) + (units[unit] ?? ''),
  }
}

function write(value: unknown): string {
  if (typeof value === 'number') return minus(value)
  if (typeof value === 'string') return value
  if (value === null || value === undefined) return '–'
  return Array.isArray(value) ? value.map(write).join(', ') : JSON.stringify(value)
}

interface Entry {
  /** Which names it explains, with or without their units. */
  names: RegExp
  title: string
  about: string
  links: Link[]
  /** What stands there instead of the number. */
  show?: (value: Value) => string
  meaning?: (value: Value, kind: Kind) => string
  /** The value in a list of devices, for what a person wants to know first. */
  brief?: (value: Value, shown: string) => string
}

const asMeasured = (_: Value, shown: string) => shown
const plain = ({ number, text }: Value) => (Number.isNaN(number) ? text : String(number))
const yesOrNo = ({ number, text }: Value) => (number === 1 ? 'yes' : number === 0 ? 'no' : text)

/** The first text whose limit is above the number. */
const upTo = (number: number, ...steps: [limit: number, text: string][]): string =>
  steps.find(([limit]) => number < limit)?.[1] ?? ''

const inOther = (number: number, unit: string, digits = 1): string => `${minus(Number(number.toFixed(digits)))}${units[unit]}`

const beaufort = [0.5, 1.6, 3.4, 5.5, 8, 10.8, 13.9, 17.2, 20.8, 24.5, 28.5, 32.7, Infinity]
const winds = [
  'calm', 'light air', 'a light breeze', 'a gentle breeze', 'a moderate breeze', 'a fresh breeze', 'a strong breeze', 'a near gale', 'a gale',
  'a strong gale', 'a storm', 'a violent storm', 'a hurricane',
]

function wind({ number, unit }: Value): string {
  const speed = number * ({ km_h: 1 / 3.6, mi_h: 0.44704 }[unit] ?? 1)
  const force = beaufort.findIndex((limit) => speed < limit)
  return force < 0 ? '' : `That is force ${force} on the Beaufort scale: ${winds[force]}.`
}

/** The entries for names that mean the same everywhere. The first one that fits counts. */
const entries: Entry[] = [
  {
    names: /^temperature(_\d)?$/,
    title: 'Temperature',
    about: 'What the thermometer in the sensor measured. Simple ones are right to about one degree. Some have a second one on a cable, for example for a pool or a freezer.',
    links: [wiki('Thermometer'), wiki('Celsius'), wiki('Fahrenheit')],
    meaning: ({ number, unit }, kind) => {
      const celsius = unit === 'F' ? (number - 32) / 1.8 : number
      const place = upTo(celsius,
        [-10, 'a freezer, or a hard winter outside'], [0, 'frost outside, or a freezer'], [10, 'a cool day outside, or a refrigerator'],
        [18, 'a cellar, a room without heating, or outside'], [27, 'a heated room, or a warm day outside'],
        [50, "a hot summer's day, or a place near a heater"], [Infinity, 'too hot for the weather. It may be a heating pipe, a boiler or a grill'])
      const other = unit === 'F' ? inOther(celsius, 'C') : inOther(celsius * 1.8 + 32, 'F')
      return kind === 'tyre' ? `That is ${other}, inside the tyre. It gets warmer while the car drives.` : `That is ${other}: ${place}.`
    },
    brief: asMeasured,
  },
  {
    names: /^humidity(_\d)?$/,
    title: 'Humidity',
    about: 'How much water the air holds, compared with the most that it can hold at this temperature. Warm air can hold more, so the same air has a lower humidity when it is heated.',
    links: [wiki('Humidity')],
    show: ({ number, text }) => (Number.isNaN(number) ? text : `${minus(number)}%`),
    meaning: ({ number }) =>
      upTo(number,
        [30, 'Dry air, as in a heated room in winter.'], [60, 'Most people find 30 to 60% comfortable.'],
        [75, 'Damp for a room. Mould can grow on cold walls.'], [Infinity, 'Usual outside, above all at night and in rain. In a room it means mould sooner or later.']),
    brief: asMeasured,
  },
  {
    names: /^moisture/,
    title: 'Soil moisture',
    about: 'How wet the soil is around the sensor. It measures how well the soil conducts or stores electricity, so the number also depends on the kind of soil and on fertiliser.',
    links: [wiki('Soil moisture')],
    show: ({ number, text }) => (Number.isNaN(number) ? text : `${minus(number)}%`),
    meaning: ({ number }) => upTo(number, [20, 'Dry. Most plants need water.'], [60, 'Pleasantly moist for most plants.'], [Infinity, 'Wet. Most plants need no more water.']),
    brief: asMeasured,
  },
  {
    names: /^battery_ok$/,
    title: 'Battery',
    about: 'What the device says about its own battery. Most say only whether it is good or low, and some how much is left.',
    links: [wiki('Electric battery'), links.fields],
    show: ({ number, text }) => (number === 1 ? 'fine' : number === 0 ? 'low' : number < 1 ? `${Math.round(number * 100)}%` : text),
    meaning: ({ number }) =>
      number === 1 ? 'Nothing to do.' : number === 0 ? 'It needs a new battery soon. Many sensors then choose a new number for themselves.' : 'That is how much is left. 100% is full.',
    brief: ({ number }) => (number === 0 ? 'battery low' : ''),
  },
  {
    names: /^battery_pct$/,
    title: 'Battery',
    about: 'How much is left in the battery of the device, by its own estimate. A cold place makes a battery look emptier than it is.',
    links: [wiki('Electric battery'), links.fields],
    meaning: () => '100% is full.',
  },
  {
    names: /^battery_m?V$/,
    title: 'Voltage of the battery',
    about: 'What the device measures at its own battery. The voltage falls slowly while the battery empties, and quickly at the end. In a cold place it is lower.',
    links: [wiki('Electric battery'), wiki('Volt')],
    meaning: () => 'Two AA or AAA cells, or one lithium button cell, give about 3 V when new.',
  },
  {
    names: /^(id|\w+_id|serial\w*|address|uid|sid)$/,
    title: 'Number of the device',
    about: 'It tells this device from others of the same kind, so that a display shows your sensor and not one next door. Simple sensors choose a new one whenever they get a new battery. Others keep theirs for life, so whoever hears it again knows that it is the same device.',
    links: [wiki('Unique identifier'), links.fields],
    show: plain,
  },
  {
    names: /^channel$/,
    title: 'Channel',
    about: 'Most sensors have a small switch for it, often behind the battery cover. Several sensors in one house get different channels, so that the display can tell the garden from the bedroom. It has nothing to do with the frequency.',
    links: [links.fields],
    show: plain,
  },
  {
    names: /^mic$/,
    title: 'Checksum',
    about: 'The sender works out a small number from the whole message and adds it. The receiver does the same. If both agree, nothing was lost on the way. This is the kind of check that this device uses.',
    links: [wiki('Checksum'), wiki('Cyclic redundancy check'), wiki('Error detection and correction')],
    meaning: () => 'It was right. Otherwise rtl_433 would not show the message.',
  },
  {
    names: /^(wind_avg|wind_speed|average|wind)$/,
    title: 'Wind',
    about: 'How fast the wind blows, on average over the last seconds or minutes. Small cups that turn in the wind measure it, or ultrasound.',
    links: [wiki('Wind speed'), wiki('Beaufort scale')],
    meaning: wind,
    brief: asMeasured,
  },
  {
    names: /^(wind_max|wind_gust|gust|gust_speed)$/,
    title: 'Strongest gust',
    about: 'The fastest wind within the last seconds or minutes. Gusts do the damage, so weather stations tell them apart from the average.',
    links: [wiki('Wind speed'), wiki('Beaufort scale')],
    meaning: wind,
  },
  {
    names: /^wind_dir$/,
    title: 'Direction of the wind',
    about: 'Where the wind comes from, clockwise from north: 90° is east, 180° south and 270° west. It is only right if whoever put up the station turned it to the north.',
    links: [wiki('Wind direction')],
    meaning: ({ number }) =>
      Number.isNaN(number) ? '' : `The wind comes from the ${['north', 'northeast', 'east', 'southeast', 'south', 'southwest', 'west', 'northwest'][Math.round(number / 45) % 8]}.`,
  },
  {
    names: /^rain_rate$/,
    title: 'Rain per hour',
    about: 'How much rain would fall in an hour if it went on like this. The sensor counts how often a small bucket fills and tips over.',
    links: [wiki('Rain gauge')],
    meaning: ({ number, unit }) => {
      const rate = unit === 'in_h' ? number * 25.4 : number
      return rate === 0 ? 'There is no rain now.' : upTo(rate, [2.5, 'Light rain.'], [7.6, 'Moderate rain.'], [Infinity, 'Heavy rain.'])
    },
    brief: asMeasured,
  },
  {
    names: /^rain/,
    title: 'Rain',
    about: 'All the rain since the sensor got its battery. It only grows, so the rain of a day is the difference between two readings. The sensor counts how often a small bucket fills and tips over.',
    links: [wiki('Rain gauge')],
    meaning: ({ number, unit }) => (unit === 'in' ? `That is ${inOther(number * 25.4, 'mm')}. ` : '') + (unit ? 'A millimetre of rain is a litre: as many litres on every square metre as there are millimetres.' : ''),
    brief: asMeasured,
  },
  {
    names: /^uvi?$/,
    title: 'UV index',
    about: 'How strongly the sun can burn the skin now. The scale begins at 0 and is the same all over the world.',
    links: [links.uv, wiki('Ultraviolet index')],
    meaning: ({ number }) =>
      upTo(number, [3, 'Low. You can stay outside without protection.'], [6, 'Moderate. Look for shade around noon.'], [8, 'High. The skin needs protection.'],
        [11, 'Very high. Stay in the shade around noon.'], [Infinity, 'Extreme. Skin without protection burns within minutes.']),
    brief: (_, shown) => `UV ${shown}`,
  },
  {
    names: /^light$/,
    title: 'Light',
    about: 'How bright it is at the sensor. Eyes get used to almost any light, so the differences are far larger than they look.',
    links: [wiki('Lux')],
    meaning: ({ number, unit }) =>
      unit === 'lux' || unit === 'klx'
        ? upTo(unit === 'klx' ? number * 1000 : number, [10, 'It is dark, or nearly.'], [1000, 'Like a lit room.'], [10_000, 'Like outside under an overcast sky.'],
            [30_000, 'Daylight in the shade.'], [Infinity, 'Bright sun.'])
        : '',
    brief: asMeasured,
  },
  {
    names: /^button/,
    title: 'Button',
    about: 'Which button somebody pressed. The number says nothing about what is printed on it. Press each one of a remote control of yours to find out.',
    links: [wiki('Remote control')],
    show: plain,
    meaning: (_, kind) => (kind === 'key' ? 'With a KeeLoq chip, the number is a sum: its four inputs count 1, 2, 4 and 8, and one button can use several of them.' : ''),
    brief: (_, shown) => `button ${shown}`,
  },
  {
    names: /^(contact|reed)_open$/,
    title: 'Contact',
    about: 'Whether the door or window is open. A magnet on the moving part closes a small switch in the sensor on the frame.',
    links: [wiki('Reed switch'), wiki('Security alarm')],
    show: ({ number, text }) => (number === 1 ? 'open' : number === 0 ? 'closed' : text),
    meaning: ({ number }) => (number === 1 ? 'The door or window was open at that time.' : number === 0 ? 'The door or window was closed at that time.' : ''),
    brief: asMeasured,
  },
  {
    names: /^tamper/,
    title: 'Tampering',
    about: 'Sensors of alarm systems notice when somebody opens their case or takes them off the wall, and say so in every message.',
    links: [wiki('Security alarm')],
    show: yesOrNo,
    meaning: ({ number }) => (number === 1 ? 'Somebody has opened the case, for example to change the battery.' : ''),
    brief: ({ number }) => (number === 1 ? 'tampered with' : ''),
  },
  {
    names: /^alarm/,
    title: 'Alarm',
    about: 'Whether the sensor has noticed what it is there for, such as smoke, water, movement, or a value beyond a limit.',
    links: [wiki('Security alarm')],
    show: yesOrNo,
    brief: ({ number }) => (number === 1 ? 'alarm' : ''),
  },
  {
    names: /^encrypted/,
    title: 'Encrypted part',
    about: 'This part of the message only makes sense to the receiver that belongs to the device. In keys it is another one with every press, so that nobody can use an old one again.',
    links: [wiki('Encryption'), wiki('Rolling code')],
    show: plain,
  },
  {
    names: /^(code|data|payload|msg|raw|message|raw_msg)$/,
    title: 'Message',
    about: 'The message as it is, or the part of it that rtl_433 cannot explain further. It is written in hexadecimal numbers: every digit from 0 to f stands for four bits.',
    links: [wiki('Hexadecimal'), links.analyse],
    show: plain,
  },
  {
    names: /^(counter|sequence|seq|sequence_num|frame_count|count)$/,
    title: 'Counter',
    about: 'It goes up by one with every message, and begins again at some point. So the receiver knows whether it has missed one, and which copies belong together.',
    links: [wiki('Packet loss')],
    show: plain,
  },
  {
    names: /^(learn|pairing|startup)$/,
    title: 'Pairing',
    about: 'Whether the device has just been switched on, or wants to introduce itself. A receiver that waits for a new device then remembers its number.',
    links: [links.fields],
    show: yesOrNo,
  },
  {
    names: /^radio_clock$/,
    title: 'Clock of the device',
    about: 'The time that the device sends. Some weather stations receive the exact time by radio outside, where it comes in better, and pass it on to the display.',
    links: [wiki('Radio clock')],
  },
  {
    names: /^power\d?$/,
    title: 'Power',
    about: 'How much electricity is being used at this moment by all that is connected to the meter.',
    links: [wiki('Watt')],
    meaning: ({ number, unit }) =>
      upTo(unit === 'kW' ? number * 1000 : number, [100, 'As much as a few lamps.'], [1000, 'Usual for a household in which nothing large is on.'],
        [Infinity, 'Something large is on, such as a kettle, an oven or a heat pump.']),
    brief: asMeasured,
  },
  {
    names: /^energy/,
    title: 'Energy',
    about: 'All the electricity since the meter began to count. What a day needs is the difference between two readings. A kilowatt-hour runs a kettle for about half an hour.',
    links: [wiki('Kilowatt-hour')],
    brief: asMeasured,
  },
  {
    names: /^current/,
    title: 'Current',
    about: 'How much current flows through the wire that the sensor is clamped around. Multiplied by the voltage of the mains, it is about the power.',
    links: [wiki('Ampere')],
    brief: asMeasured,
  },
  {
    names: /^voltage/,
    title: 'Voltage',
    about: 'The voltage that the device measures: that of the mains, 230 V in Europe and 120 V in North America, or that of a battery.',
    links: [wiki('Volt')],
    brief: asMeasured,
  },
  {
    names: /^(consumption\w*|total\w*|volume|reading)$/,
    title: 'Meter reading',
    about: 'What the meter has counted so far. The unit depends on the meter: often hundredths of a cubic metre or cubic foot, gallons, or kilowatt-hours. Compare it with the number on the front of your own meter.',
    links: [wiki('Automatic meter reading')],
    brief: asMeasured,
  },
  {
    names: /^pm2_5/,
    title: 'Fine dust PM2.5',
    about: 'Particles in the air of at most 2.5 thousandths of a millimetre. They come from fires, traffic and cooking, and go deep into the lungs.',
    links: [wiki('Particulates')],
    meaning: ({ number }) =>
      upTo(number, [15.1, 'Clean. The World Health Organization advises no more than 15 µg/m³ on average over a day.'],
        [Infinity, 'More than the 15 µg/m³ that the World Health Organization advises at most, on average over a day.']),
    brief: asMeasured,
  },
  {
    names: /^co2/,
    title: 'Carbon dioxide',
    about: 'How much carbon dioxide is in the air. People breathe it out, so it shows how stale the air in a room is. Outside it is a little above 400 ppm.',
    links: [wiki('Carbon dioxide')],
    meaning: ({ number }) => upTo(number, [1000, 'Fresh air.'], [Infinity, 'Open a window. Above 1,000 ppm many people get tired.']),
    brief: asMeasured,
  },
  {
    names: /^depth$/,
    title: 'Distance to the liquid',
    about: 'The sensor sits on top of a tank, for example for heating oil, and measures with ultrasound how far down the surface is. A larger number means less in the tank.',
    links: [wiki('Level sensor')],
    brief: asMeasured,
  },
  {
    names: /^strike_count$/,
    title: 'Lightning strikes',
    about: 'How many flashes the sensor has counted since it got its battery. It hears the crackle that lightning makes on the radio, and can take a switch or a motor nearby for one.',
    links: [wiki('Lightning detection', 'Lightning detector')],
  },
  {
    names: /^storm_dist$/,
    title: 'Distance of the storm',
    about: 'How far away the front of the thunderstorm is, estimated from the strength of the crackle that lightning makes on the radio.',
    links: [wiki('Lightning detection', 'Lightning detector')],
  },
  {
    names: /^(test|transmit)$/,
    title: 'Test',
    about: 'Whether somebody pressed the test button of the device, to see whether its messages arrive.',
    links: [links.fields],
    show: yesOrNo,
  },
  {
    names: /^repeat(ed)?$/,
    title: 'Repeated',
    about: 'Whether this message is a repetition, for example because somebody holds a button down, or because a repeater passes it on.',
    links: [wiki('Repetition code')],
    show: yesOrNo,
  },
  {
    names: /^(type|subtype|sub_type|msg_type|message_type|sensor_type)$/,
    title: 'Type',
    about: 'Which kind of device or message this is, by the numbering of its maker. The source of the decoder says what is known about it.',
    links: [links.fields],
    show: plain,
  },
  {
    names: /^flags/,
    title: 'Flags',
    about: 'A few single bits together, each of which says yes or no to something. The source of the decoder says which of them are understood. If one changes when you do something with the device, you have found its meaning.',
    links: [wiki('Bit field'), links.analyse],
    show: plain,
  },
  {
    names: /^unknown/,
    title: 'Unexplained part',
    about: 'A part of the message that nobody has explained yet. If it changes together with something that you can observe, you may be the first to find out what it is.',
    links: [links.analyse],
    show: plain,
  },
  {
    names: /^(house_code|house_id|house|group|group_call)$/,
    title: 'Code of the house',
    about: 'All switches and remote controls of one house get the same code, so that they leave those next door alone. In old ones it is set with small switches, and there are only a few to choose from.',
    links: [wiki('Home automation')],
    show: plain,
  },
  {
    names: /^unit$/,
    title: 'Unit',
    about: 'Which one of several switches or lamps with the same code this message is for.',
    links: [wiki('Home automation')],
    show: plain,
  },
  {
    names: /^(state|status|event|command|cmd|action|mode)$/,
    title: '',
    about: 'What the device says about itself or wants a receiver to do, in the words of rtl_433, or as a number by its maker. The source of the decoder says which ones there are.',
    links: [links.fields],
    show: plain,
    brief: ({ number, stem }, shown) => (Number.isNaN(number) ? shown : `${stem} ${shown}`),
  },
]

const tyrePressure: Entry = {
  names: /^pressure/,
  title: 'Pressure',
  about: 'The pressure of the air in the tyre, above that of the air around it. It rises by about a tenth while the tyre gets warm on the road, so the right value for a car counts for cold tyres.',
  links: [wiki('Cold inflation pressure'), wiki('Tire-pressure monitoring system')],
  meaning: ({ number, unit }) => {
    const kPa = number * ({ PSI: 6.89476, bar: 100, hPa: 0.1 }[unit] ?? 1)
    const usual = upTo(kPa, [180, 'That is too low for most cars, or the wheel is not on a car.'], [350, 'Most cars need 200 to 280 kPa.'], [Infinity, 'That is usual for a lorry, a bus or a van.'])
    return `This is ${inOther(kPa / 100, 'bar')} or ${inOther(kPa / 6.89476, 'PSI', 0)}. ${usual}`
  },
  brief: asMeasured,
}

const airPressure: Entry = {
  names: /^pressure/,
  title: 'Air pressure',
  about: 'The weight of all the air above the sensor. When it falls quickly, bad weather is coming. When it rises, the weather gets better.',
  links: [wiki('Atmospheric pressure')],
  meaning: ({ number, unit }) =>
    upTo(number * ({ kPa: 10, inHg: 33.8639 }[unit] ?? 1),
      [950, 'So low only because the sensor is high up, and the value is not converted to sea level. It falls by about 1 hPa for every 8 m.'],
      [1005, 'Low. That often comes with wind and rain.'], [1020, 'Near the average at sea level, 1,013 hPa.'], [Infinity, 'High. That often comes with calm, dry weather.']),
  brief: asMeasured,
}

/** For names that nothing above explains. */
const other: Entry = {
  names: /./,
  title: '',
  about: 'rtl_433 gives this value without explaining it further. Its name and the source of the decoder, linked at the top, say where in the message it is and what its unit is.',
  links: [links.fields],
}

/** A name in words: strike_count becomes Strike count. */
const words = (stem: string): string => (stem.charAt(0).toUpperCase() + stem.slice(1)).replaceAll('_', ' ')

/** Explains a value that a device sent. brief is empty if it isn't what a person wants to know first. */
export function explain(name: string, value: unknown, kind: Kind): Fact & { brief: string } {
  const taken = take(name, value)
  const { stem, unit, number } = taken
  const inTyre = kind === 'tyre' || unit === 'PSI' || (unit === 'kPa' && number >= 150)
  const entry = /^pressure/.test(stem) && unit ? (inTyre ? tyrePressure : airPressure) : (entries.find(({ names }) => names.test(stem) || names.test(name)) ?? other)
  const shown = entry.show?.(taken) ?? taken.text
  const which = /^(?:temperature|humidity)_(\d)$/.exec(stem)
  return {
    name: which ? `${entry.title} ${which[1]}` : entry.title || words(stem),
    value: shown,
    about: entry.about,
    meaning: entry.meaning?.(taken, kind) ?? '',
    links: entry.links,
    brief: entry.brief?.(taken, shown) ?? '',
  }
}
