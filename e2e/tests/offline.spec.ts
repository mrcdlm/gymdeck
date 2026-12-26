import { expect, test } from '@playwright/test'

// Ohne Trace: Playwright 1.66 bricht sonst bei Antworten aus dem Service Worker ab.
// Direkt über HTTP: Mit dem Testzertifikat registriert der Browser keinen Service Worker.
test.use({ serviceWorkers: 'allow', trace: 'off', baseURL: 'http://localhost:18096', storageState: { cookies: [], origins: [] } })

test('startet ohne Verbindung', async ({ page, context }) => {
  await page.goto('/')
  await page.evaluate(() => navigator.serviceWorker.ready)
  await context.setOffline(true)

  // Wer nie angemeldet war, sieht nur einen Hinweis.
  await page.goto('/')
  await expect(page.getByRole('alert')).toHaveText('Der Server ist nicht erreichbar.')

  // Eine frühere Anmeldung auf diesem Gerät genügt für den Start.
  await page.evaluate(() => localStorage.setItem('gymdeck-user', '{"id":"x","name":"Erika","admin":false,"totp":false}'))
  await page.goto('/training')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Training')
  await expect(page.getByRole('status')).toHaveText('Offline')
  // Daten und Healthcheck dürfen nie aus dem Cache kommen.
  expect(await page.evaluate(() => fetch('/healthz').then(() => 'da', () => 'weg'))).toBe('weg')

  // Wieder online stellt sich heraus, dass die Sitzung nicht mehr gilt.
  await context.setOffline(false)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Anmelden')
})
