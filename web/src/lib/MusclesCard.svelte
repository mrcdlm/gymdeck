<script lang="ts">
  import BodyMap from './BodyMap.svelte'
  import type { Muscle } from './progress'
  import { navigate } from './router.svelte'

  /** compact: für die Übersicht, mit Link und ohne die Liste aller Muskelgruppen. */
  const { muscles, compact = false }: { muscles: Muscle[]; compact?: boolean } = $props()
  const most = $derived(muscles.reduce((a, b) => (b.sets > a.sets ? b : a)))
  const untrained = $derived(muscles.filter((m) => !m.sets).map((m) => m.name))
</script>

<section class="glass card" aria-labelledby="muskeln">
  {#if compact}
    <a class="title" href="/fortschritt" onclick={navigate}><h2 id="muskeln">Muskeln</h2></a>
  {:else}
    <h2 id="muskeln">Muskeln</h2>
  {/if}
  <p class="soft">Arbeitssätze der letzten 28 Tage</p>
  <BodyMap {muscles} height={compact ? 200 : 270} />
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
    <ul class="muscles" aria-label="Sätze je Muskelgruppe">
      {#each muscles as m (m.name)}
        <li><i class="heat-{m.level}"></i><span>{m.name}</span><b>{m.sets}</b></li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .soft {
    color: var(--text-soft);
  }
  ul {
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 7px;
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
    gap: 8px 20px;
    font-size: 14px;
  }
  .muscles span {
    flex: 1;
    min-width: 0;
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
