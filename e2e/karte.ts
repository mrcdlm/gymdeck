// Schreibt erfundene Kartendaten in den angegebenen Ordner: ein Ort mit See und Straße, dazu ein Hügel als Gelände.
// Aufruf: node karte.ts <Ordner>
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { deflateSync, crc32 } from 'node:zlib'
import { archive, type Tile } from '../web/src/lib/pmtiles.fixture.ts'

// Mapbox Vector Tile von Hand: https://github.com/mapbox/vector-tile-spec/tree/master/2.1
const varint = (n: number): number[] => (n < 128 ? [n] : [(n % 128) | 128, ...varint(Math.floor(n / 128))])
const field = (id: number, body: number[]) => [...varint(id * 8 + 2), ...varint(body.length), ...body]
const number = (id: number, n: number) => [...varint(id * 8), ...varint(n)]
const text = (id: number, s: string) => field(id, [...new TextEncoder().encode(s)])
const zigzag = (n: number) => (n < 0 ? -2 * n - 1 : 2 * n)

/** type: 1 Punkt, 2 Linie, 3 Fläche. points: absolut im Raster von 4096 */
function layer(name: string, type: 1 | 2 | 3, properties: Record<string, string>, points: [number, number][]): number[] {
  const steps = points.map(([x, y], i) => [x - (points[i - 1]?.[0] ?? 0), y - (points[i - 1]?.[1] ?? 0)].flatMap((n) => varint(zigzag(n))))
  const geometry = [...varint(9), ...steps[0]!, ...(type > 1 ? [...varint((points.length - 1) * 8 + 2), ...steps.slice(1).flat()] : []), ...(type === 3 ? varint(15) : [])]
  const entries = Object.entries(properties)
  const feature = [...field(2, entries.flatMap((_, i) => [i, i])), ...number(3, type), ...field(4, geometry)]
  return field(3, [...text(1, name), ...field(2, feature), ...entries.flatMap(([k]) => text(3, k)), ...entries.flatMap(([, v]) => field(4, text(1, v))), ...number(5, 4096), ...number(15, 2)])
}
const vector = new Uint8Array([
  ...layer('water', 3, { kind: 'lake' }, [[600, 600], [1800, 600], [1800, 1500], [600, 1500]]),
  ...layer('roads', 2, { kind: 'major_road', name: 'Musterstraße' }, [[0, 2500], [4096, 2200]]),
  ...layer('places', 1, { kind: 'locality', name: 'Musterstadt' }, [[2600, 1200]]),
])

/** PNG mit Höhen nach „Terrarium“: Meter + 32768 = Rot · 256 + Grün + Blau / 256 */
function heights(): Buffer {
  const SIZE = 512
  const rows = Buffer.alloc(SIZE * (1 + SIZE * 3))
  for (let y = 0; y < SIZE; y++)
    for (let x = 0; x < SIZE; x++) {
      const v = 32768 + 100 + 400 * Math.sin((x * Math.PI) / SIZE) * Math.sin((y * Math.PI) / SIZE)
      rows.set([v >> 8, v & 255, (v % 1) * 256], y * (1 + SIZE * 3) + 1 + x * 3)
    }
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data])
    const out = Buffer.alloc(body.length + 8)
    out.writeUInt32BE(data.length, 0)
    body.copy(out, 4)
    out.writeUInt32BE(crc32(body), body.length + 4)
    return out
  }
  const head = Buffer.alloc(13)
  head.writeUInt32BE(SIZE, 0)
  head.writeUInt32BE(SIZE, 4)
  head.set([8, 2], 8)
  return Buffer.concat([Buffer.from('\x89PNG\r\n\x1a\n', 'latin1'), chunk('IHDR', head), chunk('IDAT', deflateSync(rows)), chunk('IEND', Buffer.alloc(0))])
}

const bounds = [10.4, 51.6, 10.9, 51.95] as const
const range = (a: number, b: number) => Array.from({ length: b - a + 1 }, (_, i) => a + i)
const column = (lon: number, z: number) => Math.floor(((lon + 180) / 360) * 2 ** z)
const row = (lat: number, z: number) => Math.floor(((1 - Math.asinh(Math.tan((lat * Math.PI) / 180)) / Math.PI) / 2) * 2 ** z)
const everywhere = (maxZoom: number, data: Uint8Array): Tile[] =>
  range(0, maxZoom).flatMap((z) => range(column(bounds[0], z), column(bounds[2], z)).flatMap((x) => range(row(bounds[3], z), row(bounds[1], z)).map((y) => ({ z, x, y, data }))))

const folder = process.argv[2]!
mkdirSync(folder, { recursive: true })
writeFileSync(join(folder, 'karte.pmtiles'), archive(everywhere(12, vector), 1, bounds))
writeFileSync(join(folder, 'gelaende.pmtiles'), archive(everywhere(10, heights()), 2, bounds))
