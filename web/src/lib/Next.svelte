<script lang="ts">
  import { message } from './api'
  import Badge from './Badge.svelte'
  import { goalBadge } from './badge'
  import { dayDate, goalParts } from './format'
  import { gym, manage, start } from './gym.svelte'
  import { navigate, visit } from './router.svelte'
  import { wide } from './wide'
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

  /** So viele Ziele zeigt die Übersicht am Desktop, der Rest steht als Zahl darunter. */
  const FEW = 6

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

<!-- Nach einem Schrägstrich darf die Zeile umbrechen. -->
{#snippet parts(name: string)}<span>{#each name.split(/(?<=\/)/) as part, i (i)}{part}<wbr />{/each}</span>{/snippet}
{#snippet go(day: ProgramDay)}<button class="primary" onclick={() => begin(day)}>{day.name} starten</button>{/snippet}

{#if running}
  {const list = $derived(activeExercises(running))}
  <section class="tile card tile-gym" aria-labelledby="laeuft">
    <h2 id="laeuft">Training läuft</h2>
    <p class="big">{running.dayName}</p>
    <p>{list.filter(isDone).length} von {list.length} Übungen fertig</p>
    <button class="primary" onclick={() => resume(running.id)}>Fortsetzen</button>
  </section>
{:else if gym.loaded && !gym.overview}
  <section class="tile card">
    <p>{gym.sync === 'offline' ? 'Dein Plan ist noch nicht auf diesem Gerät. Öffne gymdeck einmal mit Empfang.' : 'Dein Plan wird geladen …'}</p>
  </section>
{:else if gym.overview && !program}
  <section class="tile card" aria-labelledby="anfang">
    <h2 id="anfang">Womit möchtest du anfangen?</h2>
    <p>Die Startvorlage „Ganzkörper“ hat zwei Einheiten im Wechsel. Du kannst danach alles ändern.</p>
    <p class="error" role="alert">{error}</p>
    <button class="primary" onclick={template} disabled={busy}>Startvorlage übernehmen</button>
    <a class="button" href="/plaene" onclick={navigate}>Eigenen Plan anlegen</a>
    <button onclick={() => begin(null)}>Ohne Plan trainieren</button>
  </section>
{:else if program}
  {#if next && compact}
    <section class="tile card tile-gym next" aria-labelledby="naechstes">
      <h2 id="naechstes">Nächstes Training</h2>
      <div>
        <p class="big">{next.name}</p>
        <p class="soft">{next.exercises.length === 1 ? '1 Übung' : `${next.exercises.length} Übungen`}{last ? ` · zuletzt trainiert ${dayDate(last.date)}` : ''}</p>
      </div>
      {@render go(next)}
      {#if wide.current}
        <div class="preview">
          <ul aria-label="Ziele">
            {#each next.exercises.slice(0, FEW) as e (e.id)}
              {const x = $derived(gym.exercise(e.exerciseId))}
              {const goal = $derived(goalParts(e, gym.overview?.goals[e.id], x?.kind ?? 'weight'))}
              <li>{@render parts(x?.name ?? '')}<b>{goal.weight || goal.values}</b></li>
            {/each}
          </ul>
          {#if next.exercises.length > FEW}<p>und {next.exercises.length - FEW} weitere</p>{/if}
        </div>
      {/if}
    </section>
  {:else}
    <section class="tile plan" aria-labelledby="naechstes">
      {#if next}
        <div class="tile-gym head">
          <h2 id="naechstes">Nächstes Training</h2>
          <p class="big">{next.name}</p>
          {#if wide.current}{@render go(next)}{/if}
        </div>
      {/if}
      <div class="card">
        {#if next}
          <ul class="goals">
            {#each next.exercises as e (e.id)}
              {const x = $derived(gym.exercise(e.exerciseId))}
              {const target = $derived(gym.overview?.goals[e.id])}
              {const goal = $derived(goalParts(e, target, x?.kind ?? 'weight'))}
              {const badge = $derived(goalBadge(target))}
              <li>
                <span class="name">{@render parts(x?.name ?? '')}{#if badge}<Badge {...badge} />{/if}</span>
                <span class="goal">{#if goal.weight}<strong class={{ up: target?.raised }}>{goal.weight}</strong><small>{goal.values}{x?.kind === 'time' ? '' : ' Wdh'}</small>{:else}<strong>{goal.values}</strong>{/if}</span>
              </li>
            {/each}
          </ul>
          <!-- Am iPhone unten, in Daumenreichweite. -->
          {#if !wide.current}{@render go(next)}{/if}
        {:else}
          <h2 id="naechstes">Training starten</h2>
        {/if}
        <div class="others" role="group" aria-label="Andere Einheit starten">
          {#if next}<span class="soft">Oder heute:</span>{/if}
          {#each others as d (d.id)}<button onclick={() => begin(d)}>{d.name}</button>{/each}
          <button onclick={() => begin(null)}>Ohne Plan</button>
        </div>
      </div>
    </section>
  {/if}
{/if}

<style>
  /* Kopf mit Name, darunter die Ziele auf der ruhigen Kachel. */
  .head {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 22px 24px;
  }
  h2 {
    font-size: 16px;
    font-weight: 500;
  }
  .head h2,
  .tile-gym h2 {
    color: var(--text-soft);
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
    border-top: 1px solid var(--line);
  }
  /* Passt die Markierung nicht neben den Namen, steht sie als Ganzes darunter. */
  .name {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px 10px;
    min-width: 0;
  }
  .name > span {
    min-width: 0;
    hyphens: auto;
    overflow-wrap: break-word;
  }
  .preview ul {
    margin: 0;
    padding: 0;
    columns: 2;
    column-gap: 20px;
    list-style: none;
  }
  .preview li {
    padding-bottom: 10px;
    break-inside: avoid;
    line-height: 1.3;
  }
  .preview span {
    display: block;
    hyphens: auto;
    overflow-wrap: break-word;
  }
  .preview span,
  .preview p {
    color: var(--text-soft);
    font-size: 13px;
  }
  .preview b {
    font-size: 16px;
    font-weight: 500;
  }
  .goal {
    flex: none;
    max-width: 60%;
    text-align: right;
  }
  .goals strong {
    font-weight: 600;
  }
  .goals .up {
    color: var(--cardio);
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
  @media (min-width: 1024px) {
    /* Name links, Start-Knopf rechts daneben. */
    .head {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      align-items: end;
      gap: 6px 24px;
    }
    .head h2 {
      grid-column: 1 / -1;
    }
    .primary {
      width: auto;
      min-width: 200px;
      justify-self: end;
    }
    /* Links Name, Info und Knopf (unten), rechts die Ziele. */
    .next {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      grid-template-rows: auto auto 1fr;
      gap: 14px 24px;
    }
    .next > .primary {
      align-self: end;
      justify-self: start;
    }
    .preview {
      grid-area: 1 / 2 / 4 / 3;
    }
  }
</style>
