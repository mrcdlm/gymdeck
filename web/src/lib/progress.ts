// Auswertung vom Server und wie sie in Worten aussieht. Gerechnet wird nur im Backend.
import { daysBetween } from './dates'
import { decimal, kg, setText } from './format'
import { scale } from './scale'
import type { Kind } from './workout'

export type Measure = 'oneRepMax' | 'extra' | 'reps' | 'seconds'

/** Bester Satz einer Übung in einem Training. score ist je nach Messwert Gramm, Wiederholungen oder Sekunden. */
export interface Point {
  workoutId: string
  date: string
  day: string
  score: number
  weightG: number
  value: number
  volumeG: number
}

export interface Strength {
  id: string
  name: string
  kind: Kind
  measure: Measure
  first: Point
  last: Point
  best: Point
  workouts: number
  /** Veränderung seit dem ersten Training in Prozent. */
  changePct: number | null
  /** Messwert der letzten Trainings, ältestes zuerst. */
  trail: number[]
}

export interface Muscle {
  name: string
  sets: number
  /** 0 = untrainiert, 1 = bis 7 Sätze, 2 = bis 15, 3 = ab 16 */
  level: number
  /** Übungen der letzten 28 Tage, die mit den meisten Sätzen zuerst. */
  exercises: { id: string; sets: number }[]
}

export interface Progress {
  muscles: Muscle[]
  /** Zuletzt trainierte zuerst. */
  exercises: Strength[]
  /** Älteste zuerst. */
  weeks: { monday: string; workouts: number; volumeG: number }[]
  workouts: { id: string; date: string; day: string; volumeG: number }[]
}

/** Abschluss eines Trainings, verglichen nur mit früheren. */
export interface Summary {
  sets: number
  volumeG: number
  /** Letztes Training derselben Einheit. */
  previous: { date: string; sets: number; volumeG: number; changeG: number } | null
  records: { exerciseId: string; kind: Kind; measure: Measure; score: number; before: number; weightG: number; value: number }[]
}

export const measures: Record<Measure, string> = {
  oneRepMax: 'Geschätztes Maximum für eine Wiederholung',
  extra: 'Größtes Zusatzgewicht',
  reps: 'Meiste Wiederholungen in einem Satz',
  seconds: 'Längster Satz',
}

export function scoreParts(measure: Measure, score: number): [value: string, unit: string] {
  if (measure === 'reps') return [`${score}`, 'Wdh']
  if (measure === 'seconds') return [`${score}`, 's']
  return [`${measure === 'extra' && score > 0 ? '+' : ''}${decimal(score / 1000, 1)}`, 'kg']
}

export const scoreText = (measure: Measure, score: number) => scoreParts(measure, score).join(' ')

export const percentText = (pct: number) => (pct === 0 ? '±0 %' : `${pct > 0 ? '+' : '−'}${Math.abs(pct)} %`)

/** Bester Satz, z. B. „90 kg × 10“. */
export const pointText = (p: Pick<Point, 'weightG' | 'value'>, kind: Kind) => (kind === 'weight' ? `${kg(p.weightG)} kg × ${p.value}` : kind === 'bodyweight' && !p.weightG ? `${p.value} Wdh` : setText(p, kind))

/** Volumen als „6.500 kg“. */
export const volumeText = (grams: number) => `${Math.round(grams / 1000).toLocaleString('de-DE')} kg`

/** Veränderung des Volumens, z. B. „+320 kg“. */
export function volumeChange(grams: number): string {
  const text = volumeText(Math.abs(grams))
  return text === '0 kg' ? '±0 kg' : `${grams > 0 ? '+' : '−'}${text}`
}

export const setsText = (n: number) => (n === 1 ? '1 Satz' : `${n} Sätze`)

/** Der letzte Wert ist auch der beste. Nach dem ersten Training sagt das noch nichts. */
export const isBest = (e: Pick<Strength, 'last' | 'best' | 'workouts'>) => e.workouts > 1 && e.last.score === e.best.score

/** Die Übungen mit der größten Steigerung. Solange es keine gibt, die zuletzt trainierten. */
export const strongest = (list: Strength[], count = 3) => list.toSorted((a, b) => (b.changePct ?? -Infinity) - (a.changePct ?? -Infinity) || 0).slice(0, count)

/** Punkte der kleinen Verlaufslinie. Ein einzelner Wert ergibt keine Linie, gleiche Werte liegen in der Mitte. */
export function sparkline(values: number[], width: number, height: number, edge: number): [x: number, y: number][] {
  if (values.length < 2) return []
  const [low, high] = [Math.min(...values), Math.max(...values)]
  const round = (n: number) => Math.round(n * 10) / 10
  return values.map((v, i) => [
    round(edge + (i / (values.length - 1)) * (width - 2 * edge)),
    round(high === low ? height / 2 : height - edge - ((v - low) / (high - low)) * (height - 2 * edge)),
  ])
}

/** Lage der Punkte im Kraftverlauf. points: ältester zuerst. */
export function strengthChart(points: Point[], measure: Measure, box: { left: number; right: number; top: number; bottom: number }) {
  const scores = points.map((p) => p.score)
  const axis = scale(Math.min(...scores), Math.max(...scores), measure === 'reps' ? 1 : measure === 'seconds' ? 5 : 1000)
  const [from, to] = [points[0]!.date, points.at(-1)!.date]
  const days = daysBetween(from, to)
  const y = (n: number) => box.bottom - ((n - axis.min) / (axis.max - axis.min)) * (box.bottom - box.top)
  return {
    from,
    to,
    points: points.map((p, i) => ({
      ...p,
      // Alles am selben Tag: gleichmäßig verteilen, sonst lägen die Punkte übereinander.
      x: box.left + (days ? daysBetween(from, p.date) / days : points.length > 1 ? i / (points.length - 1) : 0.5) * (box.right - box.left),
      y: y(p.score),
    })),
    ticks: axis.ticks.map((n) => ({ n, y: y(n) })),
  }
}
