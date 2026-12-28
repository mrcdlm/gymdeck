// Alle Strecken sind erfunden.
import { expect, test } from 'vitest'
import { boundsOf, outline, pack, parseGpx, type Position, simplify, unpack } from './route'

const point = (lon: number, lat: number, hAcc = 4) =>
  `<trkpt lon="${lon}" lat="${lat}"><ele>100.1</ele><time>2026-01-05T17:30:00Z</time><extensions><speed>2.8</speed><course>90</course><hAcc>${hAcc}</hAcc><vAcc>3</vAcc></extensions></trkpt>`
const gpx = (...segments: string[]) =>
  `<?xml version="1.0" encoding="UTF-8"?>\n<gpx version="1.1" creator="Apple Health Export" xmlns="http://www.topografix.com/GPX/1/1"><metadata><time>2026-01-05T18:00:00Z</time></metadata><trk><name>Route</name>${segments.map((s) => `<trkseg>${s}</trkseg>`).join('')}</trk></gpx>`

test('GPX: Abschnitte, ungenaue und ungültige Punkte', () => {
  expect(parseGpx(gpx(point(10, 50) + point(10.1, 50.1) + point(10.5, 50.5, 480) + point(10.2, 50.2), point(11, 51), point(-12, -52) + point(-12.1, -52.1)))).toEqual([
    [[10, 50], [10.1, 50.1], [10.2, 50.2]],
    [[-12, -52], [-12.1, -52.1]],
  ])
  // Andere Reihenfolge, ohne Zusatzangaben, Unsinn dazwischen
  expect(parseGpx(gpx(`<trkpt lat='50' lon='10'/><trkpt lat="x" lon="10"></trkpt><trkpt lat="95" lon="10"/><trkpt\n lat="50.1" lon="10.1"/>`))).toEqual([[[10, 50], [10.1, 50.1]]])
  expect(parseGpx('<gpx/>')).toEqual([])
})

test('Verpacken wie im Beispiel des Formats', () => {
  const line: Position[] = [[-120.2, 38.5], [-120.95, 40.7], [-126.453, 43.252]]
  expect(pack([line])).toEqual(['_p~iF~ps|U_ulLnnqC_mqNvxq`@'])
  expect(unpack('_p~iF~ps|U_ulLnnqC_mqNvxq`@')).toEqual(line)
  expect(unpack('')).toEqual([])
})

test('Ausdünnen lässt die Form stehen', () => {
  // Kreis mit 2 km Durchmesser und einem Punkt je Sekunde
  const circle = Array.from({ length: 5001 }, (_, i): Position => [10 + 0.014 * Math.sin((i * Math.PI) / 2500), 50 + 0.009 * Math.cos((i * Math.PI) / 2500)])
  const [thin] = pack([circle]).map(unpack)
  expect(thin!.length).toBeGreaterThan(20)
  expect(thin!.length).toBeLessThan(120)
  expect(thin![0]).toEqual(thin!.at(-1))
  expect(boundsOf([thin!]).map((n) => Math.round(n * 1000))).toEqual(boundsOf([circle]).map((n) => Math.round(n * 1000)))
  expect(simplify([[10, 50], [10.5, 50], [11, 50]], 3)).toEqual([[10, 50], [11, 50]])
})

test('Zu kurze Abschnitte fallen weg, zu lange werden gröber', () => {
  expect(pack([[[10, 50], [10.000001, 50]], [[10, 50], [10.1, 50]]])).toHaveLength(1)
  const wild = Array.from({ length: 30_000 }, (_, i): Position => [10 + i / 1e4, 50 + (i % 2) / 5000])
  expect(pack([wild]).reduce((n, l) => n + unpack(l).length, 0)).toBeLessThanOrEqual(10_000)
})

test('Umriss ohne Karte bleibt im Feld und behält das Seitenverhältnis', () => {
  const [line] = outline([[[10, 60], [10.2, 60.1]]], 300, 200, 10)
  const [[x1, y1], [x2, y2]] = line!.split(' ').map((p) => p.split(',').map(Number)) as [[number, number], [number, number]]
  expect(Math.min(x1, x2, y1, y2)).toBeGreaterThanOrEqual(10)
  expect([y1, y2]).toEqual([190, 10])
  expect(x2 - x1).toBeCloseTo(180, 0) // auf 60 Grad Breite ist ein Grad Länge halb so lang
  expect(outline([[[10, 50], [10, 50]]], 300, 200, 10)[0]).not.toContain('NaN')
})
