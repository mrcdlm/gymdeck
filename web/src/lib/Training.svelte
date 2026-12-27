<script lang="ts">
  import { message } from './api'
  import { longDate } from './format'
  import { gym, loadOlder } from './gym.svelte'
  import Next from './Next.svelte'
  import { navigate } from './router.svelte'
  import { activeExercises, isRunning, workingSets } from './workout'

  let error = $state('')
  let busy = $state(false)
  let end = $state(false)
  const list = $derived(gym.workouts.filter((w) => w.id !== gym.running?.id))
  const sets = (n: number) => (n === 1 ? '1 Satz' : `${n} Sätze`)

  async function more() {
    busy = true
    error = ''
    try {
      end = !(await loadOlder())
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }
</script>

<Next />

{#if list.length}
  <section class="glass card" aria-labelledby="bisher">
    <h2 id="bisher">Bisherige Trainings</h2>
    <ul class="rows">
      {#each list as w (w.id)}
        <li>
          <span>
            {w.dayName}
            <small>{longDate(w.date)} · {sets(activeExercises(w).flatMap(workingSets).length)}{isRunning(w) ? ' · nicht abgeschlossen' : ''}</small>
          </span>
          <button aria-label="{w.dayName} vom {longDate(w.date)} öffnen" onclick={() => (gym.selected = w.id)}>Öffnen</button>
        </li>
      {/each}
    </ul>
    <p class="error" role="alert">{error}</p>
    {#if list.length >= 20 && !end}<button onclick={more} disabled={busy}>Ältere laden</button>{/if}
  </section>
{/if}

{#if gym.overview}
  <section class="glass card" aria-labelledby="plaene">
    <h2 id="plaene">Pläne und Übungen</h2>
    <a class="button" href="/plaene" onclick={navigate}>Bearbeiten</a>
  </section>
{/if}
