import { describe, expect, it } from 'vitest'
import { scale } from './scale'

describe('scale', () => {
  it('nimmt runde Schritte und höchstens fünf Linien', () => {
    expect(scale(79_500, 81_000, 500).ticks).toEqual([79_500, 80_000, 80_500, 81_000])
    expect(scale(100_000, 122_000, 1000).ticks).toEqual([100_000, 110_000, 120_000, 130_000])
    expect(scale(7, 23, 1).ticks).toEqual([5, 10, 15, 20, 25])
    for (const high of [1, 3, 17, 99, 1234, 98_765]) expect(scale(0, high, 1).ticks.length).toBeLessThanOrEqual(5)
  })
  it('hat auch bei einem einzigen Wert eine Höhe', () => {
    expect(scale(10, 10, 1)).toEqual({ min: 10, max: 11, ticks: [10, 11] })
  })
})
