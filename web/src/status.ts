import { createNotice } from './messages'
import { find, named, setText } from './page'
import type { State } from './protocol'

/** While there is a problem, the page says elsewhere which one, and a new attempt is no news. */
function connectionOf({ phase, problem }: State): string {
  if (phase === 'ready') return 'Connected'
  if (phase === 'update_needed') return 'Needs an update'
  if (phase === 'lent') return 'SD card lent'
  return problem ? 'Not connected' : 'Connecting'
}

const batteryStates = new Map([
  ['charging', ', charging'],
  ['charged', ', charged'],
  ['discharging', ', not charging'],
])

const size = (bytes: number) =>
  bytes < 1e9 ? `${Math.round(bytes / 1e6)} MB` : `${(bytes / 1e9).toFixed(1)} GB`

/** Finds an item of the status line. Returns how to fill it, or hide it while there is nothing to say. */
function item(id: string): (text: string) => void {
  const whole = find(`#${id}`, HTMLElement)
  const value = find(`#${id} dd`, HTMLElement)
  return (text) => {
    whole.toggleAttribute('hidden', !text)
    setText(value, text)
  }
}

/** Keeps the status line at the top of the page. */
export function createStatus(): (state: State) => void {
  const name = find('#device', HTMLElement)
  const firmware = item('firmware')
  const charge = item('battery')
  const card = item('storage')
  const connection = find('#connection', HTMLElement)
  const showNote = createNotice(find('#note', HTMLElement))
  return (state) => {
    const { phase, device, battery, storage, note } = state
    setText(name, device ? named(device.name, 'Flipper') : 'Flipper Manager')
    firmware(device?.firmware ?? '')
    charge(battery ? `${battery.level}%${batteryStates.get(battery.state) ?? ''}` : '')
    card(storage ? `${size(storage.free)} free of ${size(storage.total)}` : '')
    setText(connection, connectionOf(state))
    connection.toggleAttribute('data-ready', phase === 'ready')
    showNote(note)
  }
}
