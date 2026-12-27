import { describe, expect, it } from 'vitest'
import { addDays, addMonths, daysBetween, monday, monthDays, monthName, weekOf } from './dates'

describe('Kalendertage', () => {
  it('rechnet über Monate, Jahre und die Zeitumstellung', () => {
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
    expect(addDays('2026-03-28', 2)).toBe('2026-03-30')
    expect(daysBetween('2026-10-24', '2026-10-26')).toBe(2)
    expect(addMonths('2026-01', -1)).toBe('2025-12')
    expect(addMonths('2026-12', 1)).toBe('2027-01')
  })
  it('beginnt die Woche am Montag', () => {
    expect(monday('2026-01-05')).toBe('2026-01-05')
    expect(monday('2026-01-11')).toBe('2026-01-05')
    expect(weekOf('2026-01-01')).toEqual(['2025-12-29', '2025-12-30', '2025-12-31', '2026-01-01', '2026-01-02', '2026-01-03', '2026-01-04'])
  })
  it('füllt den Monat auf ganze Wochen auf', () => {
    expect(monthDays('2027-02')).toHaveLength(28) // Februar von Montag bis Sonntag
    const march = monthDays('2026-03') // beginnt am Sonntag
    expect([march[0], march.at(-1), march.length]).toEqual(['2026-02-23', '2026-04-05', 42])
    expect(monthName('2026-03')).toBe('März 2026')
  })
})
