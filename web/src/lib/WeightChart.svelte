<script lang="ts">
  import { bodyKg, longDate, shortDate, today } from './format'
  import { type Trend, type Week, weightChart } from './weightchart'

  /** plain: nur das Bild, ohne Ablesen und Legende. */
  const { weeks, trend = null, back = 12, height = 170, plain = false }: { weeks: Week[]; trend?: Trend | null; back?: number; height?: number; plain?: boolean } = $props()

  /** Platz für den letzten Wert neben der Linie. */
  const RIGHT = 44
  let width = $state(320)
  let picked = $state('')
  const chart = $derived(weightChart(weeks, today(), back, { left: 34, right: width - RIGHT, top: 10, bottom: height - 24 }, trend))
  const newest = $derived(chart.means.at(-1))
  const day = $derived(chart.days.find((d) => d.date === picked))
  const text = (g: number) => `${bodyKg(g)} kg`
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
        <line class="grid" x1="34" x2={width - RIGHT} y1={t.y} y2={t.y} />
        <text x="28" y={t.y + 4} text-anchor="end">{bodyKg(t.g)}</text>
      {/each}
      <text x="34" y={height - 4}>{shortDate(chart.from)}</text>
      <text x={width - RIGHT} y={height - 4} text-anchor="end">{shortDate(chart.to)}</text>
      {#if day}<line class="cursor" x1={day.x} x2={day.x} y1="10" y2={height - 24} />{/if}
      <!-- Der Trend liegt hinten, der Wochenschnitt vorn. -->
      {#if chart.trend.length}<polyline class="trend" points={chart.trend.map((p) => `${p.x},${p.y}`).join(' ')} />{/if}
      {#each chart.days as d (d.date)}<circle class={['day', { picked: d === day }]} cx={d.x} cy={d.y} r={d === day ? 5 : 2.5} />{/each}
      <polyline points={chart.means.map((m) => `${m.x},${m.y}`).join(' ')} />
      {#each chart.means as m (m.monday)}<circle class="mean" cx={m.x} cy={m.y} r="4.5" />{/each}
      {#if newest}<text class="newest" x={width - RIGHT + 8} y={newest.y + 5}>{bodyKg(newest.meanG)}</text>{/if}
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
    height: 2.5px;
    background: var(--chart);
  }
  .dashes {
    width: 16px;
    margin-left: 10px;
    border-top: 1.5px dashed var(--text-soft);
    opacity: 0.75;
  }
  .dot {
    width: 5px;
    height: 5px;
    margin-left: 10px;
    border-radius: 50%;
    background: var(--chart);
    opacity: 0.6;
  }
  svg {
    display: block;
    touch-action: pan-y;
  }
  text {
    fill: var(--text-soft);
    font-size: 12px;
  }
  .newest {
    fill: var(--text);
    font-size: 14px;
    font-weight: 600;
  }
  .grid {
    stroke: var(--line);
  }
  .cursor {
    stroke: var(--text-soft);
  }
  polyline {
    fill: none;
    stroke: var(--chart);
    stroke-width: 2.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .trend {
    stroke: var(--text-soft);
    stroke-width: 1.5;
    stroke-dasharray: 5 5;
    /* Blasser geht nicht: Auf Apricot sind es damit noch 3,4:1. */
    opacity: 0.75;
  }
  .day {
    fill: var(--chart);
    opacity: 0.6;
  }
  .day.picked {
    fill: var(--text);
    opacity: 1;
  }
  .mean {
    fill: var(--chart);
    stroke: var(--surface);
    stroke-width: 2;
  }
</style>
