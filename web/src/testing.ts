import { assert, vi } from 'vitest'
import html from '../index.html?raw'
import { find } from './page'
import type { FromManager, State, ToManager } from './protocol'

/** A connected Flipper with nothing special going on. */
const ready: State = {
  phase: 'ready',
  problem: null,
  note: null,
  device: { name: 'Testname', firmware: '1.5.1' },
  battery: { level: 84, state: 'charging' },
  storage: { total: 31_900_000_000, free: 29_700_000_000 },
  apps: [],
  appsProblem: null,
  appsLoading: false,
  appOpen: false,
  appName: '',
  locked: false,
  screen: 'live',
  launch: null,
  card: null,
}

/** Stands in for the manager at the other end of the page's WebSocket. */
export class FakeManager {
  /** Every connection the page has asked for. */
  readonly connections: Connection[] = []

  /** What the page has sent since the last look. */
  received(): ToManager[] {
    return this.connections.flatMap((connection) => connection.sent.splice(0))
  }

  /** Accepts the newest connection. */
  accept(): void {
    this.newest.readyState = Connection.OPEN
    this.newest.dispatchEvent(new Event('open'))
  }

  /** Ends the newest connection, or refuses it. A refused one is an error first, as in a browser. */
  drop(): void {
    const { newest } = this
    const refused = newest.readyState !== Connection.OPEN
    newest.readyState = Connection.CLOSED
    if (refused) newest.dispatchEvent(new Event('error'))
    newest.dispatchEvent(new Event('close'))
  }

  send(message: FromManager | { type: 'unknown' } | ArrayBuffer): void {
    const { newest } = this
    const data =
      message instanceof ArrayBuffer
        ? { arraybuffer: message, blob: new Blob([message]) }[newest.binaryType]
        : JSON.stringify(message)
    newest.dispatchEvent(new MessageEvent('message', { data }))
  }

  /** Sends a complete state: a ready Flipper, except for these changes. */
  state(changes: Partial<State> = {}): void {
    this.send({ type: 'state', state: { ...ready, ...changes } })
  }

  private get newest(): Connection {
    const connection = this.connections.at(-1)
    assert(connection, 'the page has not connected')
    return connection
  }
}

class Connection extends EventTarget {
  static readonly OPEN = 1
  static readonly CLOSED = 3
  readyState = 0
  binaryType: 'arraybuffer' | 'blob' = 'blob'
  readonly sent: ToManager[] = []
  readonly url: string

  constructor(url: string) {
    super()
    this.url = url
  }

  send(message: string): void {
    this.sent.push(JSON.parse(message))
  }
}

/** Opens the real page, with time standing still, and returns the manager it talks to. */
export async function openPage(): Promise<FakeManager> {
  vi.useFakeTimers()
  const manager = new FakeManager()
  vi.stubGlobal('WebSocket', class extends Connection {
    constructor(url: string) {
      super(url)
      manager.connections.push(this)
    }
  })
  document.body.innerHTML = new DOMParser().parseFromString(html, 'text/html').body.innerHTML
  vi.resetModules()
  await import('./main')
  return manager
}

/** Finds an element the test relies on. */
export const get = (selector: string): HTMLElement => find(selector, HTMLElement)

/** Finds a button by the name a screen reader gives it. */
export function button(name: string): HTMLButtonElement {
  const nameOf = (element: Element) => {
    const copy = element.cloneNode(true) as Element
    copy.querySelectorAll('[aria-hidden=true]').forEach((part) => part.remove())
    return element.getAttribute('aria-label') ?? seen(copy)
  }
  const found = [...document.querySelectorAll('button')].find((element) => nameOf(element) === name)
  assert(found, `the page has no button ${name}`)
  return found
}

/** The text a person can see, in reading order. */
export function seen(root: Node = document.body): string {
  const texts: string[] = []
  const read = (node: Node): void => {
    if (node instanceof Element && node.matches('[hidden], details:not([open]) > :not(summary), .visually-hidden')) return
    if (node instanceof Text) texts.push(node.data)
    node.childNodes.forEach(read)
  }
  read(root)
  return texts.join(' ').replace(/\s+/g, ' ').trim()
}

/**
 * Gives every canvas pixels that can be read back, because happy-dom has none.
 * Returns the dark ones from left to right and top to bottom, such as "5,10".
 */
export function readableCanvas(): (canvas: HTMLCanvasElement) => string[] {
  const drawn = new WeakMap<HTMLCanvasElement, { image: ImageData; left: number; top: number }>()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(function (this: HTMLCanvasElement) {
    const putImageData = (image: ImageData, left: number, top: number) => drawn.set(this, { image, left, top })
    return { putImageData } as unknown as RenderingContext
  })
  return (canvas) => {
    const last = drawn.get(canvas)
    assert(last, 'nothing was drawn')
    const { image, left, top } = last
    const dark: string[] = []
    for (let i = 0; i < image.width * image.height; i++) {
      if (image.data[i * 4 + 3] === 255) dark.push(`${left + (i % image.width)},${top + Math.floor(i / image.width)}`)
    }
    return dark
  }
}

/** A picture message whose panel bytes are 0 except for these. */
export function picture(orientation: number, panel: Record<number, number>, length = 1025): ArrayBuffer {
  const bytes = new Uint8Array(length)
  bytes[0] = orientation
  for (const [at, value] of Object.entries(panel)) bytes[1 + Number(at)] = value
  return bytes.buffer
}
