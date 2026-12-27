// Ablauf eines Trainings und Abgleich mit dem Server als reine Funktionen, ohne Speicher und ohne Netz.

export type Kind = 'weight' | 'bodyweight' | 'time'
export type Schedule = 'rotation' | 'weekdays' | 'free'

export interface Exercise {
  id: string
  name: string
  kind: Kind
  stepG: number
  muscles: string[]
  archived: boolean
  /** Fehlt bei Daten, die noch von einer älteren Version auf dem Gerät liegen. */
  settings?: Setting[]
  /** Nur auf dem Gerät: Zeitpunkt der Änderung an den Einstellungen, solange sie nicht übertragen ist. */
  unsent?: number
}

/** Frei benannte Einstellung, z. B. „Sitzhöhe“ mit „4“. Der Wert darf leer sein. */
export interface Setting {
  name: string
  value: string
}

export const MAX_SETTINGS = 12

export interface Plan {
  exerciseId: string
  sets: number
  min: number
  max: number
  restS: number
  /** Gleiche Zahl = gleicher Supersatz, 0 = keiner. */
  superset: number
  note: string
}

export interface ProgramExercise extends Plan {
  id: string
}

export interface ProgramDay {
  id: string
  name: string
  weekday: number
  exercises: ProgramExercise[]
}

export interface Program {
  id: string
  name: string
  schedule: Schedule
  active: boolean
  days: ProgramDay[]
}

export interface WorkoutSet {
  id: string
  weightG: number
  value: number
  warmup: boolean
  deleted: boolean
  changedAt: number
}

export interface WorkoutExercise extends Plan {
  id: string
  removed: boolean
  changedAt: number
  done: WorkoutSet[]
}

export interface Workout {
  id: string
  dayId: string
  dayName: string
  date: string
  startedAt: string | null
  endedAt: string | null
  note: string
  deleted: boolean
  changedAt: number
  exercises: WorkoutExercise[]
}

export interface Goal {
  weightG: number
  /** Leer heißt: Ziel ist der ganze Bereich. */
  values: number[]
  new: boolean
  raised: boolean
  /** Seit einigen Trainings kein Fortschritt, deshalb mit weniger Gewicht neu aufbauen. */
  lowered?: boolean
}

export interface Last {
  date: string
  sets: { weightG: number; value: number }[]
}

export interface Overview {
  muscles: string[]
  exercises: Exercise[]
  programs: Program[]
  last: Record<string, Last>
  goals: Record<string, Goal>
  nextDayId: string
}

/** Ein Training auf dem Gerät. */
export interface Entry {
  workout: Workout
  /** Noch nicht übertragene Teile: ID und Änderungszeit von Training, Übung oder Satz. */
  open: Record<string, number>
  /** Ziele vom Beginn des Trainings, je Übung im Training. */
  goals: Record<string, Goal>
}

export interface Changeable {
  id: string
  changedAt: number
}

/** Änderungszeit, die immer nach der vorigen liegt, auch wenn die Uhr des Geräts nachgeht. */
export const stamp = (previous: number, now = Date.now()) => Math.max(now, previous + 1)

export const isOpen = (e: Entry) => Object.keys(e.open).length > 0

export const isRunning = (w: Workout) => w.startedAt !== null && w.endedAt === null && !w.deleted

export const defaultPlan = (exerciseId: string): Plan => ({ exerciseId, sets: 3, min: 8, max: 12, restS: 120, superset: 0, note: '' })

export const newId = () => crypto.randomUUID()

/** Alles an einem Eintrag gilt als geändert, z. B. bei einem neuen Training. */
function allOpen(w: Workout): Record<string, number> {
  const items: Changeable[] = [w, ...w.exercises, ...w.exercises.flatMap((e) => e.done)]
  return Object.fromEntries(items.map((x) => [x.id, x.changedAt]))
}

export function startWorkout(day: ProgramDay | null, goals: Record<string, Goal>, date: string, now = Date.now()): Entry {
  const kept: Record<string, Goal> = {}
  const exercises = (day?.exercises ?? []).map((e): WorkoutExercise => {
    const id = newId()
    const goal = goals[e.id]
    if (goal) kept[id] = goal
    return { ...e, id, removed: false, changedAt: now, done: [] }
  })
  const workout: Workout = {
    id: newId(),
    dayId: day?.id ?? '',
    dayName: day?.name ?? 'Freies Training',
    date,
    startedAt: new Date(now).toISOString(),
    endedAt: null,
    note: '',
    deleted: false,
    changedAt: now,
    exercises,
  }
  return { workout, open: allOpen(workout), goals: kept }
}

export const activeExercises = (w: Workout) => w.exercises.filter((e) => !e.removed)
export const visibleSets = (e: WorkoutExercise) => e.done.filter((s) => !s.deleted)
export const workingSets = (e: WorkoutExercise) => e.done.filter((s) => !s.deleted && !s.warmup)
export const isDone = (e: WorkoutExercise) => workingSets(e).length >= e.sets

/** Nächste Übung mit offenen Sätzen, beginnend nach der aktuellen. */
export function nextExercise(w: Workout, currentId: string): WorkoutExercise | undefined {
  const list = activeExercises(w)
  const at = list.findIndex((e) => e.id === currentId)
  return [...list.slice(at + 1), ...list.slice(0, Math.max(at, 0))].find((e) => !isDone(e))
}

/**
 * Was nach einem erledigten Satz kommt. Im Supersatz geht es ohne Pause zur nächsten Übung der Gruppe,
 * die Pause folgt erst nach der ganzen Runde.
 */
export function afterSet(w: Workout, id: string): { id: string; rest: number } {
  const list = activeExercises(w)
  const current = list.find((e) => e.id === id)
  if (!current) return { id, rest: 0 }
  const group = current.superset ? list.filter((e) => e.superset === current.superset) : [current]
  const rounds = workingSets(current).length
  const behind = group.find((e) => !isDone(e) && workingSets(e).length < rounds)
  if (behind) return { id: behind.id, rest: 0 }
  const finished = list.every(isDone)
  return { id: (group.find((e) => !isDone(e)) ?? current).id, rest: finished ? 0 : current.restS }
}

/** Vorschlag für den nächsten Satz. Ein heute geändertes Gewicht gilt für die übrigen Sätze weiter. */
export function suggest(e: WorkoutExercise, kind: Kind, goal: Goal | undefined, last: Last | undefined): { weightG: number | null; value: number } {
  const done = workingSets(e)
  const known = goal && !goal.new ? goal.weightG : last?.sets[0]?.weightG
  const weightG = done.at(-1)?.weightG ?? known ?? (kind === 'weight' ? null : 0)
  return { weightG, value: goal?.values[done.length] ?? goal?.values.at(-1) ?? e.min }
}

/** Ende eines Trainings. Wer das Abschließen vergessen hat, bekommt die Zeit des letzten Satzes. */
export function endTime(w: Workout, now = Date.now()): string {
  const start = w.startedAt ? Date.parse(w.startedAt) : now
  const last = Math.max(start, ...w.exercises.flatMap(visibleSets).map((s) => s.changedAt))
  return new Date(now - last > 3_600_000 ? last : Math.max(now, start)).toISOString()
}

/** Entfernt aus open, was genau so übertragen wurde. Inzwischen erneut Geändertes bleibt offen. */
export function settle(open: Record<string, number>, sent: Record<string, number>): Record<string, number> {
  return Object.fromEntries(Object.entries(open).filter(([id, at]) => sent[id] !== at))
}

export const newestFirst = (a: Workout, b: Workout) =>
  b.date.localeCompare(a.date) || (b.startedAt ?? '').localeCompare(a.startedAt ?? '')

/** Übernimmt die Liste des Servers. Trainings mit offenen Änderungen bleiben, wie sie auf dem Gerät sind. */
export function reconcile(local: Entry[], server: Workout[]): Entry[] {
  const byId = new Map(local.map((e) => [e.workout.id, e]))
  const open = local.filter(isOpen)
  const openIds = new Set(open.map((e) => e.workout.id))
  const fresh = server.filter((w) => !openIds.has(w.id)).map((workout): Entry => ({ workout, open: {}, goals: byId.get(workout.id)?.goals ?? {} }))
  return [...open, ...fresh].sort((a, b) => newestFirst(a.workout, b.workout))
}

/** Noch nicht übertragene Einstellungen gehen vor, sonst verschwänden sie beim Abgleich. */
export function keepUnsent(local: Exercise[], server: Exercise[]): Exercise[] {
  const mine = new Map(local.filter((e) => e.unsent).map((e) => [e.id, e]))
  return server.map((e) => {
    const { settings, unsent } = mine.get(e.id) ?? {}
    return unsent ? { ...e, settings, unsent } : e
  })
}

/** Räumt Eingaben auf: ohne Leerzeichen am Rand und ohne leere Zeilen. Fehlt irgendwo der Name, kommt null. */
export function cleanSettings(list: Setting[]): Setting[] | null {
  const out = list.map((s) => ({ name: s.name.trim(), value: s.value.trim() })).filter((s) => s.name || s.value)
  return out.every((s) => s.name) ? out : null
}

/** Vorschläge für den Namen: was schon bei anderen Übungen steht, dann Übliches. Was es hier schon gibt, fehlt. */
export function settingNames(exercises: Exercise[], list: Setting[]): string[] {
  const count = new Map<string, number>()
  for (const { name } of exercises.flatMap((e) => e.settings ?? [])) count.set(name, (count.get(name) ?? 0) + 1)
  const own = [...count.keys()].sort((a, b) => count.get(b)! - count.get(a)!)
  const used = new Set(list.map((s) => s.name.trim()))
  return [...new Set([...own, 'Sitzhöhe', 'Rückenlehne', 'Griff', 'Fußposition'])].filter((n) => !used.has(n)).slice(0, 4)
}

/** Supersätze neu nummerieren: Eine Gruppe sind nur direkt aufeinanderfolgende Übungen, mindestens zwei. */
export function regroup<T extends { superset: number }>(list: T[]): T[] {
  let group = 0
  return list.map((e, i) => {
    const same = (x: T | undefined) => e.superset !== 0 && x?.superset === e.superset
    if (!same(list[i - 1])) {
      if (!same(list[i + 1])) return { ...e, superset: 0 }
      group++
    }
    return { ...e, superset: group }
  })
}

/** Verbindet eine Übung mit der darüber zu einem Supersatz oder löst sie davon. */
export function linkSuperset<T extends { superset: number }>(list: T[], index: number, linked: boolean): T[] {
  // Verbindungen statt Nummern betrachten: Eintrag i gehört zu i − 1.
  const links = list.map((e, i) => (i === index ? linked && i > 0 : i > 0 && e.superset !== 0 && list[i - 1]?.superset === e.superset))
  let group = 0
  return regroup(list.map((e, i) => ({ ...e, superset: links[i] ? group : ++group })))
}

export function move<T>(list: T[], from: number, by: number): T[] {
  const to = from + by
  if (to < 0 || to >= list.length) return list
  const out = [...list]
  out.splice(to, 0, ...out.splice(from, 1))
  return out
}
