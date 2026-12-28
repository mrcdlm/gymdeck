import type { Goal } from './workout'

/** best = Bestwert, good = Fortschritt, note = Hinweis, bad = Fehler oder Löschen, neutral = ohne Wertung */
export type BadgeKind = 'best' | 'good' | 'note' | 'bad' | 'neutral'
export type BadgeIcon = 'star' | 'up' | 'down' | 'check' | 'mark' | 'cross'

export interface BadgeInfo {
  kind: BadgeKind
  text: string
  icon?: BadgeIcon
}

/** Markierung eines Ziels. Bleibt das Gewicht gleich, gibt es keine. */
export function goalBadge(goal: Goal | undefined): BadgeInfo | undefined {
  if (goal?.lowered) return { kind: 'note', text: 'Neu aufbauen', icon: 'down' }
  if (goal?.raised) return { kind: 'good', text: 'Mehr Gewicht' }
  if (goal?.new) return { kind: 'neutral', text: 'Neu' }
}
