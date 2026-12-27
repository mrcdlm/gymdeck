import { describe, expect, it } from 'vitest'
import { adminView, calendarView, exerciseOf, exerciseView, match, start, views } from './views'

describe('match', () => {
  it('findet jede Ansicht', () => {
    for (const v of views) expect(match(v.path)).toBe(v)
  })
  it('verzeiht einen Schrägstrich am Ende', () => {
    expect(match('/training/').path).toBe('/training')
  })
  it('hält die Verwaltung aus dem Dock heraus', () => {
    expect(match('/verwaltung')).toBe(adminView)
    expect(views).not.toContain(adminView)
  })
  it('findet den Kalender und den Verlauf einer Übung', () => {
    expect(match('/kalender')).toBe(calendarView)
    expect(match('/kraft/00000000-0000-4000-8000-000000000001/')).toBe(exerciseView)
    expect(exerciseOf('/kraft/ab-12')).toBe('ab-12')
    expect(match('/kraft')).toBe(start)
  })
  it('führt Unbekanntes zur Übersicht', () => {
    expect(match('/gibt-es-nicht')).toBe(start)
    expect(match('')).toBe(start)
  })
  it('kennt keine doppelten Pfade', () => {
    expect(new Set(views.map((v) => v.path)).size).toBe(views.length)
  })
})
