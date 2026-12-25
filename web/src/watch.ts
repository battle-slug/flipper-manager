import { find, mark } from './page'
import type { State, ToManager } from './protocol'

const app = '/ext/apps/Tools/set_my_watch.fap'

/**
 * Keeps Set my watch, which sends the Mac's time to the Flipper and opens Set My
 * Watch there. It shows without that app too: the manager says how to install it.
 */
export function createWatch(ask: (message: ToManager) => void): (state: State) => void {
  const watch = find('#watch', HTMLElement)
  const set = find('#set-watch', HTMLButtonElement)
  /** False from a click until a state shows that nothing is being launched. */
  let idle = false

  set.addEventListener('click', () => {
    if (!idle) return
    idle = false
    ask({ type: 'set_watch' })
  })

  return (state) => {
    idle = state.phase === 'ready' && state.launch === null
    watch.toggleAttribute('hidden', state.apps.length === 0)
    mark(set, 'aria-disabled', !idle)
    mark(set, 'aria-busy', state.launch?.path === app)
  }
}
