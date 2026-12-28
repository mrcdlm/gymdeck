<script lang="ts">
  import BodyMap from './BodyMap.svelte'
  import { gym } from './gym.svelte'
  import { type Muscle, setsText } from './progress'
  import { navigate } from './router.svelte'

  /** compact: für die Übersicht, mit Link und ohne die Liste aller Muskelgruppen. */
  const { muscles, compact = false }: { muscles: Muscle[]; compact?: boolean } = $props()
  const most = $derived(muscles.reduce((a, b) => (b.sets > a.sets ? b : a)))
  let picked = $state('')
  const muscle = $derived(muscles.find((m) => m.name === picked))
  /** Erst was die Sätze gebracht hat, dann was man dafür noch machen könnte. */
  const exercises = $derived.by(() => {
    if (!muscle) return []
    const done = new Map(muscle.exercises.map((e) => [e.id, e.sets]))
    const others = (gym.overview?.exercises ?? []).filter((e) => !e.archived && e.muscles.includes(muscle.name) && !done.has(e.id))
    return [...muscle.exercises.map((e) => ({ ...e, name: gym.exercise(e.id)?.name ?? 'Unbekannte Übung' })), ...others.map(({ id, name }) => ({ id, name, sets: 0 }))]
  })
  const pick = (name: string) => (picked = picked === name ? '' : name)

  const untrained = $derived(muscles.filter((m) => !m.sets).map((m) => m.name))
</script>

<section class="glass card" aria-labelledby="muskeln">
  {#if compact}
    <a class="title" href="/fortschritt" onclick={navigate}><h2 id="muskeln">Muskeln</h2></a>
  {:else}
    <h2 id="muskeln">Muskeln</h2>
  {/if}
  <p class="soft">Arbeitssätze der letzten 28 Tage</p>
  {#if compact}<BodyMap {muscles} height={220} />{:else}<BodyMap {muscles} height={330} selected={picked} onpick={pick} />{/if}
  {#if compact}
    {#if most.sets}<p>Am meisten: {most.name} ({most.sets})</p>{/if}
    {#if untrained.length}<p class="soft">Untrainiert: {untrained.join(', ')}</p>{/if}
  {:else}
    <ul class="legend" aria-label="Farben">
      <li><i class="heat-1"></i>1–7</li>
      <li><i class="heat-2"></i>8–15</li>
      <li><i class="heat-3"></i>ab 16</li>
      <li><i></i>untrainiert</li>
    </ul>
    {#if muscle}
      <div class="detail" role="region" aria-label="Übungen für {muscle.name}">
        <h3>{muscle.name}<small>{setsText(muscle.sets)} in 28 Tagen</small></h3>
        <ul class="rows">
          {#each exercises as e (e.id)}
            <li>
              <a class="tap" href="/kraft/{e.id}" onclick={navigate}><span>{e.name}</span><span class="value">{setsText(e.sets)}</span></a>
            </li>
          {:else}
            <li>Keine deiner Übungen ist dieser Muskelgruppe zugeordnet.</li>
          {/each}
        </ul>
      </div>
    {:else}
      <p class="soft hint">Tipp auf einen Muskel, um die Übungen dazu zu sehen.</p>
    {/if}
    <ul class="muscles" aria-label="Sätze je Muskelgruppe">
      {#each muscles as m (m.name)}
        <li><button aria-pressed={m.name === picked} onclick={() => pick(m.name)}><i class="heat-{m.level}"></i><span>{m.name}</span><b>{m.sets}</b></button></li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .soft {
    color: var(--text-soft);
  }
  .legend,
  .muscles {
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .legend li,
  .muscles button {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .hint {
    width: 100%;
    font-size: 14px;
    text-align: center;
  }
  .detail {
    width: 100%;
    padding: 12px 16px 4px;
    border-radius: 16px;
    background: rgb(255 255 255 / 0.08);
  }
  h3 {
    margin: 0;
    font-size: 17px;
    font-weight: 500;
  }
  h3 small {
    display: block;
    font-weight: 400;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 4px 16px;
    color: var(--text-soft);
    font-size: 13px;
  }
  .muscles {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    /* Die Knöpfe ragen um ihren Innenabstand hinaus, damit „Oberschenkel“ in eine Zeile passt. */
    width: calc(100% + 8px);
    margin: 0 -4px;
  }
  .muscles button {
    width: 100%;
    gap: 6px;
    padding: 4px;
    border: 0;
    border-radius: 12px;
    background: none;
    line-height: 1.2;
    text-align: left;
  }
  .muscles button[aria-pressed='true'] {
    background: rgb(255 255 255 / 0.14);
  }
  .muscles span {
    flex: 1;
    min-width: 0;
    -webkit-hyphens: auto;
    hyphens: auto;
    overflow-wrap: anywhere;
  }
  b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  i {
    flex: none;
    width: 10px;
    height: 10px;
    border-radius: 3px;
    background: var(--heat-0);
  }
  .heat-1 {
    background: var(--heat-1);
  }
  .heat-2 {
    background: var(--heat-2);
  }
  .heat-3 {
    background: var(--heat-3);
  }
</style>
