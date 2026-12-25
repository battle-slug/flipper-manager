/** A number as people write it, with a real minus sign. */
export const minus = (value: number): string => value.toLocaleString('en', { maximumFractionDigits: 3 }).replace('-', '−')

/** Such as "1 signal" and "1,234 signals". */
export const count = (howMany: number, what: string): string => `${minus(howMany)} ${what}${howMany === 1 ? '' : 's'}`

/** Such as "a, b and c". */
export const listing = (parts: string[]): string =>
  parts.length < 2 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`

/** Two digits are enough for lengths that the receiver itself blurs. */
const rough = (value: number): string => String(Number(value.toPrecision(value < 0.1 ? 1 : 2)))

/** A length in us, in ms. */
export const ms = (us: number): string => `${rough(us / 1000)} ms`

/** A time in ms for a list, where all have to be compared. */
export const short = (time: number): string => (time < 100 ? `${time} ms` : `${(time / 1000).toFixed(1)} s`)

/** A time in ms, in the two largest units that say something. */
export function spell(time: number): string {
  if (time < 100) return `${time} ms`
  if (time < 10_000) return count(Number((time / 1000).toFixed(1)), 'second')
  const seconds = Math.round(time / 1000)
  if (seconds < 60) return count(seconds, 'second')
  const minutes = Math.floor(seconds / 60)
  const [large, small] =
    minutes < 60
      ? [count(minutes, 'minute'), seconds % 60 && count(seconds % 60, 'second')]
      : [count(Math.floor(minutes / 60), 'hour'), minutes % 60 && count(minutes % 60, 'minute')]
  return small ? `${large} ${small}` : large
}

const day = new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

/** When a folder began, from its name. The Flipper's clock knows no time zone. */
export function began(folder: string): string {
  const [, date, hour, minute] = /^(\d{4}-\d\d-\d\d)_(\d\d)(\d\d)\d\d/.exec(folder) ?? []
  return date ? `${day.format(new Date(date)).replace(',', '')}, ${hour}:${minute}` : folder
}
