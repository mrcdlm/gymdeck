// Rechnen mit Kalendertagen als „2026-01-05“, unabhängig von Uhrzeit und Zeitzone.

const DAY = 864e5
const parse = (date: string) => Date.parse(`${date}T00:00:00Z`)

export const addDays = (date: string, n: number) => new Date(parse(date) + n * DAY).toISOString().slice(0, 10)

export const daysBetween = (from: string, to: string) => Math.round((parse(to) - parse(from)) / DAY)

export const monday = (date: string) => addDays(date, -((new Date(parse(date)).getUTCDay() + 6) % 7))

/** Die sieben Tage der Woche ab Montag. */
export const weekOf = (date: string) => Array.from({ length: 7 }, (_, i) => addDays(monday(date), i))

/** „2026-01“ um n Monate verschoben. */
export function addMonths(month: string, n: number): string {
  const [y, m] = month.split('-').map(Number) as [number, number]
  return new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 7)
}

/** Alle Tage eines Monats, vorn und hinten auf ganze Wochen aufgefüllt. */
export function monthDays(month: string): string[] {
  const first = monday(`${month}-01`)
  const last = addDays(`${addMonths(month, 1)}-01`, -1)
  return Array.from({ length: (Math.floor(daysBetween(first, last) / 7) + 1) * 7 }, (_, i) => addDays(first, i))
}

export const monthName = (month: string) => new Date(`${month}-15T12:00:00Z`).toLocaleDateString('de-DE', { month: 'long', year: 'numeric' })
