<script lang="ts">
  import { longDate, shortDate } from './format'
  import { type Progress, volumeText } from './progress'

  const { progress }: { progress: Progress } = $props()

  const HEIGHT = 130
  const GAP = 6
  let by = $state<'weeks' | 'workouts'>('weeks')
  let width = $state(320)
  let picked = $state(-1)

  const bars = $derived(
    by === 'weeks'
      ? progress.weeks.map((w) => ({ key: w.monday, date: w.monday, volumeG: w.volumeG, text: `Woche ab ${shortDate(w.monday)} · ${w.workouts === 1 ? '1 Training' : `${w.workouts} Trainings`}` }))
      : progress.workouts.map((w) => ({ key: w.id, date: w.date, volumeG: w.volumeG, text: `${w.day} · ${longDate(w.date)}` })),
  )
  const most = $derived(Math.max(1, ...bars.map((b) => b.volumeG)))
  /** Wenige Balken sollen nicht die ganze Breite füllen. */
  const step = $derived(Math.min((width + GAP) / Math.max(bars.length, 1), 64))
  const at = $derived(picked >= 0 && picked < bars.length ? picked : bars.length - 1)
  const bar = $derived(bars[at])
  const label = $derived(`Volumen je ${by === 'weeks' ? 'Woche' : 'Training'}: ${bars.map((b) => `${shortDate(b.date)} ${volumeText(b.volumeG)}`).join(', ')}`)

  function show(what: typeof by) {
    by = what
    picked = -1
  }

  function pick(event: PointerEvent & { currentTarget: SVGSVGElement }) {
    const x = event.clientX - event.currentTarget.getBoundingClientRect().left
    picked = Math.min(Math.max(Math.floor(x / step), 0), bars.length - 1)
  }
</script>

<section class="glass card" aria-labelledby="volumen">
  <h2 id="volumen">Volumen</h2>
  <div class="switch" role="group" aria-label="Zusammenfassen">
    <button aria-pressed={by === 'weeks'} onclick={() => show('weeks')}>Je Woche</button>
    <button aria-pressed={by === 'workouts'} onclick={() => show('workouts')}>Je Training</button>
  </div>
  {#if bar}
    <div>
      <p class="big">{volumeText(bar.volumeG)}</p>
      <p class="soft">{bar.text}</p>
    </div>
    <div class="chart" bind:clientWidth={width}>
      <svg {width} height={HEIGHT + 22} role="img" aria-label={label} onpointerdown={pick} onpointermove={pick} onpointerleave={() => (picked = -1)}>
        {#each bars as b, i (b.key)}
          {const h = $derived(Math.max((b.volumeG / most) * HEIGHT, 2))}
          <rect class={{ current: i === at }} x={i * step} y={HEIGHT - h} width={Math.max(step - GAP, 0)} height={h} rx={Math.min(6, h / 2)} />
        {/each}
        <text x="0" y={HEIGHT + 18}>{shortDate(bars[0]!.date)}</text>
        {#if bars.length > 2}<text x={bars.length * step - GAP} y={HEIGHT + 18} text-anchor="end">{shortDate(bars.at(-1)!.date)}</text>{/if}
      </svg>
    </div>
  {/if}
  <small>Gewicht × Wiederholungen aller Arbeitssätze</small>
</section>

<style>
  .big {
    font-size: 34px;
    font-weight: 300;
    letter-spacing: -0.02em;
    line-height: 1.15;
    font-variant-numeric: tabular-nums;
  }
  .soft {
    color: var(--text-soft);
  }
  .switch {
    display: flex;
    gap: 8px;
  }
  .switch [aria-pressed='true'] {
    border-color: var(--text);
    background: rgb(255 255 255 / 0.22);
  }
  .chart {
    width: 100%;
    overflow: hidden;
  }
  svg {
    display: block;
    touch-action: pan-y;
  }
  rect {
    fill: var(--gym);
    opacity: 0.55;
  }
  .current {
    opacity: 1;
  }
  text {
    fill: var(--text-soft);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
</style>
