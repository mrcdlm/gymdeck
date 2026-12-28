import { expect, type Page, test } from '@playwright/test'
import { expectFits, newUser } from './helpers'

// Alle Strecken und Kartendaten sind erfunden, siehe karte.ts.
const encode = (points: [lon: number, lat: number][]) => {
  let [text, x, y] = ['', 0, 0]
  const add = (n: number) => {
    let v = n < 0 ? ~(n << 1) : n << 1
    for (; v >= 32; v >>= 5) text += String.fromCharCode((32 | (v & 31)) + 63)
    text += String.fromCharCode(v + 63)
  }
  for (const [lon, lat] of points.map((p) => p.map((n) => Math.round(n * 1e5)) as [number, number])) {
    add(lat - y)
    add(lon - x)
    ;[x, y] = [lon, lat]
  }
  return text
}
const wave = (lon: number, lat: number) => encode(Array.from({ length: 60 }, (_, i) => [lon + i * 0.0012, lat + 0.008 * Math.sin(i / 7)]))
const cardio = [
  { source: 'apple_health', source_id: 'a', date: '2026-01-05', start: '18:30', type: 'run', duration_min: 32, distance_km: 5.4, route: [wave(10.58, 51.78)] },
  { source: 'apple_health', source_id: 'b', date: '2026-01-07', type: 'bike', duration_min: 65, distance_km: 24, route: [wave(10.62, 51.8)] },
  { source: 'apple_health', source_id: 'c', date: '2026-01-08', type: 'treadmill', duration_min: 20 },
]

async function upload(page: Page, list: object[]) {
  await page.goto('/daten')
  const file = { format: 'gymdeck', version: 1, cardio: list }
  await page.getByLabel('Datei', { exact: true }).setInputFiles({ name: 'strecken.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(file)) })
  return page.getByRole('region', { name: 'Vorschau' })
}

test('Strecken: ergänzen, auf der Karte ansehen, löschen', async ({ browser, page: admin }, info) => {
  // Ohne Grafikkarte rechnet Chromium das 3D-Bild auf der CPU, auf GitHub dauert das länger als die üblichen 20 Sekunden.
  test.setTimeout(120_000)
  const page = await newUser(browser, admin, info, 'Strecke')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  const files: string[] = []
  page.on('response', (r) => r.url().includes('/api/map/') && files.push(`${r.status()} ${new URL(r.url()).pathname}`))
  const shot = async (name: string) => {
    if (!process.env.BILDER) return
    for (const [width, height, suffix] of [[393, 852, ''], [1280, 900, '-Desktop']] as const) {
      await page.setViewportSize({ width, height })
      await page.waitForTimeout(3000)
      await page.screenshot({ path: `test-results/${info.project.name}-${name}${suffix}.png`, fullPage: true })
    }
    await page.setViewportSize({ width: 393, height: 852 })
    errors.length = 0 // Bilder lösen in WebKit eine CSP-Meldung von Playwright aus
  }

  // Zuerst ohne Strecken, wie nach einem Import mit einer älteren Version.
  let preview = await upload(page, cardio.map(({ route: _, ...c }) => c))
  await preview.getByRole('button', { name: '3 Ausdauereinheiten übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toContainText('Übernommen')
  await page.goto('/ausdauer')
  await expect(page.getByRole('region', { name: 'Bisherige Einheiten' }).getByRole('listitem')).toHaveCount(3)
  await expect(page.getByRole('link', { name: 'Alle Strecken auf der Karte' })).toHaveCount(0)

  preview = await upload(page, cardio)
  await expect(preview.getByRole('group', { name: 'Strecke ergänzen' })).toContainText('Laufen · 5,4 km · 32:00 min · mit Strecke')
  await expect(preview).toContainText('1 Ausdauereinheit ist schon vorhanden')
  await preview.getByRole('button', { name: '2 Ausdauereinheiten übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toContainText('Übernommen')

  await page.goto('/ausdauer')
  await page.getByRole('link', { name: 'Alle Strecken auf der Karte' }).tap()
  await expect(page.getByRole('region', { name: 'Hier warst du unterwegs' }).getByRole('listitem')).toHaveCount(2)
  await expect(page.getByRole('region', { name: 'Karte: 2 Strecken' })).toHaveAttribute('aria-busy', 'false')
  await expectFits(page)
  await shot('strecken')

  await page.getByRole('link', { name: /^Laufen/ }).tap()
  await expect(page).toHaveURL(/\/karte\/[\w-]{36}$/)
  const map = page.getByRole('region', { name: /^Karte: Laufen vom/ })
  await expect(map).toHaveAttribute('aria-busy', 'false')
  await expect(map.locator('canvas')).toBeVisible()
  const tilt = page.getByRole('button', { name: 'Schräge Ansicht' })
  await expect(tilt).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => files.filter((f) => f === '206 /api/map/gelaende.pmtiles').length).toBeGreaterThan(1)
  await shot('strecke')
  await tilt.tap()
  await expect(tilt).toHaveAttribute('aria-pressed', 'false')
  await page.getByRole('button', { name: 'Näher' }).tap()
  await page.getByRole('button', { name: 'Alles zeigen' }).tap()
  await expect(page.getByText('konnte nicht geladen werden')).toHaveCount(0)
  await expectFits(page)
  await shot('strecke-flach')
  expect(files.every((f) => f.startsWith('206 '))).toBe(true)

  // Löschen entfernt auch die Strecke.
  await page.goto('/ausdauer')
  await page.getByRole('button', { name: /^Laufen vom .* ändern$/ }).tap()
  await expect(page.getByRole('link', { name: 'Strecke auf der Karte' })).toBeVisible()
  await page.getByRole('button', { name: 'Löschen' }).tap()
  await page.getByRole('button', { name: 'Wirklich löschen' }).tap()
  await page.getByRole('link', { name: 'Alle Strecken auf der Karte' }).tap()
  await expect(page.getByRole('region', { name: 'Hier warst du unterwegs' }).getByRole('listitem')).toHaveCount(1)
  expect(errors).toEqual([])
  await page.context().close()
})

test('Ohne Kartendaten bleibt der Umriss', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Umriss')
  const preview = await upload(page, [cardio[0]!, { ...cardio[1], route: [wave(-70, -30)] }])
  await preview.getByRole('button', { name: '2 Ausdauereinheiten übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toContainText('Übernommen')

  await page.route('**/api/map', (route) => route.fulfill({ json: { base: false, terrain: false } }))
  await page.goto('/karte')
  await page.getByRole('link', { name: /^Laufen/ }).tap()
  await expect(page.getByRole('img', { name: /^Umriss: Laufen vom/ })).toBeVisible()
  await expect(page.getByText('noch keine Kartendaten')).toBeVisible()
  await expectFits(page)
  await page.unroute('**/api/map')

  // Außerhalb des Gebiets
  await page.getByRole('link', { name: 'Alle Strecken' }).tap()
  await page.getByRole('link', { name: /^Rad/ }).tap()
  await expect(page.getByText('Hier gibt es keine Kartendaten')).toBeVisible()
  await expect(page.getByRole('img', { name: /^Umriss: Rad vom/ })).toBeVisible()
  await page.context().close()
})
