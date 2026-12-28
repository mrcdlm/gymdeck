<script lang="ts">
  import { decimal, longDate, shortDate } from './format'
  import { type Measure, type Point, scoreText, strengthChart } from './progress'

  /** points: ältester zuerst, mindestens zwei. */
  const { points, measure }: { points: Point[]; measure: Measure } = $props()
  const HEIGHT = 190
  /** Platz für den letzten Wert neben der Linie. */
  const RIGHT = 48
  let width = $state(320)
  let picked = $state('')
  const chart = $derived(strengthChart(points, measure, { left: 36, right: width - RIGHT, top: 10, bottom: HEIGHT - 24 }))
  const newest = $derived(chart.points.at(-1)!)
  const best = $derived(Math.max(...points.map((p) => p.score)))
  const point = $derived(chart.points.find((p) => p.workoutId === picked))
  const axis = (n: number) => (measure === 'reps' || measure === 'seconds' ? `${n}` : decimal(n / 1000, 1))
  const label = $derived(
    `Verlauf vom ${longDate(chart.from)} bis ${longDate(chart.to)}: von ${scoreText(measure, points[0]!.score)} auf ${scoreText(measure, points.at(-1)!.score)}, Bestwert ${scoreText(measure, best)}, ${points.length} Trainings`,
  )

  function pick(event: PointerEvent & { currentTarget: SVGSVGElement }) {
    const x = event.clientX - event.currentTarget.getBoundingClientRect().left
    picked = chart.points.reduce((a, b) => (Math.abs(b.x - x) < Math.abs(a.x - x) ? b : a)).workoutId
  }
</script>

<figure bind:clientWidth={width}>
  <figcaption>
    <span>{#if point}{longDate(point.date)}: <strong>{scoreText(measure, point.score)}</strong>{:else}Zum Ablesen antippen{/if}</span>
    <span class="key" aria-hidden="true">Bestwert</span>
  </figcaption>
  <svg {width} height={HEIGHT} role="img" aria-label={label} onpointerdown={pick} onpointermove={pick} onpointerleave={() => (picked = '')}>
    {#each chart.ticks as t (t.n)}
      <line class="grid" x1="36" x2={width - RIGHT} y1={t.y} y2={t.y} />
      <text x="30" y={t.y + 4} text-anchor="end">{axis(t.n)}</text>
    {/each}
    <text x="36" y={HEIGHT - 4}>{shortDate(chart.from)}</text>
    {#if chart.to !== chart.from}<text x={width - RIGHT} y={HEIGHT - 4} text-anchor="end">{shortDate(chart.to)}</text>{/if}
    {#if point}<line class="cursor" x1={point.x} x2={point.x} y1="10" y2={HEIGHT - 24} />{/if}
    <polyline points={chart.points.map((p) => `${p.x},${p.y}`).join(' ')} />
    {#each chart.points as p (p.workoutId)}<circle class={{ best: p.score === best }} cx={p.x} cy={p.y} r={p === point ? 7 : p.score === best ? 6 : chart.points.length > 40 ? 2.5 : 4.5} />{/each}
    <text class="newest" x={newest.x + 11} y={newest.y + 5}>{axis(newest.score)}</text>
  </svg>
</figure>

<style>
  figure {
    width: 100%;
    min-width: 0;
    margin: 0;
    overflow: hidden;
  }
  figcaption {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    min-height: 24px;
    color: var(--text-soft);
    font-size: 13px;
  }
  strong {
    color: var(--text);
    font-weight: 500;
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
  circle {
    fill: var(--chart);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .best {
    fill: var(--hint);
  }
  .key {
    display: flex;
    align-items: center;
    align-self: flex-start;
    gap: 6px;
  }
  .key::before {
    content: '';
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--hint);
  }
</style>
