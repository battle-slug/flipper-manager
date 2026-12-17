import type { Page } from '@playwright/test'
import { expect, released, test } from './manager'
import { connect, screen } from './page'

test('sends the keys of the keyboard once the screen was clicked', async ({ page, manager }) => {
  await connect(page)
  await page.keyboard.press('ArrowUp') // goes nowhere yet
  await screen(page).click()
  for (const key of ['ArrowDown', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'Enter', 'Escape']) await page.keyboard.press(key)
  await expect.poll(async () => (await manager.received()).keys).toEqual([
    ...released,
    ...['DOWN PRESS', 'DOWN SHORT', 'DOWN RELEASE'],
    ...['LEFT PRESS', 'LEFT SHORT', 'LEFT RELEASE'],
    ...['RIGHT PRESS', 'RIGHT SHORT', 'RIGHT RELEASE'],
    ...['UP PRESS', 'UP SHORT', 'UP RELEASE'],
    ...['OK PRESS', 'OK SHORT', 'OK RELEASE'],
    ...['BACK PRESS', 'BACK SHORT', 'BACK RELEASE'],
  ])
})

for (const { way, letGo } of [
  { way: 'the pointer leaves it', letGo: (page: Page) => page.mouse.move(0, 0) },
  // In a test, every page always believes that its window is in front.
  { way: 'the window loses the focus', letGo: (page: Page) => page.evaluate(() => dispatchEvent(new Event('blur'))) },
  { way: 'the tab is closed', letGo: (page: Page) => page.close() },
]) {
  test(`holds a button for as long as it is pressed, and lets go when ${way}`, async ({ page, manager }) => {
    const keys = async () => (await manager.received()).keys.slice(released.length).join()
    await connect(page)
    await page.getByRole('button', { name: 'Up', exact: true }).hover()
    await page.mouse.down()
    await expect.poll(keys).toMatch(/^UP PRESS,UP LONG(,UP REPEAT){2,}$/)
    await letGo(page)
    await expect.poll(keys).toMatch(/^UP PRESS,UP LONG(,UP REPEAT){2,},UP RELEASE$/)
  })
}
