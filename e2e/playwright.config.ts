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
  // Den Service Worker schaltet nur der Offline-Test ein: Sonst prüfen die Tests evtl. den Cache statt den Server.
  use: { ...iPhone, serviceWorkers: 'block', baseURL: 'http://localhost:18095', locale: 'de-DE', trace: 'retain-on-failure' },
  projects: [
    { name: 'webkit', use: { browserName: 'webkit' } },
    { name: 'chromium', use: { browserName: 'chromium' } },
  ],
  webServer: {
    command: './start-server.sh',
    url: 'http://localhost:18095/healthz',
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
