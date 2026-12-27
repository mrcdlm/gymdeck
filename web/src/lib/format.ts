import type { Goal, Kind, Plan } from './workout'

/** Gramm als „82,5“. */
export const kg = (grams: number) => (grams / 1000).toLocaleString('de-DE', { maximumFractionDigits: 3, useGrouping: false })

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

/** „2026-01-05“ als „05.01.“ */
export const shortDate = (date: string) => `${date.slice(8, 10)}.${date.slice(5, 7)}.`

export const longDate = (date: string) =>
  new Date(`${date}T12:00:00Z`).toLocaleDateString('de-DE', { weekday: 'short', day: '2-digit', month: '2-digit', year: 'numeric' })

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

/** Ziel für heute, z. B. „80 kg · 12 / 12 / 10“. */
export function goalText(p: Pick<Plan, 'sets' | 'min' | 'max'>, goal: Goal | undefined, kind: Kind): string {
  if (!goal || goal.new) return planText(p, kind)
  const seconds = kind === 'time' ? ' s' : ''
  const [first] = goal.values
  const values = first === undefined ? planText(p, kind) : goal.values.every((v) => v === first) ? `${goal.values.length} × ${first}${seconds}` : goal.values.join(' / ') + seconds
  return [weightText(goal.weightG, kind), values].filter(Boolean).join(' · ')
}
