import { readFileSync } from 'node:fs'
import { expect, test } from '@playwright/test'
import { password } from './helpers'

test('erstes Konto anlegen', async ({ page }) => {
  const code = /code=([A-Z0-9-]+)/.exec(readFileSync('.tmp/server.log', 'utf8'))?.[1]
  expect(code).toBeTruthy()

  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Einrichten')
  await page.getByLabel('Einrichtungscode').fill('FALSCH')
  await page.getByLabel('Benutzername').fill('Erika')
  await page.getByLabel('Passwort', { exact: false }).first().fill(password)
  await page.getByLabel('Passwort wiederholen').fill('etwas-ganz-anderes')
  await page.getByRole('button', { name: 'Einrichten' }).tap()
  await expect(page.getByRole('alert')).toHaveText('Die Passwörter sind verschieden.')

  await page.getByLabel('Passwort wiederholen').fill(password)
  await page.getByRole('button', { name: 'Einrichten' }).tap()
  await expect(page.getByRole('alert')).toHaveText('Der Einrichtungscode stimmt nicht.')

  await page.getByLabel('Einrichtungscode').fill(code!)
  await page.getByRole('button', { name: 'Einrichten' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Übersicht')
  await page.context().storageState({ path: '.tmp/admin.json' })
})
