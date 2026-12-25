import { createNotice } from './messages'
import { become, find, make, setText } from './page'
import type { Answer, Contents, Folders, Message, Recording, State } from './protocol'
import { folderView, foldersView, hash, type Place, signalView } from './views'

/** How long the page waits before it looks for something new, in ms. The app saves every 10 s. */
const pause = 10_000

const noAnswer: Message = { code: '', text: 'The manager does not answer.', next: 'The page tries again by itself.', detail: '' }

/** Whether asking again can't solve a problem. */
const lasts = (problem: Message | undefined) => ['gone', 'other_version', 'broken', 'too_long'].includes(problem?.code ?? '')

/** Whether Signal Scanner may be open. The manager doesn't always know which app is. Any other one has the Flipper for itself. */
const mayListen = ({ appOpen, appName }: State) => appOpen && (!appName || /^signal.scanner$/i.test(appName))

/** The place that the address of the page names. */
function here(): Place {
  const [, folder = '', file = ''] = location.hash.split('/')
  return { folder, file }
}

const address = ({ folder, file }: Place) => ['/api/signals', folder, file].filter(Boolean).join('/')

/** Shows what Signal Scanner has recorded on the SD card: all folders, one folder, or one signal. */
export function createSignals(): (state: State) => void {
  const title = find('#signals-title', HTMLElement)
  const none = find('#no-signals', HTMLElement)
  const showProblem = createNotice(find('#signals-problem', HTMLElement))
  const view = find('#signals-view', HTMLElement)
  /** The last answers and the last problems, by address. */
  const known = new Map<string, unknown>()
  const problems = new Map<string, Message>()
  let latest: State | null = null
  let place = here()
  let most = 100
  let all = false
  let asking = new AbortController()
  let timer: ReturnType<typeof setTimeout> | undefined

  /** The address of the folder, or of the list of folders. Every place needs what it says. */
  const above = () => address({ ...place, file: '' })

  function show(): void {
    const { folder, file } = place
    const ready = latest?.phase === 'ready'
    const around = known.get(above())
    const trouble = problems.get(above())
    const own = file ? problems.get(address(place)) : undefined
    setText(none, latest ? waiting(latest, trouble) : '')
    // What lasts is a fact about this signal, so its view says it.
    const fact = lasts(own) ? own : undefined
    showProblem((ready && trouble?.code !== 'no_card' && (trouble ?? (fact ? null : own))) || null)
    const reading = ready && !trouble
    become(view, make('div', { id: view.id },
      file
        ? signalView(place, around as Contents | undefined, known.get(address(place)) as Recording | undefined, reading && !own, fact)
        : folder
          ? folderView(folder, around as Contents | undefined, reading, most, all)
          : foldersView(around as Folders | undefined, reading)))
  }

  async function ask(address: string, signal: AbortSignal): Promise<void> {
    let answer: Answer<object>
    try {
      answer = await (await fetch(address, { signal })).json()
    } catch {
      answer = { message: noAnswer }
    }
    if (signal.aborted) return
    if ('message' in answer) problems.set(address, answer.message as Message)
    else {
      problems.delete(address)
      known.set(address, answer)
    }
    show()
  }

  /** Stops asking. The manager then reads no further. */
  function rest(): void {
    clearTimeout(timer)
    asking.abort()
  }

  /** Asks for what the place needs, and again while there is or may be something new. */
  async function look(): Promise<void> {
    rest()
    if (latest?.phase !== 'ready' || document.hidden) return
    const { signal } = (asking = new AbortController())
    const questions = [above()]
    const own = address(place)
    // A recording never changes.
    if (place.file && !known.has(own) && !lasts(problems.get(own))) questions.push(own)
    await Promise.all(questions.map((question) => ask(question, signal)))
    if (signal.aborted || lasts(problems.get(above()))) return
    const { left = 0, listening = false } = (known.get(above()) ?? {}) as Partial<Contents>
    const failed = questions.some((question) => problems.has(question) && !lasts(problems.get(question)))
    if (failed || left || listening || mayListen(latest)) timer = setTimeout(() => void look(), left && !failed ? 0 : pause)
  }

  addEventListener('hashchange', () => {
    const from = place
    place = here()
    if (place.folder !== from.folder) {
      most = 100
      all = false
    }
    show()
    // On the way up, the keyboard goes to the row that was open.
    const row = place.file ? '' : hash(from.folder, place.folder && from.file)
    const back = [...view.querySelectorAll<HTMLElement>('.signals a, .folders a')].find((link) => link.getAttribute('href') === row)
    ;(back ?? view.querySelector('h3') ?? title).focus()
    void look()
  })
  document.addEventListener('visibilitychange', () => void look())
  view.addEventListener('click', ({ target }) => {
    const wish = target instanceof Element && target.closest('[data-do]')?.getAttribute('data-do')
    if (wish === 'all') all = !all
    if (wish === 'more') most += 100
    if (!wish) return
    show()
    if (wish === 'more') [...view.querySelectorAll('.signals li')].slice(most - 100).map((row) => row.querySelector('a')).find(Boolean)?.focus()
  })

  return (state) => {
    const before = latest
    latest = state
    if (before?.phase !== state.phase) show()
    if (state.phase !== 'ready') rest()
    else if (before?.phase !== 'ready' || mayListen(before) !== mayListen(state)) void look()
  }
}

/** When the recordings appear, if there is nothing to read them from. The page says elsewhere what is wrong, and says it aloud. */
function waiting({ phase }: State, trouble: Message | undefined): string {
  if (phase === 'lent') return 'Your recordings are on the SD card, which is lent to your Mac. Eject it, and they come back.'
  if (phase !== 'ready') return 'Your recordings appear here once the Flipper is connected.'
  return trouble?.code === 'no_card' ? 'Your recordings appear here once there is an SD card in the Flipper.' : ''
}
