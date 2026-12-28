import { createHash } from 'node:crypto'
import { readFileSync, readdirSync } from 'node:fs'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

// Erzeugt sw.js: trägt die Liste aller Dateien und eine Prüfsumme darüber in den
// Service Worker ein. Ändert sich irgendeine Datei, entsteht ein neuer Cache.
function serviceWorker(): Plugin {
  return {
    name: 'gymdeck-service-worker',
    apply: 'build',
    enforce: 'post',
    generateBundle(_, bundle) {
      const source = readFileSync('src/sw.js', 'utf8')
      const hash = createHash('sha256').update(source)
      const files: string[] = []
      for (const [name, item] of Object.entries(bundle)) {
        hash.update(name).update(item.type === 'chunk' ? item.code : item.source)
        // Die Karte braucht ohnehin eine Verbindung und ist groß. Sie lädt erst, wenn man eine Strecke öffnet.
        if ((item.type === 'chunk' && item.isDynamicEntry) || name.includes('maplibre')) continue
        files.push(name === 'index.html' ? '/' : `/${name}`)
      }
      for (const name of readdirSync('public')) {
        hash.update(name).update(readFileSync(`public/${name}`))
        if (name !== 'robots.txt') files.push(`/${name}`)
      }
      this.emitFile({
        type: 'asset',
        fileName: 'sw.js',
        source: source
          .replace("'__VERSION__'", JSON.stringify(hash.digest('hex').slice(0, 12)))
          .replace("['__FILES__']", JSON.stringify(files.sort())),
      })
    },
  }
}

export default defineConfig({
  plugins: [svelte(), serviceWorker()],
  build: {
    target: 'safari17',
    // Die CSP erlaubt weder data:-Adressen noch Inline-Skripte.
    assetsInlineLimit: 0,
    modulePreload: { polyfill: false },
    chunkSizeWarningLimit: 1100, // MapLibre, lädt nur mit der Karte
  },
  server: { proxy: { '/api': 'http://localhost:8080', '/auth': 'http://localhost:8080' } },
  test: { include: ['src/**/*.test.ts'] },
})
