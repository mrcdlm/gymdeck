/** Runde Achse für ein Diagramm: drei bis vier Linien, Schritte mit 1, 2 oder 5 vorn, z. B. 500, 1000, 2000, 5000. */
export function scale(low: number, high: number, smallest: number): { min: number; max: number; ticks: number[] } {
  let step = smallest
  while (Math.ceil(high / step) - Math.floor(low / step) > 3) step *= String(step).startsWith('2') ? 2.5 : 2
  let min = Math.floor(low / step) * step
  let max = Math.max(Math.ceil(high / step) * step, min + step)
  // Liegt alles eng beieinander, kommt unten eine Linie dazu, bei 0 oben.
  if (max - min === step) {
    if (min >= step) min -= step
    else max += step
  }
  return { min, max, ticks: Array.from({ length: Math.round((max - min) / step) + 1 }, (_, i) => min + i * step) }
}
