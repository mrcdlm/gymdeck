<script lang="ts">
  import { sparkline } from './progress'

  /** Kleine Verlaufslinie, ältester Wert zuerst. Nur Schmuck: Die Zahlen stehen daneben. */
  const { values }: { values: number[] } = $props()
  const points = $derived(sparkline(values, 48, 22, 3))
</script>

<svg width="48" height="22" aria-hidden="true">
  <polyline points={points.map((p) => p.join()).join(' ')} />
  {#if points.length}<circle cx={points.at(-1)![0]} cy={points.at(-1)![1]} r="2.5" />{/if}
</svg>

<style>
  svg {
    flex: none;
  }
  polyline {
    fill: none;
    stroke: var(--chart);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  circle {
    fill: var(--chart);
  }
  /* Auf sehr schmalen Bildschirmen geht der Name vor. */
  @media (max-width: 374px) {
    svg {
      display: none;
    }
  }
</style>
