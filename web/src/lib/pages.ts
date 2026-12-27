import { authed } from './session.svelte'

export interface Page<T> {
  entries: T[]
  /** Es gibt noch ältere. */
  more: boolean
}

/** Lädt eine Liste seitenweise ab offset, bis mindestens wanted Einträge da sind oder das Ende erreicht ist. */
export async function loadPages<T>(path: string, offset = 0, wanted = 1): Promise<Page<T>> {
  const all: Page<T> = { entries: [], more: true }
  while (all.more && all.entries.length < wanted) {
    const next = await authed<Page<T>>('GET', `${path}?offset=${offset + all.entries.length}`)
    all.entries.push(...next.entries)
    all.more = next.more && next.entries.length > 0
  }
  return all
}

/** Hängt ältere an. Was inzwischen auf einem anderen Gerät dazukam, verschiebt die Seiten und käme sonst doppelt. */
export function append<T>(list: Page<T>, older: Page<T>, key: (e: T) => string): Page<T> {
  const known = new Set(list.entries.map(key))
  return { entries: [...list.entries, ...older.entries.filter((e) => !known.has(key(e)))], more: older.more }
}
