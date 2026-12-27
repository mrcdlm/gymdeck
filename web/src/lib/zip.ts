// Liest eine ZIP-Datei stückweise. Der Export aus Apple Health ist zu groß, um ihn am iPhone ganz in den Speicher zu laden.
import { ApiError } from './api'

export interface ZipEntry {
  name: string
  /** Größe nach dem Entpacken in Bytes */
  size: number
  packed: number
  method: number
  offset: number
}

export const brokenZip = () => new ApiError(422, 'Die ZIP-Datei ist beschädigt oder unvollständig')

const view = async (file: Blob, from: number, length: number) => {
  if (from < 0 || length < 0 || from + length > file.size) throw brokenZip()
  return new DataView(await file.slice(from, from + length).arrayBuffer())
}

/** Die Dateien im Archiv, gelesen aus dem Verzeichnis am Ende. */
export async function zipEntries(file: Blob): Promise<ZipEntry[]> {
  // Hinter dem Schluss darf ein Kommentar von bis zu 65535 Bytes stehen.
  const tailAt = Math.max(0, file.size - 65_557)
  const tail = await view(file, tailAt, file.size - tailAt)
  let end = tail.byteLength - 22
  while (end >= 0 && tail.getUint32(end, true) !== 0x06054b50) end--
  if (end < 0) throw brokenZip()

  let size = tail.getUint32(end + 12, true)
  let offset = tail.getUint32(end + 16, true)
  // ZIP64: Ab 4 GB stehen die echten Werte in einem zweiten Schluss.
  if (end >= 20 && tail.getUint32(end - 20, true) === 0x07064b50) {
    const big = await view(file, Number(tail.getBigUint64(end - 12, true)), 56)
    if (big.getUint32(0, true) !== 0x06064b50) throw brokenZip()
    size = Number(big.getBigUint64(40, true))
    offset = Number(big.getBigUint64(48, true))
  }

  const list = await view(file, offset, size)
  const entries: ZipEntry[] = []
  for (let at = 0; at + 46 <= size; ) {
    if (list.getUint32(at, true) !== 0x02014b50) throw brokenZip()
    const [nameLength, extraLength, commentLength] = [28, 30, 32].map((n) => list.getUint16(at + n, true)) as [number, number, number]
    const next = at + 46 + nameLength + extraLength + commentLength
    if (next > size) throw brokenZip()
    const entry = {
      name: new TextDecoder().decode(new Uint8Array(list.buffer, at + 46, nameLength)),
      method: list.getUint16(at + 10, true),
      packed: list.getUint32(at + 20, true),
      size: list.getUint32(at + 24, true),
      offset: list.getUint32(at + 42, true),
    }
    for (let x = at + 46 + nameLength; x + 4 <= next - commentLength; x += 4 + list.getUint16(x + 2, true)) {
      if (list.getUint16(x, true) !== 1) continue
      let value = x + 4
      for (const key of ['size', 'packed', 'offset'] as const) {
        if (entry[key] !== 0xffffffff) continue
        if (value + 8 > next) throw brokenZip()
        entry[key] = Number(list.getBigUint64(value, true))
        value += 8
      }
    }
    entries.push(entry)
    at = next
  }
  return entries
}

/** Entpackt eine Datei aus dem Archiv, während man sie liest. */
export async function unzip(file: Blob, entry: ZipEntry): Promise<ReadableStream<Uint8Array>> {
  const head = await view(file, entry.offset, 30)
  if (head.getUint32(0, true) !== 0x04034b50 || (entry.method !== 0 && entry.method !== 8)) throw brokenZip()
  const from = entry.offset + 30 + head.getUint16(26, true) + head.getUint16(28, true)
  if (from + entry.packed > file.size) throw brokenZip()
  const stream = file.slice(from, from + entry.packed).stream()
  return entry.method === 0 ? stream : stream.pipeThrough(new DecompressionStream('deflate-raw'))
}
