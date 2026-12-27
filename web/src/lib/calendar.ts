// Was an welchem Tag trainiert wurde, für Woche und Kalender.
import type { Cardio } from './cardio'
import { authed } from './session.svelte'
import { activeExercises, type Workout, workingSets } from './workout'

export interface CalendarWorkout {
  id: string
  date: string
  name: string
  sets: number
}

export interface Calendar {
  workouts: CalendarWorkout[]
  cardio: Cardio[]
}

export const loadCalendar = (from: string, to: string) => authed<Calendar>('GET', `/calendar?from=${from}&to=${to}`)

/** Ergänzt Trainings vom Gerät, die der Server noch nicht kennt. Das Gerät hat immer den neueren Stand. */
export function withLocal(server: Calendar | null, local: Workout[], from: string, to: string): Calendar {
  const mine = local
    .filter((w) => w.date >= from && w.date <= to)
    .map((w): CalendarWorkout => ({ id: w.id, date: w.date, name: w.dayName, sets: activeExercises(w).flatMap(workingSets).length }))
    .filter((w) => w.sets > 0)
  const ids = new Set(local.map((w) => w.id))
  return { workouts: [...(server?.workouts ?? []).filter((w) => !ids.has(w.id)), ...mine], cardio: server?.cardio ?? [] }
}

/** „2× Gym · 1× Ausdauer“, leer wenn nichts war. */
export const countText = (gym: number, cardio: number) => [gym && `${gym}× Gym`, cardio && `${cardio}× Ausdauer`].filter(Boolean).join(' · ')
