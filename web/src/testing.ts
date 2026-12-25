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

  /** What the page gets when it asks for an address. A function can change that every time. Nothing: the manager doesn't answer. */
  readonly answers = new Map<string, unknown>([['/api/signals', { folders: [], left: 0, decoder: '25.12', problem: '' }]])
  private readonly questions: string[] = []

  /** The addresses that the page has asked for since the last look. */
  asked(): string[] {
    return this.questions.splice(0)
  }

  /** Stands in for fetch. An answer comes as soon as the test lets the page go on. */
  async fetch(address: string, { signal }: { signal: AbortSignal }): Promise<Pick<Response, 'json'>> {
    this.questions.push(address)
    const set = this.answers.get(address)
    const answer = typeof set === 'function' ? await set() : set
    signal.throwIfAborted()
    if (!answer) throw new TypeError('Failed to fetch')
    return { json: async () => structuredClone(answer) }
  }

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

let closed = new AbortController()
const listenToWindow = addEventListener.bind(window)
const listenToDocument = document.addEventListener.bind(document)

// happy-dom reports a new address late, often in the middle of the next test. visit does it in time.
listenToWindow('hashchange', (event) => {
  if ((event as HashChangeEvent).newURL) event.stopImmediatePropagation()
})

/** Goes to another place on the page, as a click on a link or the browser's Back does. */
export async function visit(hash: string): Promise<void> {
  history.pushState(null, '', hash)
  dispatchEvent(new HashChangeEvent('hashchange'))
  await settle()
}

/** Opens the real page, with time standing still, and returns the manager it talks to. The page before it is closed. */
export async function openPage(hash = ''): Promise<FakeManager> {
  vi.useFakeTimers()
  vi.clearAllTimers()
  ;(document.activeElement as HTMLElement).blur()
  history.replaceState(null, '', location.pathname + hash)
  closed.abort()
  closed = new AbortController()
  const { signal } = closed
  vi.stubGlobal('addEventListener', (type: string, listener: EventListener) => listenToWindow(type, listener, { signal }))
  vi.spyOn(document, 'addEventListener').mockImplementation((type: string, listener: unknown) =>
    listenToDocument(type, listener as EventListener, { signal }))
  const manager = new FakeManager()
  vi.stubGlobal('WebSocket', class extends Connection {
    constructor(url: string) {
      super(url)
      manager.connections.push(this)
    }
  })
  vi.stubGlobal('fetch', (address: string, options: { signal: AbortSignal }) => manager.fetch(address, options))
  document.body.innerHTML = new DOMParser().parseFromString(html, 'text/html').body.innerHTML
  vi.resetModules()
  await import('./main')
  return manager
}

/** Lets the page take the answers that are ready, and then some time pass. */
export const settle = (time = 0): Promise<unknown> => vi.advanceTimersByTimeAsync(time)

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
