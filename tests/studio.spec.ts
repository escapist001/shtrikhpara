import { expect, test } from '@playwright/test'

test.use({ launchOptions: { args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--enable-webgl'] } })

test('Perelist releases a reproducible package and lists its verified files', async ({ page }, testInfo) => {
  await page.route('**/api/studio/health', (route) => route.fulfill({ status: 404 }))
  await page.goto('./#/projects/perelist/reviews?part=slot-12')
  await expect(page.getByRole('heading', { name: 'Перелист' })).toBeVisible()
  await page.getByRole('button', { name: /Количество экземпляров не сходится/ }).click()
  await expect(page.getByRole('button', { name: 'Установить 12 · в запас 2' })).toBeVisible()
  await page.getByRole('button', { name: 'Установить 12 · в запас 2' }).click()
  await expect(page.getByRole('button', { name: 'Указать 12 в шаге' })).toBeVisible()
  await page.getByRole('button', { name: 'Указать 12 в шаге' }).click()
  await expect(page.getByRole('button', { name: 'Дополнить привязки' })).toBeVisible()
  await page.getByRole('button', { name: 'Дополнить привязки' }).click()
  await expect(page.getByText('Можно проверить выпуск')).toBeVisible()
  await page.reload()
  await expect(page.getByText('Можно проверить выпуск')).toBeVisible()
  await page.getByRole('link', { name: 'К выпуску ↗' }).click()
  await page.getByRole('button', { name: 'Зафиксировать выпуск' }).click()
  await expect(page.getByRole('heading', { name: 'Выпуск R2' })).toBeVisible()
  const file = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Скачать ZIP' }).click()
  const saved = testInfo.outputPath('perelist-R2.zip')
  await (await file).saveAs(saved)
  await page.getByRole('link', { name: 'Проверить пакет ↗' }).click()
  const input = page.getByLabel('Пакет выпуска')
  const verify = page.getByRole('button', { name: 'Проверить', exact: true })
  const success = page.getByText('Пакет прошёл проверку')
  const copy = page.getByRole('button', { name: 'Открыть копию проекта' })
  const inspection = page.locator('details[data-inspection]')
  const entries = inspection.locator('[data-entry]')
  await input.setInputFiles(saved)
  await verify.click()
  await expect(success).toBeVisible()
  await expect(copy).toBeVisible()
  await expect(inspection).toHaveJSProperty('open', true)

  // В «Перелисте» нет вложенных фотографий. Обе ревизии дают по две ведомости.
  const paths = ['instruction.html', 'manifest.json', 'normalized/R1.csv', 'normalized/R2.csv', 'source/R1.csv', 'source/R2.csv']
  await expect(entries).toHaveCount(paths.length)
  for (const path of paths) {
    const row = entries.filter({ hasText: path })
    await expect(row).toBeVisible()
    await expect(row).toContainText(/\d\s+(?:Б|КиБ|МиБ)/)
  }

  await page.setViewportSize({ width: 360, height: 740 })
  const search = inspection.getByRole('searchbox', { name: 'Найти файл' })
  await expect(search).toBeVisible()
  expect(await inspection.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await search.fill(' SOURCE/ ')
  await expect(entries).toHaveCount(2)
  await expect(entries).toContainText(['source/R1.csv', 'source/R2.csv'])
  await expect(inspection.getByRole('status')).toHaveText('2 из 6')
  await search.fill('manifest.json')
  await expect(entries).toHaveCount(1)
  await expect(entries).toContainText('manifest.json')
  await search.fill('missing.csv')
  await expect(entries).toHaveCount(0)
  await inspection.getByRole('button', { name: 'Сбросить поиск' }).click()
  await expect(search).toHaveValue('')
  await expect(entries).toHaveCount(paths.length)

  await page.getByRole('button', { name: 'Другой файл' }).click()
  await expect(input).toHaveValue('')
  await expect(input).toBeFocused()
  await expect(verify).toBeDisabled()
  await expect(inspection).toHaveCount(0)
  await expect(success).toHaveCount(0)
  await expect(copy).toHaveCount(0)
})

test('dropping a truncated ZIP at 360px never offers an inventory or a project copy', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await page.route('**/api/studio/health', (route) => route.fulfill({ status: 404 }))
  await page.goto('./#/verify')
  const zone = page.locator('[data-dropzone]')
  const verify = page.getByRole('button', { name: 'Проверить', exact: true })
  await expect(verify).toBeDisabled()
  const dataTransfer = await page.evaluateHandle(() => {
    const transfer = new DataTransfer()
    // Сигнатура PK отправляет обрывок именно в проверку архива, а не в JSON-парсер.
    const header = new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0x14, 0x00])
    transfer.items.add(new File([header], 'Оборванный-выпуск-перекидного-табло-R2.zip', { type: 'application/zip' }))
    return transfer
  })
  try {
    await zone.dispatchEvent('dragover', { dataTransfer })
    await zone.dispatchEvent('drop', { dataTransfer })
  } finally {
    await dataTransfer.dispose()
  }
  await expect(verify).toBeEnabled()
  await verify.click()
  await expect(page.locator('[data-valid="false"], [role="alert"]').first()).toBeVisible()
  await expect(page.locator('[data-inspection]')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Открыть копию проекта' })).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
})

test('custom CSV import reports a source row and starts a project with repaired data', async ({ page }) => {
  await page.route('**/api/studio/health', (route) => route.fulfill({ status: 404 }))
  await page.goto('./#/projects/new')
  await page.getByLabel('Название изделия').fill('Учебный корпус')
  await page.getByLabel('Содержимое CSV до').fill('sku,name,quantity\nA,Крышка,1\nA,Крышка,1')
  await page.getByLabel('Содержимое CSV после').fill('sku,name,quantity\nA,Крышка,1\nB,Крепление,2')
  await page.getByRole('button', { name: 'Проверить CSV' }).click()
  await expect(page.getByRole('alert')).toContainText('3')
  await page.getByLabel('Содержимое CSV до').fill('sku,name,quantity\nA,Крышка,1')
  await page.getByRole('button', { name: 'Проверить CSV' }).click()
  await expect(page.getByRole('button', { name: 'Создать проект' })).toBeVisible()
  await page.getByRole('button', { name: 'Создать проект' }).click()
  await expect(page.getByRole('heading', { name: 'Учебный корпус' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Позиция не привязана к сборке' })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Учебный корпус' })).toBeVisible()
})

test('all five catalog scenes keep a meaningful fallback without WebGL', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.addInitScript(() => {
    const original = HTMLCanvasElement.prototype.getContext
    HTMLCanvasElement.prototype.getContext = function (this: HTMLCanvasElement, ...args: Parameters<HTMLCanvasElement['getContext']>) {
      if (String(args[0]).startsWith('webgl')) return null
      return original.call(this, ...args)
    } as typeof original
  })
  for (const [slug, title] of [
    ['prosvet', 'Просвет'], ['diafragma', 'Диафрагма'], ['perelist', 'Перелист'],
    ['skladen', 'Складень'], ['oranzhereya', 'Оранжерея'],
  ]) {
    await page.goto('./#/scenes/' + slug)
    await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible()
    await expect(page.locator('.studio-object img').first()).toHaveJSProperty('complete', true)
    expect(await page.locator('.studio-object img').first().evaluate((element: HTMLImageElement) => element.naturalWidth)).toBeGreaterThan(0)
    await page.getByRole('link', { name: 'Проверить сборку', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Замечания' })).toBeVisible()
  }
})

test('Diafragma repairs both the order of operations and the part reference', async ({ page }) => {
  await page.route('**/api/studio/health', (route) => route.fulfill({ status: 404 }))
  await page.goto('./#/projects/diafragma/reviews')
  await page.getByRole('button', { name: /Нарушена зависимость между шагами/ }).click()
  await page.getByRole('button', { name: 'Поставить после предыдущей операции' }).click()
  await expect(page.getByRole('button', { name: /Нарушена зависимость между шагами/ })).toHaveCount(0)
  await page.getByRole('button', { name: /Шаг ссылается на отсутствующую позицию/ }).click()
  await page.getByRole('button', { name: 'Заменить на OPT-06' }).click()
  await page.getByRole('button', { name: /Проверьте назначение артикула/ }).click()
  await page.getByLabel('Что проверено').fill('Новая оправа соответствует кольцу толщиной 6 мм.')
  await page.getByRole('button', { name: 'Подтвердить сверку' }).click()
  await expect(page.getByText('Можно проверить выпуск')).toBeVisible()
})

test('the film allows playback, scrubbing and interruption on a live model', async ({ page }) => {
  test.setTimeout(60_000)
  await page.goto('./#/showcase')
  await page.getByRole('button', { name: 'Начать фильм' }).click()
  await expect(page.locator('.studio-viewer__viewport')).toHaveAttribute('data-viewer', 'live', { timeout: 15_000 })
  const control = page.getByLabel('Время фильма')
  await expect.poll(async () => Number(await control.inputValue()), { timeout: 20_000 }).toBeGreaterThan(0.5)
  await page.getByRole('button', { name: 'Перелист', exact: true }).click()
  await expect(page.getByRole('region', { name: '3D · Перелист' }).locator('.studio-viewer__viewport'))
    .toHaveAttribute('data-viewer', 'live', { timeout: 15_000 })
  await page.locator('.studio-viewer canvas').focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('button', { name: 'Продолжить' })).toBeVisible()
  await control.evaluate((element: HTMLInputElement) => {
    element.value = '18'
    element.dispatchEvent(new Event('input', { bubbles: true }))
  })
  await expect(control).toHaveValue('18')
  await expect(page.getByRole('link', { name: 'Открыть «Перелист» ↗' })).toBeVisible()
})
