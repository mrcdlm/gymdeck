import type { Goal, Kind, Plan } from './workout'

/** Zahl mit Komma und höchstens so vielen Nachkommastellen. */
export const decimal = (n: number, digits: number) => n.toLocaleString('de-DE', { maximumFractionDigits: digits, useGrouping: false })

/** Gramm als „82,5“. */
export const kg = (grams: number) => decimal(grams / 1000, 3)

/** Körpergewicht immer mit Nachkommastelle, z. B. „80,0“. most: mehr Stellen, wenn nichts verloren gehen darf. */
export const bodyKg = (grams: number, most = 1) => (grams / 1000).toLocaleString('de-DE', { minimumFractionDigits: 1, maximumFractionDigits: most, useGrouping: false })

/** Liest „82,5“ oder „82.5“ als Gramm. Ungültiges ergibt null. */
export function parseKg(text: string): number | null {
  const clean = text.trim().replace(',', '.')
  if (!/^\d{1,4}(\.\d{1,3})?$/.test(clean)) return null
  const grams = Math.round(Number(clean) * 1000)
  return grams <= 2_000_000 ? grams : null
}

export function parseCount(text: string): number | null {
  return /^\s*\d{1,5}\s*$/.test(text) ? Number(text) : null
}

/** Veränderung des Körpergewichts als „−0,5 kg“, „+1,2 kg“ oder „unverändert“, auf 100 g genau. */
export function changeText(grams: number): string {
  const n = Math.round(grams / 100) / 10
  return n === 0 ? 'unverändert' : `${n > 0 ? '+' : '−'}${bodyKg(Math.abs(n) * 1000)} kg`
}

/** Trend über mehrere Wochen, z. B. „Trend: −0,4 kg pro Woche“. */
export function trendText(perWeekG: number): string {
  const change = changeText(perWeekG)
  return change === 'unverändert' ? 'Trend: gleichbleibend' : `Trend: ${change} pro Woche`
}

/** „2026-01-05“ als „05.01.“ */
export const shortDate = (date: string) => `${date.slice(8, 10)}.${date.slice(5, 7)}.`

export const longDate = (date: string) =>
  new Date(`${date}T12:00:00Z`).toLocaleDateString('de-DE', { weekday: 'short', day: '2-digit', month: '2-digit', year: 'numeric' })

/** „2026-01-05“ als „Mo., 5. Jan.“, in anderen Jahren mit Jahr. */
export const pastDate = (date: string, now = today()) =>
  new Date(`${date}T12:00:00Z`).toLocaleDateString('de-DE', { weekday: 'short', day: 'numeric', month: 'short', ...(date.slice(0, 4) !== now.slice(0, 4) && { year: 'numeric' }) })

/** „2026-01-05“ als „Mo., 05.01.“ */
export const dayDate = (date: string) => new Date(`${date}T12:00:00Z`).toLocaleDateString('de-DE', { weekday: 'short', day: '2-digit', month: '2-digit' })

/** Heute in Deutschland als „2026-01-05“, egal welche Zeitzone das Gerät hat. */
export const today = (now = new Date()) => now.toLocaleDateString('sv-SE', { timeZone: 'Europe/Berlin' })

/** Sekunden als „1:24“. */
export function clock(seconds: number): string {
  const s = Math.max(0, Math.ceil(seconds))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

export const unit = (kind: Kind) => (kind === 'time' ? 'Sek.' : 'Wdh')

const range = (p: Pick<Plan, 'min' | 'max'>) => (p.min === p.max ? `${p.max}` : `${p.min}–${p.max}`)

/** Vorgabe aus dem Plan, z. B. „3 × 8–12“. */
export const planText = (p: Pick<Plan, 'sets' | 'min' | 'max'>, kind: Kind) => `${p.sets} × ${range(p)}${kind === 'time' ? ' s' : ''}`

/** Gewicht eines Satzes. Beim Körpergewicht ist es das Zusatzgewicht. */
export function weightText(grams: number, kind: Kind): string {
  if (kind === 'weight') return `${kg(grams)} kg`
  return grams > 0 ? `+${kg(grams)} kg` : ''
}

export function setText(s: { weightG: number; value: number }, kind: Kind): string {
  const value = kind === 'time' ? `${s.value} s` : `${s.value}`
  if (kind === 'weight') return `${kg(s.weightG)} × ${value}`
  return s.weightG > 0 ? `+${kg(s.weightG)} × ${value}` : value
}

/** Ziel für heute, getrennt nach Gewicht und Wiederholungen. Ohne Gewicht ist weight leer. */
export function goalParts(p: Pick<Plan, 'sets' | 'min' | 'max'>, goal: Goal | undefined, kind: Kind): { weight: string; values: string } {
  if (!goal || goal.new) return { weight: '', values: planText(p, kind) }
  const seconds = kind === 'time' ? ' s' : ''
  const [first] = goal.values
  const values = first === undefined ? planText(p, kind) : goal.values.every((v) => v === first) ? `${goal.values.length} × ${first}${seconds}` : goal.values.join(' / ') + seconds
  return { weight: weightText(goal.weightG, kind), values }
}

/** Ziel für heute, z. B. „80 kg · 12 / 12 / 10“. */
export function goalText(p: Pick<Plan, 'sets' | 'min' | 'max'>, goal: Goal | undefined, kind: Kind): string {
  const { weight, values } = goalParts(p, goal, kind)
  return [weight, values].filter(Boolean).join(' · ')
}
