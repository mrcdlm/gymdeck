import { createHmac } from 'node:crypto'
import { type Browser, expect, type Page, type TestInfo } from '@playwright/test'

export const password = 'erfunden-und-lang'

/** Code einer Authenticator-App. shift verschiebt um Zeitschritte, denn jeder Code gilt nur einmal. */
export function totp(secret: string, shift = 0): string {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  const bits = [...secret].map((c) => alphabet.indexOf(c).toString(2).padStart(5, '0')).join('')
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)))
  const step = Buffer.alloc(8)
  step.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + shift))
  const mac = createHmac('sha1', key).update(step).digest()
  return String((mac.readUInt32BE(mac[19]! & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

export async function login(page: Page, name: string, secret = password) {
  await page.getByLabel('Benutzername').fill(name)
  await page.getByLabel('Passwort').fill(secret)
  await page.getByRole('button', { name: 'Anmelden' }).tap()
}

/** Neues Konto über eine Einladung, mit eigenem Browser-Kontext. So stören sich die Tests nicht. */
export async function newUser(browser: Browser, admin: Page, info: TestInfo, prefix: string): Promise<Page> {
  const response = await admin.request.post('/api/invites')
  const { path } = (await response.json()) as { path: string }
  const { storageState: _, ...options } = info.project.use
  const context = await browser.newContext({ ...options, storageState: { cookies: [], origins: [] } })
  const page = await context.newPage()
  await page.goto(path)
  await page.getByLabel('Benutzername').fill(`${prefix}-${info.project.name}-${info.retry}-${info.repeatEachIndex}`)
  await page.getByLabel('Passwort', { exact: false }).first().fill(password)
  await page.getByLabel('Passwort wiederholen').fill(password)
  await page.getByRole('button', { name: 'Konto anlegen' }).tap()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Übersicht')
  return page
}
