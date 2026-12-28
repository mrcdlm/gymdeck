// Liest Kacheln aus einer PMTiles-Datei (Version 3) über Ausschnitte. In der Adresse steht dadurch nie, welche Gegend man ansieht.
// Aufbau: https://github.com/protomaps/PMTiles/blob/main/spec/v3/spec.md
import { ApiError } from './api'
import type { Bounds } from './route'
import { tileId } from './tileid'

interface Header {
  root: [offset: number, length: number]
  leaves: number
  tiles: number
  /** Verzeichnisse und Kacheln sind mit gzip gepackt */
  packedDirectories: boolean
  packedTiles: boolean
  minZoom: number
  maxZoom: number
  bounds: Bounds
}

interface Entry {
  id: number
  offset: number
  length: number
  /** So viele Kacheln hintereinander haben diesen Inhalt. 0 = Verweis auf ein weiteres Verzeichnis */
  run: number
}

/** Kopf und erstes Verzeichnis passen laut Beschreibung immer hier hinein. */
const START = 16_384
const broken = () => new ApiError(422, 'Die Kartendaten sind beschädigt')

function readHeader(buffer: ArrayBuffer): Header {
  if (buffer.byteLength < 127) throw broken()
  const v = new DataView(buffer)
  const long = (at: number) => Number(v.getBigUint64(at, true))
  const degrees = (at: number) => v.getInt32(at, true) / 1e7
  const packed = (at: number) => {
    const kind = v.getUint8(at)
    if (kind !== 1 && kind !== 2) throw broken()
    return kind === 2
  }
  if (new TextDecoder().decode(buffer.slice(0, 7)) !== 'PMTiles' || v.getUint8(7) !== 3) throw broken()
  return {
    root: [long(8), long(16)],
    leaves: long(40),
    tiles: long(56),
    packedDirectories: packed(97),
    packedTiles: packed(98),
    minZoom: v.getUint8(100),
    maxZoom: v.getUint8(101),
    bounds: [degrees(102), degrees(106), degrees(110), degrees(114)],
  }
}

function readDirectory(buffer: ArrayBuffer): Entry[] {
  const bytes = new Uint8Array(buffer)
  let at = 0
  const next = () => {
    let [value, factor] = [0, 1]
    for (;;) {
      const b = bytes[at++]
      if (b === undefined) throw broken()
      value += (b & 127) * factor // Schieben ginge nur bis 32 Bit
      if (b < 128) return value
      factor *= 128
    }
  }
  const count = next()
  if (count > bytes.length) throw broken()
  const entries: Entry[] = []
  for (let i = 0, id = 0; i < count; i++) entries.push({ id: (id += next()), run: 0, length: 0, offset: 0 })
  for (const e of entries) e.run = next()
  for (const e of entries) e.length = next()
  entries.forEach((e, i) => {
    const n = next()
    const before = entries[i - 1]
    if (n === 0 && !before) throw broken()
    e.offset = n === 0 ? before!.offset + before!.length : n - 1
  })
  return entries
}

/** Letzter Eintrag, der bei dieser Nummer oder davor beginnt. */
function find(entries: Entry[], id: number): Entry | undefined {
  let [low, high] = [0, entries.length - 1]
  while (low <= high) {
    const middle = (low + high) >> 1
    if (entries[middle]!.id <= id) low = middle + 1
    else high = middle - 1
  }
  return entries[high]
}

const unpacked = async (buffer: ArrayBuffer, packed: boolean) => {
  if (!packed) return buffer
  try {
    return await new Response(new Blob([buffer]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer()
  } catch {
    throw broken()
  }
}

/** Die Datei wurde ausgetauscht, während sie offen war. */
class Replaced extends Error {}

export class Archive {
  private readonly url: string
  private etag = ''
  private opened: Promise<{ header: Header; root: Entry[] }> | undefined
  private leaves = new Map<number, Promise<Entry[]>>()

  constructor(url: string) {
    this.url = url
  }

  header = async () => (await this.open()).header

  /** Inhalt der Kachel, ausgepackt. null, wenn es sie nicht gibt. */
  async tile(z: number, x: number, y: number, signal?: AbortSignal): Promise<ArrayBuffer | null> {
    try {
      return await this.find(tileId(z, x, y), signal)
    } catch (err) {
      if (!(err instanceof Replaced)) throw err
      this.forget()
      return this.find(tileId(z, x, y), signal)
    }
  }

  private async find(id: number, signal?: AbortSignal) {
    const { header, root } = await this.open()
    let entry = find(root, id)
    for (let depth = 0; entry?.run === 0; depth++) {
      if (depth > 3) throw broken()
      entry = find(await this.leaf(header, entry), id)
    }
    if (!entry || id >= entry.id + entry.run) return null
    return unpacked(await this.read(header.tiles + entry.offset, entry.length, signal), header.packedTiles)
  }

  private forget() {
    this.etag = ''
    this.opened = undefined
    this.leaves.clear()
  }

  private open() {
    this.opened ??= (async () => {
      const start = await this.read(0, START)
      const header = readHeader(start)
      const [from, length] = header.root
      if (from + length > start.byteLength) throw broken()
      return { header, root: readDirectory(await unpacked(start.slice(from, from + length), header.packedDirectories)) }
    })()
    // Nach einem Fehler darf es ein neuer Versuch besser machen.
    this.opened.catch(() => this.forget())
    return this.opened
  }

  private leaf(header: Header, entry: Entry) {
    let leaf = this.leaves.get(entry.offset)
    if (!leaf) {
      leaf = this.read(header.leaves + entry.offset, entry.length).then(async (b) => readDirectory(await unpacked(b, header.packedDirectories)))
      this.leaves.set(entry.offset, leaf)
      leaf.catch(() => this.leaves.delete(entry.offset))
    }
    return leaf
  }

  private async read(from: number, length: number, signal?: AbortSignal): Promise<ArrayBuffer> {
    const response = await fetch(this.url, {
      headers: { Range: `bytes=${from}-${from + length - 1}`, ...(this.etag && { 'If-Match': this.etag }) },
      ...(signal && { signal }),
    })
    if (response.status === 412) throw new Replaced()
    if (response.status !== 206) throw new ApiError(response.status, 'Die Kartendaten sind nicht erreichbar')
    this.etag ||= response.headers.get('ETag') ?? ''
    return response.arrayBuffer()
  }
}
