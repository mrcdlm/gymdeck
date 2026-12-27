// Pausentimer über die Endzeit, nicht über einen Zähler. So stimmt er auch nach dem Sperren des iPhones.
const KEY = 'gymdeck-pause'

interface Pause {
  until: number
  total: number
}

function saved(): Pause | null {
  try {
    const p = JSON.parse(localStorage.getItem(KEY) ?? 'null') as Pause | null
    return p && typeof p.until === 'number' && typeof p.total === 'number' && p.until > Date.now() ? p : null
  } catch {
    return null
  }
}

let pause = $state<Pause | null>(saved())

function set(next: Pause | null) {
  pause = next
  try {
    if (next) localStorage.setItem(KEY, JSON.stringify(next))
    else localStorage.removeItem(KEY)
  } catch {
    // Ohne Speicher übersteht die Pause nur keinen Neustart der App.
  }
}

export const rest = {
  get current() {
    return pause
  },
  start(seconds: number) {
    set(seconds > 0 ? { until: Date.now() + seconds * 1000, total: seconds } : null)
  },
  extend(seconds: number) {
    if (pause) set({ until: Math.max(pause.until, Date.now()) + seconds * 1000, total: pause.total + seconds })
  },
  stop() {
    set(null)
  },
}
