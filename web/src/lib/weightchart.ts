// Lage der Punkte im Gewichtsverlauf. Reine Rechnung, gezeichnet wird in WeightChart.svelte.
import { addDays, daysBetween } from './dates'

export interface Week {
  monday: string
  meanG: number
  /** Zur vorigen Woche mit Werten, null = es gibt keine. */
  changeG: number | null
  days: { date: string; weightG: number }[]
}

interface Point {
  x: number
  y: number
}

export interface WeightChart {
  from: string
  to: string
  days: (Point & { date: string; weightG: number })[]
  /** Wochendurchschnitt, jeweils in der Mitte der gewogenen Tage. */
  means: (Point & { monday: string; meanG: number })[]
  ticks: { y: number; g: number }[]
}

const STEPS = [500, 1000, 2000, 5000, 10_000, 20_000, 50_000, 100_000]

/** Verlauf der letzten Wochen bis heute. weeks: neueste zuerst, wie vom Server. */
export function weightChart(weeks: Week[], today: string, back: number, box: { left: number; right: number; top: number; bottom: number }): WeightChart {
  const oldest = addDays(today, -7 * back)
  const shown = weeks
    .filter((w) => w.monday >= oldest)
    .toReversed()
    .map((w) => ({ ...w, days: w.days.toSorted((a, b) => a.date.localeCompare(b.date)) }))
  const all = shown.flatMap((w) => w.days)
  const first = all[0]?.date ?? today
  const last = all.at(-1)?.date ?? today
  const to = last > today ? last : today
  // Mindestens zwei Wochen, sonst wirken drei Tage wie ein langer Verlauf.
  const from = first < addDays(to, -13) ? first : addDays(to, -13)

  const values = all.map((d) => d.weightG)
  const [low, high] = values.length ? [Math.min(...values), Math.max(...values)] : [0, 0]
  const step = STEPS.find((s) => Math.ceil(high / s) - Math.floor(low / s) <= 4) ?? 200_000
  const min = Math.floor(low / step) * step
  const max = Math.max(Math.ceil(high / step) * step, min + step)

  const x = (days: number) => box.left + (days / daysBetween(from, to)) * (box.right - box.left)
  const y = (g: number) => box.bottom - ((g - min) / (max - min)) * (box.bottom - box.top)
  return {
    from,
    to,
    days: all.map((d) => ({ ...d, x: x(daysBetween(from, d.date)), y: y(d.weightG) })),
    means: shown.map((w) => ({
      monday: w.monday,
      meanG: w.meanG,
      x: x(w.days.reduce((sum, d) => sum + daysBetween(from, d.date), 0) / w.days.length),
      y: y(w.meanG),
    })),
    ticks: values.length ? Array.from({ length: Math.round((max - min) / step) + 1 }, (_, i) => ({ g: min + i * step, y: y(min + i * step) })) : [],
  }
}
