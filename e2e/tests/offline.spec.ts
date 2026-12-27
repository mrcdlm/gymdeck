import { expect, test } from '@playwright/test'
import { login, newUser } from './helpers'

// Verschwindet erst, wenn alles übertragen ist.
const pending = /nur auf diesem Gerät|gespeichert/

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

test.describe('Training ohne Empfang', () => {
  // Mit Anmeldung, also über HTTPS und deshalb ohne Service Worker. Den Start ohne Verbindung prüft der Test oben.
  test.use({ serviceWorkers: 'block', baseURL: 'https://localhost:18095', storageState: '.tmp/admin.json' })

  test('ganzes Training im Flugmodus, danach vollständig übertragen', async ({ browser, page: admin }, info) => {
    test.slow()
    const page = await newUser(browser, admin, info, 'Flug')
    // Langsamer Speicher: Vor jedem Schreiben hält eine andere Transaktion die Datenbank 100 ms lang besetzt.
    // Sätze, die als gespeichert angezeigt werden, müssen das Ende der App trotzdem überstehen.
    await page.context().addInitScript(() => {
      const original = IDBDatabase.prototype.transaction
      IDBDatabase.prototype.transaction = function (stores, mode, options) {
        if (mode === 'readwrite') {
          const blocker = original.call(this, stores, mode)
          const end = performance.now() + 100
          const hold = () => {
            if (performance.now() < end) blocker.objectStore('state').get('x').onsuccess = hold
          }
          hold()
        }
        return original.call(this, stores, mode, options)
      }
    })
    await page.reload()
    await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
    await expect(page.getByRole('button', { name: 'Plan A starten' })).toBeVisible()

    await page.context().setOffline(true)
    await page.getByRole('button', { name: 'Plan A starten' }).tap()
    const names = ['Beinpresse', 'Brustpresse', 'Latzug', 'Beinbeuger', 'Schulterpresse', 'Bauchmaschine/Crunch']
    const heading = page.getByRole('heading', { level: 1 })
    const done = page.locator('.active .check')
    for (const [i, name] of names.entries()) {
      await expect(heading).toHaveText(name)
      await page.getByLabel('kg nächster Satz').fill(String(40 + i))
      for (let n = i < 4 ? 3 : 2; n > 0; n--) await done.tap()
      await expect(done).toHaveCount(0)
      await expect(page.getByText('nur auf diesem Gerät')).toBeVisible()

      if (i === 2) {
        // Die App wird mitten im Training beendet und startet neu, der Server bleibt unerreichbar.
        await page.context().route('**/api/**', (r) => r.abort())
        await page.context().setOffline(false)
        await page.reload()
        await expect(heading).toHaveText('Beinbeuger')
        await page.context().setOffline(true)
        await page.context().unroute('**/api/**')
        continue
      }
      await page.getByRole('button', { name: i < 5 ? /^Weiter: / : 'Zum Abschluss' }).tap()
    }
    await page.getByRole('button', { name: 'Training abschließen' }).tap()
    const summary = page.getByRole('region', { name: 'Geschafft!' })
    await expect(page.getByRole('status').first()).toHaveText('Offline · Noch nicht übertragen')
    await expect(summary).toContainText('16 Sätze')
    await expect(summary).toContainText('sobald das Training übertragen ist')

    await page.context().setOffline(false)
    await expect(summary).toContainText('kg Volumen')
    await page.context().setOffline(true)
    await page.getByRole('button', { name: 'Fertig' }).tap()
    await expect(page.getByRole('region', { name: 'Bisherige Trainings' })).toContainText('16 Sätze')

    await page.context().setOffline(false)
    await expect(page.getByRole('status').first()).toHaveText('')
    await expect(page.getByRole('button', { name: 'Plan B starten' })).toBeVisible()
    const { workouts } = await (await page.request.get('/api/training')).json()
    expect(workouts).toHaveLength(1)
    expect(workouts[0].endedAt).not.toBeNull()
    expect(workouts[0].exercises.map((e: { done: { weightG: number; value: number }[] }) => e.done.map((s) => [s.weightG, s.value]))).toEqual(
      names.map((_, i) => Array(i < 4 ? 3 : 2).fill([40_000 + i * 1000, [8, 8, 8, 10, 8, 10][i]])),
    )
    await page.context().close()
  })

  test('Einstellungen am Gerät gehen auch ohne Empfang', async ({ browser, page: admin }, info) => {
    const page = await newUser(browser, admin, info, 'Sitz')
    await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
    await page.getByRole('button', { name: 'Plan A starten' }).tap()
    await page.context().route('**/api/**', (r) => r.abort())
    await page.getByRole('button', { name: /merken/ }).tap()
    await page.getByRole('button', { name: '+ Sitzhöhe' }).tap()
    await page.getByLabel('Wert der Einstellung 1').fill('4')
    await page.getByRole('button', { name: 'Speichern' }).tap()
    const settings = page.getByRole('region', { name: 'Einstellungen' })
    await expect(settings).toContainText('Sitzhöhe')
    await expect(page.getByRole('status').first()).toHaveText('Offline · Noch nicht übertragen')

    // Übersteht einen Neustart und kommt danach an, ohne dass der alte Stand des Servers gewinnt.
    await page.reload()
    await expect(settings).toContainText('Sitzhöhe')
    await page.context().unroute('**/api/**')
    await page.evaluate(() => dispatchEvent(new Event('online')))
    await expect(page.getByRole('status')).toHaveCount(0)
    await expect(settings).toContainText('Sitzhöhe')
    const { exercises } = await (await page.request.get('/api/training')).json()
    expect(exercises.find((e: { name: string }) => e.name === 'Beinpresse').settings).toEqual([{ name: 'Sitzhöhe', value: '4' }])
    await page.context().close()
  })

  test('abgelaufene Sitzung: nichts geht verloren, Abmelden räumt auf', async ({ browser, page: admin }, info) => {
    const page = await newUser(browser, admin, info, 'Sitzung')
    const databases = () => page.evaluate(async () => (await indexedDB.databases()).map((d) => d.name))
    await page.getByRole('button', { name: 'Startvorlage übernehmen' }).tap()
    await page.getByRole('button', { name: 'Plan A starten' }).tap()
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Beinpresse')

    await page.context().setOffline(true)
    await page.getByLabel('kg nächster Satz').fill('60')
    await page.locator('.active .check').tap()
    await page.context().clearCookies()
    await page.context().setOffline(false)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Anmelden')
    await login(page, `Sitzung-${info.project.name}-${info.retry}-${info.repeatEachIndex}`)
    await expect(page.getByLabel('kg Satz 1')).toHaveValue('60')
    await expect(page.getByText(pending)).toHaveCount(0)
    const { workouts } = await (await page.request.get('/api/training')).json()
    expect(workouts[0].exercises[0].done).toHaveLength(1)

    expect(await databases()).toHaveLength(1)
    await page.goto('/einstellungen')
    await page.getByRole('button', { name: 'Abmelden', exact: true }).first().tap()
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Anmelden')
    expect(await databases()).toEqual([])
    await page.context().close()
  })

  test('Übung wurde woanders gelöscht: das Training kommt trotzdem an', async ({ browser, page: admin }, info) => {
    const page = await newUser(browser, admin, info, 'Weg')
    const id = crypto.randomUUID()
    const exercise = { name: 'Testgerät', kind: 'weight', stepG: 5000, muscles: [], archived: false }
    expect((await page.request.put(`/api/exercises/${id}`, { data: exercise })).status()).toBe(204)
    await page.reload()
    await expect(page.getByRole('button', { name: 'Ohne Plan trainieren' })).toBeVisible()
    await expect(page.getByRole('status').first()).toHaveText('')

    await page.context().route('**/api/**', (r) => r.abort())
    await page.getByRole('button', { name: 'Ohne Plan trainieren' }).tap()
    await page.getByLabel('Übung hinzufügen').selectOption('Testgerät')
    await page.getByLabel('kg nächster Satz').fill('30')
    await page.locator('.active .check').tap()
    await expect(page.getByText('nur auf diesem Gerät')).toBeVisible()
    expect((await page.request.delete(`/api/exercises/${id}`)).status()).toBe(204)

    await page.context().unroute('**/api/**')
    await page.evaluate(() => dispatchEvent(new Event('online')))
    await expect(page.getByText(pending)).toHaveCount(0)
    const { workouts, exercises } = await (await page.request.get('/api/training')).json()
    expect(workouts[0].exercises[0].done).toHaveLength(1)
    expect(exercises).toMatchObject([{ id, name: 'Testgerät', archived: true }])
    await page.context().close()
  })
})
