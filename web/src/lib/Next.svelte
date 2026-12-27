<script lang="ts">
  import { message } from './api'
  import { dayDate, goalParts } from './format'
  import { gym, manage, start } from './gym.svelte'
  import { navigate, visit } from './router.svelte'
  import { isDone, activeExercises, type ProgramDay, workingSets } from './workout'

  /** Auf der Übersicht reicht, was ansteht. Alle Ziele stehen unter Training. */
  const { compact = false }: { compact?: boolean } = $props()

  let busy = $state(false)
  let error = $state('')

  const running = $derived(gym.running)
  const program = $derived(gym.activeProgram)
  const next = $derived(program?.days.find((d) => d.id === gym.overview?.nextDayId))
  const last = $derived(gym.workouts.find((w) => activeExercises(w).some((e) => workingSets(e).length > 0)))
  const others = $derived(program?.days.filter((d) => d !== next) ?? [])

  function begin(day: ProgramDay | null) {
    start(day)
    visit('/training')
  }

  function resume(id: string) {
    gym.selected = id
    visit('/training')
  }

  async function template() {
    busy = true
    error = ''
    try {
      await manage('POST', '/programs/template')
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }
</script>

{#if running}
  {const list = $derived(activeExercises(running))}
  <section class="glass card" aria-labelledby="laeuft">
    <h2 id="laeuft">Training läuft</h2>
    <p class="big">{running.dayName}</p>
    <p>{list.filter(isDone).length} von {list.length} Übungen fertig</p>
    <button class="primary" onclick={() => resume(running.id)}>Fortsetzen</button>
  </section>
{:else if gym.loaded && !gym.overview}
  <section class="glass card">
    <p>{gym.sync === 'offline' ? 'Dein Plan ist noch nicht auf diesem Gerät. Öffne gymdeck einmal mit Empfang.' : 'Dein Plan wird geladen …'}</p>
  </section>
{:else if gym.overview && !program}
  <section class="glass card" aria-labelledby="anfang">
    <h2 id="anfang">Womit möchtest du anfangen?</h2>
    <p>Die Startvorlage „Ganzkörper“ hat zwei Einheiten im Wechsel. Du kannst danach alles ändern.</p>
    <p class="error" role="alert">{error}</p>
    <button class="primary" onclick={template} disabled={busy}>Startvorlage übernehmen</button>
    <a class="button" href="/plaene" onclick={navigate}>Eigenen Plan anlegen</a>
    <button onclick={() => begin(null)}>Ohne Plan trainieren</button>
  </section>
{:else if program}
  <section class="glass card" aria-labelledby="naechstes">
    {#if next}
      <h2 id="naechstes">Nächstes Training</h2>
      <div>
        <p class="big">{next.name}</p>
        {#if compact}
          <p class="soft">{next.exercises.length === 1 ? '1 Übung' : `${next.exercises.length} Übungen`}{last ? ` · zuletzt trainiert ${dayDate(last.date)}` : ''}</p>
        {/if}
      </div>
      {#if !compact}
        <ul class="goals">
          {#each next.exercises as e (e.id)}
            {const x = $derived(gym.exercise(e.exerciseId))}
            {const goal = $derived(goalParts(e, gym.overview?.goals[e.id], x?.kind ?? 'weight'))}
            <li>
              <!-- Nach einem Schrägstrich darf die Zeile umbrechen. -->
              <span>{#each (x?.name ?? '').split(/(?<=\/)/) as part, i (i)}{part}<wbr />{/each}</span>
              <span>{#if goal.weight}<strong>{goal.weight}</strong><small>{goal.values}{x?.kind === 'time' ? '' : ' Wdh'}</small>{:else}<strong>{goal.values}</strong>{/if}</span>
            </li>
          {/each}
        </ul>
      {/if}
      <button class="primary" onclick={() => begin(next)}>{next.name} starten</button>
    {:else}
      <h2 id="naechstes">Training starten</h2>
    {/if}
    {#if !compact || !next}
      <div class="others" role="group" aria-label="Andere Einheit starten">
        {#if next}<span class="soft">Oder heute:</span>{/if}
        {#each others as d (d.id)}<button onclick={() => begin(d)}>{d.name}</button>{/each}
        <button onclick={() => begin(null)}>Ohne Plan</button>
      </div>
    {/if}
  </section>
{/if}

<style>
  h2 {
    color: var(--text-soft);
    font-size: 15px;
  }
  .big {
    font-size: 34px;
    font-weight: 300;
    letter-spacing: -0.02em;
    line-height: 1.15;
    overflow-wrap: anywhere;
  }
  .soft {
    color: var(--text-soft);
  }
  .goals {
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .goals li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    min-height: 46px;
    padding: 5px 0;
  }
  .goals li + li {
    border-top: 1px solid rgb(255 255 255 / 0.1);
  }
  .goals span:first-child {
    flex: 1;
    min-width: 0;
    hyphens: auto;
    overflow-wrap: break-word;
  }
  .goals span:last-child {
    flex: none;
    max-width: 60%;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .goals strong {
    color: var(--accent);
    font-weight: 500;
  }
  .goals small {
    display: block;
  }
  .primary {
    width: 100%;
    min-height: 52px;
  }
  .others {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
</style>
