<script lang="ts">
  import { type Muscle, setsText } from './progress'

  const { muscles, height = 260 }: { muscles: Muscle[]; height?: number } = $props()

  /** Formen je Muskelgruppe im Raster 160 × 330: Ellipsen als [cx, cy, rx, ry], alles andere als Pfad. */
  type Shape = [number, number, number, number] | string
  const pair = (cx: number, cy: number, rx: number, ry: number): Shape[] => [
    [cx, cy, rx, ry],
    [160 - cx, cy, rx, ry],
  ]
  const arms = { Schultern: pair(44, 70, 13, 13), Unterarme: pair(29, 162, 7, 24) }
  const figures: { label: string; parts: Record<string, Shape[]> }[] = [
    {
      label: 'Vorne',
      parts: {
        Brust: ['M54 62Q66 58 79 62V94Q64 98 54 90Z', 'M81 62Q94 58 106 62V90Q96 98 81 94Z'],
        Bauch: ['M72 100h16a8 8 0 0 1 8 8v50a8 8 0 0 1-8 8H72a8 8 0 0 1-8-8v-50a8 8 0 0 1 8-8z'],
        ...arms,
        Bizeps: pair(35, 110, 9, 24),
        'Oberschenkel vorne': pair(66, 222, 15, 44),
        Waden: pair(66, 292, 10, 28),
      },
    },
    {
      label: 'Hinten',
      parts: {
        Rücken: ['M56 56Q80 48 104 56L110 120Q96 146 80 150Q64 146 50 120Z'],
        'unterer Rücken': ['M72 148h16a8 8 0 0 1 8 8v10a8 8 0 0 1-8 8H72a8 8 0 0 1-8-8v-10a8 8 0 0 1 8-8z'],
        ...arms,
        Trizeps: pair(35, 110, 9, 24),
        Gesäß: pair(66, 194, 17, 18),
        'Oberschenkel hinten': pair(66, 244, 14, 32),
        Waden: pair(66, 298, 10, 25),
      },
    },
  ]
  const byName = $derived(new Map(muscles.map((m) => [m.name, m])))
  const label = (f: (typeof figures)[number]) =>
    `${f.label}: ${Object.keys(f.parts).map((name) => `${name} ${setsText(byName.get(name)?.sets ?? 0)}`).join(', ')}`
</script>

<div>
  {#each figures as f (f.label)}
    <figure>
      <svg viewBox="0 0 160 330" {height} role="img" aria-label={label(f)}>
        <circle cx="80" cy="26" r="17" />
        <rect x="72" y="40" width="16" height="12" rx="4" />
        <path class="torso" d="M48 58Q80 50 112 58L108 170Q80 182 52 170Z" />
        {#each Object.entries(f.parts) as [name, shapes] (name)}
          <g class="heat-{byName.get(name)?.level ?? 0}">
            {#each shapes as s, i (i)}
              {#if typeof s === 'string'}<path d={s} />{:else}<ellipse cx={s[0]} cy={s[1]} rx={s[2]} ry={s[3]} />{/if}
            {/each}
          </g>
        {/each}
      </svg>
      <figcaption aria-hidden="true">{f.label}</figcaption>
    </figure>
  {/each}
</div>

<style>
  div {
    display: flex;
    justify-content: space-evenly;
    width: 100%;
  }
  figure {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    margin: 0;
  }
  figcaption {
    color: var(--text-soft);
    font-size: 13px;
  }
  svg {
    fill: var(--heat-0);
  }
  .torso {
    fill: #6f7689;
  }
  .heat-1 {
    fill: var(--heat-1);
  }
  .heat-2 {
    fill: var(--heat-2);
  }
  .heat-3 {
    fill: var(--heat-3);
  }
</style>
