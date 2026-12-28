import { expect, type Page, test } from '@playwright/test'
import { expectFits, newUser } from './helpers'

// Alle Werte sind erfunden.
const today = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Berlin' })
const back = (days: number) => new Date(Date.parse(today()) - days * 864e5).toISOString().slice(0, 10)

const planA = ['Beinpresse', 'Brustpresse', 'Latzug', 'Beinbeuger', 'Schulterpresse', 'Bauchmaschine/Crunch']
const planB = ['Beinpresse Füße tief', 'Rudern sitzend', 'Schrägbankdrücken Maschine', 'Beinstrecker', 'Rückenstrecker', 'Bizepsmaschine', 'Trizepsmaschine']
const counts: Record<string, number> = { Schulterpresse: 2, 'Bauchmaschine/Crunch': 2, Beinstrecker: 2, Rückenstrecker: 2, Bizepsmaschine: 2, Trizepsmaschine: 2 }

/** 2× Plan A und 2× Plan B wie im Testfall der Spezifikation, dazu vier Wochen Körpergewicht. */
async function fill(page: Page) {
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await expect(page.getByRole('region', { name: 'Nächstes Training' })).toContainText('6 Übungen')
  const workout = (days: number, name: string, exercises: string[], kg: number, reps: number) => ({
    date: back(days),
    program_day: name,
    exercises: exercises.map((e) => ({ name: e, sets: Array.from({ length: counts[e] ?? 3 }, () => ({ kg: e.startsWith('Beinpresse') ? kg : kg / 2, reps })) })),
  })
  const file = {
    format: 'gymdeck',
    version: 1,
    workouts: [workout(12, 'Plan A', planA, 80, 10), workout(8, 'Plan B', planB, 70, 10), workout(4, 'Plan A', planA, 90, 10), workout(1, 'Plan B', planB, 70, 12)],
    body_weight: [0, 2, 7, 9, 14, 16, 21, 24].map((n, i) => ({ date: back(n), kg: 80 + i / 5 + (i % 2) / 2 })),
  }
  await page.goto('/daten')
  await page.getByLabel('Datei', { exact: true }).setInputFiles({ name: 'x.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(file)) })
  await page.getByRole('region', { name: 'Vorschau' }).getByRole('button', { name: /übernehmen$/ }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toContainText('Übernommen')
}

test('Fortschritt: Kraft, Muskeln, Volumen und Verlauf einer Übung', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Fortschritt')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  // Bilder zum Ansehen: BILDER=1 npx playwright test progress
  const shot = async (name: string) => {
    if (!process.env.BILDER) return
    await page.setViewportSize({ width: 393, height: 852 })
    await page.waitForTimeout(500)
    await page.screenshot({ path: `test-results/${info.project.name}-${name}.png`, fullPage: true })
    await page.setViewportSize({ width: 1280, height: 900 })
    await page.waitForTimeout(500)
    await page.screenshot({ path: `test-results/${info.project.name}-${name}-Desktop.png`, fullPage: true })
    await page.setViewportSize({ width: 393, height: 852 })
    errors.length = 0 // Bilder lösen in WebKit eine CSP-Meldung von Playwright aus
  }

  await page.goto('/fortschritt')
  await expect(page.getByText('Nach deinem ersten Training')).toBeVisible()
  await expectFits(page)
  await page.goto('/')
  await expect(page.getByRole('region', { name: 'Kraft' })).toHaveCount(0)
  await fill(page)

  await page.goto('/fortschritt')
  const strength = page.getByRole('region', { name: 'Kraft' })
  await expect(strength.getByRole('listitem')).toHaveCount(6)
  await strength.getByRole('button', { name: 'Alle 13 Übungen zeigen' }).tap()
  await expect(strength.getByRole('listitem')).toHaveCount(13)
  await expect(strength.getByRole('listitem').filter({ hasText: /^Beinpresse\s*Bestwert90/ })).toHaveText(/90 kg × 10 · .*120 kg\s*\+12 %/)

  const muscles = page.getByRole('region', { name: 'Muskeln' })
  const sets = muscles.getByRole('list', { name: 'Sätze je Muskelgruppe' })
  for (const text of ['Oberschenkel vorne16', 'Brust12', 'Rücken12', 'Gesäß12', 'Waden0', 'Unterarme0']) await expect(sets.getByRole('listitem').filter({ hasText: new RegExp(`^${text}$`) })).toHaveCount(1)
  await expect(muscles.getByRole('img', { name: /^Vorne: .*Oberschenkel vorne 16 Sätze, Waden 0 Sätze$/ })).toBeVisible()

  // Muskel in der Figur oder in der Liste antippen: die Übungen dazu, auch solche ohne Sätze.
  await muscles.locator('.hit[data-muscle="Brust"]').tap({ position: { x: 12, y: 14 } })
  const chest = muscles.getByRole('region', { name: 'Übungen für Brust' })
  await expect(chest.getByRole('listitem')).toHaveText([/^Brustpresse\s*6 Sätze$/, /^Schrägbankdrücken Maschine\s*6 Sätze$/])
  await expect(sets.getByRole('button', { name: /^Brust/ })).toHaveAttribute('aria-pressed', 'true')
  await sets.getByRole('button', { name: /^Waden/ }).tap()
  await expect(chest).toHaveCount(0)
  await expect(muscles.getByRole('region', { name: 'Übungen für Waden' })).toContainText('Keine deiner Übungen')
  await sets.getByRole('button', { name: /^Oberschenkel vorne/ }).tap()
  const thighs = muscles.getByRole('region', { name: 'Übungen für Oberschenkel vorne' })
  await expect(thighs.getByRole('listitem').last()).toHaveText(/^Hackenschmidt\s*0 Sätze$/)
  await expect(strength.locator('polyline')).toHaveCount(13)

  const volume = page.getByRole('region', { name: 'Volumen' })
  await expect(volume.getByRole('img', { name: /^Volumen je Woche: / })).toBeVisible()
  await volume.getByRole('button', { name: 'Je Training' }).tap()
  // 3 × 12 × 70 kg und 14 Sätze × 12 × 35 kg
  await expect(volume).toContainText('8.400 kg')
  await expect(volume).toContainText('Plan B')
  await expectFits(page)
  await shot('Fortschritt')

  // Am Desktop: Liste neben der Figur, meiste Sätze zuerst. Der Mauszeiger hebt beide Seiten hervor.
  await page.setViewportSize({ width: 1280, height: 900 })
  await expect(sets.getByRole('listitem').first()).toHaveText(/^Oberschenkel vorne\s*16$/)
  const [figure, beside] = [await muscles.locator('.map').boundingBox(), await sets.boundingBox()]
  expect(beside!.x).toBeGreaterThan(figure!.x + figure!.width)
  await sets.getByRole('button', { name: /^Brust/ }).hover()
  await expect(muscles.locator('.muscle.hovered')).toHaveCount(1)
  await muscles.locator('.hit[data-muscle="Brust"]').hover({ position: { x: 12, y: 14 } })
  await expect(muscles.locator('.tip')).toHaveText('Brust12 Sätze')
  await expect(sets.locator('button.hovered')).toHaveText(/^Brust\s*12$/)
  await page.setViewportSize({ width: 393, height: 852 })

  await strength.getByRole('link', { name: /^Beinpresse\s*Bestwert\s*90/ }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Kraftverlauf')
  const course = page.getByRole('region', { name: 'Beinpresse' })
  await expect(course).toContainText('120 kg')
  await expect(course.getByRole('img', { name: /von 106,7 kg auf 120 kg, Bestwert 120 kg, 2 Trainings$/ })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Ansichten' }).getByRole('link', { name: 'Fortschritt' })).toHaveAttribute('aria-current', 'page')
  await expectFits(page)
  // Das Diagramm folgt der Breite, und die Werte stehen rechts.
  const right = async (selector: string) => course.locator(selector).first().evaluate((e) => e.getBoundingClientRect().right)
  await expect.poll(async () => Math.abs((await right('svg')) - (await right('.rows')))).toBeLessThan(1)
  expect(Math.abs((await right('.value')) - (await right('.rows')))).toBeLessThan(1)
  await shot('Kraftverlauf')
  await page.reload()
  const list = page.getByRole('region', { name: 'Bester Satz je Training' })
  await expect(list.getByRole('listitem')).toHaveCount(2)
  await page.getByRole('link', { name: 'Zurück' }).tap()
  await expect(strength).toBeVisible()
  await page.goBack()
  await list.getByRole('button').first().tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Plan A')

  await page.goto('/')
  await expect(page.getByRole('region', { name: 'Kraft' }).getByRole('listitem')).toHaveCount(3)
  await expect(page.getByRole('region', { name: 'Muskeln' })).toContainText('Am meisten: Oberschenkel vorne (16)')
  await expect(page.getByRole('region', { name: 'Muskeln' })).toContainText('Untrainiert: Unterarme, Waden')
  await expect(page.getByRole('region', { name: 'Körpergewicht' })).toContainText(/Trend: −.* kg pro Woche/)
  await expectFits(page)
  await shot('Uebersicht')
  await page.goto('/koerper')
  await expect(page.getByRole('region', { name: 'Wochendurchschnitt' })).toContainText(/Trend: −.* kg pro Woche/)
  await shot('Koerper')
  expect(errors).toEqual([])
  await page.context().close()
})

test('Kraftverlauf: unbekannte Übung und fehlende Verbindung', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Verlauf')
  await page.goto('/kraft/00000000-0000-4000-8000-000000000001')
  await expect(page.getByRole('alert').filter({ hasText: /./ })).toBeVisible()
  await page.route('**/api/progress', (route) => route.abort())
  await page.goto('/fortschritt')
  await expect(page.getByRole('alert').filter({ hasText: 'nicht erreichbar' })).toBeVisible()
  await page.unroute('**/api/progress')
  await page.getByRole('button', { name: 'Erneut versuchen' }).tap()
  await expect(page.getByText('Nach deinem ersten Training')).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: /./ })).toHaveCount(0)
  await page.context().close()
})
