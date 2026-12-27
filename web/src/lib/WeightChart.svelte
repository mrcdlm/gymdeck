<script lang="ts">
  import { decimal, longDate, shortDate, today } from './format'
  import { type Trend, type Week, weightChart } from './weightchart'

  /** plain: nur das Bild, ohne Ablesen und Legende. */
  const { weeks, trend = null, back = 12, height = 170, plain = false }: { weeks: Week[]; trend?: Trend | null; back?: number; height?: number; plain?: boolean } = $props()

  let width = $state(320)
  let picked = $state('')
  const chart = $derived(weightChart(weeks, today(), back, { left: 34, right: width - 8, top: 10, bottom: height - 24 }, trend))
  const day = $derived(chart.days.find((d) => d.date === picked))
  const text = (g: number) => `${decimal(g / 1000, 1)} kg`
  const label = $derived.by(() => {
    const [first, last] = [chart.means[0], chart.means.at(-1)]
    if (!first || !last) return ''
    return `Gewichtsverlauf seit ${longDate(chart.from)}: Wochendurchschnitt von ${text(first.meanG)} auf ${text(last.meanG)}`
  })

  function pick(event: PointerEvent & { currentTarget: SVGSVGElement }) {
    if (plain) return
    const x = event.clientX - event.currentTarget.getBoundingClientRect().left
    const near = chart.days.toSorted((a, b) => Math.abs(a.x - x) - Math.abs(b.x - x))[0]
    picked = near?.date ?? ''
  }
</script>

{#if chart.days.length}
  <figure bind:clientWidth={width}>
    {#if !plain}
      <figcaption>
        {#if day}
          {longDate(day.date)}: <strong>{text(day.weightG)}</strong>
        {:else}
          <span class="key line"></span>Wochenschnitt <span class="key dot"></span>Tageswerte {#if trend}<span class="key dashes"></span>Trend{/if}
        {/if}
      </figcaption>
    {/if}
    <svg {width} {height} role="img" aria-label={label} onpointerdown={pick} onpointermove={pick} onpointerleave={() => (picked = '')}>
      {#each chart.ticks as t (t.g)}
        <line class="grid" x1="34" x2={width - 8} y1={t.y} y2={t.y} />
        <text x="28" y={t.y + 4} text-anchor="end">{decimal(t.g / 1000, 1)}</text>
      {/each}
      <text x="34" y={height - 4}>{shortDate(chart.from)}</text>
      <text x={width - 8} y={height - 4} text-anchor="end">{shortDate(chart.to)}</text>
      {#if day}<line class="cursor" x1={day.x} x2={day.x} y1="10" y2={height - 24} />{/if}
      {#each chart.days as d (d.date)}<circle class={['day', { picked: d === day }]} cx={d.x} cy={d.y} r={d === day ? 5 : 2.5} />{/each}
      {#if chart.trend.length}<polyline class="trend" points={chart.trend.map((p) => `${p.x},${p.y}`).join(' ')} />{/if}
      <polyline points={chart.means.map((m) => `${m.x},${m.y}`).join(' ')} />
      {#each chart.means as m (m.monday)}<circle class="mean" cx={m.x} cy={m.y} r="4.5" />{/each}
    </svg>
  </figure>
{/if}

<style>
  figure {
    width: 100%;
    min-width: 0;
    margin: 0;
    overflow: hidden;
  }
  figcaption {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 24px;
    color: var(--text-soft);
    font-size: 13px;
  }
  strong {
    color: var(--text);
    font-weight: 500;
  }
  .key {
    flex: none;
  }
  .line {
    width: 16px;
    height: 2px;
    background: var(--accent);
  }
  .dashes {
    width: 16px;
    margin-left: 10px;
    border-top: 2px dashed var(--accent-2);
  }
  .dot {
    width: 5px;
    height: 5px;
    margin-left: 10px;
    border-radius: 50%;
    background: rgb(255 255 255 / 0.55);
  }
  svg {
    display: block;
    touch-action: pan-y;
  }
  text {
    fill: var(--text-soft);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
  .grid {
    stroke: rgb(255 255 255 / 0.14);
  }
  .cursor {
    stroke: rgb(255 255 255 / 0.5);
  }
  polyline {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .trend {
    stroke: var(--accent-2);
    stroke-dasharray: 6 5;
  }
  .day {
    fill: rgb(255 255 255 / 0.55);
  }
  .day.picked {
    fill: var(--text);
  }
  .mean {
    fill: var(--accent);
    stroke: #1a2140;
    stroke-width: 2;
  }
</style>
