export interface View {
  path: string
  label: string
  title: string
  /** Was hier entsteht, solange die Ansicht noch leer ist. */
  text: string
  /** SVG-Pfade im Raster 24 × 24, nur Linien. */
  icon: string
}

export const start: View = {
  path: '/',
  label: 'Übersicht',
  title: 'Übersicht',
  text: 'Dein Fortschritt erscheint bald ebenfalls hier.',
  icon: 'M5 3h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM16 3h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-3a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM5 14h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2zM16 14h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-3a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z',
}

export const views: readonly View[] = [
  start,
  {
    path: '/training',
    label: 'Training',
    title: 'Training',
    text: '',
    icon: 'M6 8v8M18 8v8M3 10v4M21 10v4M6 12h12',
  },
  {
    path: '/fortschritt',
    label: 'Fortschritt',
    title: 'Fortschritt',
    text: 'Hier erscheinen bald 1RM, Volumen und Muskel-Heatmap.',
    icon: 'M3 17l6-6 4 4 8-8M15 7h6v6',
  },
  {
    path: '/ausdauer',
    label: 'Ausdauer',
    title: 'Ausdauer',
    text: 'Hier stehen bald deine Läufe, Fahrten und Schwimmeinheiten.',
    icon: 'M3 12h4l3-7 4 14 3-7h4',
  },
  {
    path: '/koerper',
    label: 'Körper',
    title: 'Körper',
    text: 'Hier siehst du bald dein Gewicht als Wochendurchschnitt.',
    icon: 'M12 2.5a2.5 2.5 0 1 1 0 5 2.5 2.5 0 0 1 0-5zM5 10h14M12 10v5M9 21l3-6 3 6',
  },
  {
    path: '/kalender',
    label: 'Kalender',
    title: 'Kalender',
    text: 'Hier siehst du bald deine Trainingstage und Pausen.',
    icon: 'M6 5h12a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V8a3 3 0 0 1 3-3zM3 10h18M8 3v4M16 3v4',
  },
  {
    path: '/einstellungen',
    label: 'Einstellungen',
    title: 'Einstellungen',
    text: '',
    icon: 'M12 9a3 3 0 1 1 0 6 3 3 0 0 1 0-6zM12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9L7 7M17 17l2.1 2.1M4.9 19.1L7 17M17 7l2.1-2.1',
  },
]

/** Nur für Admins, erreichbar über die Einstellungen und nicht im Dock. */
export const adminView: View = { path: '/verwaltung', label: 'Verwaltung', title: 'Verwaltung', text: '', icon: '' }

/** Erreichbar über Training und Einstellungen. */
export const plansView: View = { path: '/plaene', label: 'Pläne', title: 'Pläne', text: '', icon: '' }

/** Export und Import, erreichbar über die Einstellungen. */
export const dataView: View = { path: '/daten', label: 'Daten', title: 'Export und Import', text: '', icon: '' }

/** Findet die Ansicht zu einem Pfad. Unbekanntes führt zur Übersicht. */
export function match(path: string): View {
  const clean = path.replace(/\/+$/, '') || '/'
  return [...views, plansView, dataView, adminView].find((v) => v.path === clean) ?? start
}
