import { readFileSync } from 'node:fs'
import { expect, released, test } from './manager'
import { connect, connected, picture } from './page'

/** What the Flipper sends as 64 lines of text, by the rule in docs/protocol.md. */
function drawn(panel: Uint8Array): string[] {
  const line = (y: number) => Array.from({ length: 128 }, (_, x) => ((panel[(y >> 3) * 128 + x]! >> (y % 8)) & 1 ? '#' : ' ')).join('')
  return Array.from({ length: 64 }, (_, y) => line(y))
}

const home = drawn(readFileSync(new URL('../../internal/fakeflipper/frames/desktop.bin', import.meta.url)))

test('connects by itself and shows the picture, the status and the apps', async ({ page }) => {
  await page.goto('/')
  await expect.poll(() => picture(page)).toEqual(home)
  await expect(page.getByRole('banner')).toHaveText(
    'Testname Firmware 1.5.1 Battery 80%, not charging SD card 12.0 GB free of 16.0 GB Connected',
    { useInnerText: true },
  )
  await expect(page.getByRole('listitem')).toHaveText(
    [
      'Remote (Bluetooth)',
      'Snake Game',
      'GPIO Its USB-UART bridge only works with the manager stopped.',
      'iButton',
      'Infrared',
      'NFC',
      '125 kHz RFID',
      'Sub-GHz',
      'Bad USB Needs the USB connection. Use it on the Flipper with the manager stopped.',
      'Remote (USB) Disconnects the manager while it is open.',
      'U2F Needs the USB connection. Use it on the Flipper with the manager stopped.',
    ],
    { useInnerText: true },
  )
})

test('says so when the Flipper is unplugged, and connects again by itself', async ({ page, manager }) => {
  await connect(page)
  await manager.do('plug off')
  await expect(page.getByText('No Flipper found.')).toBeVisible()
  await expect(page.getByText('Connect it with a data cable and unlock it.')).toBeVisible()
  await expect(page.locator('canvas')).toBeHidden()
  await manager.do('plug')
  await connected(page)
  await expect.poll(() => picture(page)).toEqual(home)
})

test('holds no key any more after the Flipper was unplugged', async ({ page, manager }) => {
  await connect(page)
  await page.getByRole('button', { name: 'Up', exact: true }).hover()
  await page.mouse.down()
  await expect.poll(async () => (await manager.received()).held).toEqual(['UP'])
  await manager.do('plug off')
  await expect(page.getByText('No Flipper found.')).toBeVisible()
  await manager.do('plug')
  await connected(page)
  await page.mouse.up()
  await page.keyboard.press('ArrowDown') // the keyboard is on the screen as before
  const start = released.join()
  await expect.poll(async () => (await manager.received()).keys.join()).toMatch(
    new RegExp(`^${start},UP PRESS(,UP LONG)?(,UP REPEAT)*,${start},DOWN PRESS,DOWN SHORT,DOWN RELEASE$`),
  )
})

for (const { begin, end, text, next } of [
  { begin: 'holder Some Program', end: 'holder', text: 'Some Program is using the Flipper.', next: 'Quit it and this page will connect by itself.' },
  { begin: 'qflipper', end: 'qflipper off', text: 'qFlipper is open.', next: 'Finish there, then quit it.' },
]) {
  test(`leaves the Flipper alone while it says: ${text}`, async ({ page, manager }) => {
    await manager.do(begin)
    await page.goto('/')
    await expect(page.getByText(text)).toBeVisible()
    await expect(page.getByText(next)).toBeVisible()
    expect(await manager.received()).toMatchObject({ keys: [], streaming: false })
    await manager.do(end)
    await connected(page)
  })
}

test('asks for an update of old firmware, and checks again when told to', async ({ page, manager }) => {
  await manager.do('firmware 1.4.0')
  await page.goto('/')
  await expect(page.getByText('Firmware 1.4.0 is too old.')).toBeVisible()
  await expect(page.getByText('Stop the manager, update with qFlipper, then start it again.')).toBeVisible()
  await manager.do('firmware 1.5.1')
  await page.getByRole('button', { name: 'Check again' }).click()
  await connected(page)
})

test('says that there is no SD card, and shows the apps once there is one', async ({ page, manager }) => {
  await manager.do('card off')
  await connect(page)
  await expect(page.getByText('There is no SD card in the Flipper.')).toBeVisible()
  await expect(page.getByText('Insert the SD card to see your apps.')).toBeVisible()
  await expect(page.getByRole('listitem')).toHaveCount(0)
  await manager.do('card')
  await expect(page.getByRole('listitem')).toHaveCount(11)
  await expect(page.getByText('There is no SD card in the Flipper.')).toBeHidden()
})

test('says that the manager has stopped, and comes back with it', async ({ page, manager }) => {
  await connect(page)
  const attempt = page.waitForEvent('websocket')
  await manager.stop()
  await expect(page.getByText('The manager has stopped.')).toBeVisible()
  await expect(page.getByText('Start it again on your Mac.')).toBeVisible()
  const socket = await attempt
  await expect.poll(() => socket.isClosed()).toBe(true) // so far in vain
  await manager.start()
  await connected(page)
  await expect.poll(() => picture(page)).toEqual(home)
})
