/** Nummer der Kachel auf der Hilbert-Kurve, über alle Zoomstufen fortlaufend. */
export function tileId(z: number, x: number, y: number): number {
  let id = (4 ** z - 1) / 3
  for (let s = 2 ** (z - 1); s >= 1; s /= 2) {
    const [rx, ry] = [x & s ? 1 : 0, y & s ? 1 : 0]
    id += s * s * ((3 * rx) ^ ry)
    if (!ry) {
      if (rx) [x, y] = [s - 1 - (x & (s - 1)), s - 1 - (y & (s - 1))]
      ;[x, y] = [y, x]
    }
  }
  return id
}
