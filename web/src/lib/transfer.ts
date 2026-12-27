// Vorschau eines Imports, wie sie der Server liefert. Hier steht nur, was die Oberfläche daraus macht.
import type { Kind } from './workout'

type Status = 'new' | 'same' | 'changed' | 'deleted'

export interface PreviewWorkout {
  id: string
  date: string
  name: string
  exercises: number
  sets: number
  status: Status
  /** An diesem Tag gibt es schon ein anderes Training. Vielleicht ist es dasselbe. */
  sameDay: boolean
}

export interface Preview {
  problems: { line: number; text: string }[]
  notes: string[]
  unknown: { name: string; kind: Kind; workouts: number; suggestion: string }[]
  exercises: string[]
  programs: { name: string; status: Status }[]
  workouts: PreviewWorkout[]
}

/** Neues ist vorausgewählt. Was etwas überschreibt, zurückholt oder doppelt sein könnte, wählt man selbst. */
export const preselected = (w: PreviewWorkout) => w.status === 'new' && !w.sameDay

/** Auswahl nach einer neuen Vorschau: Eigene Entscheidungen bleiben, solange sich am Training nichts geändert hat. */
export function select(next: PreviewWorkout[], before: PreviewWorkout[], chosen: ReadonlySet<string>): Set<string> {
  const known = new Map(before.map((w) => [w.id, w.status]))
  return new Set(next.filter((w) => w.status !== 'same' && (known.get(w.id) === w.status ? chosen.has(w.id) : preselected(w))).map((w) => w.id))
}

export interface Group {
  title: string
  hint: string
  workouts: PreviewWorkout[]
}

/** Teilt die Trainings danach auf, was mit ihnen passiert. Leere Gruppen fehlen. */
export function groups(list: PreviewWorkout[]): Group[] {
  return [
    { title: 'Neu', hint: '', workouts: list.filter(preselected) },
    {
      title: 'Vielleicht doppelt',
      hint: 'An diesen Tagen gibt es in gymdeck schon ein Training. Wähle nur aus, was wirklich fehlt.',
      workouts: list.filter((w) => w.status === 'new' && w.sameDay),
    },
    {
      title: 'Geändert',
      hint: 'Diese Trainings stehen in gymdeck anders. Was du auswählst, wird mit dem Stand aus der Datei überschrieben.',
      workouts: list.filter((w) => w.status === 'changed'),
    },
    { title: 'Gelöscht', hint: 'Diese Trainings hast du in gymdeck gelöscht. Was du auswählst, kommt zurück.', workouts: list.filter((w) => w.status === 'deleted') },
  ].filter((g) => g.workouts.length)
}

/** „1 Training“, „3 Trainings“ */
export const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** Name aus dem Header der Antwort, z. B. gymdeck-2026-01-05.json. */
export const fileName = (header: string | null, fallback: string) => /filename="([\w.-]+)"/.exec(header ?? '')?.[1] ?? fallback
