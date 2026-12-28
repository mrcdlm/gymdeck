<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity'
  import BodyMap from './BodyMap.svelte'
  import { gym } from './gym.svelte'
  import { type Muscle, setsText } from './progress'
  import { navigate } from './router.svelte'

  /** compact: für die Übersicht, mit Link und ohne die Liste aller Muskelgruppen. */
  const { muscles, compact = false }: { muscles: Muscle[]; compact?: boolean } = $props()
  const most = $derived(muscles.reduce((a, b) => (b.sets > a.sets ? b : a)))
  /** Am Desktop: mit Balken und nach Sätzen geordnet, sonst in fester Reihenfolge von Brust bis Waden. */
  const wide = new MediaQuery('min-width: 1024px')
  const list = $derived(wide.current ? muscles.toSorted((a, b) => b.sets - a.sets) : muscles)
  let picked = $state('')
  /** Muskel unter dem Mauszeiger, in der Figur oder in der Liste. */
  let hovered = $state('')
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

<section class={['glass card', { full: !compact }]} aria-labelledby="muskeln">
  {#if compact}
    <a class="title" href="/fortschritt" onclick={navigate}><h2 id="muskeln">Muskeln</h2></a>
  {:else}
    <h2 id="muskeln">Muskeln</h2>
  {/if}
  <p class="soft">Arbeitssätze der letzten 28 Tage</p>
  {#if compact}
    <BodyMap {muscles} />
    {#if most.sets}<p>Am meisten: {most.name} ({most.sets})</p>{/if}
    {#if untrained.length}<p class="soft">Untrainiert: {untrained.join(', ')}</p>{/if}
  {:else}
    <div class="parts">
      <div class="map">
        <BodyMap {muscles} selected={picked} {hovered} onpick={pick} onhover={(name) => (hovered = name)} />
        <ul class="legend" aria-label="Farben">
          <li><i></i>untrainiert</li>
          <li><i class="heat-1"></i>1–7</li>
          <li><i class="heat-2"></i>8–15</li>
          <li><i class="heat-3"></i>ab 16</li>
        </ul>
      </div>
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
        {#each list as m (m.name)}
          <li>
            <button
              class={{ hovered: m.name === hovered }}
              aria-pressed={m.name === picked}
              onclick={() => pick(m.name)}
              onpointerenter={(e) => e.pointerType === 'mouse' && (hovered = m.name)}
              onpointerleave={() => (hovered = '')}
            >
              <i class="heat-{m.level}"></i><span>{m.name}</span><span class="bar" aria-hidden="true"><i class="heat-{m.level}" style:width="{most.sets ? (m.sets / most.sets) * 100 : 0}%"></i></span><b>{m.sets}</b>
            </button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}
</section>

<style>
  section {
    --map-height: 220px;
    border-color: transparent;
    background: var(--tile);
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
    container-type: inline-size;
  }
  .full {
    --map-height: 330px;
  }
  .parts,
  .map {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
    width: 100%;
  }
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
  .muscles button.hovered {
    background: rgb(255 255 255 / 0.06);
  }
  .muscles button[aria-pressed='true'] {
    background: var(--pressed);
  }
  .muscles .bar {
    display: none;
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

  @media (min-width: 1024px) {
    /* Braucht die ganze Breite, also unter Kraft und Volumen. */
    .full {
      --map-height: 380px;
      grid-column: 1 / -1;
      order: 1;
    }
    .muscles {
      grid-template-columns: minmax(0, 1fr);
    }
    .muscles button {
      gap: 14px;
      padding: 4px 10px;
    }
    .muscles button > i {
      display: none;
    }
    .muscles button > span:first-of-type {
      flex: 0 0 160px;
    }
    .muscles .bar {
      display: block;
      height: 10px;
      border-radius: 5px;
      background: var(--track);
    }
    .bar i {
      display: block;
      border-radius: 5px;
    }
    b {
      min-width: 24px;
      text-align: right;
    }
    .detail,
    .hint {
      order: 1;
    }
    @container (min-width: 800px) {
      .parts {
        grid-template-columns: minmax(0, 5fr) minmax(0, 6fr);
        align-items: center;
        gap: 20px 32px;
      }
      .detail,
      .hint {
        grid-column: 1 / -1;
      }
    }
  }
</style>
