import { expect, test } from '@playwright/test'
import { expectFits, newUser, unfold } from './helpers'

test('Apple Health: Schlüssel erzeugen, Workout empfangen, Schlüssel löschen', async ({ browser, page: admin, playwright }, info) => {
  const page = await newUser(browser, admin, info, 'Schluessel')
  const errors: string[] = []
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()))
  page.on('pageerror', (e) => errors.push(e.message))
  await page.goto('/einstellungen')
  await page.getByRole('link', { name: 'Apple Health' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Apple Health')
  const card = page.getByRole('region', { name: 'Automatisch senden' })
  await card.getByRole('button', { name: 'Schlüssel erzeugen' }).tap()
  await expect(card.getByText('Noch nichts empfangen')).toBeVisible()
  const address = await card.getByText(/\/api\/ingest\/cardio$/).last().innerText()
  const token = await card.getByText(/^gymdeck_/).innerText()
  await unfold(page, 'Kurzbefehl einrichten')
  await expect(page.getByText('Von selbst senden')).toBeVisible()
  await expectFits(page)

  // Der Kurzbefehl hat keine Sitzung, nur den Schlüssel.
  const phone = await playwright.request.newContext({ ignoreHTTPSErrors: true })
  const send = () =>
    phone.post(address, {
      headers: { Authorization: `Bearer ${token}` },
      data: { type: 'Laufen', start: '2026-01-05T18:30:00+01:00', end: '2026-01-05T19:00:00+01:00', distance_km: '5,2', avg_hr: '141,4', max_hr: '' },
    })
  expect(await (await send()).json()).toMatchObject({ created: 1 })
  expect(await (await send()).json()).toMatchObject({ created: 0, unchanged: 1 })

  await page.goto('/ausdauer')
  const list = page.getByRole('region', { name: 'Bisherige Einheiten' })
  await expect(list).toContainText('5,2 km')
  await expect(list).toContainText('18:30 Uhr')

  // Der Schlüssel ist nicht noch einmal zu sehen.
  await page.goto('/apple-health')
  await expect(card).toContainText('Zuletzt empfangen')
  await expect(card.getByText(/^gymdeck_/)).toHaveCount(0)
  const remove = card.getByRole('button', { name: 'Schlüssel iPhone löschen' })
  await remove.tap()
  await expect(remove).toHaveText('Wirklich löschen')
  await remove.tap()
  await expect(remove).toHaveCount(0)
  expect((await send()).status()).toBe(401)
  expect(errors).toEqual([])
  await phone.dispose()
  await page.context().close()
})
