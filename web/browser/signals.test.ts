import type { Locator, Page } from '@playwright/test'
import { expect, test } from './manager'
import { connect, connected, screen } from './page'

const signals = (page: Page): Locator => page.getByRole('region', { name: 'Signals' })
const link = (page: Page, name: string | RegExp): Locator => signals(page).getByRole('link', { name })
const heading = (page: Page, name: string): Locator => signals(page).getByRole('heading', { name })
/** The recordings of the open folder, each as one line of text. */
const recordings = (page: Page): Locator => signals(page).getByRole('link', { name: /^\d\d:\d\d:\d\d/ })
/** A value with its explanation. */
const fact = (page: Page, name: string): Locator => signals(page).locator('.facts > div').filter({ has: page.getByText(name, { exact: true }) })

test('goes from the folders to a signal, explains every value, and comes back', async ({ page, manager }) => {
  await manager.do('evening')
  await connect(page)
  await link(page, 'Friday 25 December 2026, 10:42 10 minutes, 7 recordings').click()
  await expect(heading(page, 'Friday 25 December 2026, 10:42')).toBeFocused()
  await expect(link(page, /^Nexus-TH Weather sensor 21.5 °C, 45% heard 2 times, last at 10:51:37/)).toBeVisible()
  await expect(recordings(page)).toHaveCount(7)

  await recordings(page).first().click()
  await expect(heading(page, 'Nexus-TH')).toBeFocused()
  await expect(fact(page, 'Temperature')).toContainText('21.5 °C')
  await expect(fact(page, 'Temperature')).toContainText('That is 70.7 °F: a heated room, or a warm day outside.')
  await expect(fact(page, 'Humidity')).toContainText('45%')
  await expect(signals(page).getByRole('img', { name: 'Pulses of 12 packets below each other' })).toBeVisible()
  // Nothing is without an explanation and somewhere to read on, and no address says what was recorded.
  const facts = await signals(page).locator('.facts > div').evaluateAll((all) =>
    all.map((one) => ({
      name: one.querySelector('dt')!.textContent,
      about: one.querySelector('dd:last-child')!.textContent.length,
      links: [...one.querySelectorAll('a')].map(({ href, target, rel }) => `${target} ${rel} ${new URL(href).protocol} ${/165|21\.5|00007|2026-12/.test(href)}`),
    })))
  expect(facts.length).toBeGreaterThan(15)
  for (const { name, about, links } of facts) {
    expect(about, name).toBeGreaterThan(100)
    expect(new Set(links), name).toEqual(new Set(['_blank noopener noreferrer https: false']))
  }

  await page.goBack()
  await expect(recordings(page).first()).toBeFocused()
  await page.goBack()
  await expect(link(page, /^Friday/)).toBeFocused()
  await expect(link(page, /^Thursday 24 December 2026, 22:00 8 hours, 2 recordings/)).toBeVisible()
})

test('needs no mouse, and sends no key to the Flipper', async ({ page, manager, browserName }) => {
  await manager.do('evening')
  await connect(page)
  const before = (await manager.received()).keys
  await link(page, /^Friday/).focus()
  await page.keyboard.press('Enter')
  await expect(heading(page, 'Friday 25 December 2026, 10:42')).toBeFocused()
  await expect(recordings(page)).toHaveCount(7)
  await page.keyboard.press('ArrowDown')
  await signals(page).getByRole('button', { name: 'Show 2 stops without a recording' }).focus()
  await page.keyboard.press('Space')
  await expect(signals(page).getByText('Nothing followed', { exact: true })).toHaveCount(2)
  await recordings(page).nth(2).focus()
  await page.keyboard.press('Enter')
  await expect(heading(page, 'Unknown signal')).toBeFocused()
  await expect(fact(page, 'What it could be')).toContainText('probably no message at all')
  await page.keyboard.press(browserName === 'webkit' ? 'Alt+Tab' : 'Tab') // Safari's Tab alone goes past links
  await expect(fact(page, 'What it could be').getByRole('link').first()).toBeFocused()
  expect((await manager.received()).keys).toEqual(before)
  await expect(screen(page)).not.toBeFocused()
})

/** Waits for something new. The page looks for it every 10 seconds, so its clock is moved. */
const soon = (page: Page, appears: (options: { timeout: number }) => Promise<void>) =>
  expect(async () => {
    await page.clock.fastForward(10_000)
    await appears({ timeout: 500 })
  }).toPass()

test('shows what the app hears as it hears it, and moves nothing away from the keyboard', async ({ page, manager }) => {
  await page.clock.install()
  await connect(page)
  await expect(signals(page).getByText('Nothing has been recorded yet.')).toBeVisible()
  await manager.do('listen')
  await expect(link(page, /Listening now/)).toBeVisible()
  await link(page, /Listening now/).click()
  await expect(signals(page).getByText('No recordings in this folder.')).toBeVisible()
  await manager.do('hear remote')
  await soon(page, (options) => expect(recordings(page)).toHaveCount(1, options))
  await recordings(page).first().focus()
  await manager.do('hear thermometer')
  await soon(page, (options) => expect(recordings(page)).toHaveCount(2, options))
  await expect(recordings(page).first()).toContainText('Nexus-TH')
  await expect(recordings(page).last()).toBeFocused()
})

test('works without the program that names devices, and says how to get it', async ({ page, manager }) => {
  await manager.do('rtl_433 off')
  await manager.do('evening')
  await page.goto('/#signals/2026-12-25_104207')
  await expect(recordings(page)).toHaveCount(7)
  await expect(recordings(page).first()).toContainText('Unknown 12 packets of about 36 bits')
  await expect(signals(page).getByText('brew install rtl_433')).toBeVisible()
  await recordings(page).first().click()
  await expect(fact(page, 'What it could be')).toContainText('probably a weather sensor')
  await expect(signals(page).getByRole('img', { name: /^Pulses of 12 packets/ })).toBeVisible()
  await expect(fact(page, 'Strength')).toContainText('−59 dBm')
  await manager.do('rtl_433 on')
  await link(page, 'Friday 25 December 2026, 10:42').click()
  await expect(recordings(page).first()).toContainText('Nexus-TH 21.5 °C, 45%')
  await recordings(page).first().click()
  await expect(fact(page, 'Temperature')).toContainText('21.5 °C')
})

test('reads a remote control with a changing code itself', async ({ page, manager }) => {
  await manager.do('rtl_433 off')
  await manager.do('listen')
  await manager.do('hear garage')
  await connect(page)
  await link(page, /Listening now/).click()
  await expect(recordings(page).first()).toContainText('KeeLoq remote button 1')
  await recordings(page).first().click()
  await expect(fact(page, 'Device')).toContainText('The manager itself has read the message, without rtl_433.')
  await expect(fact(page, 'Device').getByRole('link').first()).toHaveAttribute('href', /microchip\.com.*\.pdf$/)
  await expect(fact(page, 'Kind')).toContainText('Key with a changing code')
})

test('keeps what it has shown while the Flipper is away', async ({ page, manager }) => {
  await manager.do('evening')
  await connect(page)
  await link(page, /^Friday/).click()
  await recordings(page).first().click()
  await expect(fact(page, 'Temperature')).toBeVisible()
  await manager.do('plug off')
  await expect(signals(page).getByText('Your recordings appear here once the Flipper is connected.')).toBeVisible()
  await expect(fact(page, 'Temperature')).toBeVisible()
  await page.goBack()
  await expect(recordings(page)).toHaveCount(7)
  await manager.do('plug')
  await connected(page)
  await expect(signals(page).getByText('Your recordings appear here')).toBeHidden()
})

test('fits into a narrow window', async ({ page, manager }) => {
  await manager.do('evening')
  await page.setViewportSize({ width: 360, height: 740 })
  for (const place of ['', '/2026-12-25_104207', '/2026-12-25_104207/00007', '/2026-12-25_104207/00006']) {
    await page.goto(`/#signals${place}`)
    await expect(signals(page).getByText('Names and values come from')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(360)
  }
})
