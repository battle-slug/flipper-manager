import { find, mark } from './page'
import type { State, ToManager } from './protocol'

/**
 * Keeps Show SD card in Finder, which lends the Flipper's SD card to the Mac,
 * and Open in Finder and Eject while the Mac shows it.
 */
export function createLend(ask: (message: ToManager) => void): (state: State) => void {
  const lend = find('#lend', HTMLButtonElement)
  const open = find('#open-card', HTMLButtonElement)
  const eject = find('#eject-card', HTMLButtonElement)
  /** False from a click until a state shows that nothing is being launched. */
  let idle = false
  /** From a click on Eject until the next state or answer. Meanwhile the Mac writes what it still holds for the card. */
  let ejecting = false

  lend.addEventListener('click', () => {
    if (!idle) return
    idle = false
    ask({ type: 'lend' })
  })
  open.addEventListener('click', () => ask({ type: 'open_card' }))
  eject.addEventListener('click', () => {
    if (ejecting) return
    ejecting = true
    mark(eject, 'aria-busy', true)
    ask({ type: 'eject_card' })
  })

  return (state) => {
    const lender = state.apps.find((app) => app.lends)
    idle = state.phase === 'ready' && state.launch === null
    lend.toggleAttribute('hidden', !lender)
    mark(lend, 'aria-disabled', !idle)
    mark(lend, 'aria-busy', state.launch !== null && state.launch.path === lender?.path)
    open.toggleAttribute('hidden', !state.card?.open)
    eject.toggleAttribute('hidden', !state.card)
    ejecting = false
    mark(eject, 'aria-busy', false)
  }
}
