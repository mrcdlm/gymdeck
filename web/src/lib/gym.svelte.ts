// Trainingsdaten der App: erst auf dem Gerät speichern, dann übertragen.
import { ApiError, message } from './api'
import * as db from './db'
import { today } from './format'
import { authed } from './session.svelte'
import {
  type Changeable,
  type Entry,
  type Exercise,
  type Goal,
  isOpen,
  isRunning,
  keepUnsent,
  newestFirst,
  type Overview,
  type Program,
  type ProgramDay,
  reconcile,
  type Setting,
  settle,
  stamp,
  startWorkout,
  type Workout,
} from './workout'

/** idle: alles gut · offline: Server nicht erreichbar · failed: Server hat etwas abgelehnt */
type Sync = 'idle' | 'offline' | 'failed'

/** Stand auf dem Gerät. Erst bei saved übersteht alles ein Ende der App. */
type Storage = 'saved' | 'saving' | 'failed'

const RETRY = 30_000

let user = ''
let loaded = $state(false)
let overview = $state<Overview | null>(null)
let entries = $state<Entry[]>([])
/** Ältere Trainings, nur angezeigt und nicht auf dem Gerät gespeichert. */
let older = $state<Workout[]>([])
/** IDs aller nachgeladenen Trainings, auch wenn sie inzwischen bearbeitet wurden. */
const seen = new Set<string>()
let selected = $state('')
let sync_ = $state<Sync>('idle')
let storage = $state<Storage>('saved')
let problem = $state('')
/** Entwurf im Plan-Editor. Liegt hier, damit er einen Wechsel der Ansicht übersteht. */
let draft = $state<Program | null>(null)

export const gym = {
  /** Der Stand auf dem Gerät ist gelesen. Vorher darf nichts geändert werden. */
  get loaded() {
    return loaded
  },
  get overview() {
    return overview
  },
  get workouts(): Workout[] {
    return [...entries.map((e) => e.workout).filter((w) => !w.deleted), ...older]
  },
  get running(): Workout | undefined {
    return entries.find((e) => isRunning(e.workout))?.workout
  },
  /** Anzahl der Trainings und Übungen mit Änderungen, die nur auf diesem Gerät liegen. */
  get waiting() {
    return entries.filter(isOpen).length + unsent().length
  },
  get sync() {
    return sync_
  },
  get storage() {
    return storage
  },
  get problem() {
    return problem
  },
  /** ID des geöffneten Trainings, leer = keines. */
  get selected() {
    return selected
  },
  set selected(id: string) {
    selected = id
  },
  get draft() {
    return draft
  },
  set draft(p: Program | null) {
    draft = p
  },
  get activeProgram(): Program | undefined {
    return overview?.programs.find((p) => p.active)
  },
  exercise: (id: string): Exercise | undefined => overview?.exercises.find((e) => e.id === id),
  workout: (id: string): Workout | undefined => entries.find((e) => e.workout.id === id && !e.workout.deleted)?.workout ?? older.find((w) => w.id === id),
  /** Das Ziel vom Server geht vor. Ohne Empfang gilt das vom Beginn des Trainings. */
  goal: (workoutId: string, exerciseId: string): Goal | undefined =>
    overview?.goals[exerciseId] ?? entries.find((e) => e.workout.id === workoutId)?.goals[exerciseId],
  /** Ist etwas an diesem Training noch nicht übertragen? */
  isOpen: (workoutId: string) => entries.some((e) => e.workout.id === workoutId && isOpen(e)),
  /** Wartet dieser Teil eines Trainings noch auf die Übertragung? */
  isWaiting: (workoutId: string, id: string) => entries.find((e) => e.workout.id === workoutId)?.open[id] !== undefined,
}

const unsent = () => (overview?.exercises ?? []).filter((e) => e.unsent)

interface Batch {
  owner: string
  all: db.Saved | null
  entries: Map<string, Entry>
}

// Es schreibt immer nur einer, damit nie ein älterer Stand einen neueren überholt. Was in der Zwischenzeit
// dazukommt, sammelt sich in einem einzigen Stapel. So staut sich auch bei langsamem Speicher nichts.
let writes: Promise<void> = Promise.resolve()
let queued: Batch | null = null
let version = 0

function batch(): Batch {
  version++
  storage = 'saving'
  if (queued?.owner === user) return queued
  const mine: Batch = { owner: user, all: null, entries: new Map() }
  queued = mine
  writes = writes.then(async () => {
    if (queued === mine) queued = null
    try {
      await db.save(mine.owner, mine.all, [...mine.entries.values()])
      if (!queued) storage = 'saved'
    } catch (err) {
      console.error('Speicher auf dem Gerät:', err)
      storage = 'failed'
      problem = 'Auf diesem Gerät lässt sich nichts speichern. Schließe die App nicht, bevor alles übertragen ist.'
    }
  })
  return mine
}

function persistEntry(entry: Entry) {
  // Ging zuletzt etwas schief, fehlt vielleicht mehr als dieser Eintrag.
  if (storage === 'failed') persistAll()
  else batch().entries.set(entry.workout.id, $state.snapshot(entry))
}

function persistAll() {
  const b = batch()
  b.all = { overview: $state.snapshot(overview), entries: $state.snapshot(entries) }
  b.entries.clear()
}

function reset(next: string) {
  user = next
  loaded = false
  overview = draft = null
  entries = []
  older = []
  seen.clear()
  selected = problem = ''
  sync_ = 'idle'
  storage = 'saved'
}

/** Öffnet die Daten eines Benutzers. Nach erneuter Anmeldung geht es mit der Übertragung weiter. */
export async function open(id: string) {
  if (id === user) return sync()
  reset(id)
  try {
    const saved = await db.load(id)
    if (user !== id) return
    overview = saved.overview
    entries = saved.entries.sort((a, b) => newestFirst(a.workout, b.workout))
  } catch (err) {
    if (user !== id) return
    console.error('Speicher auf dem Gerät:', err)
    problem = 'Auf diesem Gerät lässt sich nichts speichern. Ohne Empfang geht nichts.'
  }
  // Nach einem Neustart mitten im Training geht es dort weiter.
  if (location.pathname === '/training') selected = gym.running?.id ?? ''
  loaded = true
  // Bitte an den Browser, die Daten nicht von selbst zu löschen. Ein Nein ändert nichts.
  void navigator.storage?.persist?.().catch(() => undefined)
  await sync()
}

/** Beim Zurückkehren: Vielleicht hat ein anderer Tab inzwischen etwas geändert. */
export async function resume() {
  if (!loaded) return
  const [owner, before] = [user, version]
  try {
    await writes
    const saved = await db.load(owner)
    if (user === owner && version === before && saved.overview) {
      overview = saved.overview
      entries = saved.entries.sort((a, b) => newestFirst(a.workout, b.workout))
    }
  } catch {
    // Dann gilt weiter der Stand im Arbeitsspeicher.
  }
  await sync()
}

/** Löscht die Daten beim Abmelden vom Gerät, außer es ist noch etwas nicht übertragen. */
export async function forget() {
  const [owner, waiting] = [user, gym.waiting]
  if (!owner || waiting) return
  reset('')
  await writes
  await db.remove(owner).catch((err: unknown) => console.error('Speicher auf dem Gerät:', err))
}

let running: Promise<void> | null = null
let again = false
let pull = false
let retry: ReturnType<typeof setTimeout> | undefined

/** Überträgt Offenes und holt danach den Stand des Servers, wenn full gesetzt ist. Läuft nie doppelt. */
export function sync(full = true): Promise<void> {
  pull ||= full
  again = true
  running ??= (async () => {
    while (again) {
      again = false
      await once()
    }
  })().finally(() => (running = null))
  return running
}

async function once() {
  const owner = user
  if (!owner || !loaded) return
  clearTimeout(retry)
  let failed = ''
  try {
    for (const id of entries.filter(isOpen).map((e) => e.workout.id)) {
      try {
        await push(owner, id)
      } catch (err) {
        // Lehnt der Server ein Training ab, sollen die anderen trotzdem ankommen.
        if (!(err instanceof ApiError) || err.status === 0 || err.status === 401 || err.status >= 500) throw err
        failed = `Ein Training wurde nicht übertragen: ${message(err)}`
      }
      if (user !== owner) return
    }
    for (const e of unsent()) {
      try {
        await pushSettings(owner, e.id)
      } catch (err) {
        if (!(err instanceof ApiError) || err.status === 0 || err.status === 401 || err.status >= 500) throw err
        failed = `Einstellungen wurden nicht übertragen: ${message(err)}`
      }
      if (user !== owner) return
    }
    if (pull) {
      pull = false
      try {
        const fresh = await authed<Overview & { workouts: Workout[] }>('GET', '/training')
        if (user !== owner) return
        apply(fresh)
      } catch (err) {
        pull = true
        throw err
      }
    }
    sync_ = failed ? 'failed' : 'idle'
    problem = failed
  } catch (err) {
    if (user !== owner || (err instanceof ApiError && err.status === 401)) return
    sync_ = 'offline'
    if (gym.waiting) retry = setTimeout(() => document.visibilityState === 'visible' && void sync(false), RETRY)
  }
}

async function push(owner: string, id: string) {
  const entry = () => entries.find((e) => e.workout.id === id)
  const before = entry()
  if (!before) return
  const sent = $state.snapshot(before)
  try {
    await authed('PUT', `/workouts/${id}`, sent.workout)
  } catch (err) {
    if (!(err instanceof ApiError && err.status === 404)) throw err
    await restoreExercises(sent.workout)
    await authed('PUT', `/workouts/${id}`, sent.workout)
  }
  const after = entry()
  if (user !== owner || !after) return
  after.open = settle(after.open, sent.open)
  persistEntry(after)
}

async function pushSettings(owner: string, id: string) {
  const e = gym.exercise(id)
  if (!e) return
  const { settings, unsent: sent } = $state.snapshot(e)
  try {
    await authed('PUT', `/exercises/${id}/settings`, { settings })
  } catch (err) {
    // Die Übung gibt es nicht mehr, also auch nichts zu übertragen.
    if (!(err instanceof ApiError && err.status === 404)) throw err
  }
  const after = gym.exercise(id)
  if (user !== owner || after?.unsent !== sent) return
  delete after?.unsent
  persistAll()
}

/** Wurde eine Übung inzwischen woanders gelöscht, legt das Gerät sie wieder an. Sonst ginge das Training verloren. */
async function restoreExercises(w: Workout) {
  const { exercises } = await authed<Overview>('GET', '/training')
  const known = new Set(exercises.map((e) => e.id))
  const missing = new Set(w.exercises.map((e) => e.exerciseId).filter((id) => !known.has(id)))
  for (const id of missing) {
    const e = $state.snapshot(gym.exercise(id))
    if (!e) continue
    const taken = exercises.some((x) => x.name.toLowerCase() === e.name.toLowerCase())
    const { id: _, unsent: __, ...body } = { ...e, name: taken ? `${e.name.slice(0, 60)} (${id.slice(0, 4)})` : e.name, archived: true }
    await authed('PUT', `/exercises/${id}`, body)
  }
}

const isWaiting = (id: string) => entries.some((e) => e.workout.id === id && isOpen(e))

function apply({ workouts, ...rest }: Overview & { workouts: Workout[] }) {
  overview = { ...rest, exercises: keepUnsent($state.snapshot(overview?.exercises ?? []), rest.exercises) }
  // Was aus der Liste der neuesten herausfällt, aber schon angezeigt wurde, bleibt sichtbar.
  const recent = new Set(workouts.map((w) => w.id))
  const dropped = entries.map((e) => e.workout).filter((w) => !isWaiting(w.id) && !w.deleted && !recent.has(w.id) && seen.has(w.id))
  older = [...older.filter((w) => !recent.has(w.id)), ...dropped].sort(newestFirst)
  entries = reconcile($state.snapshot(entries), workouts)
  persistAll()
}

/** Ändert ein Training. touch markiert, was sich geändert hat. */
export function change(id: string, edit: (w: Workout, touch: (item: Changeable) => void) => void) {
  let entry = entries.find((e) => e.workout.id === id)
  if (!entry) {
    const old = older.find((w) => w.id === id)
    if (!old) return
    entries.push({ workout: $state.snapshot(old), open: {}, goals: {} })
    older = older.filter((w) => w.id !== id)
    entries.sort((a, b) => newestFirst(a.workout, b.workout))
    entry = entries.find((e) => e.workout.id === id)!
  }
  const { open } = entry
  edit(entry.workout, (item) => {
    item.changedAt = stamp(item.changedAt)
    open[item.id] = item.changedAt
  })
  persistEntry(entry)
  void sync(false)
}

/** Beginnt ein Training und öffnet es. */
export function start(day: ProgramDay | null) {
  const entry = startWorkout($state.snapshot(day), $state.snapshot(overview?.goals ?? {}), today())
  entries.unshift(entry)
  selected = entry.workout.id
  persistEntry(entry)
  // Mit Empfang kommen dabei gleich die neuesten Ziele.
  void sync()
}

export async function loadOlder(): Promise<boolean> {
  // Was der Server noch nicht kennt, zählt nicht mit. Doppeltes wird unten aussortiert.
  const offset = entries.filter((e) => !isOpen(e)).length + older.length
  const list = await authed<Workout[]>('GET', `/workouts?offset=${offset}`)
  const known = new Set(gym.workouts.map((w) => w.id))
  for (const w of list) seen.add(w.id)
  older = [...older, ...list.filter((w) => !known.has(w.id))]
  return list.length > 0
}

/** Öffnet ein Training. Ist es älter als alles auf dem Gerät, wird bis dahin nachgeladen. */
export async function openWorkout(id: string) {
  while (!gym.workout(id)) if (!(await loadOlder())) throw new ApiError(404, 'Dieses Training gibt es nicht mehr')
  selected = id
}

/** Ändert die Einstellungen einer Übung. Geht auch ohne Empfang, denn meistens steht man dabei am Gerät. */
export function setSettings(id: string, settings: Setting[]) {
  const e = gym.exercise(id)
  if (!e) return
  e.settings = settings
  e.unsent = stamp(e.unsent ?? 0)
  persistAll()
  void sync(false)
}

/** Speichert eine ganze Übung. Was der Editor schickt, ersetzt auch noch nicht übertragene Einstellungen. */
export async function saveExercise(e: Exercise) {
  const { id, unsent: _, ...body } = e
  await authed('PUT', `/exercises/${id}`, body)
  delete gym.exercise(id)?.unsent
  await sync()
}

/** Änderungen an Plänen und Übungen gehen direkt an den Server, danach kommt der neue Stand. */
export async function manage(method: string, path: string, body?: unknown) {
  await authed(method, path, body)
  await sync()
}
