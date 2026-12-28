import { describe, expect, it } from 'vitest'
import { isBest, percentText, type Point, pointText, scoreText, sparkline, type Strength, strengthChart, strongest, volumeChange, volumeText } from './progress'

// Alle Werte sind erfunden.
const point = (date: string, score: number): Point => ({ workoutId: date, date, day: 'Plan A', score, weightG: 90_000, value: 10, volumeG: 0 })

describe('Texte', () => {
  it('nennt Werte mit Einheit', () => {
    expect(scoreText('oneRepMax', 104_533)).toBe('104,5 kg')
    expect(scoreText('extra', 5000)).toBe('+5 kg')
    expect(scoreText('extra', 0)).toBe('0 kg')
    expect(scoreText('reps', 12)).toBe('12 Wdh')
    expect(scoreText('seconds', 60)).toBe('60 s')
    expect([percentText(20), percentText(-3), percentText(0)]).toEqual(['+20 %', '−3 %', '±0 %'])
    expect(volumeText(6_500_400)).toBe('6.500 kg')
    expect([1_380_000, -1_380_000, 400, 0].map(volumeChange)).toEqual(['+1.380 kg', '−1.380 kg', '±0 kg', '±0 kg'])
  })
  it('nennt den besten Satz je nach Satzart', () => {
    const p = point('2026-01-05', 0)
    expect(pointText({ ...p, weightG: 82_500 }, 'weight')).toBe('82,5 kg × 10')
    expect(pointText({ ...p, weightG: 0 }, 'bodyweight')).toBe('10 Wdh')
    expect(pointText({ ...p, weightG: 5000 }, 'bodyweight')).toBe('+5 × 10')
    expect(pointText({ ...p, weightG: 0, value: 45 }, 'time')).toBe('45 s')
  })
})

describe('strongest', () => {
  const of = (id: string, changePct: number | null) => ({ id, changePct }) as Strength
  it('zeigt die größte Steigerung zuerst, ohne Steigerung die Reihenfolge vom Server', () => {
    expect(strongest([of('a', null), of('b', 5), of('c', 20), of('d', -3), of('e', 7)]).map((e) => e.id)).toEqual(['c', 'e', 'b'])
    expect(strongest([of('a', null), of('b', null)]).map((e) => e.id)).toEqual(['a', 'b'])
  })
})

describe('sparkline', () => {
  it('zeichnet von links nach rechts, mehr ist oben', () => {
    expect(sparkline([10, 30, 20], 48, 22, 3)).toEqual([[3, 19], [24, 3], [45, 11]])
  })
  it('liegt bei gleichen Werten in der Mitte und braucht zwei', () => {
    expect(sparkline([5, 5], 48, 22, 3)).toEqual([[3, 11], [45, 11]])
    expect(sparkline([5], 48, 22, 3)).toEqual([])
  })
})

describe('strengthChart', () => {
  const box = { left: 0, right: 100, top: 0, bottom: 100 }
  it('ordnet nach Datum, nicht nach Anzahl', () => {
    const c = strengthChart([point('2026-01-01', 100_000), point('2026-01-03', 110_000), point('2026-01-11', 120_000)], 'oneRepMax', box)
    expect(c.points.map((p) => p.x)).toEqual([0, 20, 100])
    expect(c.points.map((p) => p.y)).toEqual([100, 50, 0])
    expect(c.ticks.map((t) => t.n)).toEqual([100_000, 105_000, 110_000, 115_000, 120_000])
  })
  it('kommt mit einem Tag zurecht', () => {
    expect(strengthChart([point('2026-01-01', 10)], 'reps', box).points[0]!.x).toBe(50)
    expect(strengthChart([point('2026-01-01', 10), point('2026-01-01', 11)], 'reps', box).points.map((p) => p.x)).toEqual([0, 100])
  })
})

describe('Bestwert', () => {
  it('gilt, wenn der letzte Wert der beste ist', () => {
    expect(isBest({ last: point('2026-01-05', 120), best: point('2026-01-05', 120), workouts: 2 })).toBe(true)
    expect(isBest({ last: point('2026-01-05', 110), best: point('2026-01-05', 120), workouts: 2 })).toBe(false)
  })

  it('gilt nicht nach dem ersten Training', () => expect(isBest({ last: point('2026-01-05', 120), best: point('2026-01-05', 120), workouts: 1 })).toBe(false))
})
