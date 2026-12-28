// Ausdauer: Texte und Eingaben. Das Tempo rechnet der Server aus.
import { ApiError } from './api'
import { clock, decimal, parseCount, parseKg } from './format'

export const types = {
  run: 'Laufen',
  treadmill: 'Laufband',
  walk: 'Gehen',
  hike: 'Wandern',
  bike: 'Rad',
  indoor_bike: 'Ergometer',
  elliptical: 'Crosstrainer',
  row: 'Rudern',
  stairs: 'Treppe/Stepper',
  swim: 'Schwimmen',
  other: 'Sonstige',
}
export type CardioType = keyof typeof types

export interface Cardio {
  id: string
  type: CardioType
  date: string
  /** „18:30“ oder leer */
  time: string
  durationS: number | null
  distanceM: number | null
  avgHr: number | null
  maxHr: number | null
  note: string
  source: string
  /** Es gibt eine aufgezeichnete Strecke */
  route: boolean
  /** Sekunden je perM Meter, 0 = unbekannt */
  paceS: number
  perM: number
  /** Meter je Stunde, 0 = unbekannt */
  perHM: number
}

export const durationText = (s: number) =>
  s < 3600 ? `${clock(s)} min` : `${Math.floor(s / 3600)}:${String(Math.floor((s % 3600) / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')} h`

export const distanceText = (m: number) => (m < 1000 ? `${m} m` : `${decimal(m / 1000, 2)} km`)

function speedText(c: Pick<Cardio, 'paceS' | 'perM' | 'perHM'>): string {
  if (c.perHM) return `${decimal(c.perHM / 1000, 1)} km/h`
  return c.paceS ? `${clock(c.paceS)} min/${c.perM === 1000 ? 'km' : `${c.perM} m`}` : ''
}

/** „5 km · 30:00 min · 6:00 min/km · Ø 140 · max. 170“, ohne das, was fehlt. */
export const cardioText = (c: Pick<Cardio, 'durationS' | 'distanceM' | 'paceS' | 'perM' | 'perHM' | 'avgHr' | 'maxHr'>) =>
  [
    c.distanceM && distanceText(c.distanceM),
    c.durationS && durationText(c.durationS),
    speedText(c),
    c.avgHr && `Puls Ø ${c.avgHr}`,
    c.maxHr && `${c.avgHr ? '' : 'Puls '}max. ${c.maxHr}`,
  ]
    .filter(Boolean)
    .map((part) => String(part).replaceAll(' ', '\u00a0')) // Zahl und Einheit bleiben in einer Zeile
    .join(' · ')

/** Was im Formular steht. Die Dauer hat drei Felder, denn die Zifferntastatur am iPhone hat keinen Doppelpunkt. */
export interface CardioForm {
  id: string
  type: CardioType
  date: string
  time: string
  hours: string
  minutes: string
  seconds: string
  km: string
  avgHr: string
  maxHr: string
  note: string
}

export const emptyForm = (id: string, date: string, type: CardioType): CardioForm => ({
  id,
  type,
  date,
  time: '',
  hours: '',
  minutes: '',
  seconds: '',
  km: '',
  avgHr: '',
  maxHr: '',
  note: '',
})

export function toForm(c: Cardio): CardioForm {
  const s = c.durationS
  const text = (n: number | null) => (n === null ? '' : String(n))
  return {
    id: c.id,
    type: c.type,
    date: c.date,
    time: c.time,
    hours: s !== null && s >= 3600 ? String(Math.floor(s / 3600)) : '',
    minutes: s === null ? '' : String(Math.floor((s % 3600) / 60)),
    seconds: s !== null && s % 60 ? String(s % 60) : '',
    km: c.distanceM === null ? '' : decimal(c.distanceM / 1000, 3),
    avgHr: text(c.avgHr),
    maxHr: text(c.maxHr),
    note: c.note,
  }
}

function read(name: string, text: string, parse: (text: string) => number | null): number | null {
  if (!text.trim()) return null
  const n = parse(text)
  if (n === null) throw new ApiError(422, `${name}: „${text.trim()}“ ist keine gültige Zahl`)
  return n
}

/** Anfrage an den Server. Der prüft die Grenzen, hier geht es nur um lesbare Zahlen. */
export function fromForm(f: CardioForm) {
  const [h, m, s] = [read('Stunden', f.hours, parseCount), read('Minuten', f.minutes, parseCount), read('Sekunden', f.seconds, parseCount)]
  return {
    type: f.type,
    date: f.date,
    time: f.time,
    durationS: (h ?? 0) * 3600 + (m ?? 0) * 60 + (s ?? 0) || null,
    distanceM: read('Strecke', f.km, parseKg), // Kilometer in Meter ist dieselbe Rechnung wie Kilo in Gramm
    avgHr: read('Puls im Schnitt', f.avgHr, parseCount),
    maxHr: read('Höchster Puls', f.maxHr, parseCount),
    note: f.note.trim(),
  }
}
