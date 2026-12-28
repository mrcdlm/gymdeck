import { expect, test } from 'vitest'
import { type Cardio, cardioText as text, emptyForm, fromForm, toForm } from './cardio'
import { append } from './pages'

const cardioText = (c: Cardio) => text(c).replaceAll('\u00a0', ' ')

const run: Cardio = {
  id: 'a',
  type: 'run',
  date: '2026-01-05',
  time: '18:30',
  durationS: 1805,
  distanceM: 5003,
  avgHr: 140,
  maxHr: 170,
  note: 'am Kanal',
  source: 'manual',
  route: false,
  paceS: 361,
  perM: 1000,
  perHM: 0,
}

test('Zeile in der Liste', () => {
  expect(cardioText(run)).toBe('5 km · 30:05 min · 6:01 min/km · Puls Ø 140 · max. 170')
  expect(cardioText({ ...run, durationS: 3905, distanceM: 27400, paceS: 0, perHM: 25260, avgHr: null })).toBe('27,4 km · 1:05:05 h · 25,3 km/h · Puls max. 170')
  expect(cardioText({ ...run, distanceM: 800, paceS: 135, perM: 100, avgHr: null, maxHr: null })).toBe('800 m · 30:05 min · 2:15 min/100 m')
  expect(cardioText({ ...run, distanceM: 5000, durationS: 1200, paceS: 120, perM: 500, avgHr: null, maxHr: null })).toBe('5 km · 20:00 min · 2:00 min/500 m')
  expect(cardioText({ ...run, distanceM: null, paceS: 0, avgHr: null, maxHr: null })).toBe('30:05 min')
})

test('Öffnen und unverändert speichern ändert nichts', () => {
  for (const c of [run, { ...run, durationS: 3600, avgHr: null }, { ...run, durationS: null, time: '' }, { ...run, durationS: 7325, distanceM: null }]) {
    const { type, date, time, durationS, distanceM, avgHr, maxHr, note } = c
    expect(fromForm(toForm(c))).toEqual({ type, date, time, durationS, distanceM, avgHr, maxHr, note })
  }
})

test('Eingaben', () => {
  const form = emptyForm('a', '2026-01-05', 'bike')
  expect(fromForm(form)).toMatchObject({ durationS: null, distanceM: null, avgHr: null })
  expect(fromForm({ ...form, minutes: '90', km: '5.25' })).toMatchObject({ durationS: 5400, distanceM: 5250 })
  expect(() => fromForm({ ...form, km: 'weit' })).toThrow('Strecke: „weit“')
  expect(() => fromForm({ ...form, minutes: '32:30' })).toThrow('Minuten')
})

test('Nachladen zeigt nichts doppelt', () => {
  expect(append({ entries: ['a', 'b'], more: true }, { entries: ['b', 'c'], more: false }, (e) => e)).toEqual({ entries: ['a', 'b', 'c'], more: false })
})
