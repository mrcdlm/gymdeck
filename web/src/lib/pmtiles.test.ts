import { afterEach, expect, test, vi } from 'vitest'
import { Archive } from './pmtiles'
import { archive, type Tile } from './pmtiles.fixture'
import { tileId } from './tileid'

const bounds = [10, 50, 11, 51] as const
const text = (b: ArrayBuffer | null) => b && new TextDecoder().decode(b)

/** Alle Kacheln bis Zoom 3, jede mit eigenem Inhalt. Nur unten rechts ist es überall gleich. */
const tiles: Tile[] = [0, 1, 2, 3].flatMap((z) =>
  Array.from({ length: 4 ** z }, (_, i) => ({ z, x: i % 2 ** z, y: Math.floor(i / 2 ** z) })).map((t) => ({
    ...t,
    data: new TextEncoder().encode(t.x >= 6 && t.y >= 6 ? 'Meer' : `${t.z}/${t.x}/${t.y}`),
  })),
)

/** Server mit einer Datei. Wie der echte prüft er If-Match und liefert nur Ausschnitte. */
function serve(file: Buffer) {
  const state = { file, etag: '"1"', requests: 0, status: 0 }
  vi.stubGlobal('fetch', async (_url: string, init: { headers: Record<string, string> }) => {
    state.requests++
    if (state.status) return new Response('', { status: state.status })
    const match = init.headers['If-Match']
    if (match && match !== state.etag) return new Response('', { status: 412 })
    const [from, to] = /^bytes=(\d+)-(\d+)$/.exec(init.headers['Range']!)!.slice(1).map(Number) as [number, number]
    return new Response(new Uint8Array(state.file.subarray(from, to + 1)), { status: 206, headers: { ETag: state.etag } })
  })
  return state
}
afterEach(() => vi.unstubAllGlobals())

test('Nummern der Kacheln wie in der Beschreibung des Formats', () => {
  expect([[0, 0, 0], [1, 0, 0], [1, 0, 1], [1, 1, 1], [1, 1, 0], [2, 0, 0], [12, 3423, 1763]].map(([z, x, y]) => tileId(z!, x!, y!))).toEqual([0, 1, 2, 3, 4, 5, 19078479])
  expect(new Set(tiles.map((t) => tileId(t.z, t.x, t.y))).size).toBe(tiles.length)
})

test('Findet jede Kachel, mit und ohne Unterverzeichnisse', async () => {
  for (const leaves of [0, 7]) {
    const server = serve(archive(tiles, 1, bounds, leaves))
    const a = new Archive('/karte')
    expect(await a.header()).toMatchObject({ minZoom: 0, maxZoom: 3, bounds: [10, 50, 11, 51] })
    for (const t of tiles) expect(text(await a.tile(t.z, t.x, t.y))).toBe(new TextDecoder().decode(t.data))
    expect(await a.tile(4, 0, 0)).toBeNull()
    // Kopf und Verzeichnisse kommen nur einmal.
    expect(server.requests).toBeLessThanOrEqual(1 + tiles.length + (leaves ? 13 : 0))
  }
})

test('Lücken und ungepackte Bilder', async () => {
  serve(archive([tiles[1]!, tiles[4]!], 2, bounds))
  const a = new Archive('/karte')
  expect(text(await a.tile(1, 0, 0))).toBe('1/0/0')
  expect(await a.tile(1, 0, 1)).toBeNull()
  expect(await a.tile(0, 0, 0)).toBeNull()
})

test('Eine ausgetauschte Datei wird neu gelesen', async () => {
  const server = serve(archive(tiles, 1, bounds, 7))
  const a = new Archive('/karte')
  await a.tile(3, 0, 0)
  server.file = archive(tiles.map((t) => ({ ...t, data: new TextEncoder().encode('neu') })), 1, bounds)
  server.etag = '"2"'
  expect(text(await a.tile(3, 1, 2))).toBe('neu')
})

test('Fehler: kaputte Datei, danach Besserung', async () => {
  const server = serve(Buffer.from('kein PMTiles'.repeat(20)))
  const a = new Archive('/karte')
  await expect(a.header()).rejects.toThrow('beschädigt')
  server.file = archive(tiles, 1, bounds)
  server.status = 404
  await expect(a.header()).rejects.toThrow('nicht erreichbar')
  server.status = 0
  server.etag = '"2"'
  expect((await a.header()).maxZoom).toBe(3)
})
