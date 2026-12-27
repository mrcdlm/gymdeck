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
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^Hallo /)
  return page
}

/** Klappt einen Bereich in den Einstellungen auf. */
export const unfold = (page: Page, name: string) => page.getByRole('region', { name }).locator('summary').tap()

/**
 * Prüft bei zwei Breiten: Nichts läuft über, Bedienflächen sind ab 44 px hoch, Schrift ab 16 px (sonst zoomt iOS).
 * Alles in einer Abfrage, denn einzeln je Element dauert es in WebKit zu lange.
 */
export async function expectFits(page: Page) {
  for (const width of [320, 393]) {
    await page.setViewportSize({ width, height: 700 })
    const { count, problems } = await page.evaluate((width) => {
      const list = [...document.querySelectorAll<HTMLElement>('button, input:not([type=checkbox]), select, a.button, summary')].filter((e) => e.checkVisibility())
      const problems = document.documentElement.scrollWidth > width ? [`Seite ist ${document.documentElement.scrollWidth} px breit`] : []
      const main = document.querySelector('main')
      const inner = main ? main.getBoundingClientRect().right - parseFloat(getComputedStyle(main).paddingRight) : width
      for (const card of document.querySelectorAll('main .glass:not(nav)')) {
        const { right } = card.getBoundingClientRect()
        if (card.checkVisibility() && right > inner + 0.5) problems.push(`Karte ${card.className} ragt bis ${right} statt ${inner} px`)
      }
      for (const text of document.querySelectorAll('.rows > li > span:not(.value, .count), .rows .tap > span:first-of-type')) {
        const { width } = text.getBoundingClientRect()
        if (text.checkVisibility() && text.textContent!.trim().length > 3 && width < 90) problems.push(`Text „${text.textContent!.trim().slice(0, 20)}“ hat nur ${width} px`)
      }
      for (const e of list) {
        const box = e.getBoundingClientRect()
        const font = parseFloat(getComputedStyle(e).fontSize)
        // Kleine Toleranz, weil Browser auf Bruchteile von Pixeln runden.
        if (box.height < 43.99 || box.left < -0.01 || box.right > width + 0.01 || font < 16) {
          problems.push(`${e.getAttribute('aria-label') ?? e.textContent?.trim()}: ${box.left}–${box.right} px, ${box.height} px hoch, Schrift ${font} px`)
        }
      }
      return { count: list.length, problems }
    }, width)
    expect(problems, `Breite ${width}`).toEqual([])
    expect(count).toBeGreaterThan(0)
  }
}
