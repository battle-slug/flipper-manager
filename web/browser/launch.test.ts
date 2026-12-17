import { expect, test } from './manager'
import { accept, app, connect, connected, question, screen } from './page'

const nfc = '/ext/apps/NFC/nfc.fap'

test('opens an app and puts the keyboard on the screen', async ({ page, manager }) => {
  await connect(page)
  await app(page, 'NFC').click()
  await expect(page.getByText('NFC is open')).toBeVisible()
  await expect(screen(page)).toBeFocused()
  await expect(page.getByText('Your keyboard controls the Flipper.')).toBeVisible()
  expect(await manager.received()).toMatchObject({ open: 'NFC', started: [nfc] })
})

test('asks before it closes the open app: Cancel changes nothing, yes closes that app and opens the other', async ({ page, manager }) => {
  await manager.do('open Sub-GHz')
  await connect(page)
  await app(page, 'NFC').click()
  await expect(question(page, 'Close Sub-GHz?')).toContainText("Sub-GHz is open on the Flipper. Anything you haven't saved there will be lost.")
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(question(page, 'Close Sub-GHz?')).toBeHidden()
  // That it asks again shows that Sub-GHz is still open. The keyboard works at once, a click would have to wait.
  await app(page, 'NFC').press('Enter')
  await expect(question(page, 'Close Sub-GHz?')).toBeVisible()
  expect(await manager.received()).toMatchObject({ open: 'Sub-GHz', started: [] })
  await accept(page, 'Close Sub-GHz?')
  await expect(page.getByText('NFC is open')).toBeVisible()
  expect(await manager.received()).toMatchObject({ open: 'NFC', started: [nfc] })
})

test('says that Snake Game has to be closed on the Flipper, and opens nothing', async ({ page, manager }) => {
  await manager.do('open Snake Game')
  await connect(page)
  await app(page, 'NFC').click()
  await accept(page, 'Close Snake Game?')
  await expect(page.getByText("Snake Game can't be closed from here.")).toBeVisible()
  await expect(page.getByText('Press Back on the live screen until it closes.')).toBeVisible()
  expect(await manager.received()).toMatchObject({ open: 'Snake Game', started: [] })
})

test('asks again if another app is open by the time of the yes', async ({ page, manager }) => {
  await manager.do('open Sub-GHz')
  await connect(page)
  await app(page, 'NFC').click()
  await expect(question(page, 'Close Sub-GHz?')).toBeVisible()
  await manager.do('open Infrared')
  await accept(page, 'Close Sub-GHz?')
  await expect(question(page, 'Close Infrared?')).toBeVisible()
  expect(await manager.received()).toMatchObject({ open: 'Infrared', started: [] })
  await accept(page, 'Close Infrared?')
  await expect.poll(() => manager.received()).toMatchObject({ open: 'NFC', started: [nfc] })
})

test('opens nothing while the Flipper is locked, and says how to unlock it', async ({ page, manager }) => {
  await manager.do('lock')
  await connect(page)
  await expect(page.getByText('The Flipper is locked. Press Back three times quickly to unlock it.')).toBeVisible()
  await app(page, 'NFC').click()
  await expect(page.getByText('Press Back three times quickly on the live screen, then open NFC again.')).toBeVisible()
  expect((await manager.received()).started).toEqual([])
  await screen(page).click()
  for (let i = 0; i < 3; i++) await page.keyboard.press('Escape')
  await expect(page.getByText('The Flipper is locked')).toHaveCount(0)
  await app(page, 'NFC').click()
  await expect.poll(() => manager.received()).toMatchObject({ open: 'NFC', started: [nfc] })
})

test('takes a question back when the Flipper is unplugged, and changes nothing', async ({ page, manager }) => {
  await manager.do('open Sub-GHz')
  await connect(page)
  await app(page, 'NFC').click()
  await expect(question(page, 'Close Sub-GHz?')).toBeVisible()
  await manager.do('plug off')
  await expect(question(page, 'Close Sub-GHz?')).toBeHidden()
  await expect(page.getByText('No Flipper found.')).toBeVisible()
  await manager.do('plug')
  await connected(page)
  expect(await manager.received()).toMatchObject({ open: 'Sub-GHz', started: [] })
})

// The Flipper has the order already, so the app may open all the same.
test('does not claim to know what became of an app that was starting when the Flipper was unplugged', async ({ page, manager }) => {
  await manager.do('load 2s')
  await connect(page)
  await app(page, 'NFC').click()
  await expect(app(page, 'NFC')).toContainText('Starting NFC')
  await manager.do('plug off')
  await expect(page.getByText('The connection was lost while opening NFC.')).toBeVisible()
  await expect(page.getByText("If NFC isn't open when the Flipper is back, open it again.")).toBeVisible()
  await expect(page.getByText('No Flipper found.')).toBeVisible()
  await expect.poll(async () => (await manager.received()).open).toBe('NFC')
  await manager.do('plug')
  await expect(page.getByText('An app is open')).toBeVisible()
  expect((await manager.received()).started).toEqual([nfc])
})

test('warns before Remote (USB) takes the connection, and connects again when it is closed', async ({ page, manager }) => {
  await connect(page)
  await app(page, 'Remote (USB)').click()
  await expect(question(page, 'Open Remote (USB)?')).toContainText('This disconnects the manager until you close Remote (USB) on the Flipper.')
  await accept(page, 'Open Remote (USB)?', 'Open it')
  await expect(page.getByText('Remote (USB) is open on the Flipper and uses the USB connection.')).toBeVisible()
  await expect(page.getByText('Close it on the Flipper and this page will connect by itself.')).toBeVisible()
  await manager.do('exit')
  await connected(page)
})
