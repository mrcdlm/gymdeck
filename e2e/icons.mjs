// Erzeugt die PNG-Symbole aus web/public/icon.svg:  node e2e/icons.mjs
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'

const dir = fileURLToPath(new URL('../web/public/', import.meta.url))
const svg = readFileSync(`${dir}icon.svg`, 'utf8')
const browser = await chromium.launch()
for (const [name, size] of [['apple-touch-icon', 180], ['icon-192', 192], ['icon-512', 512]]) {
  const page = await browser.newPage({ viewport: { width: size, height: size } })
  await page.setContent(`<style>body{margin:0}svg{display:block;width:100vw;height:100vh}</style>${svg}`)
  await page.screenshot({ path: `${dir}${name}.png` })
}
await browser.close()
