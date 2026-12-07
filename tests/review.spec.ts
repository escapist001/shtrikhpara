import { execFileSync } from 'node:child_process'
import { readFile } from 'node:fs/promises'
import { expect, test, type Page } from '@playwright/test'

async function open(page: Page) {
  await page.goto('./')
  await expect(page.getByRole('heading', { name: 'Ревизия' })).toBeVisible()
  await expect(page.getByTestId('remaining')).toHaveText('2')
}

async function downloadedReport(page: Page, name: string) {
  const pending = page.waitForEvent('download')
  await page.getByRole('button', { name }).click()
  return readFile(await (await pending).path())
}

function cliReport(args: string[] = []) {
  return execFileSync(process.env.REVISION_GO || 'go', [
    'run', './cmd/revision', ...args,
  ], { timeout: 30_000 })
}

test('complete the review and reproduce both downloaded reports in Go', async ({ page }) => {
  await open(page)
  expect(await downloadedReport(page, 'Скачать текущий отчёт')).toEqual(cliReport())
  await page.getByRole('button', { name: 'Заменить на ST-25' }).click()
  await expect(page.getByTestId('remaining')).toHaveText('1')
  await page.getByRole('button', { name: 'Сверить фото' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Подтвердить сверку' })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Выбрать кадр R4' }).click()
  await expect(page.getByTestId('remaining')).toHaveText('1')
  await dialog.getByRole('button', { name: 'Подтвердить сверку' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByTestId('remaining')).toHaveText('0')
  await expect(page.getByText('Проверки пройдены')).toBeVisible()

  expect(await downloadedReport(page, 'Скачать манифест')).toEqual(
    cliReport(['-check', '-decisions', 'examples/resolved.json']),
  )
})

test('retain the remaining check after Escape and allow photo first', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await open(page)
  const opener = page.getByRole('button', { name: 'Сверить фото' })
  await opener.focus()
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Выбрать кадр R4' }).click()
  await page.keyboard.press('Escape')
  await expect(opener).toBeFocused()
  await expect(page.getByTestId('remaining')).toHaveText('2')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Выбрать кадр R4' }).focus()
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Подтвердить сверку' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('remaining')).toHaveText('1')
  await page.getByRole('button', { name: 'Заменить на ST-25' }).click()
  await expect(page.getByTestId('remaining')).toHaveText('0')
  await page.getByRole('button', { name: 'Сбросить пример' }).click()
  await expect(page.getByTestId('remaining')).toHaveText('2')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('offer a retry for an unavailable example file', async ({ page }) => {
  await page.route('**/demo/before.csv', (route) => route.abort(), { times: 1 })
  await page.goto('./')
  await expect(page.getByRole('alert')).toContainText('Не удалось открыть пример')
  await page.getByRole('button', { name: 'Попробовать снова' }).click()
  await expect(page.getByTestId('remaining')).toHaveText('2')
})

test('the displayed photo is bound to the exact bytes that Go checks', async ({ page }) => {
  let requests = 0
  await page.route('**/demo/media/r4.webp', async (route) => {
    requests++
    await route.fulfill({ path: 'web/public/demo/media/r3.webp', contentType: 'image/webp' })
  })
  await open(page)
  await page.getByRole('button', { name: 'Сверить фото' }).click()
  const dialog = page.getByRole('dialog')
  const newPhoto = dialog.getByRole('img', { name: /25 мм/ })
  await expect(newPhoto).toHaveAttribute('src', /^blob:/)
  await dialog.getByRole('button', { name: 'Выбрать кадр R4' }).click()
  await dialog.getByRole('button', { name: 'Подтвердить сверку' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Контрольная сумма кадра не совпадает')
  await expect(dialog).toBeVisible()
  expect(requests).toBe(1)
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('remaining')).toHaveText('2')
})

test('a missing candidate frame only prevents confirming that photo', async ({ page }) => {
  await page.route('**/demo/media/r4.webp', (route) => route.abort())
  await open(page)
  await page.getByRole('button', { name: 'Заменить на ST-25' }).click()
  await page.getByRole('button', { name: 'Сверить фото' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('status')).toHaveText('Новый кадр недоступен.')
  await expect(dialog.getByRole('button', { name: 'Подтвердить сверку' })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Закрыть' }).click()
  expect(JSON.parse((await downloadedReport(page, 'Скачать текущий отчёт')).toString()).open).toBe(1)
})

test('keep the report available when a replacement mapping is missing', async ({ page }) => {
  await page.route('**/demo/project.json', async (route) => {
    const response = await route.fetch()
    const project = await response.json()
    await route.fulfill({ json: { ...project, replacements: [] } })
  })
  await open(page)
  await expect(page.getByText('Для артикула не задана замена.')).toHaveCount(2)
  expect(JSON.parse((await downloadedReport(page, 'Скачать текущий отчёт')).toString()).open).toBe(2)
})


test('decode the gzip asset on a host without Content-Encoding', async ({ page }) => {
  await page.route('**/engine/revision.wasm.gz', (route) => route.fulfill({
    path: 'dist/engine/revision.wasm.gz', contentType: 'application/gzip',
  }))
  await open(page)
})
