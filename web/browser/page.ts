import { expect, type Locator, type Page } from '@playwright/test'

/** Waits until the page shows the Flipper. */
export async function connected(page: Page): Promise<void> {
  await expect(page.getByText('Connected', { exact: true })).toBeVisible()
}

/** Opens the page and waits until it shows the Flipper. */
export async function connect(page: Page): Promise<void> {
  await page.goto('/')
  await connected(page)
}

export const screen = (page: Page): Locator => page.getByRole('application', { name: 'Flipper screen' })

/** The button of an app in the list. */
export const app = (page: Page, name: string): Locator => page.getByRole('button', { name })

export const question = (page: Page, title: string): Locator => page.getByRole('alertdialog', { name: title })

/** Says yes to a question. For the first half second the page takes no yes, in case a click was meant for something else. */
export async function accept(page: Page, title: string, yes = 'Close it and continue'): Promise<void> {
  await expect(async () => {
    await question(page, title).getByRole('button', { name: yes }).click()
    await expect(question(page, title)).toBeHidden({ timeout: 50 })
  }).toPass()
}

/** The picture on the page as 64 lines of text. */
export const picture = (page: Page): Promise<string[]> =>
  page.locator('canvas').evaluate((canvas: HTMLCanvasElement) => {
    const { data } = canvas.getContext('2d')!.getImageData(0, 0, 128, 64)
    const line = (y: number) => Array.from({ length: 128 }, (_, x) => (data[(y * 128 + x) * 4 + 3] ? '#' : ' ')).join('')
    return Array.from({ length: 64 }, (_, y) => line(y))
  })
