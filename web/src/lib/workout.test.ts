import { describe, expect, it } from 'vitest'
import {
  afterSet,
  cleanSettings,
  defaultPlan,
  endTime,
  type Entry,
  type Exercise,
  isOpen,
  keepUnsent,
  linkSuperset,
  move,
  nextExercise,
  reconcile,
  regroup,
  settingNames,
  settle,
  stamp,
  startWorkout,
  suggest,
  type Workout,
  type WorkoutExercise,
} from './workout'

const set = (id: string, more = {}) => ({ id, weightG: 80000, value: 10, warmup: false, deleted: false, changedAt: 1, ...more })
const exercise = (id: string, done: number, more: Partial<WorkoutExercise> = {}): WorkoutExercise => ({
  ...defaultPlan(`x-${id}`),
  id,
  sets: 2,
  removed: false,
  changedAt: 1,
  done: Array.from({ length: done }, (_, i) => set(`${id}${i}`)),
  ...more,
})
const workout = (id: string, exercises: WorkoutExercise[] = [], more: Partial<Workout> = {}): Workout => ({
  id,
  dayId: '',
  dayName: 'Erfunden',
  date: '2026-01-05',
  startedAt: '2026-01-05T17:00:00Z',
  endedAt: null,
  note: '',
  deleted: false,
  changedAt: 1,
  exercises,
  ...more,
})

describe('Training starten', () => {
  const day = { id: 'd', name: 'Plan A', weekday: 0, exercises: [{ id: 'p', ...defaultPlan('x') }] }
  const goal = { weightG: 80000, values: [], new: false, raised: true }
  it('kopiert Vorgaben und Ziele, alles ist noch offen', () => {
    const e = startWorkout(day, { p: goal }, '2026-01-05', 5)
    const [x] = e.workout.exercises
    expect(x).toMatchObject({ exerciseId: 'x', sets: 3, done: [], changedAt: 5 })
    expect(x!.id).not.toBe('p')
    expect(e.goals).toEqual({ [x!.id]: goal })
    expect(e.open).toEqual({ [e.workout.id]: 5, [x!.id]: 5 })
  })
  it('geht auch ohne Einheit', () => {
    expect(startWorkout(null, {}, '2026-01-05').workout).toMatchObject({ dayId: '', dayName: 'Freies Training', exercises: [] })
  })
})

describe('Nach einem Satz', () => {
  it('bleibt bei der Übung und macht Pause', () => {
    expect(afterSet(workout('w', [exercise('a', 1), exercise('b', 0)]), 'a')).toEqual({ id: 'a', rest: 120 })
  })
  it('wechselt im Supersatz ohne Pause und pausiert nach der Runde', () => {
    const w = (a: number, b: number) => workout('w', [exercise('a', a, { superset: 1 }), exercise('b', b, { superset: 1 })])
    expect(afterSet(w(1, 0), 'a')).toEqual({ id: 'b', rest: 0 })
    expect(afterSet(w(1, 1), 'b')).toEqual({ id: 'a', rest: 120 })
    expect(afterSet(w(2, 1), 'a')).toEqual({ id: 'b', rest: 0 })
    expect(afterSet(w(2, 2), 'b')).toEqual({ id: 'b', rest: 0 }) // alles fertig
  })
  it('beachtet entfernte Übungen im Supersatz nicht', () => {
    const w = workout('w', [exercise('a', 1, { superset: 1 }), exercise('b', 0, { superset: 1, removed: true })])
    expect(afterSet(w, 'a')).toEqual({ id: 'a', rest: 120 })
  })
  it('findet die nächste offene Übung, auch von vorn', () => {
    const w = workout('w', [exercise('a', 0), exercise('b', 2), exercise('c', 1, { removed: true }), exercise('d', 1)])
    expect(nextExercise(w, 'a')?.id).toBe('d')
    expect(nextExercise(w, 'd')?.id).toBe('a')
    expect(nextExercise(workout('w', [exercise('a', 1), exercise('b', 2)]), 'a')).toBeUndefined()
  })
})

describe('Vorschlag', () => {
  const goal = { weightG: 80000, values: [12, 11], new: false, raised: false }
  it('folgt dem Ziel je Satz', () => {
    expect(suggest(exercise('a', 0), 'weight', goal, undefined)).toEqual({ weightG: 80000, value: 12 })
    expect(suggest(exercise('a', 1), 'weight', goal, undefined)).toEqual({ weightG: 80000, value: 11 })
    expect(suggest(exercise('a', 2), 'weight', goal, undefined)).toEqual({ weightG: 80000, value: 11 })
  })
  it('behält ein heute geändertes Gewicht, aber nicht das vom Aufwärmen', () => {
    const e = exercise('a', 0, { done: [set('1', { weightG: 40000, warmup: true })] })
    expect(suggest(e, 'weight', goal, undefined).weightG).toBe(80000)
    e.done.push(set('2', { weightG: 75000 }))
    expect(suggest(e, 'weight', goal, undefined).weightG).toBe(75000)
  })
  it('rät ohne Historie kein Gewicht', () => {
    const fresh = { weightG: 0, values: [], new: true, raised: false }
    expect(suggest(exercise('a', 0), 'weight', fresh, undefined)).toEqual({ weightG: null, value: 8 })
    expect(suggest(exercise('a', 0), 'bodyweight', fresh, undefined)).toEqual({ weightG: 0, value: 8 })
  })
  it('nimmt für eine eingetauschte Übung das letzte Gewicht', () => {
    expect(suggest(exercise('a', 0), 'weight', undefined, { date: '2026-01-01', sets: [{ weightG: 60000, value: 9 }] }).weightG).toBe(60000)
  })
})

describe('Ende', () => {
  const at = (iso: string) => Date.parse(iso)
  it('ist jetzt, oder der letzte Satz, wenn man es vergessen hat', () => {
    const w = workout('w', [exercise('a', 0, { done: [set('1', { changedAt: at('2026-01-05T17:50:00Z') })] })])
    expect(endTime(w, at('2026-01-05T18:00:00Z'))).toBe('2026-01-05T18:00:00.000Z')
    expect(endTime(w, at('2026-01-06T08:00:00Z'))).toBe('2026-01-05T17:50:00.000Z')
  })
  it('liegt nie vor dem Beginn', () => {
    expect(endTime(workout('w'), at('2026-01-05T16:00:00Z'))).toBe('2026-01-05T17:00:00.000Z')
  })
})

describe('Abgleich', () => {
  const entry = (w: Workout, open = {}): Entry => ({ workout: w, open, goals: { g: { weightG: 1, values: [], new: false, raised: false } } })
  it('vergibt immer spätere Änderungszeiten', () => {
    expect(stamp(5, 10)).toBe(10)
    expect(stamp(10, 5)).toBe(11)
  })
  it('hält offen, was während der Übertragung geändert wurde', () => {
    expect(settle({ a: 1, b: 3, c: 1 }, { a: 1, b: 2 })).toEqual({ b: 3, c: 1 })
  })
  it('überschreibt nie, was noch nicht übertragen ist', () => {
    const list = reconcile([entry(workout('a', [], { note: 'Gerät' }), { a: 1 })], [workout('a', [], { note: 'Server' })])
    expect(list).toHaveLength(1)
    expect(list[0]!.workout.note).toBe('Gerät')
    expect(isOpen(list[0]!)).toBe(true)
  })
  it('übernimmt sonst den Server und behält die Ziele', () => {
    const list = reconcile([entry(workout('a')), entry(workout('weg'))], [workout('a', [], { note: 'Server' }), workout('neu', [], { date: '2026-01-07' })])
    expect(list.map((e) => e.workout.id)).toEqual(['neu', 'a'])
    expect(list[1]).toMatchObject({ workout: { note: 'Server' }, goals: { g: {} } })
  })
})

describe('Einstellungen einer Übung', () => {
  const x = (id: string, more: Partial<Exercise> = {}): Exercise => ({ id, name: id, kind: 'weight', stepG: 5000, muscles: [], archived: false, ...more })
  const seat = [{ name: 'Sitzhöhe', value: '4' }]

  it('behält beim Abgleich, was noch nicht übertragen ist', () => {
    const local = [x('a', { settings: seat, unsent: 7 }), x('b', { settings: seat }), x('weg', { settings: seat, unsent: 7 })]
    const server = [x('a', { name: 'umbenannt', settings: [] }), x('b', { settings: [] }), x('neu')]
    expect(keepUnsent(local, server)).toEqual([x('a', { name: 'umbenannt', settings: seat, unsent: 7 }), x('b', { settings: [] }), x('neu')])
  })

  it('räumt Eingaben auf und verlangt nur einen Namen', () => {
    expect(cleanSettings([{ name: ' Sitzhöhe ', value: '4 ' }, { name: '', value: ' ' }, { name: 'Füße eng', value: '' }])).toEqual([...seat, { name: 'Füße eng', value: '' }])
    expect(cleanSettings([{ name: ' ', value: '4' }])).toBeNull()
  })

  it('schlägt zuerst eigene Namen vor und nie einen doppelt', () => {
    const own = [x('a', { settings: [...seat, { name: 'Polster', value: '2' }] }), x('b', { settings: [{ name: 'Polster', value: '3' }] }), x('c')]
    expect(settingNames(own, [])).toEqual(['Polster', 'Sitzhöhe', 'Rückenlehne', 'Griff'])
    expect(settingNames(own, [{ name: 'Polster ', value: '' }])).toEqual(['Sitzhöhe', 'Rückenlehne', 'Griff', 'Fußposition'])
  })
})

describe('Supersätze', () => {
  const list = (...n: number[]) => n.map((superset, i) => ({ id: i, superset }))
  const numbers = (l: { superset: number }[]) => l.map((e) => e.superset)
  it('löst einzelne und getrennte Gruppen auf', () => {
    expect(numbers(regroup(list(0, 5, 5, 0, 7)))).toEqual([0, 1, 1, 0, 0])
    expect(numbers(regroup(list(1, 0, 1)))).toEqual([0, 0, 0])
    expect(numbers(regroup(list(1, 1, 2, 2)))).toEqual([1, 1, 2, 2])
  })
  it('verbindet und trennt', () => {
    expect(numbers(linkSuperset(list(0, 0, 0), 1, true))).toEqual([1, 1, 0])
    expect(numbers(linkSuperset(list(1, 1, 0), 2, true))).toEqual([1, 1, 1])
    expect(numbers(linkSuperset(list(1, 1, 1, 1), 2, false))).toEqual([1, 1, 2, 2])
    expect(numbers(linkSuperset(list(1, 1), 1, false))).toEqual([0, 0])
    expect(numbers(linkSuperset(list(0, 0), 0, true))).toEqual([0, 0])
  })
  it('verschiebt nur innerhalb der Liste', () => {
    expect(move([1, 2, 3], 0, 1)).toEqual([2, 1, 3])
    expect(move([1, 2, 3], 2, 1)).toEqual([1, 2, 3])
    expect(move([1, 2, 3], 0, -1)).toEqual([1, 2, 3])
  })
})
