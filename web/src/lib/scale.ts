/** Runde Achse für ein Diagramm: höchstens fünf Linien, Schritte 1, 2, 5, 10 … mal der kleinsten Einheit. */
export function scale(low: number, high: number, smallest: number): { min: number; max: number; ticks: number[] } {
  let step = smallest
  for (let i = 0; Math.ceil(high / step) - Math.floor(low / step) > 4; i++) step *= i % 3 === 1 ? 2.5 : 2
  const min = Math.floor(low / step) * step
  const max = Math.max(Math.ceil(high / step) * step, min + step)
  return { min, max, ticks: Array.from({ length: Math.round((max - min) / step) + 1 }, (_, i) => min + i * step) }
}
