// Alle Werte sind erfunden, der Aufbau folgt dem Export von iOS.
import { deflateRawSync } from 'node:zlib'
import { expect, test } from 'vitest'
import { healthFile, isZip, readHealth, readRoutes, type Routes, scanHealth, skippedText } from './health'
import { unpack } from './route'

const head = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE HealthData [
<!ELEMENT HealthData (ExportDate,Me,(Record|Workout)*)>
<!ELEMENT Workout ((MetadataEntry|WorkoutEvent|WorkoutStatistics)*)>
<!ELEMENT RightEye EMPTY>
<!ATTLIST
]>
<HealthData locale="de_DE">
 <ExportDate value="2026-01-20 09:00:00 +0100"/>
`
const device = 'device="&lt;&lt;HKDevice: 0x1&gt;, name:Apple Watch&gt;"'
const heart = '<Record type="HKQuantityTypeIdentifierHeartRate" unit="count/min" startDate="2026-01-05 18:31:00 +0100" value="120"/>\n'
const workout = (type: string, start: string, more = '', minutes = '30.5', inner = '') =>
  `<Workout workoutActivityType="HKWorkoutActivityType${type}" duration="${minutes}" durationUnit="min" ${more} sourceName="Uhr" ${device} startDate="${start}" endDate="${start}">${inner}</Workout>\n`
const pulse = '<WorkoutStatistics type="HKQuantityTypeIdentifierHeartRate" average="146.533" minimum="82" maximum="175" unit="count/min"/>'
const run = workout(
  'Running',
  '2026-01-05 18:30:00 +0100',
  '',
  '30.5',
  `<MetadataEntry key="HKIndoorWorkout" value="0"/><WorkoutEvent type="HKWorkoutEventTypeSegment"/>${pulse}
   <WorkoutStatistics type="HKQuantityTypeIdentifierDistanceWalkingRunning" sum="5.2004" unit="km"/>`,
)
const xml = (...parts: string[]) => `${head}${parts.join('')}</HealthData>`

/** Zerlegt in kleine Stücke, damit Elemente und Umlaute an jeder Stelle getrennt werden. */
const stream = (text: string, step = 7) => {
  const bytes = new TextEncoder().encode(text)
  let at = 0
  return new ReadableStream<Uint8Array>({
    pull(c) {
      if (at >= bytes.length) c.close()
      else c.enqueue(bytes.slice(at, (at += step)))
    },
  })
}
const scan = (...parts: string[]) => scanHealth(stream(xml(...parts)))

function zip(files: Record<string, string>, stored = false): Blob {
  const parts: Buffer[] = []
  const list: Buffer[] = []
  let offset = 0
  for (const [name, text] of Object.entries(files)) {
    const [raw, title] = [Buffer.from(text), Buffer.from(name)]
    const data = stored ? raw : deflateRawSync(raw)
    const local = Buffer.alloc(30) // Größen fehlen hier, so schreibt es auch iOS beim Streamen
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(title.length, 26)
    const central = Buffer.alloc(46)
    central.writeUInt32LE(0x02014b50, 0)
    central.writeUInt16LE(stored ? 0 : 8, 10)
    central.writeUInt32LE(data.length, 20)
    central.writeUInt32LE(raw.length, 24)
    central.writeUInt16LE(title.length, 28)
    central.writeUInt32LE(offset, 42)
    parts.push(local, title, data)
    list.push(central, title)
    offset += 30 + title.length + data.length
  }
  const directory = Buffer.concat(list)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt32LE(directory.length, 12)
  end.writeUInt32LE(offset, 16)
  return new Blob([Buffer.concat([...parts, directory, end])])
}

test('Lauf mit Puls und Strecke', async () => {
  expect((await scan(heart, run)).cardio).toEqual([
    { source: 'apple_health', source_id: '2026-01-05T17:30:00Z/Running', date: '2026-01-05', type: 'run', start: '2026-01-05T17:30:00Z', duration_min: 30.5, distance_km: 5.2, avg_hr: 147, max_hr: 175 },
  ])
})

test('Arten, Einheiten und fehlende Angaben', async () => {
  const { cardio } = await scan(
    workout('Running', '2026-01-01 08:00:00 +0100', '', '20', '<MetadataEntry key="HKIndoorWorkout" value="1"/>'),
    workout('Cycling', '2026-01-02 08:00:00 +0100', 'totalDistance="10" totalDistanceUnit="mi"'),
    workout('Cycling', '2026-01-02 18:00:00 +0100', '', '45', '<MetadataEntry key="HKIndoorWorkout" value="1"/>'),
    workout('Elliptical', '2026-01-02 20:00:00 +0100', '', '15', '<MetadataEntry key="HKIndoorWorkout" value="1"/>'),
    workout('Swimming', '2026-01-03 08:00:00 +0100', '', '30', '<WorkoutStatistics type="HKQuantityTypeIdentifierDistanceSwimming" sum="1000" unit="yd"/>'),
    workout('Walking', '2026-01-04 08:00:00 +0100', 'totalDistance="3" totalDistanceUnit="Seemeilen"'),
    workout('DiscSports', '2026-01-05 08:00:00 +0100', 'totalDistance="0" totalDistanceUnit="km"'),
    '<Workout workoutActivityType="HKWorkoutActivityTypeRowing" startDate="2026-01-06 08:00:00 +0100" endDate="2026-01-06 08:10:00 +0100"/>',
  )
  expect(cardio.map((c) => [c.type, c.distance_km, c.note, c.duration_min])).toEqual([
    ['treadmill', undefined, undefined, 20],
    ['bike', 16.093, undefined, 30.5],
    ['indoor_bike', undefined, undefined, 45],
    ['elliptical', undefined, undefined, 15],
    ['swim', 0.914, undefined, 30],
    ['walk', undefined, undefined, 30.5],
    ['other', undefined, 'Disc Sports', 30.5],
    ['row', undefined, undefined, 10],
  ])
})

test('Was keine Ausdauer ist, wird gezählt statt übernommen', async () => {
  const h = await scan(
    workout('TraditionalStrengthTraining', '2025-06-01 18:00:00 +0200'),
    workout('FunctionalStrengthTraining', '2026-01-02 18:00:00 +0100'),
    workout('Yoga', '2026-01-02 08:00:00 +0100'),
    workout('Running', '2026-01-03 08:00:00 +0100', '', '0.4'),
    workout('Running', 'gestern'),
    workout('Running', '2999-01-01 08:00:00 +0100'),
  )
  expect(h.cardio).toEqual([])
  expect(skippedText(h, '2026-01-01')).toEqual(['1 × Krafttraining, das trägst du unter Training ein', '1 × Yoga, Dehnen und Ähnliches', '1 × kürzer als eine Minute', '2 × unlesbar'])
  expect(skippedText(h, '2020-01-01')[0]).toMatch(/^2 ×/)
})

test('Dieselbe Einheit aus zwei Apps zählt einmal, die mit Puls bleibt', async () => {
  const other = workout('Running', '2026-01-05 18:31:00 +0100', 'totalDistance="5" totalDistanceUnit="km"', '29')
  for (const parts of [[run, other], [other, run]]) {
    const h = await scan(...parts)
    expect(h.cardio.map((c) => c.avg_hr)).toEqual([147])
    expect(h.skipped.twice).toHaveLength(1)
  }
  expect((await scan(run, workout('Running', '2026-01-05 19:30:00 +0100'), workout('Cycling', '2026-01-05 18:30:00 +0100'))).cardio).toHaveLength(3)
})

test('Teile eines Workouts überschreiben nicht das Ganze', async () => {
  const part = `<WorkoutActivity uuid="1" startDate="2026-01-05 18:30:00 +0100"><WorkoutStatistics type="HKQuantityTypeIdentifierDistanceWalkingRunning" sum="1" unit="km"/></WorkoutActivity>`
  expect((await scan(run.replace('</Workout>', `${part}</Workout>`))).cardio[0]!.distance_km).toBe(5.2)
})

test('Stücke jeder Größe ergeben dasselbe', async () => {
  const text = xml(heart.repeat(30), run, heart.repeat(30), workout('Cycling', '2026-01-06 08:00:00 +0100'))
  const want = await scanHealth(stream(text, 1e6))
  expect(want.cardio).toHaveLength(2)
  for (const step of [1, 13, 64, 1000]) expect(await scanHealth(stream(text, step))).toEqual(want)
})

test('ZIP: Name in jeder Sprache, gepackt und ungepackt', async () => {
  for (const [name, stored] of [['apple_health_export/export.xml', false], ['apple_health_export/Export.xml', true], ['apple_health_export/导出.xml', false]] as const) {
    const file = zip({ 'apple_health_export/export_cda.xml': `<ClinicalDocument>${'x'.repeat(5000)}</ClinicalDocument>`, 'apple_health_export/workout-routes/route.gpx': '<gpx/>', [name]: xml(run) }, stored)
    expect(await isZip(file)).toBe(true)
    const shares: number[] = []
    expect((await readHealth(file, (s) => shares.push(s))).cardio).toHaveLength(1)
    expect(shares.at(-1)).toBe(1)
  }
})

test('Falsche und kaputte Dateien', async () => {
  await expect(readHealth(zip({ 'foto.jpg': 'x' }))).rejects.toThrow('kein Export aus Apple Health')
  await expect(readHealth(zip({ 'a.xml': '<andere/>' }))).rejects.toThrow('kein Export aus Apple Health')
  const good = zip({ 'export.xml': xml(run, heart.repeat(500)) })
  await expect(readHealth(good.slice(0, good.size / 2))).rejects.toThrow('beschädigt')
  await expect(readHealth(new Blob([]))).rejects.toThrow('beschädigt')
  const bytes = new Uint8Array(await good.arrayBuffer())
  bytes.fill(0xff, 100, 200)
  await expect(readHealth(new Blob([bytes]))).rejects.toThrow('beschädigt')
  expect(await isZip(new Blob(['{}']))).toBe(false)
})

const route = (path: string) =>
  `<WorkoutRoute sourceName="Uhr" startDate="2026-01-05 18:30:00 +0100" endDate="2026-01-05 19:00:30 +0100"><MetadataEntry key="HKMetadataKeySyncVersion" value="2"/><FileReference path="${path}"/></WorkoutRoute>`
const gpx = (...points: [number, number][]) => `<gpx><trk><trkseg>${points.map(([lon, lat]) => `<trkpt lon="${lon}" lat="${lat}"><ele>1</ele></trkpt>`).join('')}</trkseg></trk></gpx>`

test('Strecken kommen aus den GPX-Dateien der Einheiten ab dem Tag', async () => {
  const outdoor = (type: string, day: string, ...paths: string[]) => workout(type, `${day} 18:30:00 +0100`, '', '30', paths.map(route).join(''))
  const file = zip({
    'apple_health_export/Export.xml': xml(
      outdoor('Running', '2026-01-05', '/workout-routes/route_2026-01-05_6.30pm.gpx', '/workout-routes/teil2.gpx'),
      outdoor('Cycling', '2026-01-06', '/workout-routes/fehlt.gpx'),
      outdoor('Hiking', '2026-01-07', '/workout-routes/route_Ü.gpx'),
      outdoor('Running', '2025-12-01', '/workout-routes/alt.gpx'),
      workout('Running', '2026-01-08 18:30:00 +0100', '', '30', `<MetadataEntry key="HKIndoorWorkout" value="1"/>${route('/workout-routes/alt.gpx')}`),
    ),
    'apple_health_export/workout-routes/route_2026-01-05_6.30pm.gpx': gpx([10, 50], [10.1, 50.1]),
    'apple_health_export/workout-routes/teil2.gpx': gpx([10.2, 50.2], [10.3, 50.1]),
    ['apple_health_export/workout-routes/route_Ü.gpx'.normalize('NFD')]: gpx([11, 51], [11.1, 51]),
    'apple_health_export/workout-routes/alt.gpx': gpx([12, 52], [12.1, 52]),
  })
  const h = await readHealth(file)
  const routes: Routes = new Map()
  const shares: number[] = []
  await readRoutes(file, h, '2026-01-01', routes, (s) => shares.push(s))
  expect(shares).toEqual([1 / 3, 2 / 3, 1])
  const lines = (from: string) => (JSON.parse(healthFile(h, from, routes)) as { cardio: { route?: string[] }[] }).cardio.map((c) => c.route?.map(unpack))
  expect(lines('2026-01-01')).toEqual([[[[10, 50], [10.1, 50.1]], [[10.2, 50.2], [10.3, 50.1]]], undefined, [[[11, 51], [11.1, 51]]], undefined])
  // Wählt man einen früheren Tag, kommt nur das Fehlende dazu.
  await readRoutes(file, h, '2025-01-01', routes, (s) => shares.push(s))
  expect(shares).toHaveLength(4)
  expect(lines('2025-01-01')[0]).toEqual([[[12, 52], [12.1, 52]]])
  await expect(readRoutes(file.slice(0, 500), h, '2025-01-01', new Map())).rejects.toThrow('beschädigt')
})

test('Doppelte Einheit: Die Strecke der anderen App geht nicht verloren', async () => {
  const other = workout('Running', '2026-01-05 18:31:00 +0100', '', '29', route('/workout-routes/a.gpx'))
  for (const parts of [[run, other], [other, run]]) {
    const h = await scan(...parts)
    expect([...h.paths]).toEqual([[h.cardio[0]!.source_id, ['/workout-routes/a.gpx']]])
    expect(h.cardio[0]!.avg_hr).toBe(147)
  }
})

test('Datei für die Vorschau enthält nur Neueres', async () => {
  const h = await scan(run, workout('Cycling', '2026-01-04 08:00:00 +0100'))
  expect(h.cardio).toHaveLength(2)
  expect(JSON.parse(healthFile(h, '2026-01-05'))).toEqual({ format: 'gymdeck', version: 1, cardio: [h.cardio[1]] })
})
