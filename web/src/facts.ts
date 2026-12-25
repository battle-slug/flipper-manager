import { pressed } from './kinds'
import { type Link, links, wiki } from './links'
import type { Contents, Recording, Shape, Signal } from './protocol'
import { sumUp } from './pulses'
import { count, listing, minus, ms, spell } from './words'

/** One piece of data, with all that helps to understand it. */
export interface Fact {
  name: string
  value: string
  /** What it is, and how it was measured. */
  about: string
  /** What this very value means. Empty if there is nothing to say. */
  meaning: string
  links: Link[]
}

/** Everything that the app and the pulses say about a signal. */
export function signalFacts(signal: Signal, folder: Contents, recording?: Recording): Fact[] {
  const { shape } = signal
  return [
    heardAt(signal, folder),
    frequency(signal),
    modulation(signal),
    strength(signal),
    silence(signal),
    length(signal),
    {
      name: 'Pulses and pauses',
      value: minus(signal.lengths),
      about: `The recording holds how long the radio was on, then how long it was off, and so on, in millionths of a second. ${signal.fm ? 'In FM, on means the higher of the two frequencies. ' : ''}All that follows is worked out from these numbers.`,
      meaning: recording ? sumUp(recording) : '',
      links: [links.analyse, links.primer],
    },
    ...(shape ? shapeFacts(shape) : []),
    {
      name: 'Recording',
      value: `${signal.file}.sub`,
      about: `This file is on the Flipper's SD card, in the folder apps_data/signal_scanner/${folder.name}. It has the format of the raw signals that the Flipper's own Sub-GHz app saves.`,
      meaning: 'For research of your own, copy it to your Mac and open it with Universal Radio Hacker, version 2.9.4 or newer. It shows the pulses, and lets you mark bits and compare packets.',
      links: [links.urh, links.format, links.raw],
    },
  ]
}

function heardAt(signal: Signal, folder: Contents): Fact {
  // The newest is first, and people read the other way.
  const again = folder.signals.filter((other) => other.file !== signal.file && sameForm(signal, other)).reverse()
  const times = again.slice(0, 5).map(({ time }) => time)
  const patterned = signal.shape && signal.shape.coding !== 'none'
  return {
    name: 'Heard at',
    value: signal.time,
    about: `The time on the Flipper's clock when the app noticed the signal, ${spell(signal.ms)} after it was started. Sensors come back at regular distances, often every 30 seconds to every few minutes. What a person presses or opens comes at any time.`,
    meaning: !patterned
      ? ''
      : again.length
        ? `The same form was heard ${count(again.length, 'more time')} in this folder${again.length > times.length ? ', the first ones' : ':'} at ${listing(times)}.`
        : 'No other signal in this folder has the same form.',
    links: [links.periodic, links.clock],
  }
}

/** Whether two signals look as if the same kind of device had sent them. */
function sameForm(a: Signal, b: Signal): boolean {
  if (!a.shape || !b.shape || a.shape.coding === 'none') return false
  return (
    a.band === b.band && a.fm === b.fm && a.shape.coding === b.shape.coding &&
    Math.abs(a.shape.bits - b.shape.bits) <= 1 && Math.abs(a.shape.step - b.shape.step) <= a.shape.step * 0.15
  )
}

/** Who sends on a band, and where to read about it. */
const bands: Record<string, { who: string; links: Link[] }> = {
  '315.00': {
    who: 'In North America, much that people press or drive sends here: car keys, garage doors and the sensors in tyres. In Europe hardly anything does.',
    links: [links.periodic, wiki('Remote keyless system')],
  },
  '345.00': {
    who: 'In North America, the door, window and motion sensors of some alarm systems send here, above all those by Honeywell and 2GIG. Elsewhere it is hardly used for that.',
    links: [links.periodic, wiki('Security alarm')],
  },
  '390.00': {
    who: 'In North America, remote controls for garage doors and gates send here. Elsewhere it is hardly used for that.',
    links: [wiki('Garage door opener'), links.periodic],
  },
  '433.92': {
    who: 'This is the busiest band for small senders in Europe, and common almost everywhere: thermometers, weather stations, sockets with a remote control, door bells and car keys. It is the middle of a range from 433.05 to 434.79 MHz.',
    links: [wiki('LPD433'), links.europe, links.periodic],
  },
  '868.35': {
    who: 'This is the other band for small senders in Europe: alarm systems, smoke alarms, radiator valves, smart homes, weather stations, and meters for heat and water. In America hardly any of them use it.',
    links: [links.europe, wiki('Short-range device')],
  },
  '915.00': {
    who: 'This is the middle of a range from 902 to 928 MHz that such devices share in the Americas: weather stations, meters for electricity, gas and water, smart homes, and networks such as LoRa. Many jump from channel to channel, so only a part of what they send is heard here.',
    links: [links.hopping, wiki('ISM radio band')],
  },
}

function frequency({ band, fm }: Signal): Fact {
  const known = bands[band]
  return {
    name: 'Frequency',
    value: `${band} MHz`,
    about: `The frequency that the app was listening to. The sender may be a little beside it, because the receiver takes in ${fm ? '0.27' : '0.65'} MHz at once. Which devices use a frequency depends on the country.`,
    meaning: known?.who ?? '',
    links: [...(known?.links ?? [wiki('ISM radio band')]), links.frequencies],
  }
}

const modulation = ({ fm }: Signal): Fact =>
  fm
    ? {
        name: 'Modulation',
        value: 'FM',
        about: 'The sender stays on and jumps between two frequencies close to each other, one for each state. Engineers call that frequency-shift keying. It copes better with noise and carries more data, so meters, many sensors in tyres and newer weather stations use it.',
        meaning: "The app knows this because the receiver's output had no gap in the first 3 ms, and the strength did not come and go with pulses.",
        links: [wiki('Frequency-shift keying'), links.primer],
      }
    : {
        name: 'Modulation',
        value: 'AM',
        about: 'The sender turns its radio on and off, and the pattern of both is the message. Engineers call that on-off keying, the simplest kind of amplitude modulation. It needs the cheapest parts, so most remote controls and simple sensors work like this.',
        meaning: "The app knows this because the receiver's output had gaps in the first 3 ms, or because the strength came and went with the pulses.",
        links: [wiki('On–off keying'), links.primer],
      }

function strength({ strength, quiet }: Signal): Fact {
  const above = strength - quiet
  const near =
    strength < -80
      ? 'Very weak. The sender is far away, or behind several walls.'
      : strength < -70
        ? 'Weak. The sender is probably outside, some houses away, or behind several walls.'
        : strength < -55
          ? 'Clear. The sender is probably in the same building or just outside.'
          : 'Strong. The sender is probably in the same room or next door.'
  return {
    name: 'Strength',
    value: `${minus(strength)} dBm`,
    about: "How strong the signal was at the Flipper's antenna, at its strongest. 0 dBm is a thousandth of a watt, and every 10 less is a tenth of that. In the open, twice the distance takes 6 dB away. Walls, metal and people take more.",
    meaning: `${near} That is ${above} dB above the silence of the band${above < 10 ? ', so parts of it may be missing' : ''}.`,
    links: [wiki('DBm', 'dBm'), wiki('Free-space path loss'), wiki('Received signal strength indicator')],
  }
}

const silence = ({ quiet }: Signal): Fact => ({
  name: 'Silence of the band',
  value: `${minus(quiet)} dBm`,
  about: 'What the receiver measures on this band while nobody sends: its own noise, and that of all electrical devices around. The app follows it all the time, and stops when something is clearly above it.',
  meaning: `Nothing weaker than about ${minus(quiet + 7)} dBm is noticed here.`,
  links: [wiki('Noise floor'), links.receiver],
})

const length = ({ length, strong, shape }: Signal): Fact => ({
  name: 'Length',
  value: spell(length),
  about: `From the moment when the app noticed the signal until its last sign, which it found in ${minus(strong)} of its readings. What was sent before is missing: the app visits six bands in turn, and stays only where it finds something.`,
  meaning:
    shape?.coding === 'none'
      ? ''
      : length < 20
        ? 'That is very short: the end of something longer, a device with little to say, or one that has jumped to another frequency.'
        : length < pressed
          ? 'Usual for a sensor or a remote control. They repeat a short message for some tenths of a second.'
          : length < 2900
            ? 'Long for a sensor, which is done after about a second. Somebody has probably kept a button pressed.'
            : 'That is the longest that the app records, so the sender went on, for example because somebody kept a button pressed.',
  links: [wiki('Duty cycle'), links.periodic],
})

/** How each way to send bits works. */
const codings: Record<Shape['coding'], { value: string; about: string; links: Link[] }> = {
  pauses: {
    value: 'in the pauses',
    about: 'All pulses are alike, and the length of the pause after each one says whether it is a 0 or a 1. Engineers call that pulse-position or pulse-distance modulation.',
    links: [wiki('Pulse-position modulation')],
  },
  pulses: {
    value: 'in the pulses',
    about: 'The length of each pulse says whether it is a 0 or a 1, and the pause after it fills up the rest. Engineers call that pulse-width modulation.',
    links: [wiki('Pulse-width modulation')],
  },
  changes: {
    value: 'in the changes',
    about: 'Every bit is a change from on to off, or the other way round, so nothing stays the same for longer than two steps. That keeps the receiver in time with the sender. Engineers call it Manchester code.',
    links: [wiki('Manchester code')],
  },
  levels: {
    value: 'in on and off',
    about: 'A bit is simply on or off for one step, so several equal bits in a row make one long pulse or pause. Engineers call that NRZ. It packs the most bits into a second.',
    links: [wiki('Non-return-to-zero')],
  },
  none: {
    value: 'no pattern found',
    about: 'The lengths have nothing regular that the manager knows. Then it is noise, several senders at once, a signal that is too weak or cut off, or a way to send bits that the manager does not know.',
    links: [links.catalogue],
  },
}

function shapeFacts({ packets, same, step, coding, bits }: Shape): Fact[] {
  const shape: Fact[] = [
    {
      name: 'Packets',
      value: packets === 1 ? '1' : `${packets}, ${same === packets ? 'all the same' : same === 1 ? 'all different' : `of which ${same} are the same`}`,
      about: 'Long pauses cut the recording into packets. Small senders cannot hear whether anybody has received them, so they send the same message several times. One whole copy is enough.',
      meaning:
        coding === 'none' && packets === 1
          ? ''
          : packets === 1
            ? 'Only one: this sender does not repeat itself, or the app came too late for the others.'
            : same === 1
              ? 'No two of them are the same: the message changes, some parts are lost, or it is noise.'
              : `${same} packets say the same. Noise does not do that, so this is a real sender.`,
      links: [wiki('Repetition code'), wiki('Network packet')],
    },
    {
      name: 'Where the bits are',
      value: codings[coding].value,
      about: codings[coding].about,
      meaning: coding === 'none' ? '' : 'The manager has worked this out from the lengths, so it can be wrong.',
      links: [...codings[coding].links, links.primer],
    },
  ]
  if (step)
    shape.push({
      name: 'Shortest length',
      value: ms(step),
      about: `The shortest pulse or pause that the pattern is made of. All others are about a multiple of it. To teach rtl_433 a device that it does not know, give it ${coding === 'pauses' || coding === 'pulses' ? `the two lengths of the ${coding}` : 'this length'}.`,
      meaning: `That makes up to ${minus(Number((1e6 / step).toPrecision(2)))} steps a second.`,
      links: [wiki('Symbol rate'), links.analyse],
    })
  if (bits)
    shape.push({
      name: 'Bits in a packet',
      value: `about ${bits}`,
      about: 'How many zeros and ones one packet carries. It can be a few more or less, because the beginning often only wakes up the receiver, and the manager cannot know where the message begins.',
      meaning: room(bits),
      links: [wiki('Bit'), ...(bits > 48 && bits <= 80 ? [wiki('Rolling code'), wiki('KeeLoq')] : [links.analyse])],
    })
  return shape
}

/** What fits into so many bits. */
function room(bits: number): string {
  if (bits < 20) return 'That is room for little more than the number of a remote control and a few buttons.'
  if (bits < 33) return 'Usual for simple remote controls: a number for the device, and the button. They send the same with every press.'
  if (bits < 49) return 'Room for the number of a device, a temperature, a humidity, and not much more.'
  if (bits < 81) return 'Room for several values and a checksum, or for a new code with every press, as car keys send it.'
  return 'Messages this long come from weather stations with many values, from meters, and from devices that encrypt what they send.'
}

/** How the listening went. */
export function folderFacts({ totals, older, bad }: Contents): Fact[] {
  const facts = totals ? totalFacts(totals) : []
  if (older)
    facts.push({
      name: 'Older signals',
      value: minus(older),
      about: 'The page shows the newest 5,000 signals of a folder, so that it stays quick. These here are older. They are safe in the table stops.csv on the SD card.',
      meaning: '',
      links: [links.card],
    })
  if (bad)
    facts.push({
      name: 'Unreadable lines',
      value: minus(bad),
      about: "Lines of the app's tables that make no sense. The last line of a table can be cut off if the Flipper was switched off or lost its SD card while it wrote.",
      meaning: '',
      links: [links.card],
    })
  return facts
}

const names = ['315', '345', '390', '433.92', '868.35', '915']

function totalFacts({ ms: time, rounds, stopped, tune, saved, lost, free, least, quiet }: NonNullable<Contents['totals']>): Fact[] {
  const round = Math.round((time - stopped) / Math.max(rounds, 1))
  const share = (stopped / time) * 100
  return [
    {
      name: 'Listened for',
      value: spell(time),
      about: 'From the start of the app to the last line in its table minutes.csv. It adds a line every minute and one at the end, so up to a minute can be missing.',
      meaning: '',
      links: [wiki('Radio scanner')],
    },
    {
      name: 'Rounds',
      value: `${minus(rounds)}, each of ${round} ms`,
      about: 'The Flipper has one receiver, and it hears one band at a time. So the app visits six bands in turn, 2 ms each. One visit to all of them is a round. What is sent on one band while the app is on another goes unnoticed, unless it lasts longer than a round.',
      meaning: round <= 15 ? 'Quick enough for almost all sensors, which send for a tenth of a second or longer.' : 'Slower than it should be. Short signals are missed.',
      links: [wiki('Radio scanner'), links.receiver],
    },
    {
      name: 'Time spent on signals',
      value: `${minus(Number(share.toFixed(share < 1 ? 1 : 0)))}%`,
      about: 'While the app records on one band, it hears none of the others. This is the part of the time that all stops took together.',
      meaning: share < 10 ? 'Little, so hardly anything was missed because of it.' : 'A lot. Something here sends all the time, or the place is noisy.',
      links: [wiki('Duty cycle')],
    },
    {
      name: 'Longest change of the band',
      value: ms(tune),
      about: 'How long the receiver took at most to change to another band and settle there. During that time it hears nothing.',
      meaning: '',
      links: [links.receiver],
    },
    {
      name: 'Recordings',
      value: minus(saved),
      about: 'How many signals were saved as files. The app saves a signal if its pulses come evenly, or if an FM signal stays strong. Everything else is only counted, as a stop without a recording.',
      meaning: saved < 3000 ? 'It stops saving at 3,000 recordings in one folder.' : 'The folder is full. Start the app again to get a new one.',
      links: [links.format],
    },
    {
      name: 'Lost signals',
      value: minus(lost),
      about: 'The app has room for three recordings in its memory while it saves them. A signal that comes while all are full is lost.',
      meaning: lost ? 'The SD card was too slow for so many signals in a short time.' : 'None, so the SD card was quick enough.',
      links: [links.card],
    },
    {
      name: 'Free memory',
      value: `${Math.round(free / 1000)} KB, at the lowest ${Math.round(least / 1000)} KB`,
      about: 'What was left of the 256 KB of memory that the Flipper has for its system, this app, and the connection to your Mac. If it runs out, the Flipper restarts.',
      meaning: least < 24_000 ? 'Tight. Close this page while the app listens, because the connection to your Mac needs some of it.' : 'Enough.',
      links: [links.specs, wiki('Random-access memory')],
    },
    {
      name: 'Silence of the bands',
      value: listing(quiet.map((level, i) => (i ? `${minus(level)} at ${names[i]}` : `${minus(level)} dBm at ${names[i]} MHz`))),
      about: 'What the receiver measures on each band while nobody sends. A band with a higher value is noisier, so a sender there has to be nearer to be heard. Power supplies, screens and computers make such noise.',
      meaning: '',
      links: [wiki('Noise floor')],
    },
  ]
}
