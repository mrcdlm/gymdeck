import { expect, test } from '@playwright/test'
import { password, unfold } from './helpers'

test('Pocket ID verknüpfen, damit anmelden und wieder abmelden', async ({ browser }, info) => {
  // Der nachgebaute Anbieter kennt nur ein Konto, deshalb nacheinander und am Ende wieder lösen.
  test.skip(info.project.name !== 'webkit', 'Ein Browser genügt, WebKit entspricht dem iPhone')
  const { storageState, ...options } = info.project.use
  const context = await browser.newContext({ ...options, storageState: { cookies: [], origins: [] } })
  const page = await context.newPage()

  await page.goto('/')
  await page.getByRole('link', { name: 'Mit Pocket ID anmelden' }).tap()
  await expect(page.getByRole('alert')).toContainText('noch mit keinem Benutzer verknüpft')
  expect(new URL(page.url()).hash).toBe('')

  const admin = await browser.newContext({ ...options, storageState })
  const settings = await admin.newPage()
  await settings.goto('/einstellungen')
  const section = settings.getByRole('region', { name: 'Pocket ID' })
  await unfold(settings, 'Pocket ID')
  await section.getByLabel('Passwort').fill(password)
  await section.getByRole('button', { name: 'Pocket ID verknüpfen' }).tap()
  await expect(settings.getByRole('status', { name: 'Meldung' })).toHaveText('Pocket ID ist verknüpft.')

  await page.getByRole('link', { name: 'Mit Pocket ID anmelden' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^Hallo /)
  await page.goto('/einstellungen')
  await expect(page.getByText('Angemeldet als Erika')).toBeVisible()
  await page.getByRole('button', { name: 'Abmelden', exact: true }).first().tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Anmelden')

  await unfold(settings, 'Pocket ID')
  await section.getByLabel('Passwort').fill(password)
  await section.getByRole('button', { name: 'Verknüpfung entfernen' }).tap()
  await expect(settings.getByRole('status', { name: 'Meldung' })).toContainText('entfernt')
  await context.close()
  await admin.close()
})
