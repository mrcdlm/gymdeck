import { message } from './api'
import { gym } from './gym.svelte'
import type { Progress } from './progress'
import { authed } from './session.svelte'

/** Lädt die Auswertung beim Anzeigen und noch einmal, sobald alles vom Gerät übertragen ist. */
export function liveProgress() {
  let data = $state.raw<Progress | null>(null)
  let error = $state('')
  let attempt = $state(0)
  const synced = $derived(gym.waiting === 0)
  $effect(() => {
    void [attempt, synced]
    let current = true
    authed<Progress>('GET', '/progress').then(
      (p) => {
        if (!current) return
        data = p
        error = ''
      },
      (err: unknown) => current && (error = message(err)),
    )
    return () => (current = false)
  })
  return {
    get data() {
      return data
    },
    get error() {
      return error
    },
    retry: () => attempt++,
  }
}
