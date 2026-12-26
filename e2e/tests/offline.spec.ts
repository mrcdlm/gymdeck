import { expect, test } from '@playwright/test'

// Ohne Trace: Playwright 1.66 bricht sonst bei Antworten aus dem Service Worker ab.
test.use({ serviceWorkers: 'allow', trace: 'off' })

test('startet ohne Verbindung', async ({ page, context }) => {
  await page.goto('/')
  await page.evaluate(() => navigator.serviceWorker.ready)
  await context.setOffline(true)
  await page.goto('/training')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Training')
  await expect(page.getByRole('status')).toHaveText('Offline')
  // Daten und Healthcheck dürfen nie aus dem Cache kommen.
  expect(await page.evaluate(() => fetch('/healthz').then(() => 'da', () => 'weg'))).toBe('weg')
  await context.setOffline(false)
  await expect(page.getByRole('status')).toBeEmpty()
})
