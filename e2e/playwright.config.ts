import { defineConfig, devices } from '@playwright/test'

const { defaultBrowserType: _, ...iPhone } = devices['iPhone 15']

export default defineConfig({
  testDir: './tests',
  outputDir: './test-results',
  timeout: 20_000,
  retries: process.env.CI ? 1 : 0,
  workers: 2,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    ...iPhone,
    // Den Service Worker schaltet nur der Offline-Test ein: Sonst prüfen die Tests evtl. den Cache statt den Server.
    serviceWorkers: 'block',
    baseURL: 'https://localhost:18095',
    ignoreHTTPSErrors: true,
    locale: 'de-DE',
    trace: 'retain-on-failure',
  },
  projects: [
    // Legt das erste Konto an. Die anderen Tests starten mit dieser Anmeldung.
    { name: 'setup', testMatch: 'account.setup.ts', use: { browserName: 'webkit' } },
    { name: 'webkit', dependencies: ['setup'], use: { browserName: 'webkit', storageState: '.tmp/admin.json' } },
    { name: 'chromium', dependencies: ['setup'], use: { browserName: 'chromium', storageState: '.tmp/admin.json' } },
  ],
  webServer: {
    command: './start-server.sh',
    url: 'https://localhost:18095/healthz',
    ignoreHTTPSErrors: true,
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
