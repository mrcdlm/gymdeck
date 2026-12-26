// Service Worker: Die App-Hülle startet auch ohne Verbindung.
// Beim Build trägt vite.config.ts Version und Dateiliste ein.
const CACHE = `gymdeck-${'__VERSION__'}`
const FILES = ['__FILES__']
const NAVIGATION_TIMEOUT = 3000

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.addAll(FILES.map((url) => new Request(url, { cache: 'reload' }))))
      .then(() => self.skipWaiting()),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith('gymdeck-') && k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const { request } = event
  const url = new URL(request.url)
  if (request.method !== 'GET' || url.origin !== self.location.origin) return
  // Daten und Anmeldung gehen immer direkt an den Server und nie in den Cache.
  if (/^\/(api|auth)\/|^\/healthz$/.test(url.pathname)) return

  if (request.mode === 'navigate') event.respondWith(navigate(request))
  else if (FILES.includes(url.pathname)) event.respondWith(fromCache(request))
})

async function fromCache(request) {
  const cache = await caches.open(CACHE)
  return (await cache.match(request, { ignoreSearch: true })) ?? fetch(request)
}

// Seiten zuerst aus dem Netz. Dauert es zu lange, ist der Server weg oder meldet der
// Proxy einen Fehler, kommt die gespeicherte Hülle.
async function navigate(request) {
  const shell = async () => (await caches.open(CACHE)).match('/')
  try {
    const response = await fetch(request, { signal: AbortSignal.timeout(NAVIGATION_TIMEOUT) })
    if (response.status < 500) return response
    return (await shell()) ?? response
  } catch {
    return (await shell()) ?? Response.error()
  }
}
