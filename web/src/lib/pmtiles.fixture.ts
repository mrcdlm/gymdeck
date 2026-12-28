// Baut kleine PMTiles-Dateien für Tests, hier und in /e2e. Kommt nicht in die App.
import { gzipSync } from 'node:zlib'
import { tileId } from './tileid.ts'

function varint(n: number): number[] {
  const out: number[] = []
  for (; n >= 128; n = Math.floor(n / 128)) out.push((n % 128) | 128)
  return [...out, n]
}

interface Entry {
  id: number
  run: number
  length: number
  offset: number
}

function directory(entries: Entry[]): Buffer {
  const bytes = [
    ...varint(entries.length),
    ...entries.flatMap((e, i) => varint(e.id - (entries[i - 1]?.id ?? 0))),
    ...entries.flatMap((e) => varint(e.run)),
    ...entries.flatMap((e) => varint(e.length)),
    ...entries.flatMap((e, i) => {
      const before = entries[i - 1]
      return varint(before && before.offset + before.length === e.offset ? 0 : e.offset + 1)
    }),
  ]
  return gzipSync(Buffer.from(bytes))
}

export interface Tile {
  z: number
  x: number
  y: number
  data: Uint8Array
}

/** leaves: so viele Kacheln je Unterverzeichnis, 0 = alles im ersten Verzeichnis. type: 1 = Vektoren (gepackt), 2 = PNG. */
export function archive(tiles: Tile[], type: 1 | 2, bounds: readonly [number, number, number, number], leaves = 0): Buffer {
  const parts: Buffer[] = []
  let offset = 0
  const entries: Entry[] = []
  for (const t of tiles.map((t) => ({ ...t, id: tileId(t.z, t.x, t.y) })).sort((a, b) => a.id - b.id)) {
    const data = type === 1 ? gzipSync(t.data) : Buffer.from(t.data)
    const before = entries.at(-1)
    // Gleicher Inhalt direkt dahinter zählt als Wiederholung, so machen es auch die echten Werkzeuge.
    if (before && before.id + before.run === t.id && parts.at(-1)!.equals(data)) {
      before.run++
      continue
    }
    entries.push({ id: t.id, run: 1, length: data.length, offset })
    parts.push(data)
    offset += data.length
  }
  let root = directory(entries)
  const lower: Buffer[] = []
  if (leaves) {
    const links: Entry[] = []
    let at = 0
    for (let i = 0; i < entries.length; i += leaves) {
      const leaf = directory(entries.slice(i, i + leaves))
      links.push({ id: entries[i]!.id, run: 0, length: leaf.length, offset: at })
      lower.push(leaf)
      at += leaf.length
    }
    root = directory(links)
  }
  const below = Buffer.concat(lower)
  const header = Buffer.alloc(127)
  header.write('PMTiles')
  header.writeUInt8(3, 7)
  const long = (at: number, n: number) => header.writeBigUInt64LE(BigInt(n), at)
  long(8, 127)
  long(16, root.length)
  long(40, 127 + root.length)
  long(48, below.length)
  long(56, 127 + root.length + below.length)
  long(64, offset)
  header.writeUInt8(1, 96)
  header.writeUInt8(2, 97)
  header.writeUInt8(type === 1 ? 2 : 1, 98)
  header.writeUInt8(type, 99)
  header.writeUInt8(Math.min(...tiles.map((t) => t.z)), 100)
  header.writeUInt8(Math.max(...tiles.map((t) => t.z)), 101)
  bounds.forEach((n, i) => header.writeInt32LE(Math.round(n * 1e7), 102 + 4 * i))
  return Buffer.concat([header, root, below, ...parts])
}
