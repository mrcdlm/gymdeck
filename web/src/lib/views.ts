export interface View {
  path: string
  label: string
  title: string
  /** SVG-Pfade im Raster 24 × 24, nur Linien. */
  icon: string
  /** Unterseite: Dahin führt der Pfeil oben links. In der installierten App gibt es keinen Zurück-Knopf. */
  parent?: string
  /** Punkt im Dock, der hier markiert bleibt. Ohne Angabe die Ansicht selbst. */
  dock?: string
}

export const start: View = {
  path: '/',
  label: 'Übersicht',
  title: 'Übersicht',
  icon: 'M5 3h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM16 3h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-3a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM5 14h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2zM16 14h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2h-3a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z',
}

/** Kraft, Muskeln und Volumen. */
export const progressView: View = {
  path: '/fortschritt',
  label: 'Fortschritt',
  title: 'Fortschritt',
  icon: 'M3 17l6-6 4 4 8-8M15 7h6v6',
}

/** Zweiter Reiter unter Fortschritt. */
export const calendarView: View = { path: '/kalender', label: 'Kalender', title: 'Fortschritt', icon: '', dock: '/fortschritt' }

/** Verlauf einer Übung unter /kraft/<ID>. */
export const exerciseView: View = { path: '/kraft', label: 'Kraftverlauf', title: 'Kraftverlauf', icon: '', parent: '/fortschritt', dock: '/fortschritt' }

/** Alle aufgezeichneten Strecken unter /karte, eine einzelne unter /karte/<ID der Einheit>. */
export const mapView: View = { path: '/karte', label: 'Strecken', title: 'Strecken', icon: '', parent: '/ausdauer', dock: '/ausdauer' }
export const routeView: View = { ...mapView, title: 'Strecke' }

/** Die Punkte im Dock. Mehr als fünf mit Beschriftung passen nicht aufs iPhone. */
export const views: readonly View[] = [
  start,
  {
    path: '/training',
    label: 'Training',
    title: 'Training',
    icon: 'M6 8v8M18 8v8M3 10v4M21 10v4M6 12h12',
  },
  {
    path: '/ausdauer',
    label: 'Ausdauer',
    title: 'Ausdauer',
    icon: 'M3 12h4l3-7 4 14 3-7h4',
  },
  {
    path: '/koerper',
    label: 'Körper',
    title: 'Körper',
    icon: 'M12 2.5a2.5 2.5 0 1 1 0 5 2.5 2.5 0 0 1 0-5zM5 10h14M12 10v5M9 21l3-6 3 6',
  },
  progressView,
]

/** Erreichbar über das Zahnrad oben rechts. */
export const settingsView: View = {
  path: '/einstellungen',
  label: 'Einstellungen',
  title: 'Einstellungen',
  icon: 'M12 9a3 3 0 1 1 0 6 3 3 0 0 1 0-6zM10.4 5.0L10.6 2.3L13.4 2.3L13.6 5.0L15.8 5.9L17.9 4.2L19.8 6.1L18.1 8.2L19.0 10.4L21.7 10.6L21.7 13.4L19.0 13.6L18.1 15.8L19.8 17.9L17.9 19.8L15.8 18.1L13.6 19.0L13.4 21.7L10.6 21.7L10.4 19.0L8.2 18.1L6.1 19.8L4.2 17.9L5.9 15.8L5.0 13.6L2.3 13.4L2.3 10.6L5.0 10.4L5.9 8.2L4.2 6.1L6.1 4.2L8.2 5.9z',
  parent: '/',
}

/** Nur für Admins, erreichbar über die Einstellungen und nicht im Dock. */
export const adminView: View = { path: '/verwaltung', label: 'Verwaltung', title: 'Verwaltung', icon: '', parent: '/einstellungen' }

/** Erreichbar über das Training und die Einstellungen. */
export const plansView: View = { path: '/plaene', label: 'Pläne', title: 'Pläne', icon: '', parent: '/training', dock: '/training' }

/** Export und Import, erreichbar über die Einstellungen. */
export const dataView: View = { path: '/daten', label: 'Daten', title: 'Export und Import', icon: '', parent: '/einstellungen' }

/** Schlüssel und Anleitung für den Kurzbefehl, erreichbar über die Einstellungen. */
export const healthView: View = { path: '/apple-health', label: 'Apple Health', title: 'Apple Health', icon: '', parent: '/einstellungen' }

/** ID der Übung aus /kraft/<ID>, sonst leer. */
export const exerciseOf = (path: string) => /^\/kraft\/([\w-]+)\/?$/.exec(path)?.[1] ?? ''

/** ID der Einheit aus /karte/<ID>, sonst leer. */
export const routeOf = (path: string) => /^\/karte\/([\w-]+)\/?$/.exec(path)?.[1] ?? ''

/** Findet die Ansicht zu einem Pfad. Unbekanntes führt zur Übersicht. */
export function match(path: string): View {
  const clean = path.replace(/\/+$/, '') || '/'
  if (exerciseOf(clean)) return exerciseView
  if (routeOf(clean)) return routeView
  return [...views, calendarView, mapView, settingsView, plansView, dataView, healthView, adminView].find((v) => v.path === clean) ?? start
}
