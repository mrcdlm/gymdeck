import { describe, expect, it } from 'vitest'
import { type Week, weightChart } from './weightchart'

// Erfundene Werte, neueste zuerst.
const week = (monday: string, meanG: number, days: [string, number][]): Week => ({ monday, meanG, changeG: null, days: days.map(([date, weightG]) => ({ date, weightG })) })
const weeks = [
  week('2026-01-12', 80_000, [['2026-01-13', 80_500], ['2026-01-12', 79_500]]),
  week('2026-01-05', 81_000, [['2026-01-05', 81_000]]),
  week('2025-06-02', 95_000, [['2025-06-02', 95_000]]),
]
const box = { left: 0, right: 100, top: 0, bottom: 100 }

describe('weightChart', () => {
  it('zeigt nur die letzten Wochen, älteste links', () => {
    const c = weightChart(weeks, '2026-01-18', 12, box)
    expect(c.days.map((d) => d.date)).toEqual(['2026-01-05', '2026-01-12', '2026-01-13'])
    expect([c.from, c.to]).toEqual(['2026-01-05', '2026-01-18'])
    expect(c.days[0]!.x).toBe(0)
    expect(c.means.map((m) => m.meanG)).toEqual([81_000, 80_000])
    expect(c.means[1]!.x).toBeCloseTo((7.5 / 13) * 100)
  })
  it('hat runde Linien, und alles liegt dazwischen', () => {
    const c = weightChart(weeks, '2026-01-18', 12, box)
    expect(c.ticks.map((t) => t.g)).toEqual([79_500, 80_000, 80_500, 81_000])
    for (const p of [...c.days, ...c.means]) {
      expect(p.y).toBeGreaterThanOrEqual(0)
      expect(p.y).toBeLessThanOrEqual(100)
    }
    expect(weightChart(weeks, '2026-01-18', 60, box).ticks.length).toBeLessThanOrEqual(5)
  })
  it('zeichnet die Trendlinie zwischen erstem und letztem Tag', () => {
    const c = weightChart(weeks, '2026-01-18', 12, box, { from: '2026-01-05', to: '2026-01-18', fromG: 81_500, toG: 79_500, perWeekG: -1000 })
    expect(c.trend.map((p) => p.x)).toEqual([0, 100])
    expect(c.trend.map((p) => Math.round(p.y))).toEqual([17, 83])
    expect(weightChart(weeks, '2026-01-18', 12, box).trend).toEqual([])
  })
  it('kommt mit einem oder keinem Wert zurecht', () => {
    const one = weightChart([week('2026-01-05', 80_000, [['2026-01-05', 80_000]])], '2026-01-05', 12, box)
    expect([one.from, one.days[0]!.x, Number.isFinite(one.days[0]!.y)]).toEqual(['2025-12-23', 100, true])
    expect(weightChart([], '2026-01-05', 12, box)).toMatchObject({ days: [], means: [], ticks: [] })
  })
})
