import { readFile } from 'node:fs/promises'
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
