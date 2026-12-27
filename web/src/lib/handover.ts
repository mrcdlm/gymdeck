import type { Cardio } from './cardio'

/** Was die Ausdauer-Ansicht beim Öffnen gleich zeigen soll: ein leeres Formular oder diese Einheit. */
let cardio: Cardio | 'new' | null = null

export const passCardio = (value: Cardio | 'new') => (cardio = value)

/** Gilt nur einmal. */
export function takeCardio() {
  const value = cardio
  cardio = null
  return value
}
