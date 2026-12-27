import { expect, test } from '@playwright/test'

const views = ['Training', 'Ausdauer', 'Körper', 'Fortschritt']

test('Dock führt durch alle Ansichten, ohne Fehler in der Konsole', async ({ page }) => {
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))

  await page.goto('/')
  const dock = page.getByRole('navigation', { name: 'Ansichten' })
  for (const name of views) {
    await dock.getByRole('link', { name }).tap()
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
    await expect(dock.getByRole('link', { name })).toHaveAttribute('aria-current', 'page')
  }
  await dock.getByRole('link', { name: 'Übersicht' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Hallo Erika')
  await page.goBack()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Fortschritt')
  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Fortschritt')

  // Unterseiten führen mit dem Pfeil zurück, denn die installierte App hat keinen Zurück-Knopf.
  await page.getByRole('link', { name: 'Einstellungen' }).tap()
  await page.getByRole('link', { name: 'Export und Import' }).tap()
  await page.getByRole('link', { name: 'Zurück' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Einstellungen')
  await page.getByRole('link', { name: 'Zurück' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Hallo Erika')
  await page.goto('/kalender') // frühere Adresse
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Fortschritt')
  expect(errors).toEqual([])
})

test('passt aufs iPhone: nichts läuft über, Tasten sind groß genug', async ({ page }) => {
  for (const width of [320, 393]) {
    await page.setViewportSize({ width, height: 700 })
    await page.goto('/')
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    for (const link of await page.getByRole('navigation').getByRole('link').all()) {
      const box = await link.boundingBox()
      expect(box).not.toBeNull()
      expect(box!.width).toBeGreaterThanOrEqual(44)
      expect(box!.height).toBeGreaterThanOrEqual(44)
      expect(box!.x).toBeGreaterThanOrEqual(0)
      expect(box!.x + box!.width).toBeLessThanOrEqual(width)
      expect(await link.evaluate((e) => e.scrollWidth <= e.clientWidth), 'Beschriftung passt').toBe(true)
    }
  }
})

test('lässt sich installieren: Manifest und Symbole sind erreichbar', async ({ page, request }) => {
  await page.goto('/')
  const href = await page.locator('link[rel=manifest]').getAttribute('href')
  const response = await request.get(href!)
  expect(response.headers()['content-type']).toContain('application/manifest+json')
  const manifest = await response.json()
  expect(manifest).toMatchObject({ display: 'standalone', start_url: '/', lang: 'de' })
  for (const src of [...manifest.icons.map((i: { src: string }) => i.src), '/apple-touch-icon.png']) {
    const icon = await request.get(src)
    expect(icon.status(), src).toBe(200)
    expect(icon.headers()['content-type'], src).toBe('image/png')
  }
})
