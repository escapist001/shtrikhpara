import { expect, test } from '@playwright/test'

test.use({ launchOptions: { args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--enable-webgl'] } })

test('Perelist releases a reproducible package after independent repairs', async ({ page }) => {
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
  const saved = await (await file).path()
  await page.getByRole('link', { name: 'Проверить пакет ↗' }).click()
  await page.getByLabel('Пакет выпуска').setInputFiles(saved!)
  await page.getByRole('button', { name: 'Проверить', exact: true }).click()
  await expect(page.getByText('Пакет прошёл проверку')).toBeVisible()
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
    HTMLCanvasElement.prototype.getContext = function (...args: Parameters<HTMLCanvasElement['getContext']>) {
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
