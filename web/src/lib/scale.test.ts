import { describe, expect, it } from 'vitest'
import { scale } from './scale'

describe('scale', () => {
  it('nimmt runde Schritte, drei bis vier Linien', () => {
    expect(scale(79_500, 81_000, 500).ticks).toEqual([79_500, 80_000, 80_500, 81_000])
    expect(scale(100_000, 122_000, 1000).ticks).toEqual([100_000, 110_000, 120_000, 130_000])
    expect(scale(79_500, 83_000, 500).ticks).toEqual([78_000, 80_000, 82_000, 84_000])
    expect(scale(7, 23, 1).ticks).toEqual([0, 10, 20, 30])
    for (const high of [1, 3, 17, 99, 1234, 98_765]) {
      const { length } = scale(0, high, 1).ticks
      expect(length).toBeGreaterThanOrEqual(3)
      expect(length).toBeLessThanOrEqual(4)
    }
  })
  it('hat auch bei einem einzigen Wert eine Höhe', () => {
    expect(scale(10, 10, 1)).toEqual({ min: 9, max: 11, ticks: [9, 10, 11] })
    expect(scale(0, 0, 1).ticks).toEqual([0, 1, 2])
  })
})
