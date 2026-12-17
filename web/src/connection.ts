import type { FromManager, ToManager } from './protocol'

interface Listener {
  message: (message: FromManager) => void
  picture: (picture: ArrayBuffer) => void
  lost: () => void
}

const address = `ws://${location.host}/ws`

/** Connects to the manager. Returns how to send to it. */
export function connect(listener: Listener): (message: ToManager) => void {
  const socket = new WebSocket(address)
  socket.binaryType = 'arraybuffer'
  socket.addEventListener('message', ({ data }: MessageEvent<string | ArrayBuffer>) => {
    if (data instanceof ArrayBuffer) listener.picture(data)
    else listener.message(JSON.parse(data))
  })
  socket.addEventListener('close', () => {
    // A tab that the browser has frozen for a while finds its connection closed, though the manager still runs.
    tryAgain(() => {
      listener.lost()
      waitForManager()
    })
  })
  return (message) => {
    if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify(message))
  }
}

/** Loads the page again once the manager is back, because it may be a newer version. */
function waitForManager(): void {
  setTimeout(() => tryAgain(waitForManager), 2000)
}

/** Connects once more, and loads the page again if that works. */
function tryAgain(failed: () => void): void {
  const attempt = new WebSocket(address)
  attempt.addEventListener('open', () => location.reload())
  attempt.addEventListener('close', failed)
}
