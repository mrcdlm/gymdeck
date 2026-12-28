import { expect, type Page, test } from '@playwright/test'
import { expectFits, newUser } from './helpers'

// Alle Werte sind erfunden.

function watch(page: Page) {
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  return errors
}

test('Ausdauer eintragen, ändern und löschen', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Ausdauer')
  const errors = watch(page)
  await page.goto('/ausdauer')
  await expect(page.getByText('Noch nichts eingetragen.')).toBeVisible()
  await page.getByRole('button', { name: 'Einheit eintragen' }).tap()
  const form = page.getByRole('form', { name: 'Neue Einheit' })
  await form.getByLabel('Datum').fill('2026-01-05')
  await form.getByRole('button', { name: 'Speichern' }).tap()
  await expect(form.getByRole('alert')).toHaveText('Dauer oder Strecke fehlt.')
  expect(errors.splice(0)).toEqual([expect.stringContaining('422')]) // die Ablehnung war gewollt
  await expectFits(page)

  await form.getByLabel('Beginn').fill('18:30')
  await form.getByLabel('Min.').fill('30')
  await form.getByLabel('Strecke in km').fill('5,2')
  await form.getByLabel('Puls im Schnitt').fill('140')
  await form.getByLabel('Notiz').fill('am Kanal')
  await form.getByRole('button', { name: 'Speichern' }).tap()
  const rows = page.getByRole('region', { name: 'Bisherige Einheiten' }).getByRole('listitem')
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText('Laufen')
  await expect(rows).toContainText('05.01.2026, 18:30 Uhr')
  await expect(rows).toContainText('30:00 min · 5:46 min/km · Puls Ø 140')

  // Ändern: andere Art, anderes Tempo. Der Rest bleibt stehen.
  await page.getByRole('button', { name: /^Laufen vom .* ändern$/ }).tap()
  const edit = page.getByRole('form', { name: 'Einheit ändern' })
  await expect(edit.getByLabel('Strecke in km')).toHaveValue('5,2')
  await expectFits(page)
  await edit.getByLabel('Art').selectOption({ label: 'Rad' })
  await edit.getByLabel('Std.').fill('1')
  await edit.getByLabel('Strecke in km').fill('30')
  await edit.getByRole('button', { name: 'Speichern' }).tap()
  await expect(rows).toContainText('1:30:00 h · 20 km/h')
  await expect(rows).toContainText('30 km')
  await expect(rows).toContainText('am Kanal')

  // Geräte im Studio sind eigene Arten.
  await page.reload()
  await page.getByRole('button', { name: /^Rad vom .* ändern$/ }).tap()
  await edit.getByLabel('Art').selectOption({ label: 'Crosstrainer' })
  await edit.getByRole('button', { name: 'Speichern' }).tap()
  await page.getByRole('button', { name: /^Crosstrainer vom .* ändern$/ }).tap()
  await edit.getByRole('button', { name: 'Löschen' }).tap()
  await edit.getByRole('button', { name: 'Wirklich löschen' }).tap()
  await expect(page.getByText('Noch nichts eingetragen.')).toBeVisible()
  expect(errors).toEqual([])
  await page.context().close()
})

test('Viele Einheiten kommen in Seiten', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Seiten')
  for (let i = 1; i <= 25; i++) {
    const id = await page.evaluate(() => crypto.randomUUID())
    const response = await page.request.put(`/api/cardio/${id}`, { data: { type: 'run', date: `2026-01-${String(i).padStart(2, '0')}`, durationS: 1800 } })
    expect(response.status()).toBe(204)
  }
  await page.goto('/ausdauer')
  const rows = page.getByRole('region', { name: 'Bisherige Einheiten' }).getByRole('listitem')
  await expect(rows).toHaveCount(20)
  await page.getByRole('button', { name: 'Ältere laden' }).tap()
  await expect(rows).toHaveCount(25)
  await expect(page.getByRole('button', { name: 'Ältere laden' })).toHaveCount(0)
  await page.context().close()
})

test('Körpergewicht: ein Wert am Tag, Durchschnitt je Woche', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Gewicht')
  const errors = watch(page)
  await page.goto('/koerper')
  await expect(page.getByText('Noch nichts eingetragen.')).toBeVisible()
  const enter = async (day: string, kg: string) => {
    await page.getByLabel('Gewicht in kg').fill(kg)
    await page.getByLabel('Tag').fill(day)
    await page.getByRole('button', { name: 'Speichern' }).tap()
  }
  await enter('2026-01-05', 'schwer')
  await expect(page.getByRole('alert').filter({ hasText: '80,5' })).toBeVisible()
  await enter('2026-01-05', '81')
  // Danach steht der letzte Wert schon da, meistens genügt ein Tipp auf − oder +.
  await expect(page.getByLabel('Gewicht in kg')).toHaveValue('81,0')
  await page.getByRole('button', { name: '0,1 kg weniger' }).tap()
  await page.getByRole('button', { name: '0,1 kg weniger' }).tap()
  await page.getByRole('button', { name: '0,1 kg mehr' }).tap()
  await expect(page.getByLabel('Gewicht in kg')).toHaveValue('80,9')
  await enter('2026-01-11', '80,0')
  await expect(page.getByRole('region', { name: 'Wochendurchschnitt' })).toContainText('80,5 kg')
  await enter('2026-01-12', '79.8')
  const mean = page.getByRole('region', { name: 'Wochendurchschnitt' })
  await expect(mean).toContainText('79,8 kg')
  await expect(mean).toContainText('Woche ab 12.01. · −0,7 kg')

  // Ein zweiter Wert am selben Tag ersetzt den ersten, vorher steht da ein Hinweis.
  await page.getByLabel('Tag').fill('2026-01-12')
  await expect(page.getByText('stehen schon 79,8 kg da')).toBeVisible()
  await expect(page.getByLabel('Gewicht in kg')).toHaveValue('79,8')
  await enter('2026-01-12', '80,1')
  await expect(mean).toContainText('80,1 kg')
  const weeks = page.getByRole('region', { name: 'Alle Werte' })
  await weeks.getByText('Woche ab 05.01.2026').tap()
  await expect(weeks.getByRole('listitem')).toHaveCount(3)
  await expectFits(page)
  // Antippen holt den Tag ins Formular, erst dort lässt er sich löschen.
  await weeks.getByRole('button', { name: /12\.01\.2026 ändern$/ }).tap()
  await expect(page.getByLabel('Gewicht in kg')).toHaveValue('80,1')
  await page.getByRole('button', { name: 'Löschen' }).tap()
  await page.getByRole('button', { name: 'Wirklich löschen' }).tap()
  await expect(mean).toContainText('80,5 kg')
  expect(errors).toEqual([])
  await page.context().close()
})

test('Alles zusammen importieren, zweimal ohne Dubletten', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Gemischt')
  const errors = watch(page)
  const file = {
    format: 'gymdeck',
    version: 1,
    workouts: [{ date: '2026-01-05', exercises: [{ name: 'Rudern', sets: [{ kg: 40, reps: 10 }] }] }],
    cardio: [{ date: '2026-01-06', type: 'swim', duration_min: 25, distance_km: 0.8 }],
    body_weight: [{ date: '2026-01-05', kg: 80.4 }],
  }
  const upload = () => page.getByLabel('Datei', { exact: true }).setInputFiles({ name: 'alles.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(file)) })
  await page.goto('/daten')
  await upload()
  const preview = page.getByRole('region', { name: 'Vorschau' })
  await expect(preview).toContainText('Schwimmen · 800 m · 25:00 min')
  await expect(preview).toContainText('Körpergewicht · 80,4 kg')
  await expectFits(page)
  await preview.getByRole('button', { name: '3 Einträge übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toHaveText('Übernommen: 1 Training, 1 Ausdauereinheit, 1 Gewicht, 1 Übung.')
  await upload()
  await expect(preview).toContainText('3 Einträge sind schon vorhanden')
  await expect(preview.getByRole('button', { name: 'Nichts zu übernehmen' })).toBeDisabled()

  await page.goto('/ausdauer')
  await expect(page.getByRole('region', { name: 'Bisherige Einheiten' }).getByRole('listitem')).toContainText('25:00 min · 3:08 min/100 m')
  await page.goto('/koerper')
  await expect(page.getByRole('region', { name: 'Wochendurchschnitt' })).toContainText('80,4 kg')
  expect(errors).toEqual([])
  await page.context().close()
})

test('Ohne Verbindung steht da, woran es liegt', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Getrennt')
  await page.route('**/api/cardio*', (route) => route.abort())
  await page.goto('/ausdauer')
  await expect(page.getByRole('alert').filter({ hasText: 'nicht erreichbar' })).toBeVisible()
  await page.unroute('**/api/cardio*')
  await page.getByRole('button', { name: 'Erneut versuchen' }).tap()
  await expect(page.getByText('Noch nichts eingetragen.')).toBeVisible()
  await page.context().close()
})
