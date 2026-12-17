import { expect, test } from './manager'
import { app, connect, connected, picture, question } from './page'

test('two tabs show the same', async ({ page, context, manager }) => {
  const other = await context.newPage()
  await connect(page)
  await connect(other)
  const before = await picture(page)
  await app(page, 'NFC').click()
  for (const tab of [page, other]) await expect(tab.getByText('NFC is open')).toBeVisible()
  await expect.poll(() => picture(page)).not.toEqual(before)
  await expect.poll(() => picture(other)).toEqual(await picture(page))
  await manager.do('plug off')
  for (const tab of [page, other]) await expect(tab.getByText('No Flipper found.')).toBeVisible()
  await manager.do('plug')
  for (const tab of [page, other]) await connected(tab)
})

test('a tab lets go only of the keys that it holds itself', async ({ page, context, manager }) => {
  const held = async () => (await manager.received()).held
  const other = await context.newPage()
  await connect(page)
  await connect(other)
  await page.getByRole('button', { name: 'Up', exact: true }).hover()
  await page.mouse.down()
  await expect.poll(held).toEqual(['UP'])
  await other.getByRole('button', { name: 'Up', exact: true }).click()
  await other.getByRole('button', { name: 'Down', exact: true }).hover()
  await other.mouse.down()
  await expect.poll(held).toEqual(['UP', 'DOWN'])
  await other.close()
  await expect.poll(held).toEqual(['UP'])
  await page.mouse.up()
  await expect.poll(held).toEqual([])
})

test('only the tab that wants to open an app is asked, and the last one counts', async ({ page, context, manager }) => {
  await manager.do('open Sub-GHz')
  const other = await context.newPage()
  await connect(page)
  await connect(other)
  await app(page, 'NFC').click()
  await expect(question(page, 'Close Sub-GHz?')).toBeVisible()
  await app(other, 'Infrared').click()
  await expect(question(other, 'Close Sub-GHz?')).toBeVisible()
  await expect(question(page, 'Close Sub-GHz?')).toBeHidden()
  await other.getByRole('button', { name: 'Cancel' }).click()
  expect(await manager.received()).toMatchObject({ open: 'Sub-GHz', started: [] })
})
