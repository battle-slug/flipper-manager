import { createNotice } from './messages'
import { arrange, find, mark, named, setText } from './page'
import type { App, State } from './protocol'

/** What the manager is doing while it checks, closes or starts an app. */
export function progress({ launch, appOpen, appName }: State): string {
  if (launch?.step === 'closing' && appOpen) return `Closing ${named(appName, 'the open app')}`
  if (launch?.step === 'closing' || launch?.step === 'starting') return `Starting ${named(launch.name, 'the app')}`
  return 'Checking which app is open'
}

/** Keeps the list of apps. Rows and groups stay the same elements for as long as the page is open. */
export function createApps(launch: (path: string) => void, refreshList: () => void): (state: State) => void {
  const list = find('#list', HTMLElement)
  const refresh = find('#refresh', HTMLButtonElement)
  const openApp = find('#open-app', HTMLElement)
  const noApps = find('#no-apps', HTMLElement)
  const showProblem = createNotice(find('#apps-problem', HTMLElement))
  const groups = new Map<string, Group>()
  const rows = new Map<string, Row>()
  /** False from a click until a state shows that nothing is being launched. */
  let idle = false

  const launchOnce = (path: string) => {
    if (!idle) return
    idle = false
    launch(path)
  }

  refresh.addEventListener('click', refreshList)

  return (state) => {
    const before = [...list.querySelectorAll('button')]
    const focusedAt = before.findIndex((button) => button === document.activeElement)
    const ready = state.phase === 'ready'
    idle = ready && state.launch === null
    const open = state.appOpen ? named(state.appName, 'An app') : 'No app'
    const wait = ready
      ? 'Reading your apps'
      : `Your apps appear here once the Flipper ${state.phase === 'lent' ? 'has its SD card back' : 'is connected'}.`
    refresh.toggleAttribute('hidden', !ready)
    mark(refresh, 'aria-busy', state.appsLoading)
    setText(openApp, ready ? `${open} is open` : '')
    setText(noApps, state.apps.length === 0 && !state.appsProblem ? wait : '')
    showProblem(state.appsProblem)
    const byCategory = Map.groupBy(state.apps, ({ category }) => category)
    const shown = [...byCategory].map(([category, apps]) => {
      const group = groups.get(category) ?? createGroup(category)
      groups.set(category, group)
      const members = apps.map((app) => {
        const row = rows.get(app.path) ?? createRow(() => launchOnce(app.path))
        rows.set(app.path, row)
        row.show(app, state, idle)
        return row.element
      })
      arrange(group.rows, members)
      return group.element
    })
    arrange(list, shown)
    if (before[focusedAt]?.isConnected === false) {
      const after = [...list.querySelectorAll('button')]
      ;(after[focusedAt] ?? after.at(-1) ?? refresh).focus()
    }
  }
}

interface Group {
  element: Element
  rows: Element
}

function createGroup(category: string): Group {
  const element = document.createElement('div')
  const heading = document.createElement('h3')
  const rows = document.createElement('ul')
  setText(heading, named(category, 'Other'))
  rows.setAttribute('aria-label', heading.textContent)
  rows.setAttribute('role', 'list') // Safari takes the role away from a list without bullets
  element.append(heading, rows)
  return { element, rows }
}

interface Row {
  element: Element
  show: (app: App, state: State, idle: boolean) => void
}

function createRow(launch: () => void): Row {
  const element = document.createElement('li')
  const button = document.createElement('button')
  const name = document.createElement('span')
  const note = document.createElement('span')
  const step = document.createElement('span')
  let inactive = true
  button.addEventListener('click', () => {
    if (!inactive) launch()
  })
  button.append(name, note, step)
  element.append(button)
  return {
    element,
    show(app, state, idle) {
      inactive = app.unavailable !== '' || !idle
      const busy = state.launch?.path === app.path
      mark(button, 'aria-disabled', inactive)
      mark(button, 'aria-busy', busy)
      setText(name, named(app.name, 'Unnamed app'))
      setText(note, app.unavailable || app.hint)
      setText(step, busy ? progress(state) : '')
    },
  }
}
