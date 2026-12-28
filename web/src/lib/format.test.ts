import { describe, expect, it } from 'vitest'
import { bodyKg, changeText, clock, goalText, kg, parseCount, parseKg, pastDate, planText, setText, shortDate, today } from './format'

describe('Gewichte', () => {
  it('schreibt deutsch', () => {
    expect([80000, 82500, 1250, 0].map(kg)).toEqual(['80', '82,5', '1,25', '0'])
  })
  it('liest Komma und Punkt', () => {
    expect(['82,5', '82.5', ' 80 ', '0', '1,25'].map(parseKg)).toEqual([82500, 82500, 80000, 0, 1250])
  })
  it('nennt die Veränderung', () => {
    expect([-500, 1234, 2000, 0, -40].map(changeText)).toEqual(['−0,5 kg', '+1,2 kg', '+2,0 kg', 'unverändert', 'unverändert'])
    expect([bodyKg(80_000), bodyKg(80_250), bodyKg(80_250, 3)]).toEqual(['80,0', '80,3', '80,25'])
  })
  it('lehnt Unsinn ab', () => {
    expect(['', '-5', '8,', ',5', '1e3', '80 kg', '2001', '1.000,5'].map(parseKg)).toEqual(Array(8).fill(null))
    expect(['12', ' 8 ', '', '8,5', '-1', 'x'].map(parseCount)).toEqual([12, 8, null, null, null, null])
  })
})

describe('Zeiten', () => {
  it('rundet die Pause auf, damit 0:00 erst am Ende steht', () => {
    expect([120, 84, 0.2, 0, -5].map(clock)).toEqual(['2:00', '1:24', '0:01', '0:00', '0:00'])
  })
  it('nimmt das Datum in Deutschland', () => {
    expect(today(new Date('2026-01-05T23:30:00Z'))).toBe('2026-01-06')
    expect(shortDate('2026-01-06')).toBe('06.01.')
  })
})

describe('Ziele', () => {
  const plan = { sets: 3, min: 8, max: 12 }
  const goal = (weightG: number, values: number[], more = {}) => ({ weightG, values, new: false, raised: false, ...more })
  it('nennt Gewicht und Wiederholungen', () => {
    expect(goalText(plan, goal(80000, [12, 12, 10]), 'weight')).toBe('80 kg · 12 / 12 / 10')
    expect(goalText(plan, goal(80000, [12, 12, 12]), 'weight')).toBe('80 kg · 3 × 12')
    expect(goalText(plan, goal(85000, [], { raised: true }), 'weight')).toBe('85 kg · 3 × 8–12')
  })
  it('nennt ohne Historie nur den Bereich', () => {
    expect(goalText(plan, goal(0, [], { new: true }), 'weight')).toBe('3 × 8–12')
    expect(goalText(plan, undefined, 'weight')).toBe('3 × 8–12')
  })
  it('kennt Körpergewicht und Zeit', () => {
    expect(goalText(plan, goal(0, [9, 9, 9]), 'bodyweight')).toBe('3 × 9')
    expect(goalText(plan, goal(2500, [9, 9, 9]), 'bodyweight')).toBe('+2,5 kg · 3 × 9')
    expect(goalText(plan, goal(0, [45, 60]), 'time')).toBe('45 / 60 s')
    expect(planText({ sets: 2, min: 60, max: 60 }, 'time')).toBe('2 × 60 s')
    expect(setText({ weightG: 80000, value: 12 }, 'weight')).toBe('80 × 12')
    expect(setText({ weightG: 0, value: 12 }, 'bodyweight')).toBe('12')
  })
})

describe('pastDate', () => {
  it('nennt das Jahr nur, wenn es nicht das aktuelle ist', () => {
    expect(pastDate('2026-12-26', '2026-12-28')).toBe('Sa., 26. Dez.')
    expect(pastDate('2025-12-26', '2026-01-02')).toBe('Fr., 26. Dez. 2025')
  })
})
