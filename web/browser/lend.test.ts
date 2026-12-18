import { expect, test } from './manager'
import { accept, connect, connected, question, screen } from './page'

const reader = '/ext/apps/USB/sd_card_reader.fap'
const asked = 'Show the SD card in Finder?'

test('asks first, with Cancel at hand, then shows the SD card in Finder, and is back once Finder ejects it', async ({ page, manager }) => {
  await manager.do('reader')
  await connect(page)
  const lend = page.getByRole('button', { name: 'Show SD card in Finder' })
  await lend.click()
  await expect(question(page, asked)).toContainText("This stops the live screen and the Flipper's apps until you eject the card.")
  await expect(question(page, asked).getByRole('button', { name: 'Cancel' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(question(page, asked)).toBeHidden()
  expect((await manager.received()).started).toEqual([])
  await lend.press('Enter') // the keyboard works at once, a click would have to wait
  await accept(page, asked, 'Show it')
  await expect(page.getByText("Your Flipper's SD card is in Finder as Flipper_SD.")).toBeVisible()
  await expect(page.getByText('SD card lent')).toBeVisible()
  await expect(screen(page)).toBeHidden()
  expect((await manager.received()).started).toEqual([reader])
  await page.getByRole('button', { name: 'Open in Finder' }).click()
  await expect.poll(async () => (await manager.received()).opened).toEqual(['/Volumes/Flipper_SD'])
  await manager.do('eject') // as Finder does
  await connected(page)
  await expect(screen(page)).toBeVisible()
  await expect(lend).toBeVisible()
})

test('ejects the SD card from the page, and lists the apps again without a click', async ({ page, manager }) => {
  await manager.do('reader')
  await connect(page)
  await page.getByRole('button', { name: 'Show SD card in Finder' }).click()
  await accept(page, asked, 'Show it')
  await page.getByRole('button', { name: 'Eject' }).click()
  await connected(page)
  await expect(page.getByRole('listitem').filter({ hasText: 'SD Card Reader' })).toBeVisible()
  expect((await manager.received()).open).toBe('')
})

test("shows the card's name as text, never as part of the page", async ({ page, manager }) => {
  const name = '<img src=x onerror=alert(1)>'
  await manager.do('reader')
  await manager.do(`name ${name}`)
  await connect(page)
  await page.getByRole('button', { name: 'Show SD card in Finder' }).click()
  await accept(page, asked, 'Show it')
  await expect(page.getByText(`Your Flipper's SD card is in Finder as ${name}.`)).toBeVisible()
  await expect(page.locator('img')).toHaveCount(0)
})
