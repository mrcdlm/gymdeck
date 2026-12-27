<script lang="ts">
  import { message } from './api'
  import { dayDate } from './format'
  import { gym } from './gym.svelte'
  import { pointText, scoreText, setsText, type Summary, volumeChange, volumeText } from './progress'
  import { navigate } from './router.svelte'
  import { authed } from './session.svelte'
  import { activeExercises, type Workout, workingSets } from './workout'

  /** Abschluss eines Trainings. finished: gerade eben abgeschlossen. */
  const { workout, finished }: { workout: Workout; finished: boolean } = $props()

  let data = $state.raw<Summary | null>(null)
  let error = $state('')
  let asked = 0

  // Gerechnet wird auf dem Server. Er muss das Training also erst haben.
  const open = $derived(gym.isOpen(workout.id))
  const ready = $derived(!open && gym.sync !== 'offline')
  const sets = $derived(activeExercises(workout).flatMap(workingSets).length)

  async function load(id: string) {
    const mine = ++asked
    error = ''
    try {
      const fresh = await authed<Summary>('GET', `/workouts/${id}/summary`)
      if (mine === asked) data = fresh
    } catch (err) {
      if (mine === asked) error = message(err)
    }
  }
  $effect(() => {
    if (ready) void load(workout.id)
  })
</script>

<section class="glass card" aria-labelledby="abschluss">
  <h2 id="abschluss">{finished ? 'Geschafft!' : 'Auswertung'}</h2>
  <div class="facts">
    <p><strong>{sets}</strong> {sets === 1 ? 'Satz' : 'Sätze'}</p>
    {#if data && data.volumeG > 0}<p><strong>{volumeText(data.volumeG).replace(' kg', '')}</strong> kg Volumen</p>{/if}
  </div>
  {#if data}
    {#if data.previous}
      {const p = $derived(data.previous)}
      <ul class="rows">
        <li>
          <span>Letztes Mal<small>{dayDate(p.date)} · {setsText(p.sets)}{p.volumeG > 0 ? ` · ${volumeText(p.volumeG)}` : ''}</small></span>
          {#if p.volumeG > 0 || data.volumeG > 0}<span class="value">{volumeChange(p.changeG)}</span>{/if}
        </li>
      </ul>
    {/if}
    {#if data.records.length}
      <div class="records">
        <h3>{data.records.length === 1 ? 'Neuer Bestwert' : `${data.records.length} neue Bestwerte`}</h3>
        <ul class="rows" aria-label="Neue Bestwerte">
          {#each data.records as r (r.exerciseId)}
            <li>
              <a class="tap" href="/kraft/{r.exerciseId}" onclick={navigate}>
                <span>{gym.exercise(r.exerciseId)?.name ?? 'Unbekannte Übung'}<small>{pointText(r, r.kind)}</small></span>
                <span class="value">{scoreText(r.measure, r.score)}<small>vorher {scoreText(r.measure, r.before)}</small></span>
              </a>
            </li>
          {/each}
        </ul>
        {#if data.records.some((r) => r.measure === 'oneRepMax')}<small>Rechts steht das geschätzte Maximum für eine Wiederholung.</small>{/if}
      </div>
    {/if}
  {:else if error && ready}
    <p class="error" role="alert">{error}</p>
    <button onclick={() => load(workout.id)}>Erneut versuchen</button>
  {:else}
    <p class="soft" role="status">
      {#if gym.sync === 'idle'}Moment …{:else}Vergleich und Bestwerte erscheinen, sobald {open ? 'das Training übertragen ist' : 'wieder eine Verbindung besteht'}.{/if}
    </p>
  {/if}
</section>

<style>
  .facts {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 28px;
    color: var(--text-soft);
  }
  strong {
    color: var(--text);
    font-size: 40px;
    font-weight: 300;
    letter-spacing: -0.02em;
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .records {
    width: 100%;
  }
  h3 {
    margin: 0;
    color: var(--hint);
    font-size: 16px;
    font-weight: 500;
  }
  .value {
    text-align: right;
  }
  .soft {
    color: var(--text-soft);
  }
</style>
