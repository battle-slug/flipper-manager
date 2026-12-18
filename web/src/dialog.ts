import { find, named, setText } from './page'
import type { Confirm, ToManager } from './protocol'

interface Dialog {
  ask: (question: Confirm) => void
  /** Takes a question away without an answer, if it is still the one that is shown. */
  withdraw: (id: string) => void
  /** Takes any question away without an answer. */
  close: () => void
}

/** Asks before a launch that closes an app or drops the connection. */
export function createDialog(send: (message: ToManager) => void): Dialog {
  let shown: { id: string; dialog: HTMLDialogElement } | null = null
  let quietUntil = 0

  const close = () => {
    if (!shown) return
    const { dialog } = shown
    shown = null
    quietUntil = performance.now() + 500
    dialog.close()
    dialog.remove()
  }

  // The second half of a double click on an answer hits what was below the question.
  const page = find('main', HTMLElement)
  for (const type of ['pointerdown', 'click'] as const) {
    page.addEventListener(
      type,
      (event) => {
        const byKeyboard = event.type === 'click' && event.detail === 0
        if (performance.now() < quietUntil && !byKeyboard) event.stopPropagation()
      },
      { capture: true },
    )
  }

  return {
    ask(question) {
      // Someone may be about to click on what was here before.
      const acceptFrom = performance.now() + 500
      close()
      const { title, text, action } = wording(question)
      const { id } = question
      const dialog = document.createElement('dialog')
      const heading = document.createElement('h2')
      const body = document.createElement('p')
      const cancel = document.createElement('button')
      const accept = document.createElement('button')
      heading.id = 'question'
      body.id = 'consequence'
      dialog.setAttribute('role', 'alertdialog')
      dialog.setAttribute('aria-labelledby', heading.id)
      dialog.setAttribute('aria-describedby', body.id)
      setText(heading, title)
      setText(body, text)
      setText(cancel, 'Cancel')
      setText(accept, action)

      const answer = (accepted: boolean) => {
        if (shown?.dialog !== dialog) return
        close()
        send({ type: 'answer', id, accept: accepted })
      }
      cancel.addEventListener('click', () => answer(false))
      accept.addEventListener('click', () => {
        if (performance.now() >= acceptFrom) answer(true)
      })
      dialog.addEventListener('close', () => answer(false)) // by Escape

      dialog.append(heading, body, cancel, accept)
      document.body.append(dialog)
      shown = { id, dialog }
      dialog.showModal()
      cancel.focus()
    },
    withdraw(id) {
      if (shown?.id === id) close()
    },
    close,
  }
}

function wording({ target, closeApp, openName, takesUSB, lends }: Confirm): { title: string; text: string; action: string } {
  const app = named(target, 'the app')
  const stops = "the live screen and the Flipper's apps until you eject the card."
  if (!closeApp && lends) return { title: 'Show the SD card in Finder?', text: `This stops ${stops}`, action: 'Show it' }
  if (!closeApp) {
    return { title: `Open ${app}?`, text: `This disconnects the manager until you close ${app} on the Flipper.`, action: 'Open it' }
  }
  const open = named(openName, '')
  const texts = [
    open ? `${open} is open on the Flipper.` : "An app is open on the Flipper, but it doesn't say which one.",
    "Anything you haven't saved there will be lost.",
  ]
  if (lends) texts.push(`Showing the SD card in Finder stops ${stops}`)
  else if (takesUSB) texts.push(`Opening ${app} disconnects the manager until you close it on the Flipper.`)
  return { title: `Close ${open || 'the open app'}?`, text: texts.join(' '), action: 'Close it and continue' }
}
