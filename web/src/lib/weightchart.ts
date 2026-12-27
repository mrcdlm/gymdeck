// Lage der Punkte im Gewichtsverlauf. Reine Rechnung, gezeichnet wird in WeightChart.svelte.
import { addDays, daysBetween } from './dates'
import { scale } from './scale'

export interface Week {
  monday: string
  meanG: number
  /** Zur vorigen Woche mit Werten, null = es gibt keine. */
  changeG: number | null
  days: { date: string; weightG: number }[]
}

/** Gerade durch die Wochenmittel, vom ersten bis zum letzten gewogenen Tag. */
export interface Trend {
  from: string
  to: string
  fromG: number
  toG: number
  perWeekG: number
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
  /** Trendlinie, leer unter drei Wochen. */
  trend: Point[]
  ticks: { y: number; g: number }[]
}

/** Verlauf der letzten Wochen bis heute. weeks: neueste zuerst, wie vom Server. */
export function weightChart(weeks: Week[], today: string, back: number, box: { left: number; right: number; top: number; bottom: number }, trend: Trend | null = null): WeightChart {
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

  const values = [...all.map((d) => d.weightG), ...(trend ? [trend.fromG, trend.toG] : [])]
  const [low, high] = values.length ? [Math.min(...values), Math.max(...values)] : [0, 0]
  const { min, max, ticks } = scale(low, high, 500)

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
    trend: trend
      ? [
          { x: x(daysBetween(from, trend.from)), y: y(trend.fromG) },
          { x: x(daysBetween(from, trend.to)), y: y(trend.toG) },
        ]
      : [],
    ticks: values.length ? ticks.map((g) => ({ g, y: y(g) })) : [],
  }
}
