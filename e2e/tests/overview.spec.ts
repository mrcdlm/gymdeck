import { expect, type Page, test } from '@playwright/test'
import { expectFits, newUser } from './helpers'

// Alle Werte sind erfunden.
const today = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Berlin' })
const back = (days: number) => new Date(Date.parse(today()) - days * 864e5).toISOString().slice(0, 10)

/** Legt einen Verlauf über den Import an: ein Training und eine Ausdauereinheit heute, dazu Älteres. */
async function fill(page: Page, workouts: string[]) {
  const file = {
    format: 'gymdeck',
    version: 1,
    workouts: workouts.map((date) => ({ date, program_day: 'Plan A', exercises: [{ name: 'Beinpresse', sets: [{ kg: 80, reps: 12 }, { kg: 80, reps: 10 }] }] })),
    cardio: [{ date: today(), type: 'bike', duration_min: 45, distance_km: 15.5 }],
    body_weight: [0, 1, 7, 8, 14].map((n, i) => ({ date: back(n), kg: 80 + i / 2 })),
  }
  await page.goto('/daten')
  await page.getByLabel('Datei', { exact: true }).setInputFiles({ name: 'x.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(file)) })
  await page.getByRole('region', { name: 'Vorschau' }).getByRole('button', { name: /übernehmen$/ }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toContainText('Übernommen')
}

test('Übersicht: was ansteht, die Woche, das Gewicht und schnelles Eintragen', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Start')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  const week = page.getByRole('region', { name: 'Diese Woche' })
  await expect(week).toContainText('Noch nichts eingetragen')
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await expect(page.getByRole('region', { name: 'Nächstes Training' })).toContainText('6 Übungen')
  await fill(page, [today()])

  await page.goto('/')
  await expect(page.getByRole('region', { name: 'Nächstes Training' })).toContainText('7 Übungen · zuletzt trainiert')
  await expect(week).toContainText('1× Gym · 1× Ausdauer')
  await expect(week.getByRole('listitem', { name: /: Gym und Ausdauer$/ })).toHaveCount(1)
  const weight = page.getByRole('region', { name: 'Körpergewicht' })
  await expect(weight).toContainText('zur Woche davor')
  await expect(weight.getByRole('img', { name: /^Gewichtsverlauf seit/ })).toBeVisible()
  await expectFits(page)

  // Am Desktop stehen zusätzlich die Ziele in der Kachel, und das Dock ist eine Menüzeile oben.
  const goals = page.getByRole('list', { name: 'Ziele' })
  const dock = page.getByRole('navigation', { name: 'Ansichten' })
  await expect(goals).toHaveCount(0)
  const phone = page.viewportSize()!
  await page.setViewportSize({ width: 1280, height: 900 })
  await expect(goals.getByRole('listitem')).toHaveCount(6)
  await expect(page.getByRole('region', { name: 'Nächstes Training' })).toContainText('und 1 weitere')
  expect((await dock.boundingBox())!.y).toBeLessThan(40)
  await expect(page.getByRole('link', { name: 'Einstellungen' })).toHaveCount(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(1280)
  await page.setViewportSize(phone)
  await expect(goals).toHaveCount(0)

  await page.getByRole('button', { name: 'Ausdauer' }).tap()
  await expect(page.getByRole('form', { name: 'Neue Einheit' })).toBeVisible()
  await page.getByRole('navigation', { name: 'Ansichten' }).getByRole('link', { name: 'Übersicht' }).tap()
  await page.getByRole('button', { name: 'Gewicht' }).tap()
  await expect(page.getByLabel('Gewicht in kg')).toBeVisible()
  // Nur einmal: Beim nächsten Besuch ist das Formular wieder zu.
  await page.getByRole('navigation', { name: 'Ansichten' }).getByRole('link', { name: 'Ausdauer' }).tap()
  await expect(page.getByRole('button', { name: 'Einheit eintragen' })).toBeEnabled()
  await expect(page.getByRole('form')).toHaveCount(0)
  expect(errors).toEqual([])
  await page.context().close()
})

test('Kalender: blättern, Tag wählen, Einheiten öffnen', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Kalender')
  // 21 Trainings, damit das älteste nicht mehr auf dem Gerät liegt.
  await fill(page, ['2025-03-03', ...Array.from({ length: 20 }, (_, i) => `2025-05-${String(i + 1).padStart(2, '0')}`)])
  await page.goto('/fortschritt')
  await page.getByRole('navigation', { name: 'Fortschritt' }).getByRole('link', { name: 'Kalender' }).tap()
  const entries = page.getByRole('region', { name: /^Einheiten im / })
  await expect(entries).toContainText('1× Ausdauer · 1 aktiver Tag')
  await expect(page.getByRole('button', { name: 'Nächster Monat' })).toBeDisabled()
  await expectFits(page)
  await entries.getByRole('button', { name: /^Rad vom / }).tap()
  await expect(page.getByRole('form', { name: 'Einheit ändern' }).getByLabel('Strecke in km')).toHaveValue('15,5')
  await page.goBack()

  await expect(entries).toContainText('1 aktiver Tag')
  const month = page.getByRole('heading', { name: 'März 2025' })
  while (!(await month.isVisible())) await page.getByRole('button', { name: 'Voriger Monat' }).tap()
  await expect(entries.getByRole('listitem')).toHaveCount(1)
  await page.getByRole('button', { name: 'Mo., 03.03.2025: Gym', exact: true }).tap()
  const day = page.getByRole('region', { name: 'Mo., 03.03.2025' })
  await expect(day).toContainText('2 Sätze')
  await day.getByRole('button', { name: /öffnen$/ }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Plan A')
  await page.context().close()
})
