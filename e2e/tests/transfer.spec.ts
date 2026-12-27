import { readFile } from 'node:fs/promises'
import { deflateRawSync } from 'node:zlib'
import { expect, type Page, test } from '@playwright/test'
import { expectFits, newUser } from './helpers'

const upload = (page: Page, name: string, text: string) => page.getByLabel('Datei', { exact: true }).setInputFiles({ name, mimeType: 'text/plain', buffer: Buffer.from(text) })

const csv = `date;program_day;exercise;set;kg;reps;warmup
05.01.2026;Plan A;Beinpresse;1;40;15;ja
05.01.2026;Plan A;Beinpresse;2;77,5;12;
05.01.2026;Plan A;Kabelzug;1;20;10;
07.01.2026;Plan B;Rudern sitzend;1;45;9;
`

async function openData(page: Page) {
  await page.goto('/einstellungen')
  await page.getByRole('link', { name: 'Export und Import' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Export und Import')
}

test('Import mit Vorschau, danach Export und Wiederherstellen', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Import')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  await page.goto('/training')
  await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
  await expect(page.getByRole('button', { name: 'Plan A starten' })).toBeVisible()
  await openData(page)

  // Fehler stehen mit Zeile da, und es gibt nichts zu übernehmen.
  await upload(page, 'kaputt.csv', csv.replace(';9;', ';neun;'))
  await expect(page.getByRole('region', { name: 'Fehler in der Datei' })).toContainText('Zeile 5')
  await expect(page.getByRole('region', { name: 'Vorschau' })).toHaveCount(0)

  // Unbekannte Übung zuordnen, alles übernehmen.
  await upload(page, 'alt.csv', csv)
  const preview = page.getByRole('region', { name: 'Vorschau' })
  await expect(page.getByRole('region', { name: 'Fehler in der Datei' })).toHaveCount(0)
  await page.getByLabel('Kabelzug').selectOption({ label: 'Latzug' })
  await expectFits(page)
  const all = preview.getByRole('group', { name: 'Neu' }).getByRole('checkbox', { name: /^Neu/ })
  await expect(all).toBeChecked()
  await preview.getByLabel(/07\.01\.2026/).uncheck()
  await expect(all).not.toBeChecked()
  await expect(preview.getByRole('button', { name: '1 Training übernehmen' })).toBeVisible()
  await all.check()
  await preview.getByRole('button', { name: '2 Trainings übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toHaveText('Übernommen: 2 Trainings.')

  // Zweimal importieren ergibt keine Dubletten, und die Zuordnung ist noch bekannt.
  await upload(page, 'alt.csv', csv)
  await expect(page.getByLabel('Kabelzug').locator('option:checked')).toHaveText('Latzug')
  await expect(preview).toContainText('2 Trainings sind schon vorhanden')
  await expect(preview.getByRole('button', { name: 'Nichts zu übernehmen' })).toBeDisabled()

  // Die Trainings zählen sofort: nächste Einheit, Ziel und letztes Mal.
  await page.goto('/training')
  await expect(page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('listitem')).toHaveCount(2)
  await page.getByRole('button', { name: 'Plan A starten' }).tap()
  await expect(page.getByRole('region', { name: 'Letztes Mal' })).toContainText('77,5 × 12')
  await page.getByRole('button', { name: 'Übungen' }).tap()
  await page.getByRole('button', { name: 'Training verwerfen' }).tap()
  await page.getByRole('button', { name: 'Wirklich löschen' }).tap()

  // Export, ein Training löschen, aus dem Export zurückholen.
  await openData(page)
  const waiting = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Alles als JSON' }).tap()
  const download = await waiting
  expect(download.suggestedFilename()).toMatch(/^gymdeck-\d{4}-\d\d-\d\d\.json$/)
  const text = await readFile(await download.path(), 'utf8')
  const backup = JSON.parse(text) as { workouts: { id: string; date: string }[] }
  expect(backup.workouts.map((w) => w.date)).toEqual(['2026-01-05', '2026-01-07'])

  await page.goto('/training')
  await page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('button', { name: /07\.01/ }).tap()
  await page.getByRole('button', { name: /löschen|verwerfen/ }).tap()
  await page.getByRole('button', { name: 'Wirklich löschen' }).tap()
  await expect(page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('listitem')).toHaveCount(1)
  await openData(page)
  await upload(page, 'gymdeck.json', text)
  const deleted = preview.getByRole('group', { name: 'Gelöscht' }).getByRole('checkbox', { name: /^Gelöscht/ })
  await expect(deleted).not.toBeChecked()
  await deleted.check()
  await preview.getByRole('button', { name: '1 Training übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toHaveText('Übernommen: 1 Training.')
  await page.goto('/training')
  await expect(page.getByRole('region', { name: 'Bisherige Trainings' }).getByRole('listitem')).toHaveCount(2)

  expect(errors).toEqual([])
  await page.context().close()
})

test('Export am iPhone geht über das Teilen-Menü', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Teilen')
  await page.addInitScript(() => {
    const shared: string[] = []
    Object.assign(window, { shared })
    Object.defineProperty(navigator, 'canShare', { value: () => true })
    Object.defineProperty(navigator, 'share', { value: async (d: ShareData) => void shared.push(...d.files!.map((f) => `${f.name} ${f.type}`)) })
  })
  await openData(page)
  await page.getByRole('button', { name: 'Trainings als CSV' }).tap()
  const save = page.getByRole('button', { name: /^gymdeck-trainings-.*\.csv sichern$/ })
  await save.tap()
  await expect(save).toHaveCount(0)
  expect(await page.evaluate(() => (window as unknown as { shared: string[] }).shared)).toEqual([expect.stringMatching(/^gymdeck-trainings-[\d-]+\.csv text\/csv$/)])
  await page.context().close()
})

/** ZIP mit einer Datei, wie iOS sie schreibt. */
function zip(name: string, text: string): Buffer {
  const [data, title] = [deflateRawSync(text), Buffer.from(name)]
  const [local, central, end] = [Buffer.alloc(30), Buffer.alloc(46), Buffer.alloc(22)]
  local.writeUInt32LE(0x04034b50, 0)
  local.writeUInt16LE(title.length, 26)
  central.writeUInt32LE(0x02014b50, 0)
  central.writeUInt16LE(8, 10)
  central.writeUInt32LE(data.length, 20)
  central.writeUInt32LE(Buffer.byteLength(text), 24)
  central.writeUInt16LE(title.length, 28)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt32LE(46 + title.length, 12)
  end.writeUInt32LE(30 + title.length + data.length, 16)
  return Buffer.concat([local, title, data, central, title, end])
}

test('Apple Health: ZIP auf dem Gerät lesen und übernehmen', async ({ browser, page: admin }, info) => {
  const page = await newUser(browser, admin, info, 'Health')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  const sent: string[] = []
  page.on('request', (r) => r.url().includes('/api/import') && sent.push(r.postData() ?? ''))
  const ago = (days: number) => new Date(Date.now() - days * 864e5).toISOString().slice(0, 10)
  const workout = (type: string, day: string, inner = '') =>
    `<Workout workoutActivityType="HKWorkoutActivityType${type}" duration="30" durationUnit="min" startDate="${day} 10:00:00 +0100" endDate="${day} 10:30:00 +0100">${inner}</Workout>`
  const stats = '<WorkoutStatistics type="HKQuantityTypeIdentifierHeartRate" average="141.2" maximum="165" unit="count/min"/><WorkoutStatistics type="HKQuantityTypeIdentifierDistanceWalkingRunning" sum="5" unit="km"/>'
  const heart = `<Record type="HKQuantityTypeIdentifierHeartRate" unit="count/min" startDate="${ago(3)} 10:00:00 +0100" value="61"/>`
  const file = zip(
    'apple_health_export/Export.xml',
    `<?xml version="1.0"?><HealthData locale="de_DE">${heart.repeat(20_000)}<Record type="HKQuantityTypeIdentifierBodyMass" unit="kg" startDate="${ago(2)} 07:00:00 +0100" value="80.4"/>
    ${workout('Running', ago(3), stats)}${workout('Walking', ago(2))}${workout('TraditionalStrengthTraining', ago(2))}${workout('Cycling', ago(400))}</HealthData>`,
  )
  const choose = () => page.getByLabel('Datei', { exact: true }).setInputFiles({ name: 'Export.zip', mimeType: 'application/zip', buffer: file })

  await openData(page)
  await page.getByText('So exportierst du aus Apple Health').tap()
  await expect(page.getByText('Alle Gesundheitsdaten exportieren')).toBeVisible()
  await choose()
  const preview = page.getByRole('region', { name: 'Vorschau' })
  await expect(preview).toContainText('Gehen')
  await expect(preview).toContainText('5 km')
  await expect(preview.getByRole('button', { name: '2 Ausdauereinheiten übernehmen' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Apple Health' })).toContainText('1 × Krafttraining')
  await expectFits(page)

  // Früheres kommt dazu, wenn man das Datum ändert.
  await page.getByLabel('Übernehmen ab').fill(ago(500))
  await preview.getByRole('button', { name: '3 Ausdauereinheiten übernehmen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toHaveText('Übernommen: 3 Ausdauereinheiten.')
  // Alles andere bleibt auf dem Gerät.
  expect(sent.join()).not.toMatch(/HeartRate|StrengthTraining|BodyMass|80\.4/)

  await choose()
  // Es gilt wieder der übliche Zeitraum, die alte Radtour fehlt.
  await expect(preview).toContainText('2 Ausdauereinheiten sind schon vorhanden')
  await expect(preview.getByRole('button', { name: 'Nichts zu übernehmen' })).toBeDisabled()

  await page.goto('/ausdauer')
  await expect(page.getByRole('region', { name: 'Bisherige Einheiten' })).toContainText('Puls\u00a0Ø\u00a0141')
  expect(errors).toEqual([])
  await page.context().close()
})
