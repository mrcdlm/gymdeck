import { expect, test } from 'vitest'
import { count, fileName, groups, type PreviewWorkout, select } from './transfer'

const row = (id: string, status: PreviewWorkout['status'], sameDay = false): PreviewWorkout => ({ id, status, sameDay, date: '2026-01-05', name: 'Plan A', exercises: 1, sets: 3 })
const list = [row('neu', 'new'), row('doppelt', 'new', true), row('anders', 'changed'), row('weg', 'deleted'), row('da', 'same')]

test('Nur eindeutig Neues ist vorausgewählt', () => {
  expect([...select(list, [], new Set())]).toEqual(['neu'])
})

test('Nach neuer Vorschau bleibt die eigene Auswahl, solange der Stand gleich ist', () => {
  expect([...select(list, list, new Set(['doppelt', 'da']))]).toEqual(['doppelt'])
  const before = list.map((w) => ({ ...w, status: 'changed' as const }))
  expect([...select(list, before, new Set(['doppelt', 'weg']))]).toEqual(['neu'])
})

test('Gruppen: jedes Training genau einmal, Vorhandenes fehlt', () => {
  expect(groups(list).map((g) => [g.title, g.workouts.map((w) => w.id)])).toEqual([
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
