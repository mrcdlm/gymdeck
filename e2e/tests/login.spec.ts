import { expect, test } from '@playwright/test'
import { login, password, totp } from './helpers'

test('Einladung, zweiter Faktor, Abmelden und wieder Anmelden', async ({ page: admin, browser }, info) => {
  const errors: string[] = []
  const name = `Max-${info.project.name}-${info.retry}-${info.repeatEachIndex}`

  await admin.goto('/einstellungen')
  await admin.getByRole('region', { name: 'Verwaltung' }).getByRole('link', { name: 'Öffnen' }).tap()
  await expect(admin.getByRole('heading', { level: 1 })).toHaveText('Verwaltung')
  await admin.getByRole('button', { name: 'Einladen' }).tap()
  const link = await admin.getByLabel('Einladungslink').inputValue()

  const { storageState: _, ...options } = info.project.use
  const guest = await browser.newContext({ ...options, storageState: { cookies: [], origins: [] } })
  const page = await guest.newPage()
  page.on('pageerror', (e) => errors.push(e.message))
  await page.goto(link)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Konto anlegen')
  await page.getByLabel('Benutzername').fill(name)
  await page.getByLabel('Passwort', { exact: false }).first().fill(password)
  await page.getByLabel('Passwort wiederholen').fill(password)
  await page.getByRole('button', { name: 'Konto anlegen' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Übersicht')
  expect(new URL(page.url()).hash).toBe('')

  await page.goto('/einstellungen')
  await expect(page.getByRole('heading', { name: 'Geräte' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Verwaltung' })).toHaveCount(0)
  await page.goto('/verwaltung')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Übersicht')
  await page.goto('/einstellungen')

  const factor = page.getByRole('region', { name: 'Zweiter Faktor' })
  await factor.getByLabel('Passwort').fill(password)
  await factor.getByRole('button', { name: 'Einrichten' }).tap()
  const uri = await factor.getByRole('link', { name: 'In Authenticator-App öffnen' }).getAttribute('href')
  const secret = new URL(uri!).searchParams.get('secret')!
  // Jeder Code gilt nur einmal. Für die Anmeldung unten kommt der nächste dran, der schon jetzt angenommen wird.
  await factor.getByLabel('Code aus der App').fill(totp(secret))
  await factor.getByRole('button', { name: 'Einschalten' }).tap()
  await expect(factor.getByRole('listitem')).toHaveCount(10)
  const recovery = await factor.getByRole('listitem').first().textContent()

  await page.getByRole('button', { name: 'Abmelden', exact: true }).first().tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Anmelden')
  await login(page, name, 'falsch-aber-lang')
  await expect(page.getByRole('alert')).toHaveText('Benutzername oder Passwort stimmt nicht.')
  await login(page, name)
  await page.getByLabel('Code aus der Authenticator-App').fill(totp(secret, 1))
  await page.getByRole('button', { name: 'Anmelden' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Einstellungen')

  await page.getByRole('button', { name: 'Abmelden', exact: true }).first().tap()
  await login(page, name)
  await page.getByLabel('Code aus der Authenticator-App').fill(recovery!)
  await page.getByRole('button', { name: 'Anmelden' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Einstellungen')

  // Zurücksetzen: Das neue Passwort gilt, der zweite Faktor ist weg.
  await admin.reload()
  const row = admin.getByRole('region', { name: 'Benutzer' }).getByRole('listitem').filter({ hasText: name })
  await row.getByRole('button', { name: 'Verwalten' }).tap()
  await row.getByLabel('Dein Passwort').fill(password)
  await row.getByRole('button', { name: 'Ausführen' }).tap()
  const fresh = await admin.getByRole('region', { name: 'Benutzer' }).locator('.mono').textContent()
  await page.reload()
  await login(page, name, fresh!)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Einstellungen')

  // Löschen: Das andere Gerät ist damit abgemeldet.
  await row.getByRole('button', { name: 'Verwalten' }).tap()
  await row.getByLabel('Aktion').selectOption('Konto löschen')
  await row.getByLabel('Dein Passwort').fill(password)
  await row.getByRole('button', { name: 'Endgültig löschen' }).tap()
  await expect(row).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Anmelden')

  expect(errors).toEqual([])
  await guest.close()
})

test('Verwaltung zeigt den Zustand und legt Backups an', async ({ page }) => {
  await page.goto('/verwaltung')
  await expect(page.getByRole('region', { name: 'Sicherheit' })).toContainText('Zweiter Faktorverfügbar')
  // Der Testproxy ist als vertrauenswürdig eingetragen.
  await expect(page.getByText('Achtung:')).toHaveCount(0)
  await page.getByRole('button', { name: 'Backup jetzt anlegen' }).tap()
  await expect(page.getByRole('status', { name: 'Meldung' })).toHaveText('Backup angelegt.')
  await expect(page.getByRole('region', { name: 'System' })).not.toContainText('noch keines')
})

test('Anmeldung und Konto passen aufs iPhone', async ({ page, browser }, info) => {
  const { storageState: _, ...options } = info.project.use
  const guest = await browser.newContext({ ...options, storageState: { cookies: [], origins: [] } })
  for (const [p, path, heading] of [[await guest.newPage(), '/', 'Anmelden'], [page, '/einstellungen', 'Einstellungen'], [page, '/verwaltung', 'Verwaltung']] as const) {
    for (const width of [320, 393]) {
      await p.setViewportSize({ width, height: 700 })
      await p.goto(path)
      await expect(p.getByRole('heading', { level: 1 })).toHaveText(heading)
      expect(await p.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      for (const el of await p.locator('main button:visible, main input:visible, main select:visible, main a.button:visible').all()) {
        expect((await el.boundingBox())!.height).toBeGreaterThanOrEqual(44)
        // Unter 16 px zoomt iOS beim Antippen hinein.
        expect(await el.evaluate((e) => parseFloat(getComputedStyle(e).fontSize))).toBeGreaterThanOrEqual(16)
      }
    }
    await p.screenshot({ path: `test-results/${info.project.name}-${heading}.png`, fullPage: true })
  }
  await guest.close()
})
