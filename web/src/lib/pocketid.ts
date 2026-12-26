const texts: Record<string, string> = {
  unbekannt: 'Dieses Pocket-ID-Konto ist noch mit keinem Benutzer verknüpft. Melde dich mit Passwort an und verknüpfe es in den Einstellungen.',
  abgebrochen: 'Die Anmeldung bei Pocket ID wurde abgebrochen.',
  abgelaufen: 'Die Anmeldung ist abgelaufen oder gehört zu einem anderen Browser. Bitte noch einmal versuchen.',
  vergeben: 'Dieses Pocket-ID-Konto ist schon mit einem anderen Benutzer verknüpft.',
  fehler: 'Pocket ID hat nicht richtig geantwortet. Bitte später noch einmal versuchen.',
}

/** Liest das Ergebnis nach der Rückkehr von Pocket ID aus der Adresse. Angezeigt werden nur feste Texte. */
export function pocketIdResult(hash: string): { ok: boolean; text: string } | null {
  const value = /^#pocketid=([a-z]+)$/.exec(hash)?.[1]
  if (!value) return null
  if (value === 'verknuepft') return { ok: true, text: 'Pocket ID ist verknüpft.' }
  return { ok: false, text: (Object.hasOwn(texts, value) ? texts[value] : undefined) ?? texts['fehler']! }
}

/** Liest das Ergebnis und entfernt es aus der Adresse, damit es nach dem Neuladen nicht wieder erscheint. */
export function takePocketIdResult() {
  const result = pocketIdResult(location.hash)
  if (result) history.replaceState(null, '', location.pathname)
  return result
}
