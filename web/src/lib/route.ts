// Aufgezeichnete Strecken: aus GPX lesen, ausdünnen, platzsparend verpacken. Läuft alles auf dem Gerät.

/** Länge und Breite in Grad, in dieser Reihenfolge wie bei GeoJSON. */
export type Position = [lon: number, lat: number]
export type Bounds = [west: number, south: number, east: number, north: number]

/** Ungenauer als so viele Meter ist ein Punkt eher Rauschen, meist kurz nach dem Start. */
const MAX_ERROR = 100
/** Um so viele Meter darf die ausgedünnte Linie abweichen. Genauer misst eine Uhr nicht. */
const TOLERANCE = 3
/** Der Server nimmt höchstens 20.000 Punkte und 1.000 Abschnitte je Einheit. */
const MAX_POINTS = 10_000
const MAX_LINES = 1000
/** So viele Punkte dünnt es am Stück aus. Bei Zickzack wächst der Aufwand sonst mit dem Quadrat der Länge. */
const PIECE = 500

/** Liest die Abschnitte einer GPX-Datei. Reguläre Ausdrücke genügen, denn gebraucht werden nur Ort und Genauigkeit. */
export function parseGpx(text: string): Position[][] {
  const lines: Position[][] = [[]]
  let last = false
  for (const m of text.matchAll(/<trkpt\s([^>]*)>|<hAcc>\s*([\d.]+)\s*<\/hAcc>|<\/trkseg>/g)) {
    const line = lines.at(-1)!
    if (m[1] !== undefined) {
      const [lon, lat] = ['lon', 'lat'].map((name) => Number(new RegExp(`(?:^|\\s)${name}\\s*=\\s*["']([-\\d.]+)["']`).exec(m[1]!)?.[1] ?? NaN)) as Position
      last = Math.abs(lon) <= 180 && Math.abs(lat) <= 90
      if (last) line.push([lon, lat])
    } else if (m[2] !== undefined) {
      if (last && Number(m[2]) > MAX_ERROR) line.pop()
      last = false
    } else lines.push([])
  }
  return lines.filter((l) => l.length > 1)
}

/** Douglas-Peucker: lässt Punkte weg, solange die Linie höchstens um tolerance Meter abweicht. */
export function simplify(line: Position[], tolerance: number): Position[] {
  if (line.length < 3) return line
  const north = 111_320
  const east = north * Math.cos((line[0]![1] * Math.PI) / 180)
  const flat = line.map(([lon, lat]) => [lon * east, lat * north] as const)
  const keep = new Uint8Array(line.length)
  keep[0] = 1
  const open: [number, number][] = []
  for (let from = 0; from < line.length - 1; from += PIECE) {
    const to = Math.min(from + PIECE, line.length - 1)
    keep[to] = 1
    open.push([from, to])
  }
  for (let part = open.pop(); part; part = open.pop()) {
    const [from, to] = part
    const [ax, ay] = flat[from]!
    const [dx, dy] = [flat[to]![0] - ax, flat[to]![1] - ay]
    const length = dx * dx + dy * dy
    let far = tolerance * tolerance
    let at = 0
    for (let i = from + 1; i < to; i++) {
      const [px, py] = [flat[i]![0] - ax, flat[i]![1] - ay]
      const t = length ? Math.max(0, Math.min(1, (px * dx + py * dy) / length)) : 0
      const distance = (px - t * dx) ** 2 + (py - t * dy) ** 2
      if (distance > far) [far, at] = [distance, i]
    }
    if (at) {
      keep[at] = 1
      open.push([from, at], [at, to])
    }
  }
  return line.filter((_, i) => keep[i])
}

/** Verpackt Abschnitte für den Server. Was zu kurz ist, fällt weg. */
export function pack(lines: Position[][]): string[] {
  for (let tolerance = TOLERANCE; ; tolerance *= 2) {
    const thin = lines.map((l) => round(simplify(l, tolerance))).filter((l) => l.length > 1)
    if (tolerance > 1000 || thin.reduce((n, l) => n + l.length, 0) <= MAX_POINTS) return thin.slice(0, MAX_LINES).map(encode)
  }
}

/** Fünf Nachkommastellen, also etwa ein Meter. Punkte, die dadurch zusammenfallen, zählen einmal. */
const round = (line: Position[]) =>
  line.map(([lon, lat]) => [Math.round(lon * 1e5), Math.round(lat * 1e5)] as Position).filter((p, i, all) => !i || p[0] !== all[i - 1]![0] || p[1] !== all[i - 1]![1])

/** „Encoded Polyline“: Abstände zum vorigen Punkt als kurzer Text, zuerst die Breite. */
function encode(line: Position[]): string {
  let text = ''
  const add = (n: number) => {
    let v = n < 0 ? ~(n << 1) : n << 1
    for (; v >= 32; v >>= 5) text += String.fromCharCode((32 | (v & 31)) + 63)
    text += String.fromCharCode(v + 63)
  }
  line.forEach(([lon, lat], i) => {
    const [x, y] = line[i - 1] ?? [0, 0]
    add(lat - y)
    add(lon - x)
  })
  return text
}

export function unpack(text: string): Position[] {
  const line: Position[] = []
  let [at, lat, lon] = [0, 0, 0]
  const next = () => {
    let [value, shift, b] = [0, 0, 32]
    while (b >= 32 && at < text.length) {
      b = text.charCodeAt(at++) - 63
      value |= (b & 31) << shift
      shift += 5
    }
    return value & 1 ? ~(value >> 1) : value >> 1
  }
  while (at < text.length) {
    lat += next()
    lon += next()
    line.push([lon / 1e5, lat / 1e5])
  }
  return line
}

export function boundsOf(lines: Position[][]): Bounds {
  const b: Bounds = [180, 90, -180, -90]
  for (const [lon, lat] of lines.flat()) {
    b[0] = Math.min(b[0], lon)
    b[1] = Math.min(b[1], lat)
    b[2] = Math.max(b[2], lon)
    b[3] = Math.max(b[3], lat)
  }
  return b
}

/** Umriss für die Anzeige ohne Karte: Punkte je Abschnitt in einem Feld der Größe width × height, Norden oben. */
export function outline(lines: Position[][], width: number, height: number, edge: number): string[] {
  const [west, south, east, north] = boundsOf(lines)
  const squeeze = Math.cos((((south + north) / 2) * Math.PI) / 180)
  const [w, h] = [(east - west) * squeeze, north - south]
  const size = Math.min((width - 2 * edge) / (w || 1e-9), (height - 2 * edge) / (h || 1e-9))
  const [left, top] = [(width - w * size) / 2, (height - h * size) / 2]
  const short = (n: number) => Math.round(n * 10) / 10
  return lines.map((l) => l.map(([lon, lat]) => `${short(left + (lon - west) * squeeze * size)},${short(top + (north - lat) * size)}`).join(' '))
}
