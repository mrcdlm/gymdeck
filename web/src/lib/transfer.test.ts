import { expect, test } from 'vitest'
import { count, countEntries, doneText, entryText, fileName, groups, type PreviewEntry, select } from './transfer'

const row = (key: string, status: PreviewEntry['status'], sameDay = false): PreviewEntry => ({ key, kind: 'workout', status, sameDay, date: '2026-01-05', name: 'Plan A', exercises: 1, sets: 3 })
const list = [row('neu', 'new'), row('doppelt', 'new', true), row('anders', 'changed'), row('weg', 'deleted'), row('da', 'same')]

test('Nur eindeutig Neues ist vorausgewählt', () => {
  expect([...select(list, [], new Set())]).toEqual(['neu'])
})

test('Nach neuer Vorschau bleibt die eigene Auswahl, solange der Stand gleich ist', () => {
  expect([...select(list, list, new Set(['doppelt', 'da']))]).toEqual(['doppelt'])
  const before = list.map((w) => ({ ...w, status: 'changed' as const }))
  expect([...select(list, before, new Set(['doppelt', 'weg']))]).toEqual(['neu'])
})

test('Gruppen: jeder Eintrag genau einmal, Vorhandenes fehlt', () => {
  expect(groups(list).map((g) => [g.title, g.entries.map((e) => e.key)])).toEqual([
    ['Neu', ['neu']],
    ['Vielleicht doppelt', ['doppelt']],
    ['Geändert', ['anders']],
    ['Gelöscht', ['weg']],
  ])
  expect(groups([row('da', 'same')])).toEqual([])
})

test('Texte', () => {
  expect(count(1, 'Training', 'Trainings')).toBe('1 Training')
  expect(count(0, 'Training', 'Trainings')).toBe('0 Trainings')
  expect(fileName('attachment; filename="gymdeck-2026-01-05.json"', 'x')).toBe('gymdeck-2026-01-05.json')
  expect(fileName('attachment; filename="../böse"', 'x')).toBe('x')
  expect(fileName(null, 'x')).toBe('x')
})

test('Texte je Art', () => {
  const base = { key: 'x', date: '2026-01-05', status: 'new', sameDay: false } as const
  const run: PreviewEntry = { ...base, kind: 'cardio', type: 'run', durationS: 1830, distanceM: 5200 }
  const weight: PreviewEntry = { ...base, kind: 'weight', weightG: 80400 }
  expect([row('a', 'new'), run, weight].map((e) => entryText(e).replaceAll('\u00a0', ' '))).toEqual(['Plan A · 1 Übung, 3 Sätze', 'Laufen · 5,2 km · 30:30 min', 'Körpergewicht · 80,4 kg'])
  expect(entryText({ ...run, type: 'other', name: 'Tennis', durationS: 60, distanceM: undefined })).toMatch(/^Tennis · /)
  expect(entryText({ ...base, kind: 'workout' })).toBe(' · 0 Übungen, 0 Sätze')
  expect([[], [run], [run, run], [run, weight]].map(countEntries)).toEqual(['0 Einträge', '1 Ausdauereinheit', '2 Ausdauereinheiten', '2 Einträge'])
  expect(doneText({ workouts: 2, cardio: 0, weights: 1, exercises: 0, programs: 1 })).toBe('2 Trainings, 1 Gewicht, 1 Programm')
})
