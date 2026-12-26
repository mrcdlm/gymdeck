import { api, ApiError } from './api'

export interface User {
  id: string
  name: string
  admin: boolean
  totp: boolean
}

interface Status {
  setup: boolean
  totpAvailable: boolean
  user: User | null
}

type Phase = 'loading' | 'unreachable' | 'setup' | 'login' | 'app'

// Merkt sich nur, wer angemeldet war. So startet die App auch ohne Empfang.
// Die Sitzung selbst steckt im Cookie, das JavaScript nicht lesen kann.
const KEY = 'gymdeck-user'

function remembered(): User | null {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? 'null') as User | null
  } catch {
    return null
  }
}

function remember(user: User | null) {
  try {
    if (user) localStorage.setItem(KEY, JSON.stringify(user))
    else localStorage.removeItem(KEY)
  } catch {
    // Ohne Speicher (privates Surfen) fehlt nur der Start ohne Empfang.
  }
}

const known = remembered()
let user = $state<User | null>(known)
let phase = $state<Phase>(known ? 'app' : 'loading')
let totpAvailable = $state(false)

export const session = {
  get user() {
    return user
  },
  get phase() {
    return phase
  },
  get totpAvailable() {
    return totpAvailable
  },
}

/** Fragt den Server nach dem Stand. Ohne Verbindung bleibt eine bekannte Anmeldung bestehen. */
export async function refresh() {
  try {
    const status = await api<Status>('GET', '/status')
    totpAvailable = status.totpAvailable
    user = status.user
    remember(user)
    phase = user ? 'app' : status.setup ? 'setup' : 'login'
  } catch {
    if (phase !== 'app') phase = 'unreachable'
  }
}

/** Meldet an, ab oder richtet ein und übernimmt danach den Stand des Servers. */
export async function signIn(path: '/setup' | '/login' | '/invite/accept', body: Record<string, string>) {
  await api('POST', path, body)
  await refresh()
}

export async function signOut() {
  try {
    await api('POST', '/logout')
  } catch (err) {
    if (!(err instanceof ApiError && err.status === 401)) throw err
  }
  await refresh()
}

/** Wie api(), merkt aber, wenn die Sitzung inzwischen beendet wurde. */
export async function authed<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  try {
    return await api<T>(method, path, body)
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) await refresh()
    throw err
  }
}
