import { expect, it } from 'vitest'
import { countText, withLocal } from './calendar'
import { startWorkout, type Workout } from './workout'

const local = (id: string, date: string, sets: number): Workout => ({
  ...startWorkout(null, {}, date).workout,
  id,
  exercises: [{ id: 'e', exerciseId: 'x', sets: 3, min: 8, max: 12, restS: 0, superset: 0, note: '', removed: false, changedAt: 1, done: Array.from({ length: sets }, (_, i) => ({ id: `${i}`, weightG: 0, value: 10, warmup: false, deleted: false, changedAt: 1 })) }],
})

it('ergänzt Trainings vom Gerät, die der Server noch nicht kennt', () => {
  const server = { workouts: [{ id: 'a', date: '2026-01-05', name: 'Plan A', sets: 1 }, { id: 'alt', date: '2026-01-06', name: 'Plan B', sets: 2 }], cardio: [] }
  const list = withLocal(server, [local('a', '2026-01-05', 3), local('neu', '2026-01-07', 2), local('leer', '2026-01-08', 0), local('später', '2026-02-01', 1)], '2026-01-01', '2026-01-31').workouts
  expect(list.map((w) => [w.id, w.sets]).sort()).toEqual([['a', 3], ['alt', 2], ['neu', 2]])
  expect(withLocal(null, [local('neu', '2026-01-07', 2)], '2026-01-01', '2026-01-31').workouts).toHaveLength(1)
})

it('fasst zusammen', () => {
  expect([countText(2, 1), countText(0, 3), countText(0, 0)]).toEqual(['2× Gym · 1× Ausdauer', '3× Ausdauer', ''])
})
