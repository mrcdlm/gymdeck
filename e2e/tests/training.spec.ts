import { expect, type Page, test } from '@playwright/test'
import { expectFits, newUser } from './helpers'

const title = (page: Page) => page.getByRole('heading', { level: 1 })
const waiting = (page: Page) => page.getByText(/nur auf diesem Gerät|gespeichert/)

/** Erledigt den nächsten Satz, auf Wunsch mit eigenem Gewicht und eigener Zahl. */
async function set(page: Page, kg?: string, value?: string) {
  if (kg !== undefined) await page.getByLabel('kg nächster Satz').fill(kg)
  if (value !== undefined) await page.getByLabel('Wdh nächster Satz').fill(value)
  await page.locator('.active .check').tap()
}

test('Training: Vorlage, Eintragen, Korrigieren, Abschließen, neues Ziel', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Gym')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))

  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await page.getByRole('button', { name: 'Plan A starten' }).tap()
  await expect(title(page)).toHaveText('Beinpresse')
  await expect(page.getByText('Neu', { exact: true })).toBeVisible()
  await expect(page.getByText('Ziel heute: 3 × 8–12')).toBeVisible()

  // Ohne Historie gibt es kein Gewicht zum Übernehmen.
  await set(page)
  await expect(page.getByText('Trag noch das Gewicht ein.')).toBeVisible()
  await page.getByRole('button', { name: 'Aufwärmsatz davor' }).tap()
  await set(page, '40', '15')
  await expect(page.getByRole('region', { name: 'Pause' })).toHaveCount(0)
  await set(page, '77,5', '12')
  await expect(page.getByRole('timer')).toHaveText(/^(2:00|1:5\d)$/)
  await page.getByRole('button', { name: 'Pause um 30 Sekunden' }).tap()
  await expect(page.getByRole('timer')).toHaveText(/^2:[23]\d$/)
  await page.getByRole('button', { name: 'Beenden' }).tap()

  // Das geänderte Gewicht gilt weiter, die Tasten gehen in Stufen.
  await expect(page.getByLabel('kg nächster Satz')).toHaveValue('77,5')
  await page.getByRole('button', { name: '5 kg mehr' }).tap()
  await expect(page.getByLabel('kg nächster Satz')).toHaveValue('82,5')
  await set(page, '80', '11')
  await set(page, undefined, '9')
  await page.getByLabel('kg Satz 1').fill('80')
  await page.getByLabel('kg Satz 1').blur()
  await expect(waiting(page)).toHaveCount(0)

  await page.getByRole('button', { name: 'Weiter: Brustpresse' }).tap()
  await expect(title(page)).toHaveText('Brustpresse')
  await set(page, '40', '12')
  await page.getByRole('button', { name: 'Satz 1 erledigt' }).tap() // doch nicht
  await expect(page.getByLabel('kg Satz 1')).toHaveCount(0)

  // Nach einem Neustart geht es bei der ersten offenen Übung weiter.
  await expect(waiting(page)).toHaveCount(0)
  await page.reload()
  await expect(title(page)).toHaveText('Brustpresse')
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await expect(page.getByRole('region', { name: 'Übungen' })).toContainText('80 × 12, 80 × 11, 80 × 9')
  await page.getByLabel('Notiz').fill('erfunden')
  await page.getByRole('button', { name: 'Training abschließen' }).tap()
  const summary = page.getByRole('region', { name: 'Geschafft!' })
  await expect(summary).toContainText('3 Sätze')
  await expect(summary).toContainText('2.560 kg Volumen')
  await expect(summary).not.toContainText('Bestwert')
  await page.getByRole('button', { name: 'Fertig' }).tap()

  await expect(page.getByRole('button', { name: 'Plan B starten' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Bisherige Trainings' })).toContainText('3 Sätze')
  await page.getByRole('button', { name: 'Plan A', exact: true }).tap()
  await expect(page.getByText('Ziel heute: 80 kg · 12 / 12 / 10')).toBeVisible()
  await expect(page.getByRole('region', { name: 'Letztes Mal' })).toContainText('80 × 9')

  // Der Normalfall ist ein Tipp.
  await set(page)
  await expect(page.getByLabel('kg Satz 1')).toHaveValue('80')
  await expect(page.getByLabel('Wdh Satz 1')).toHaveValue('12')
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await page.getByRole('button', { name: 'Training verwerfen' }).tap()
  await page.getByRole('button', { name: 'Wirklich löschen' }).tap()
  await expect(page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('listitem')).toHaveCount(1)

  expect(errors).toEqual([])
  await page.context().close()
})

test('Supersatz wechselt ohne Pause, „nur heute“ ändert den Plan nicht', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Super')
  await page.goto('/training')
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await page.getByRole('button', { name: 'Plan B', exact: true }).tap()
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await page.getByRole('button', { name: /^Bizepsmaschine/ }).first().tap()
  await expect(page.getByText('Supersatz mit Trizepsmaschine')).toBeVisible()
  await set(page, '20', '15')
  await expect(title(page)).toHaveText('Trizepsmaschine')
  await expect(page.getByRole('timer')).toHaveCount(0)
  await set(page, '25', '15')
  await expect(title(page)).toHaveText('Bizepsmaschine')
  await expect(page.getByRole('timer')).toBeVisible()

  await page.getByText('Nur heute ändern').tap()
  await page.getByRole('button', { name: 'Ein Satz mehr' }).tap()
  await expect(page.locator('.later')).toHaveCount(1)
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await page.getByRole('button', { name: /^Beinstrecker/ }).first().tap()
  await page.getByText('Nur heute ändern').tap()
  await page.getByLabel('Tauschen gegen').selectOption('Hackenschmidt')
  await expect(title(page)).toHaveText('Hackenschmidt')
  await page.getByRole('button', { name: 'Übung weglassen' }).tap()
  await expect(page.getByRole('region', { name: 'Übungen' }).getByRole('listitem')).toHaveCount(6)
  await page.getByRole('button', { name: 'Training abschließen' }).tap()
  await expect(page.getByRole('region', { name: 'Geschafft!' })).toContainText('675 kg Volumen')

  await page.goto('/plaene')
  await page.getByRole('button', { name: 'Ganzkörper öffnen' }).tap()
  const day = page.getByRole('region', { name: 'Plan B' })
  await expect(day.getByRole('listitem')).toHaveCount(7)
  await expect(day).toContainText('Beinstrecker')
  await page.context().close()
})

test('Plan und Übungen bearbeiten', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Plan')
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await expect(page.getByRole('button', { name: 'Plan A starten' })).toBeVisible()
  await page.goto('/plaene')

  const exercises = page.getByRole('region', { name: 'Übungen' })
  await exercises.getByRole('button', { name: 'Neue Übung' }).tap()
  await exercises.getByLabel('Name').fill('beinpresse')
  await exercises.getByRole('button', { name: 'Speichern' }).tap()
  await expect(exercises.getByRole('alert')).toContainText('gibt es schon')
  await exercises.getByLabel('Name').fill('Wadenheben')
  await exercises.getByLabel('Gewichtsstufe in kg').fill('2,5')
  await exercises.getByLabel('Waden', { exact: true }).check()
  await exercises.getByRole('button', { name: 'Speichern' }).tap()
  await expect(exercises.getByRole('listitem').filter({ hasText: 'Wadenheben' })).toContainText('Waden')
  await exercises.getByRole('button', { name: 'Beinpresse ändern', exact: true }).tap()
  await exercises.getByRole('button', { name: 'Löschen' }).tap()
  await expect(exercises.getByRole('alert')).toContainText('steht noch in einem Plan')

  await page.getByRole('button', { name: 'Ganzkörper öffnen' }).tap()
  const day = page.getByRole('region', { name: 'Plan A' })
  await day.getByLabel('Übung hinzufügen').selectOption('Wadenheben')
  await day.getByLabel('Sätze').fill('4')
  await day.getByLabel('Wdh von').fill('20')
  await day.getByRole('button', { name: 'Nach oben' }).first().tap()
  await page.getByRole('button', { name: 'Speichern' }).tap()
  await expect(page.getByRole('alert')).toHaveText('Wadenheben: Die Untergrenze liegt über der Obergrenze.')
  await day.getByLabel('bis').fill('25')
  await day.getByRole('checkbox', { name: /^Supersatz mit/ }).check()
  await page.screenshot({ path: `test-results/${info.project.name}-Plan.png`, fullPage: true })

  // Der Entwurf übersteht einen Wechsel der Ansicht.
  await page.getByRole('navigation', { name: 'Ansichten' }).getByRole('link', { name: 'Training' }).tap()
  await page.goBack()
  await page.getByRole('button', { name: 'Speichern' }).tap()
  await expect(page.getByRole('region', { name: 'Programme' })).toBeVisible()
  await page.reload()
  await page.getByRole('navigation', { name: 'Ansichten' }).getByRole('link', { name: 'Training' }).tap()
  const goals = page.getByRole('region', { name: 'Nächstes Training' }).getByRole('listitem')
  await expect(goals).toHaveCount(7)
  await expect(goals.nth(5)).toHaveText(/Wadenheben\s*Neu\s*4 × 20–25/)
  await page.context().close()
})

test('Programme: öffnen, kopieren, aktivieren, löschen', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Programme')
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await expect(page.getByRole('button', { name: 'Plan A starten' })).toBeVisible()
  await page.goto('/plaene')
  const programs = page.getByRole('region', { name: 'Programme' })
  await expect(programs.getByRole('listitem')).toHaveText(/Ganzkörper\s*Plan A, Plan B\s*Aktiv/)
  await expectFits(page)
  await page.setViewportSize({ width: 393, height: 852 })
  await page.screenshot({ path: `test-results/${info.project.name}-Programme.png` })

  await programs.getByRole('button', { name: 'Ganzkörper öffnen' }).tap()
  const manage = page.getByRole('region', { name: 'Programm verwalten' })
  await expect(manage.getByRole('button', { name: 'Aktivieren' })).toHaveCount(0)
  await expectFits(page)
  await manage.getByRole('button', { name: 'Programm kopieren' }).tap()
  await expect(page.getByLabel('Name des Programms')).toHaveValue('Ganzkörper (Kopie)')
  await expect(manage).toHaveCount(0) // noch nicht gespeichert
  await page.getByRole('button', { name: 'Speichern' }).tap()
  await expect(programs.getByRole('listitem')).toHaveCount(2)

  await programs.getByRole('button', { name: 'Ganzkörper (Kopie) öffnen' }).tap()
  await manage.getByRole('button', { name: 'Aktivieren' }).tap()
  await expect(manage.getByRole('button', { name: 'Aktivieren' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Verwerfen' }).tap()
  await expect(programs.getByRole('listitem').filter({ hasText: 'Aktiv' })).toContainText('Ganzkörper (Kopie)')
  await programs.getByRole('button', { name: 'Ganzkörper öffnen' }).tap()
  await manage.getByRole('button', { name: 'Programm löschen' }).tap()
  await manage.getByRole('button', { name: 'Wirklich löschen' }).tap()
  await expect(programs.getByRole('listitem')).toHaveCount(1)
  await page.context().close()
})

test('Bildschirme fürs Training passen aufs iPhone', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Breite')
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await expect(page.getByRole('button', { name: 'Plan A starten' })).toBeVisible()
  const check = async () => {
    await expectFits(page)
    await page.setViewportSize({ width: 393, height: 852 })
  }
  await check()
  await page.screenshot({ path: `test-results/${info.project.name}-Start.png`, fullPage: true })
  await page.goto('/plaene')
  await page.getByRole('button', { name: 'Ganzkörper öffnen' }).tap()
  await page.getByRole('button', { name: 'Beinpresse Füße tief ändern' }).tap()
  await check()
  await page.goto('/training')
  await expect(page.getByRole('button', { name: 'Plan A starten' })).toBeVisible()
  await check()
  await page.getByRole('button', { name: 'Plan B', exact: true }).tap()
  await set(page, '102,5', '12')
  await expect(page.getByRole('timer')).toBeVisible()
  await check()
  await page.screenshot({ path: `test-results/${info.project.name}-Satz.png` })
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await check()
  await page.screenshot({ path: `test-results/${info.project.name}-Liste.png`, fullPage: true })
  await page.context().close()
})

test('altes Training nachladen und korrigieren', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Alt')
  const exerciseId = crypto.randomUUID()
  await page.request.put(`/api/exercises/${exerciseId}`, { data: { name: 'Testgerät', kind: 'weight', stepG: 5000, muscles: [], archived: false } })
  for (let day = 1; day <= 22; day++) {
    const plan = { exerciseId, sets: 1, min: 8, max: 12, restS: 60, superset: 0, note: '' }
    const done = [{ id: crypto.randomUUID(), weightG: 50_000, value: 10, warmup: false, deleted: false, changedAt: 1 }]
    const response = await page.request.put(`/api/workouts/${crypto.randomUUID()}`, {
      data: {
        dayId: '', dayName: `Tag ${day}`, date: `2026-01-${String(day).padStart(2, '0')}`, startedAt: null, endedAt: null, note: '', deleted: false, changedAt: 1,
        exercises: [{ id: crypto.randomUUID(), ...plan, removed: false, changedAt: 1, done }],
      },
    })
    expect(response.status()).toBe(204)
  }
  await page.goto('/training')
  const rows = page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('listitem')
  await expect(rows).toHaveCount(20)
  await page.getByRole('button', { name: 'Ältere laden' }).tap()
  await expect(rows).toHaveCount(22)
  await rows.last().getByRole('button').tap()
  await expect(title(page)).toHaveText('Tag 1')
  await page.getByRole('button', { name: /^Testgerät/ }).tap()
  await page.getByLabel('kg Satz 1').fill('52,5')
  await page.getByLabel('kg Satz 1').blur()
  await expect(waiting(page)).toHaveCount(0)
  await page.getByRole('button', { name: 'Fertig' }).tap()
  // Auch nach dem Abgleich bleibt es in der Liste.
  await page.evaluate(() => dispatchEvent(new Event('online')))
  await expect
    .poll(async () => (await (await page.request.get('/api/workouts?offset=20')).json())[1].exercises[0].done[0].weightG)
    .toBe(52_500)
  await expect(rows).toHaveCount(22)
  await expect(rows.last()).toContainText('Tag 1')
  await page.context().close()
})

test('Einstellungen, Stillstand und Abschluss mit Bestwerten', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Bestwert')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  // Bilder zum Ansehen: BILDER=1 npx playwright test training
  const shot = async (name: string) => {
    await page.setViewportSize({ width: 393, height: 852 })
    if (!process.env.BILDER) return
    await page.waitForTimeout(400)
    await page.screenshot({ path: `test-results/${info.project.name}-${name}.png`, fullPage: true })
    errors.length = 0 // Bilder lösen in WebKit eine CSP-Meldung von Playwright aus
  }

  // Viermal dasselbe an der Beinpresse, an der Brustpresse geht es voran.
  await page.request.post('/api/programs/template')
  const { programs } = await (await page.request.get('/api/training')).json()
  const day = programs[0].days[0]
  for (let i = 0; i < 4; i++) {
    const exercises = [0, 1].map((n) => {
      const { id: _, ...plan } = day.exercises[n]
      const done = [10, 9, 8].map((value) => ({ id: crypto.randomUUID(), weightG: n ? 40_000 : 80_000, value: value + n * i, warmup: false, deleted: false, changedAt: 1 }))
      return { id: crypto.randomUUID(), ...plan, removed: false, changedAt: 1, done }
    })
    const data = { dayId: day.id, dayName: day.name, date: `2026-01-${10 + 2 * i}`, startedAt: null, endedAt: null, note: '', deleted: false, changedAt: 1, exercises }
    expect((await page.request.put(`/api/workouts/${crypto.randomUUID()}`, { data })).status()).toBe(204)
  }

  // In den Plänen angelegt, beim Training sichtbar.
  await page.goto('/plaene')
  const list = page.getByRole('region', { name: 'Übungen' })
  await list.getByRole('button', { name: 'Beinpresse ändern', exact: true }).tap()
  await list.getByRole('button', { name: '+ Eigene' }).tap()
  await list.getByLabel('Wert der Einstellung 1').fill('3')
  await list.getByRole('button', { name: 'Speichern' }).tap()
  await expect(list.getByRole('alert')).toHaveText('Gib jeder Einstellung einen Namen.')
  await list.getByLabel('Name der Einstellung 1').fill('Schlitten')
  await expectFits(page)
  await shot('Einstellungen-Plan')
  await list.getByRole('button', { name: 'Speichern' }).tap()
  await expect(list.getByRole('button', { name: 'Speichern' })).toHaveCount(0)

  await page.goto('/training')
  await page.getByRole('button', { name: 'Plan A', exact: true }).tap()
  await expect(page.getByText('Ziel heute: 70 kg · 3 × 8–12')).toBeVisible()
  await expect(page.getByText('Neu aufbauen')).toBeVisible()
  await expect(page.getByText('Drei Trainings ohne Fortschritt')).toBeVisible()
  const settings = page.getByRole('region', { name: 'Einstellungen' })
  await expect(settings).toHaveText(/Schlitten\s*3/)
  await settings.getByRole('button', { name: 'Einstellungen ändern' }).tap()
  await settings.getByRole('button', { name: '+ Rückenlehne' }).tap()
  await expect(settings.getByLabel('Wert der Einstellung 2')).toBeFocused()
  await settings.getByLabel('Wert der Einstellung 2').fill('flach')
  await expectFits(page)
  await shot('Einstellungen-Aendern')
  await settings.getByRole('button', { name: 'Speichern' }).tap()
  await expect(settings).toHaveText(/Schlitten\s*3\s*Rückenlehne\s*flach/)
  await expectFits(page)
  await shot('Einstellungen')
  for (let n = 0; n < 3; n++) await page.locator('.active .check').tap()

  // Andere Übung: eigene Einstellungen, die selbst gewählten Namen werden vorgeschlagen.
  await page.getByRole('button', { name: 'Weiter: Brustpresse' }).tap()
  await expect(page.getByText('Neu aufbauen')).toHaveCount(0)
  await settings.getByRole('button', { name: /merken/ }).tap()
  await expect(settings.getByRole('button', { name: '+ Schlitten' })).toBeVisible()
  await settings.getByRole('button', { name: 'Abbrechen' }).tap()
  await set(page, '45', '12')
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await page.getByRole('button', { name: 'Training abschließen' }).tap()

  // Beinpresse mit weniger Gewicht ist kein Bestwert, die Brustpresse schon.
  const summary = page.getByRole('region', { name: 'Geschafft!' })
  await expect(summary).toContainText('4 Sätze')
  await expect(summary).toContainText('2.220 kg Volumen')
  // Bestwerte stehen ganz oben.
  await expect(summary.getByRole('listitem').first()).toContainText('Brustpresse')
  await expect(summary.getByRole('listitem').last()).toHaveText(/Letztes Mal.*6 Sätze · 3\.600 kg\s*−1\.380 kg/)
  await expect(summary).toContainText('Neuer Bestwert')
  await expect(summary.getByRole('list', { name: 'Neue Bestwerte' }).getByRole('listitem')).toHaveText(/Brustpresse\s*45 kg × 12\s*63 kg\s*vorher 57,3 kg/)
  await expectFits(page)
  await shot('Abschluss')

  // Eine Korrektur rechnet neu, auch später noch.
  await page.getByRole('button', { name: 'Fertig' }).tap()
  await page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('button').first().tap()
  await page.getByRole('button', { name: /^Brustpresse/ }).tap()
  await page.getByLabel('kg Satz 1').fill('30')
  await page.getByLabel('kg Satz 1').blur()
  await page.getByRole('button', { name: 'Übungen' }).tap()
  const later = page.getByRole('region', { name: 'Auswertung' })
  await expect(later).toContainText('2.040 kg Volumen')
  await expect(later).not.toContainText('Bestwert')
  expect(errors).toEqual([])
  await page.context().close()
})
