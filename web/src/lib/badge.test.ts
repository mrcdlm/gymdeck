import { describe, expect, it } from 'vitest'
import { goalBadge } from './badge'

describe('Markierung eines Ziels', () => {
  const goal = { weightG: 80_000, values: [12, 11], new: false, raised: false }

  it('kennt mehr Gewicht, Neuaufbau und neue Übungen', () => {
    expect(goalBadge({ ...goal, raised: true })).toMatchObject({ kind: 'good', text: 'Mehr Gewicht' })
    expect(goalBadge({ ...goal, lowered: true })).toMatchObject({ kind: 'note', text: 'Neu aufbauen' })
    expect(goalBadge({ ...goal, new: true })).toMatchObject({ kind: 'neutral', text: 'Neu' })
  })

  it('lässt alles andere ohne Markierung', () => {
    expect(goalBadge(goal)).toBeUndefined()
    expect(goalBadge(undefined)).toBeUndefined()
  })
})
