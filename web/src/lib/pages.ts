import { authed } from './session.svelte'

export interface Page<T> {
  entries: T[]
  /** Es gibt noch ältere. */
  more: boolean
}

/**
 * Lädt eine Liste seitenweise ab offset, bis mindestens wanted Einträge da sind oder das Ende erreicht ist.
 * Extra sind weitere Felder der Antwort, die für die ganze Liste gelten.
 */
export async function loadPages<T, Extra = unknown>(path: string, offset = 0, wanted = 1): Promise<Page<T> & Extra> {
  let all: Page<T> = { entries: [], more: true }
  while (all.more && all.entries.length < wanted) {
    const next = await authed<Page<T> & Extra>('GET', `${path}?offset=${offset + all.entries.length}`)
    all = { ...next, entries: [...all.entries, ...next.entries], more: next.more && next.entries.length > 0 }
  }
  return all as Page<T> & Extra
}

/** Hängt ältere an. Was inzwischen auf einem anderen Gerät dazukam, verschiebt die Seiten und käme sonst doppelt. */
export function append<T, L extends Page<T>>(list: L, older: Page<T>, key: (e: T) => string): L {
  const known = new Set(list.entries.map(key))
  return { ...list, entries: [...list.entries, ...older.entries.filter((e) => !known.has(key(e)))], more: older.more }
}
