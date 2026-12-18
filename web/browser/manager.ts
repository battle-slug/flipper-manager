import { type ChildProcessByStdio, spawn } from 'node:child_process'
import { once } from 'node:events'
import { createInterface } from 'node:readline'
import type { Readable, Writable } from 'node:stream'
import { expect, test as base } from '@playwright/test'

export { expect }

/** What the simulated Flipper got from the manager, see cmd/devfake/control.go. */
interface Received {
  open: string
  started: string[]
  keys: string[]
  held: string[]
  streaming: boolean
  /** The folders that Finder was asked to show. */
  opened: string[]
}

/** Every session begins by letting go of all keys, because one could still be down. */
export const released = ['UP RELEASE', 'DOWN RELEASE', 'RIGHT RELEASE', 'LEFT RELEASE', 'OK RELEASE', 'BACK RELEASE']

/** The whole program with a simulated Flipper. */
class Manager {
  readonly address: string
  private readonly port: number
  private process!: ChildProcessByStdio<Writable, Readable, null>
  private lines!: AsyncIterator<string>

  constructor(port: number) {
    this.port = port
    this.address = `http://127.0.0.1:${port}`
  }

  async start(): Promise<void> {
    this.process = spawn(process.env['DEVFAKE']!, ['--port', String(this.port)], { stdio: ['pipe', 'pipe', 'inherit'] })
    this.lines = createInterface({ input: this.process.stdout })[Symbol.asyncIterator]()
    const { value } = await this.lines.next()
    if (value !== `Flipper Manager is running at ${this.address}`) throw new Error(value)
    await this.lines.next() // how to stop it
  }

  get running(): boolean {
    return this.process.exitCode === null
  }

  async stop(): Promise<void> {
    if (this.running) {
      const ended = once(this.process, 'exit')
      this.process.kill('SIGINT')
      await ended
    }
    expect(this.process.exitCode).toBe(0) // a manager that crashed during the test has another one
  }

  /** Does something to the Flipper, such as "open NFC", and waits until it is done. */
  async do(command: string): Promise<void> {
    this.process.stdin.write(`${command}\n`)
    await this.received()
  }

  async received(): Promise<Received> {
    this.process.stdin.write('show\n')
    const { value } = await this.lines.next()
    return JSON.parse(value)
  }
}

export const test = base.extend<{ manager: Manager }>({
  manager: async ({}, use, { parallelIndex }) => {
    const manager = new Manager(49000 + parallelIndex) // tests with the same index run one after the other
    await manager.start()
    await use(manager)
    await manager.stop()
  },
  baseURL: async ({ manager }, use) => use(manager.address),

  // In every test: no errors, nothing against the page's security policy, which the
  // browser reports as an error, and no request to any other address.
  context: async ({ context, manager }, use) => {
    const trouble: string[] = []
    const visit = (url: string) => {
      if (new URL(url).host !== new URL(manager.address).host) trouble.push(`request to ${url}`)
    }
    context.on('console', (message) => {
      // Browsers report every attempt to connect while there is no manager.
      if (message.type() === 'error' && manager.running) trouble.push(message.text())
    })
    context.on('weberror', (error) => trouble.push(String(error.error())))
    context.on('request', (request) => visit(request.url()))
    context.on('page', (page) => page.on('websocket', (socket) => visit(socket.url())))
    await use(context)
    // What went wrong at the last moment is still on its way.
    for (const page of context.pages()) await page.evaluate(() => new Promise((done) => setTimeout(done)))
    expect(trouble).toEqual([])
  },
})
