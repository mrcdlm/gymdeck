// Speicher auf dem Gerät: je Benutzer eine IndexedDB. Hier liegt, was ohne Empfang gebraucht wird.
import type { Entry, Overview } from './workout'

const VERSION = 1
const nameOf = (user: string) => `gymdeck-${user}`

let current: { user: string; db: Promise<IDBDatabase> } | null = null

function connect(user: string): Promise<IDBDatabase> {
  if (current?.user === user) return current.db
  disconnect()
  const db = new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open(nameOf(user), VERSION)
    request.onupgradeneeded = () => {
      request.result.createObjectStore('state')
      request.result.createObjectStore('workouts', { keyPath: 'workout.id' })
    }
    request.onsuccess = () => {
      const opened = request.result
      opened.onclose = drop
      // Ein anderer Tab löscht oder erneuert die Datenbank: nicht im Weg stehen.
      opened.onversionchange = () => {
        opened.close()
        drop()
      }
      resolve(opened)
    }
    request.onerror = () => reject(request.error)
  })
  const mine = { user, db }
  const drop = () => {
    if (current === mine) current = null
  }
  db.catch(drop)
  current = mine
  return db
}

function disconnect() {
  void current?.db.then(
    (db) => db.close(),
    () => undefined,
  )
  current = null
}

/** Führt eine Transaktion aus. iOS trennt die Verbindung manchmal im Hintergrund, dann hilft ein zweiter Versuch. */
async function transaction<T>(user: string, mode: IDBTransactionMode, work: (tx: IDBTransaction) => () => T): Promise<T> {
  const attempt = async () => {
    const db = await connect(user)
    return new Promise<T>((resolve, reject) => {
      const tx = db.transaction(['state', 'workouts'], mode)
      const result = work(tx)
      tx.oncomplete = () => resolve(result())
      tx.onabort = () => reject(tx.error)
    })
  }
  try {
    return await attempt()
  } catch {
    disconnect()
    return attempt()
  }
}

export interface Saved {
  overview: Overview | null
  entries: Entry[]
}

export const load = (user: string) =>
  transaction<Saved>(user, 'readonly', (tx) => {
    const overview = tx.objectStore('state').get('overview') as IDBRequest<Overview | undefined>
    const entries = tx.objectStore('workouts').getAll() as IDBRequest<Entry[]>
    return () => ({ overview: overview.result ?? null, entries: entries.result })
  })

/** Schreibt in einem Schritt: all ersetzt den ganzen Stand, entries kommen danach einzeln dazu. */
export const save = (user: string, all: Saved | null, entries: Entry[]) =>
  transaction(user, 'readwrite', (tx) => {
    const workouts = tx.objectStore('workouts')
    if (all) {
      tx.objectStore('state').put(all.overview, 'overview')
      workouts.clear()
    }
    for (const e of [...(all?.entries ?? []), ...entries]) workouts.put(e)
    // Sofort abschließen statt auf die nächste Runde des Browsers zu warten.
    tx.commit()
    return () => undefined
  })

export function remove(user: string): Promise<void> {
  disconnect()
  return new Promise((resolve, reject) => {
    const request = indexedDB.deleteDatabase(nameOf(user))
    request.onsuccess = () => resolve()
    request.onerror = () => reject(request.error)
  })
}
