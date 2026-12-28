import { exerciseOf, match, routeOf } from './views'

let path = $state(location.pathname)

addEventListener('popstate', () => {
  path = location.pathname
})

export const router = {
  get view() {
    return match(path)
  },
  /** Übung, deren Verlauf offen ist. */
  get exercise() {
    return exerciseOf(path)
  },
  /** Einheit, deren Strecke offen ist. */
  get route() {
    return routeOf(path)
  },
}

/** Klick auf einen Link der App: ohne Neuladen wechseln. Neuer Tab usw. bleibt dem Browser überlassen. */
export function navigate(event: MouseEvent & { currentTarget: HTMLAnchorElement }) {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  visit(event.currentTarget.pathname)
}

/** Wechselt die Ansicht mit Eintrag im Verlauf. */
export function visit(target: string) {
  if (target === path) return
  history.pushState(null, '', target)
  path = target
  scrollTo(0, 0)
}

/** Ersetzt die aktuelle Adresse, z. B. damit kein Einladungslink im Verlauf bleibt. */
export function go(target: string) {
  history.replaceState(null, '', target)
  path = target
}
