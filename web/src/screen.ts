/** Which panel pixel shows at (u, v) of the upright picture, by orientation. */
const turns: ((u: number, v: number) => [x: number, y: number])[] = [
  (u, v) => [u, v],
  (u, v) => [127 - u, 63 - v],
  (u, v) => [v, 63 - u],
  (u, v) => [127 - v, u],
]

/** Shows a picture from the manager: its orientation, then the 1,024 bytes of the panel. */
export function drawPicture(canvas: HTMLCanvasElement, picture: ArrayBuffer): void {
  if (picture.byteLength !== 1025) return
  const bytes = new DataView(picture)
  const orientation = bytes.getUint8(0)
  const turn = turns[orientation]
  if (!turn) return
  const upright = orientation >= 2
  canvas.width = upright ? 64 : 128
  canvas.height = upright ? 128 : 64
  const image = new ImageData(canvas.width, canvas.height)
  for (let v = 0; v < image.height; v++) {
    for (let u = 0; u < image.width; u++) {
      const [x, y] = turn(u, v)
      const eight = bytes.getUint8(1 + (y >> 3) * 128 + x)
      if ((eight >> (y % 8)) & 1) image.data[(v * image.width + u) * 4 + 3] = 255
    }
  }
  canvas.getContext('2d')?.putImageData(image, 0, 0)
}

/** Keeps the style sheet informed, so that it can make a Flipper pixel a whole number of device pixels. */
export function followDevicePixels(): void {
  document.documentElement.style.setProperty('--device-pixel', `${1 / devicePixelRatio}px`)
  matchMedia(`(resolution: ${devicePixelRatio}dppx)`).addEventListener('change', followDevicePixels, { once: true })
}
