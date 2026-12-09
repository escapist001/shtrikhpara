import { execFileSync } from 'node:child_process'
import { readFile } from 'node:fs/promises'
import { expect, test, type Page } from '@playwright/test'

const remaining = (page: Page) => page.getByTestId('remaining')
const action = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true })

async function open(page: Page) {
  await page.addInitScript(() => localStorage.setItem('revision:tour:v2', 'seen'))
  await page.goto('./#/legacy')
  await expect(page.getByRole('heading', { name: 'Штрихпара', exact: true })).toBeVisible()
  await expect(remaining(page)).toHaveText('3', { timeout: 15_000 })
}

async function photoOpener(page: Page) {
  await action(page, /Фото 04-Б/).click()
  return action(page, 'Сверить фото')
}

async function downloadedReport(page: Page, name: string) {
  const pending = page.waitForEvent('download')
  await action(page, name).click()
  return readFile(await (await pending).path())
}

function cliReport(args: string[] = []) {
  return execFileSync(process.env.REVISION_GO || 'go', [
    'run', './cmd/revision', ...args,
  ], { timeout: 30_000 })
}

test('complete the review and reproduce both downloaded reports in Go', async ({ page }) => {
  test.setTimeout(60_000)
  await open(page)
  expect(await downloadedReport(page, 'Скачать текущий отчёт')).toEqual(cliReport())
  await action(page, 'Заменить на ST-25').click()
  await expect(remaining(page)).toHaveText('2')
  await (await photoOpener(page)).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('button', { name: 'Подтвердить сверку' })).toBeDisabled()
  await action(page, 'Выбрать кадр R4').click()
  await expect(remaining(page)).toHaveText('2')
  await action(page, 'Подтвердить сверку').click()
  await expect(dialog).toBeHidden()
  await expect(remaining(page)).toHaveText('1')

  await action(page, /Крепёж · шаг 06/).click()
  await page.getByRole('radio', { name: '4 шт.', exact: true }).check()
  await action(page, 'Проверить количество').click()
  await expect(page.getByText('Количество в инструкции пока расходится с ведомостью.')).toBeVisible()
  await expect(remaining(page)).toHaveText('1')
  await page.getByRole('radio', { name: '6 шт.', exact: true }).check()
  await action(page, 'Проверить количество').click()
  await expect(remaining(page)).toHaveText('0')
  await expect(page.getByText('Проверки пройдены', { exact: true })).toBeVisible()

  expect(await downloadedReport(page, 'Скачать манифест')).toEqual(
    cliReport(['-check', '-decisions', 'examples/resolved.json']),
  )
  await page.reload()
  await expect(remaining(page)).toHaveText('0')
  await action(page, /Крепёж · шаг 06/).click()
  await action(page, 'Отменить сверку количества').click()
  await expect(remaining(page)).toHaveText('1')
})
test('retain checks after Escape and allow photo first on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await open(page)
  const opener = await photoOpener(page)
  await opener.focus()
  await page.keyboard.press('Enter')
  await action(page, 'Выбрать кадр R4').click()
  await page.keyboard.press('Escape')
  await expect(opener).toBeFocused()
  await expect(remaining(page)).toHaveText('3')
  await page.keyboard.press('Enter')
  await action(page, 'Выбрать кадр R4').focus()
  await page.keyboard.press('Enter')
  await action(page, 'Подтвердить сверку').focus()
  await page.keyboard.press('Enter')
  await expect(remaining(page)).toHaveText('2')
  await action(page, /Шаг 04/).click()
  await action(page, 'Заменить на ST-25').click()
  await expect(remaining(page)).toHaveText('1')
  await action(page, 'Сбросить пример').click()
  await expect(remaining(page)).toHaveText('3')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('offer a retry for an unavailable example file', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('revision:tour:v2', 'seen'))
  await page.route('**/demo/before.csv', (route) => route.abort(), { times: 1 })
  await page.goto('./#/legacy')
  await expect(page.getByRole('alert')).toContainText('Не удалось открыть пример')
  await action(page, 'Попробовать снова').click()
  await expect(remaining(page)).toHaveText('3')
})

test('the displayed photo is bound to the exact bytes that Go checks', async ({ page }) => {
  let requests = 0
  await page.route('**/demo/media/r4.webp', async (route) => {
    requests++
    await route.fulfill({ path: 'web/public/demo/media/r3.webp', contentType: 'image/webp' })
  })
  await open(page)
  await (await photoOpener(page)).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('img', { name: /25 мм/ })).toHaveAttribute('src', /^blob:/)
  await action(page, 'Выбрать кадр R4').click()
  await action(page, 'Подтвердить сверку').click()
  await expect(dialog.getByRole('alert')).toContainText('Контрольная сумма кадра не совпадает')
  await expect(dialog).toBeVisible()
  expect(requests).toBe(1)
  await page.keyboard.press('Escape')
  await expect(remaining(page)).toHaveText('3')
})

test('a missing candidate frame only prevents confirming that photo', async ({ page }) => {
  await page.route('**/demo/media/r4.webp', (route) => route.abort())
  await open(page)
  await action(page, 'Заменить на ST-25').click()
  await (await photoOpener(page)).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('status')).toHaveText('Новый кадр недоступен.')
  await expect(action(page, 'Подтвердить сверку')).toBeDisabled()
  await dialog.getByRole('button', { name: 'Закрыть' }).click()
  expect(JSON.parse((await downloadedReport(page, 'Скачать текущий отчёт')).toString()).open).toBe(2)
})

test('keep the report available when a replacement mapping is missing', async ({ page }) => {
  await page.route('**/demo/project.json', async (route) => {
    const response = await route.fetch()
    const project = await response.json()
    await route.fulfill({ json: { ...project, replacements: [] } })
  })
  await open(page)
  await expect(page.getByText(/не указана замена/)).toBeVisible()
  expect(JSON.parse((await downloadedReport(page, 'Скачать текущий отчёт')).toString()).open).toBe(3)
})

test('decode the gzip asset on a host without Content-Encoding', async ({ page }) => {
  await page.route('**/engine/revision.wasm.gz', (route) => route.fulfill({
    path: 'dist/engine/revision.wasm.gz', contentType: 'application/gzip',
  }))
  await open(page)
})

test('restore valid decisions when a saved reference no longer exists', async ({ page }) => {
  await open(page)
  const saved = JSON.parse((await readFile('examples/resolved.json')).toString())
  await page.evaluate((decisions) => sessionStorage.setItem('revision:decisions:v2', JSON.stringify(decisions)), saved)
  await page.route('**/demo/project.json', async (route) => {
    const project = await (await route.fetch()).json()
    await route.fulfill({ json: {
      ...project,
      references: project.references.map((row: { id: string }) => row.id === 'qty-06' ? { ...row, id: 'qty-06-new' } : row),
    } })
  })
  await page.reload()
  await expect(remaining(page)).toHaveText('1')
  await expect(action(page, /Шаг 04.*Сверено/)).toBeVisible()
  await expect(action(page, /Фото 04-Б.*Сверено/)).toBeVisible()
  await expect(page.getByRole('alert')).toContainText('Остальные восстановлены')
})

test('explain the workflow on a first visit and allow replay and skip', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('./#/legacy')
  const tour = page.getByRole('dialog')
  await expect(tour.getByRole('heading', { name: /Что проверяет/ })).toBeFocused()
  await action(page, 'Дальше').click()
  await expect(tour.getByRole('heading', { name: /Сравните версии/ })).toBeFocused()
  await action(page, 'Показать R4').click()
  await expect(page.locator('.scene-caption')).toHaveText('Стойки ST-25 · 25 мм')
  await action(page, 'Назад').click()
  await expect(tour.getByRole('heading', { name: /Что проверяет/ })).toBeFocused()
  await action(page, 'Дальше').click()
  await action(page, 'Дальше').click()
  await expect(tour.getByRole('heading', { name: 'Откройте замечание' })).toBeFocused()
  await action(page, 'Дальше').click()
  await expect(tour.getByRole('heading', { name: 'Заберите результат' })).toBeFocused()
  await expect(page.locator('.guide-spot')).toBeVisible()
  await action(page, 'Начать проверку').click()
  await expect(tour).toBeHidden()
  await expect(page.getByRole('region', { name: 'Проверка выпуска' })).toBeFocused()
  await page.reload()
  await expect(remaining(page)).toHaveText('3')
  await expect(tour).toBeHidden()
  await action(page, 'Ведомость').click()
  const onlyChanges = page.getByRole('checkbox', { name: 'Только изменения' })
  await onlyChanges.check()
  await action(page, 'Как это работает').click()
  await action(page, 'Пропустить').click()
  await expect(action(page, 'Как это работает')).toBeFocused()
  await expect(onlyChanges).toBeChecked()
  await expect(onlyChanges).toBeVisible()
  await action(page, 'Как это работает').click()
  await page.keyboard.press('Escape')
  await expect(action(page, 'Как это работает')).toBeFocused()
})

test('filter and download the actual BOM, then inspect the report and its source check', async ({ page }) => {
  let requests = 0
  await page.route('**/demo/after.csv', async (route) => {
    requests++
    await route.fulfill({ path: requests === 1 ? 'web/public/demo/after.csv' : 'web/public/demo/before.csv' })
  })
  await open(page)
  await action(page, 'Ведомость').click()
  await expect(page.getByRole('row', { name: /SCR-M3.*4.*6.*Новое количество/ })).toBeVisible()
  await page.getByRole('checkbox', { name: 'Только изменения' }).check()
  await expect(page.getByRole('row', { name: /CTRL-01/ })).toBeHidden()
  await action(page, 'SCR-M3').click()
  await expect(page.locator('.scene-caption')).toHaveText('Крепёж SCR-M3 · 4 шт.')
  await action(page, 'ST-25').click()
  await expect(page.locator('.scene-caption')).toHaveText('Стойки ST-25 · 25 мм')
  const download = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Ведомость R4 · CSV' }).click()
  expect(await readFile(await (await download).path())).toEqual(await readFile('web/public/demo/after.csv'))
  expect(requests).toBe(1)
  await action(page, 'Отчёт').click()
  await page.getByText('Посмотреть JSON и контрольные суммы').click()
  await expect(page.locator('pre')).toContainText('"bom"')
  await action(page, 'Крепёж · шаг 06').click()
  await expect(page.getByRole('heading', { name: 'Проверьте количество винтов' })).toBeVisible()
})

test('keep the model comparison and review usable when the GLB is unavailable', async ({ page }) => {
  await page.route('**/demo/media/table.glb', (route) => route.abort())
  await open(page)
  const viewer = page.locator('.table-viewer')
  await expect(viewer).toHaveAttribute('data-viewer', 'still')
  await expect(action(page, 'Разнести детали')).toBeDisabled()
  await action(page, 'После R4').click()
  await expect(page.locator('.scene-caption')).toHaveText('Стойки ST-25 · 25 мм')
  await expect(viewer.getByRole('img', { name: /25 мм.*R4/ })).toBeVisible()
  await action(page, 'Заменить на ST-25').click()
  await expect(remaining(page)).toHaveText('2')
})

test('do not show the R3 frame as R4 when neither the model nor the R4 frame loads', async ({ page }) => {
  await page.route('**/demo/media/table.glb', (route) => route.abort())
  await page.route('**/demo/media/r4.webp', (route) => route.abort())
  await open(page)
  const viewer = page.locator('.table-viewer')
  await expect(viewer).toHaveAttribute('data-viewer', 'still')
  await expect(viewer.getByRole('img', { name: /20 мм.*R3/ })).toBeVisible()
  await action(page, 'После R4').click()
  await expect(viewer.getByRole('status')).toContainText('Кадр этой версии недоступен')
  await expect(viewer.getByRole('img')).toHaveCount(0)
})
