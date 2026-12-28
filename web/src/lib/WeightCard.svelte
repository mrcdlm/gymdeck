<script lang="ts">
  import { bodyKg, changeText, trendText } from './format'
  import { loadPages } from './pages'
  import { navigate } from './router.svelte'
  import { wide } from './wide'
  import WeightChart from './WeightChart.svelte'
  import type { Trend, Week } from './weightchart'

  let weeks = $state.raw<Week[] | null>(null)
  let trend = $state.raw<Trend | null>(null)
  let failed = $state(false)
  const latest = $derived(weeks?.[0])

  loadPages<Week, { trend: Trend | null }>('/body-weight').then(
    (list) => {
      weeks = list.entries
      trend = list.trend
    },
    () => (failed = true),
  )
</script>

<section class={['tile card', { 'tile-body': latest }]} aria-labelledby="gewicht">
  <a class="title" href="/koerper" onclick={navigate}><h2 id="gewicht">Körpergewicht</h2></a>
  {#if weeks && latest}
    <div>
      <p class="big">{bodyKg(latest.meanG)} <span>kg im Wochenschnitt</span></p>
      {#if latest.changeG !== null}<p class="soft">{changeText(latest.changeG)} zur Woche davor</p>{/if}
      {#if trend}<p class="soft">{trendText(trend.perWeekG)}</p>{/if}
    </div>
    <WeightChart {weeks} {trend} height={wide.current ? 320 : 130} plain />
  {:else if weeks}
    <p class="soft">Noch nichts eingetragen</p>
  {:else}
    <p class="soft">{failed ? 'Lässt sich gerade nicht laden.' : 'Moment …'}</p>
  {/if}
</section>

<style>
  .soft {
    color: var(--text-soft);
  }
</style>
