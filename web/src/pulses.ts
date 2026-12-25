import { make } from './page'
import type { Recording } from './protocol'
import { count, listing, ms } from './words'

/** The packets as lengths, without the pause after each. */
const packetsOf = ({ lengths, packets }: Recording): number[][] =>
  packets.map(([from, to]) => lengths.slice(from, lengths[to - 1]! < 0 ? to - 1 : to))

const sum = (lengths: number[]) => lengths.reduce((sum, us) => sum + Math.abs(us), 0)

/** Which lengths of pulses and pauses there are, and how many of each. */
export function sumUp(recording: Recording): string {
  const inside = packetsOf(recording).flat()
  const say = (what: string, lengths: number[]) => {
    const groups = gather(lengths).map((group) => `${group.length} of about ${ms(sum(group) / group.length)}`)
    return groups.length ? `${what}: ${listing(groups)}.` : ''
  }
  const between = recording.packets.slice(0, -1).map(([, to]) => -recording.lengths[to - 1]!)
  return [
    say('Pulses', inside.filter((us) => us > 0)),
    say('Pauses', inside.filter((us) => us < 0).map(Math.abs)),
    between.length ? `Between the packets: about ${ms(sum(between) / between.length)}.` : '',
  ].filter(Boolean).join(' ')
}

/** The four most frequent lengths, the shortest first. Another one begins where the next is a quarter longer. */
function gather(lengths: number[]): number[][] {
  const groups: number[][] = []
  for (const us of lengths.toSorted((a, b) => a - b)) {
    const last = groups.at(-1)
    if (last && us <= last.at(-1)! * 1.25) last.push(us)
    else groups.push([us])
  }
  return groups.toSorted((a, b) => b.length - a.length).slice(0, 4).sort((a, b) => a[0]! - b[0]!)
}

/** How many lengths of the usual kind a line may hold. More would be too narrow to see. */
const perLine = 300
const mostLines = 40

/** A picture of the pulses, with the packets below each other so that equal ones look equal. */
export function drawPulses(recording: Recording): HTMLElement {
  const packets = packetsOf(recording)
  const usual = packets.flat().map(Math.abs).sort((a, b) => a - b)
  const longest = Math.min(Math.max(...packets.map(sum)), perLine * usual[usual.length >> 1]!)
  const lines = packets.flatMap((packet) => wrap(packet, longest))
  const shown = lines.slice(0, mostLines)
  const width = Math.max(...shown.map(sum))
  const svg = draw('svg', {
    viewBox: `0 0 ${width} ${shown.length * 10}`,
    height: String(shown.length * 18),
    preserveAspectRatio: 'none',
    role: 'img',
    'aria-label': `Pulses of ${count(packets.length, 'packet')}${packets.length > 1 ? ' below each other' : ''}`,
  })
  svg.append(...shown.map((line, i) => draw('path', { d: bars(line, i * 10) })))
  const caption = [
    'Every line is a packet, from left to right.',
    `A bar means that ${recording.fm ? 'the sender is on the higher of its two frequencies' : 'the radio is on'}.`,
    lines.length > packets.length ? 'A packet that is longer than a line goes on in the next one.' : '',
    lines.length > shown.length ? `${count(lines.length - shown.length, 'more line')} are not shown.` : '',
  ]
  const figure = make('figure', { class: 'pulses' },
    make('p', { class: 'scale' }, make('span', {}, '0'), ' ', make('span', {}, ms(width))),
    make('figcaption', {}, caption.filter(Boolean).join(' ')))
  figure.prepend(svg)
  return figure
}

/** Cuts a packet into lines. Each begins with a pulse. */
function wrap(packet: number[], longest: number): number[][] {
  const lines: number[][] = []
  let used = Infinity
  packet.forEach((us, i) => {
    if (us > 0 && used + us > longest) {
      lines.push([])
      used = 0
    }
    // A pause at the end of a line shows nothing. After every other one comes a pulse.
    if (us > 0 || used + -us + packet[i + 1]! <= longest) lines.at(-1)?.push(us)
    used += Math.abs(us)
  })
  return lines
}

function bars(line: number[], top: number): string {
  let at = 0
  let path = ''
  for (const us of line) {
    if (us > 0) path += `M${at} ${top}h${us}v7h-${us}z`
    at += Math.abs(us)
  }
  return path
}

function draw(tag: string, attributes: Record<string, string>): SVGElement {
  const element = document.createElementNS('http://www.w3.org/2000/svg', tag)
  for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value)
  return element as SVGElement
}
