import { describe, expect, it } from 'vitest'
import { match, start, views } from './views'

describe('match', () => {
  it('findet jede Ansicht', () => {
    for (const v of views) expect(match(v.path)).toBe(v)
  })
  it('verzeiht einen Schrägstrich am Ende', () => {
    expect(match('/training/').path).toBe('/training')
  })
  it('führt Unbekanntes zur Übersicht', () => {
    expect(match('/gibt-es-nicht')).toBe(start)
    expect(match('')).toBe(start)
  })
  it('kennt keine doppelten Pfade', () => {
    expect(new Set(views.map((v) => v.path)).size).toBe(views.length)
  })
})
