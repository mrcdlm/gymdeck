<script lang="ts">
  import { message } from './api'
  import Badge from './Badge.svelte'
  import { longDate, pastDate } from './format'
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

<div class="columns twelve">
  <div class="stack">
    <Next />
    {#if gym.overview}<a class="tile link" href="/plaene" onclick={navigate}>Pläne und Übungen bearbeiten</a>{/if}
  </div>

  {#if list.length}
    <section class="tile card" aria-labelledby="bisher">
      <h2 id="bisher">Bisherige Trainings</h2>
      <ul class="rows">
        {#each list as w (w.id)}
          <li>
            <button class="tap" aria-label="{w.dayName} vom {longDate(w.date)} öffnen" onclick={() => (gym.selected = w.id)}>
              <span>
                {w.dayName}
                <small>{pastDate(w.date)}</small>
                {#if isRunning(w)}<div><Badge kind="note" text="Nicht abgeschlossen" /></div>{/if}
              </span>
              <span class="value">{sets(activeExercises(w).flatMap(workingSets).length)}</span>
            </button>
          </li>
        {/each}
      </ul>
      <p class="error" role="alert">{error}</p>
      {#if list.length >= 20 && !end}<button onclick={more} disabled={busy}>Ältere laden</button>{/if}
    </section>
  {/if}
</div>

<style>
  li div {
    margin-top: 4px;
  }
  @media (min-width: 1024px) {
    .stack {
      grid-column: span 7;
    }
    section {
      grid-column: span 5;
    }
  }
</style>
