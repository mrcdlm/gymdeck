<script lang="ts">
  import { changeText, decimal, trendText } from './format'
  import { loadPages } from './pages'
  import { navigate } from './router.svelte'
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

<section class="glass card" aria-labelledby="gewicht">
  <a class="title" href="/koerper" onclick={navigate}><h2 id="gewicht">Körpergewicht</h2></a>
  {#if weeks && latest}
    <div>
      <p class="big">{decimal(latest.meanG / 1000, 1)} <span>kg im Wochenschnitt</span></p>
      {#if latest.changeG !== null}<p class="soft">{changeText(latest.changeG)} zur Woche davor</p>{/if}
      {#if trend}<p class="soft">{trendText(trend.perWeekG)}</p>{/if}
    </div>
    <WeightChart {weeks} {trend} height={120} plain />
  {:else if weeks}
    <p class="soft">Noch nichts eingetragen</p>
  {:else}
    <p class="soft">{failed ? 'Lässt sich gerade nicht laden.' : 'Moment …'}</p>
  {/if}
</section>

<style>
  .big {
    font-size: 34px;
    font-weight: 300;
    letter-spacing: -0.02em;
    line-height: 1.15;
    font-variant-numeric: tabular-nums;
  }
  .big span {
    font-size: 15px;
    letter-spacing: 0;
  }
  .soft {
    color: var(--text-soft);
  }
</style>
