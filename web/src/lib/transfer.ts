// Vorschau eines Imports, wie sie der Server liefert. Hier steht nur, was die Oberfläche daraus macht.
import { cardioText, type CardioType, types } from './cardio'
import { bodyKg } from './format'
import type { Kind } from './workout'

/** route: Die Einheit ist da, nur ihre aufgezeichnete Strecke kommt dazu. */
type Status = 'new' | 'same' | 'changed' | 'deleted' | 'route'

interface Base {
  /** ID, beim Gewicht der Tag */
  key: string
  date: string
  status: Status
  /** An diesem Tag gibt es schon etwas Ähnliches. Vielleicht ist es dasselbe. */
  sameDay: boolean
}

/** Was null oder leer ist, lässt der Server weg. */
export type PreviewEntry = Base &
  (
    | { kind: 'workout'; name?: string; exercises?: number; sets?: number }
    | { kind: 'cardio'; /** nur bei Sonstigem, z. B. „Tennis“ */ name?: string; type: CardioType; durationS?: number; distanceM?: number; route?: boolean }
    | { kind: 'weight'; weightG: number }
  )

export interface Preview {
  problems: { line: number; text: string }[]
  notes: string[]
  unknown: { name: string; kind: Kind; workouts: number; suggestion: string }[]
  exercises: string[]
  programs: { name: string; status: Status }[]
  entries: PreviewEntry[]
}

/** „1 Training“, „3 Trainings“ */
export const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

const names = { workout: ['Training', 'Trainings'], cardio: ['Ausdauereinheit', 'Ausdauereinheiten'], weight: ['Gewicht', 'Gewichte'] } as const

/** „3 Trainings“, bei gemischten Arten „3 Einträge“. */
export function countEntries(list: PreviewEntry[]): string {
  const kind = list[0]?.kind
  const [one, many] = kind && list.every((e) => e.kind === kind) ? names[kind] : ['Eintrag', 'Einträge']
  return count(list.length, one, many)
}

/** Was der Server übernommen hat, z. B. „2 Trainings, 1 Gewicht“. */
export const doneText = (done: { workouts: number; cardio: number; weights: number; exercises: number; programs: number }) =>
  (
    [
      [done.workouts, ...names.workout],
      [done.cardio, ...names.cardio],
      [done.weights, ...names.weight],
      [done.exercises, 'Übung', 'Übungen'],
      [done.programs, 'Programm', 'Programme'],
    ] as const
  )
    .filter(([n]) => n > 0)
    .map(([n, one, many]) => count(n, one, many))
    .join(', ') || 'nichts, alles war schon da'

export function entryText(e: PreviewEntry): string {
  if (e.kind === 'weight') return `Körpergewicht · ${bodyKg(e.weightG)} kg`
  if (e.kind === 'cardio') {
    const { durationS = null, distanceM = null } = e
    return [e.name || types[e.type], cardioText({ durationS, distanceM, avgHr: null, maxHr: null, paceS: 0, perM: 0, perHM: 0 }), e.route && 'mit Strecke'].filter(Boolean).join(' · ')
  }
  return `${e.name ?? ''} · ${count(e.exercises ?? 0, 'Übung', 'Übungen')}, ${count(e.sets ?? 0, 'Satz', 'Sätze')}`
}

/** Neues ist vorausgewählt. Was etwas überschreibt, zurückholt oder doppelt sein könnte, wählt man selbst. */
export const preselected = (e: PreviewEntry) => e.status === 'route' || (e.status === 'new' && !e.sameDay)

/** Auswahl nach einer neuen Vorschau: Eigene Entscheidungen bleiben, solange sich am Eintrag nichts geändert hat. */
export function select(next: PreviewEntry[], before: PreviewEntry[], chosen: ReadonlySet<string>): Set<string> {
  const known = new Map(before.map((e) => [e.key, e.status]))
  return new Set(next.filter((e) => e.status !== 'same' && (known.get(e.key) === e.status ? chosen.has(e.key) : preselected(e))).map((e) => e.key))
}

export interface Group {
  title: string
  hint: string
  entries: PreviewEntry[]
}

/** Teilt die Einträge danach auf, was mit ihnen passiert. Leere Gruppen fehlen. */
export function groups(list: PreviewEntry[]): Group[] {
  return [
    { title: 'Neu', hint: '', entries: list.filter((e) => e.status === 'new' && !e.sameDay) },
    {
      title: 'Strecke ergänzen',
      hint: 'Diese Einheiten hast du schon. Dazu kommt nur die aufgezeichnete Strecke für die Karte.',
      entries: list.filter((e) => e.status === 'route'),
    },
    {
      title: 'Vielleicht doppelt',
      hint: 'An diesen Tagen gibt es in gymdeck schon etwas Ähnliches. Wähle nur aus, was wirklich fehlt.',
      entries: list.filter((e) => e.status === 'new' && e.sameDay),
    },
    {
      title: 'Geändert',
      hint: 'Das steht in gymdeck anders. Was du auswählst, wird mit dem Stand aus der Datei überschrieben.',
      entries: list.filter((e) => e.status === 'changed'),
    },
    { title: 'Gelöscht', hint: 'Das hast du in gymdeck gelöscht. Was du auswählst, kommt zurück.', entries: list.filter((e) => e.status === 'deleted') },
  ].filter((g) => g.entries.length)
}

/** Name aus dem Header der Antwort, z. B. gymdeck-2026-01-05.json. */
export const fileName = (header: string | null, fallback: string) => /filename="([\w.-]+)"/.exec(header ?? '')?.[1] ?? fallback
