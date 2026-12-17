import { setText } from './page'
import type { Message } from './protocol'

/** Fills root with what happened and what to do next, or empties it. */
export function createNotice(root: Element): (message: Message | null) => void {
  const spoken = document.createElement('div')
  const text = document.createElement('p')
  const next = document.createElement('p')
  const details = document.createElement('details')
  const summary = document.createElement('summary')
  const detail = document.createElement('p')
  summary.textContent = 'Technical details'
  spoken.setAttribute('role', 'status')
  spoken.append(text, next)
  details.append(summary, detail)
  root.append(spoken, details)
  const show = (message: Message | null) => {
    setText(text, message?.text ?? '')
    setText(next, message?.next ?? '')
    setText(detail, message?.detail ?? '')
    details.toggleAttribute('hidden', !message?.detail)
    if (!message) details.open = false
  }
  show(null)
  return show
}
