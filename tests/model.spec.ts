import { expect, test } from '@playwright/test'

test.use({ launchOptions: { args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--enable-webgl'] } })

test('compare revisions, explode the model and select a check from its part', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('revision:tour:v2', 'seen'))
  await page.goto('./#/legacy')
  const viewer = page.locator('.table-viewer')
  const caption = page.locator('.scene-caption')
  await expect(viewer).toHaveAttribute('data-viewer', 'live', { timeout: 15_000 })
  await page.getByRole('button', { name: 'После R4' }).click()
  await expect(caption).toHaveText('Стойки ST-25 · 25 мм')
  await page.getByRole('button', { name: 'Разнести детали' }).click()
  await expect(page.getByRole('button', { name: 'Собрать' })).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'Крепёж', exact: true }).click()
  await expect(caption).toHaveText('Крепёж SCR-M3 · 6 шт.')
  await expect(page.getByRole('heading', { name: 'Проверьте количество винтов' })).toBeVisible()
  await page.getByRole('button', { name: 'К проверке детали' }).click()
  await expect(page.getByRole('region', { name: 'Проверка выпуска' })).toBeFocused()
  await viewer.locator('canvas').focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Home')
  await expect(viewer).toHaveAttribute('data-viewer', 'live')
})
