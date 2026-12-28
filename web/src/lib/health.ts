// Export aus Apple Health. Alles hier läuft auf dem Gerät: Zum Server gehen nur Ausdauer-Workouts, der Rest bleibt hier.
import { ApiError } from './api'
import type { CardioType } from './cardio'
import { addDays } from './dates'
import { today } from './format'
import { pack, parseGpx } from './route'
import { brokenZip, unzip, zipEntries } from './zip'

interface HealthCardio {
  source: 'apple_health'
  source_id: string
  date: string
  type: CardioType
  start: string
  duration_min: number
  distance_km?: number
  avg_hr?: number
  max_hr?: number
  note?: string
}

export interface Health {
  cardio: HealthCardio[]
  /** Dateien mit der aufgezeichneten Strecke, nach source_id */
  paths: Map<string, string[]>
  /** Datum jedes ausgelassenen Eintrags, nach Grund */
  skipped: Record<Skip, string[]>
}

type Skip = 'strength' | 'calm' | 'short' | 'twice' | 'broken'

const cardioTypes: Record<string, CardioType> = {
  Running: 'run',
  Walking: 'walk',
  Hiking: 'hike',
  Cycling: 'bike',
  HandCycling: 'bike',
  Elliptical: 'elliptical',
  Rowing: 'row',
  StairClimbing: 'stairs',
  Stairs: 'stairs',
  Swimming: 'swim',
}
/** In Räumen heißt die Art anders. */
const indoorTypes: Partial<Record<CardioType, CardioType>> = { run: 'treadmill', bike: 'indoor_bike' }

/** Krafttraining trägt man in gymdeck ein, Ruhiges ist keine Ausdauer. */
const noCardio: Record<string, Skip> = {
  TraditionalStrengthTraining: 'strength',
  FunctionalStrengthTraining: 'strength',
  CoreTraining: 'strength',
  Barre: 'calm',
  Cooldown: 'calm',
  Flexibility: 'calm',
  MindAndBody: 'calm',
  Pilates: 'calm',
  PreparationAndRecovery: 'calm',
  TaiChi: 'calm',
  Yoga: 'calm',
}

/** Namen für „Sonstige“. Was hier fehlt, behält seinen englischen Namen. */
const names: Record<string, string> = {
  Badminton: 'Badminton',
  Basketball: 'Basketball',
  Boxing: 'Boxen',
  CardioDance: 'Tanzen',
  Climbing: 'Klettern',
  CrossCountrySkiing: 'Langlauf',
  CrossTraining: 'Crosstraining',
  DownhillSkiing: 'Ski alpin',
  Golf: 'Golf',
  Handball: 'Handball',
  HighIntensityIntervalTraining: 'HIIT',
  JumpRope: 'Seilspringen',
  Kickboxing: 'Kickboxen',
  MartialArts: 'Kampfsport',
  MixedCardio: 'Gemischtes Cardio',
  Other: 'Anderes Training',
  PaddleSports: 'Paddeln',
  SkatingSports: 'Skaten',
  Snowboarding: 'Snowboarden',
  Soccer: 'Fußball',
  SocialDance: 'Tanzen',
  StepTraining: 'Step-Training',
  Surfing: 'Surfen',
  SwimBikeRun: 'Triathlon',
  TableTennis: 'Tischtennis',
  Tennis: 'Tennis',
  Volleyball: 'Volleyball',
  WaterFitness: 'Wassergymnastik',
}

const meters: Record<string, number> = { m: 1, km: 1000, mi: 1609.344, yd: 0.9144, ft: 0.3048 }
const seconds: Record<string, number> = { s: 1, min: 60, hr: 3600 }

const entities: Record<string, string> = { lt: '<', gt: '>', amp: '&', quot: '"', apos: "'" }
const attributes = (tag: string) =>
  Object.fromEntries([...tag.matchAll(/([\w:.-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g)].map((m) => [m[1]!, (m[2] ?? m[3] ?? '').replace(/&(lt|gt|amp|quot|apos);/g, (_, e: string) => entities[e]!)]))

/** „2026-01-05 18:30:00 +0100“ in Millisekunden, sonst NaN. */
function moment(text = ''): number {
  const m = /^(\d{4}-\d\d-\d\d) (\d\d:\d\d:\d\d) ([+-]\d\d)(\d\d)$/.exec(text)
  return m ? Date.parse(`${m[1]}T${m[2]}${m[3]}:${m[4]}`) : NaN
}

/** Wert mal Faktor der Einheit. Unbekannte Einheiten ergeben NaN, geraten wird nicht. */
const measure = (value: string | undefined, unit: string | undefined, factors: Record<string, number>) => (value ? Number(value) * (factors[unit ?? ''] ?? NaN) : NaN)

const pulse = (text: string | undefined) => {
  const n = Math.round(Number(text))
  return n >= 30 && n <= 250 ? n : undefined
}

interface Session {
  from: number
  to: number
  entry: HealthCardio
  paths: string[]
}

/** Sammelt Workouts aus einzelnen XML-Elementen. */
class Collector {
  private sessions: Session[] = []
  private skipped: Health['skipped'] = { strength: [], calm: [], short: [], twice: [], broken: [] }
  private last = addDays(today(), 1)

  workout(xml: string) {
    // Teile eines Workouts (z. B. beim Triathlon) haben eigene Werte. Es zählen die des ganzen.
    const [head = '', ...parts] = xml.replace(/<WorkoutActivity[ >][^]*?<\/WorkoutActivity>/g, '').match(/<(?:[^>"']|"[^"]*"|'[^']*')*>/g) ?? []
    const a = attributes(head)
    const activity = (a['workoutActivityType'] ?? '').replace('HKWorkoutActivityType', '')
    const from = moment(a['startDate'])
    const date = this.day(from)
    const given = measure(a['duration'], a['durationUnit'], seconds)
    const duration = Math.round(given > 0 ? given : (moment(a['endDate']) - from) / 1000)
    if (!activity || !date || !(duration >= 0 && duration <= 86_400)) return void this.skipped.broken.push(date)
    if (noCardio[activity]) return void this.skipped[noCardio[activity]].push(date)
    if (duration < 60) return void this.skipped.short.push(date)

    let distance = measure(a['totalDistance'], a['totalDistanceUnit'], meters)
    let indoor = false
    let hr: Record<string, string> = {}
    const paths: string[] = []
    for (const part of parts) {
      const p = attributes(part)
      if (part.startsWith('<FileReference') && /\.gpx$/i.test(p['path'] ?? '')) paths.push(p['path']!)
      if (part.startsWith('<MetadataEntry') && p['key'] === 'HKIndoorWorkout') indoor = p['value'] === '1'
      if (!part.startsWith('<WorkoutStatistics')) continue
      if (p['type'] === 'HKQuantityTypeIdentifierHeartRate') hr = p
      if (p['type']?.startsWith('HKQuantityTypeIdentifierDistance')) distance = measure(p['sum'], p['unit'], meters)
    }
    const outdoor = cardioTypes[activity] ?? 'other'
    const type = (indoor && indoorTypes[outdoor]) || outdoor
    const start = new Date(from).toISOString().replace('.000', '')
    const [avg, max] = [pulse(hr['average']), pulse(hr['maximum'])]
    const km = Math.round(distance) / 1000
    const entry: HealthCardio = {
      source: 'apple_health',
      source_id: `${start}/${activity}`,
      date,
      type,
      start,
      duration_min: Math.round((duration / 60) * 10_000) / 10_000,
      ...(km > 0 && km <= 1000 && { distance_km: km }),
      ...(avg && { avg_hr: avg }),
      ...(max && max >= (avg ?? 0) && { max_hr: max }),
      ...(type === 'other' && { note: names[activity] ?? activity.replace(/([a-z])([A-Z])/g, '$1 $2').slice(0, 80) }),
    }
    this.sessions.push({ from, to: from + duration * 1000, entry, paths: indoor ? [] : paths })
  }

  result(): Health {
    // Dieselbe Einheit aus zwei Apps (z. B. Uhr und Lauf-App): Die mit Puls bleibt, sonst die mit Strecke.
    const worth = ({ entry: e }: Session) => (e.avg_hr ? 2 : 0) + (e.distance_km ? 1 : 0)
    const kind = ({ entry: e }: Session) => (e.type === 'treadmill' ? 'run' : e.type === 'indoor_bike' ? 'bike' : (e.note ?? e.type))
    const kept: Session[] = []
    for (const s of this.sessions.sort((a, b) => a.from - b.from || a.to - b.to)) {
      const i = kept.findIndex((k) => kind(k) === kind(s) && 2 * (Math.min(k.to, s.to) - Math.max(k.from, s.from)) >= Math.min(k.to - k.from, s.to - s.from))
      if (i < 0) kept.push(s)
      else {
        this.skipped.twice.push(s.entry.date)
        const [best, other] = worth(s) > worth(kept[i]!) ? [s, kept[i]!] : [kept[i]!, s]
        // Die Strecke hat vielleicht nur die andere App aufgezeichnet.
        kept[i] = { ...best, paths: best.paths.length ? best.paths : other.paths }
      }
    }
    return {
      cardio: kept.map((s) => s.entry),
      paths: new Map(kept.filter((s) => s.paths.length).map((s) => [s.entry.source_id, s.paths])),
      skipped: this.skipped,
    }
  }

  /** Tag in Deutschland. Leer, wenn der Zeitpunkt fehlt oder in der Zukunft liegt. */
  private day(at: number): string {
    const date = Number.isNaN(at) ? '' : today(new Date(at))
    return date <= this.last ? date : ''
  }
}

const element = /<(?:[^>"']|"[^"]*"|'[^']*')*>/y

/**
 * Geht die XML-Datei stückweise durch. Ein XML-Parser bräuchte alles auf einmal im Speicher und scheitert zudem am fehlerhaften Kopf,
 * den iOS schreibt. In Werten steht „<“ nie roh, deshalb beginnt jedes Element eindeutig.
 */
export async function scanHealth(stream: ReadableStream<Uint8Array>, progress: (bytes: number) => void = () => {}): Promise<Health> {
  const found = new Collector()
  const reader = stream.getReader()
  const decoder = new TextDecoder()
  let text = ''
  let bytes = 0
  let checked = false
  for (;;) {
    const { done, value } = await reader.read()
    text += value ? decoder.decode(value, { stream: true }) : decoder.decode()
    bytes += value?.length ?? 0
    progress(bytes)
    if (!checked && (done || text.length > 100_000)) {
      if (!text.includes('<HealthData')) {
        void reader.cancel()
        throw new ApiError(422, 'Das ist kein Export aus Apple Health')
      }
      checked = true
    }
    if (checked) text = text.slice(take(text, found))
    if (done) return found.result()
    // Ein einzelnes Workout ist höchstens ein paar Hundert Kilobyte groß.
    if (text.length > 50_000_000) throw brokenZip()
  }
}

/** Verarbeitet alles Vollständige und liefert, ab wo der Rest auf das nächste Stück warten muss. */
function take(text: string, found: Collector): number {
  let at = 0
  for (let start = text.indexOf('<Workout '); start >= 0; start = text.indexOf('<Workout ', at)) {
    element.lastIndex = start
    if (!element.test(text)) return start
    at = element.lastIndex
    if (text[at - 2] !== '/') {
      const close = text.indexOf('</Workout>', at)
      if (close < 0) return start
      at = close + 10
    }
    found.workout(text.slice(start, at))
  }
  // Das letzte angefangene Element bleibt für das nächste Stück.
  return Math.max(at, text.lastIndexOf('<'))
}

/** Liest den Export. progress bekommt den Anteil von 0 bis 1. */
export async function readHealth(file: Blob, progress: (share: number) => void = () => {}): Promise<Health> {
  // Der Name der Datei hängt von der Sprache des iPhones ab: export.xml, Export.xml, 导出.xml. Der Arztbericht endet auf _cda.xml.
  const entry = (await zipEntries(file)).filter((e) => /\.xml$/i.test(e.name) && !/_cda\.xml$/i.test(e.name) && !/(^|\/)(__MACOSX|\._)/.test(e.name)).sort((a, b) => b.size - a.size)[0]
  if (!entry) throw new ApiError(422, 'In der ZIP-Datei ist kein Export aus Apple Health')
  const stream = await unzip(file, entry)
  try {
    return await scanHealth(stream, (bytes) => progress(entry.size ? Math.min(1, bytes / entry.size) : 0))
  } catch (err) {
    throw err instanceof ApiError ? err : brokenZip()
  }
}

export const isZip = async (file: Blob) => (await file.slice(0, 4).text()) === 'PK\u0003\u0004'

/** Fertig verpackte Strecken nach source_id. Leer heißt: gelesen, aber ohne brauchbare Punkte. */
export type Routes = Map<string, string[]>

/** Liest die Strecken aller Einheiten ab dem Tag, die in routes noch fehlen. Es sind viele große Dateien, deshalb eine nach der anderen. */
export async function readRoutes(file: Blob, h: Health, from: string, routes: Routes, progress: (share: number) => void = () => {}): Promise<void> {
  const wanted = h.cardio.filter((c) => c.date >= from && h.paths.has(c.source_id) && !routes.has(c.source_id))
  if (!wanted.length) return
  try {
    // Im Archiv steht davor noch ein Ordner, dessen Name von der Sprache abhängen kann.
    const short = (name: string) => name.normalize('NFC').split('/').slice(-2).join('/')
    const files = new Map((await zipEntries(file)).filter((e) => /\.gpx$/i.test(e.name)).map((e) => [short(e.name), e]))
    for (const [i, { source_id }] of wanted.entries()) {
      const lines = []
      for (const path of h.paths.get(source_id)!) {
        const entry = files.get(short(path))
        if (entry) lines.push(...parseGpx(await new Response(await unzip(file, entry)).text()))
      }
      routes.set(source_id, pack(lines))
      progress((i + 1) / wanted.length)
    }
  } catch (err) {
    // iOS gibt eine Datei aus der Cloud nach einer Weile manchmal nicht mehr her.
    throw err instanceof DOMException && err.name === 'NotReadableError' ? new ApiError(422, 'Die ZIP-Datei lässt sich nicht mehr lesen, bitte wähle sie noch einmal') : brokenZip()
  }
}

/** Alles ab dem Tag als Datei im Format von gymdeck, für die übliche Vorschau. */
export const healthFile = (h: Health, from: string, routes: Routes = new Map()) =>
  JSON.stringify({
    format: 'gymdeck',
    version: 1,
    cardio: h.cardio.filter((c) => c.date >= from).map((c) => (routes.get(c.source_id)?.length ? { ...c, route: routes.get(c.source_id) } : c)),
  })

const reasons: Record<Skip, (n: number) => string> = {
  strength: (n) => `${n} × Krafttraining, das trägst du unter Training ein`,
  calm: (n) => `${n} × Yoga, Dehnen und Ähnliches`,
  short: (n) => `${n} × kürzer als eine Minute`,
  twice: (n) => `${n} × doppelt aus einer zweiten App`,
  broken: (n) => `${n} × unlesbar`,
}

/** Was ab dem Tag nicht übernommen wird und warum. Einträge ohne lesbares Datum zählen immer mit. */
export const skippedText = (h: Health, from: string): string[] =>
  (Object.keys(reasons) as Skip[]).flatMap((k) => {
    const n = h.skipped[k].filter((date) => !date || date >= from).length
    return n ? [reasons[k](n)] : []
  })
