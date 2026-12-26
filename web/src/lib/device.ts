/** Macht aus der Browserkennung einen kurzen Namen, z. B. „iPhone · Safari“. */
export function deviceName(userAgent: string): string {
  const pick = (list: [RegExp, string][]) => list.find(([re]) => re.test(userAgent))?.[1]
  const system = pick([
    [/iPhone/, 'iPhone'],
    [/iPad/, 'iPad'],
    [/Android/, 'Android'],
    [/Windows/, 'Windows'],
    [/Macintosh/, 'Mac'],
    [/Linux/, 'Linux'],
  ])
  // Reihenfolge zählt: Edge nennt sich auch Chrome, Chrome auch Safari.
  const browser = pick([
    [/Edg/, 'Edge'],
    [/Firefox|FxiOS/, 'Firefox'],
    [/Chrome|CriOS/, 'Chrome'],
    [/Safari/, 'Safari'],
    // Vom Home-Bildschirm gestartet fehlt auf iOS der Name „Safari“.
    [/iPhone|iPad/, 'App'],
  ])
  return [system, browser].filter(Boolean).join(' · ') || 'Unbekanntes Gerät'
}

export function formatTime(iso: string): string {
  return new Date(iso).toLocaleString('de-DE', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export function formatBytes(bytes: number): string {
  const mb = bytes / 1024 / 1024
  return `${mb.toLocaleString('de-DE', { maximumFractionDigits: mb < 10 ? 1 : 0 })} MB`
}
