import { expect, test } from './manager'
import { connect, screen } from './page'

const watch = '/ext/apps/Tools/set_my_watch.fap'

test('says that Set My Watch is missing, and opens it with the time once it is there', async ({ page, manager }) => {
  await connect(page)
  const set = page.getByRole('button', { name: 'Set my watch', exact: true })
  await set.click()
  await expect(page.getByText("The Set My Watch app isn't on the Flipper's SD card.")).toBeVisible()
  await manager.do('watch')
  await set.press('Enter')
  await expect(screen(page)).toBeFocused()
  const { started, open } = await manager.received()
  expect(started).toEqual([watch, watch])
  expect(open).toBe('Set My Watch')
})
