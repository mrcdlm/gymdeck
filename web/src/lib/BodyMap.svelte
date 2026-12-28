<script lang="ts">
  import { back, front } from './bodypaths'
  import { type Muscle, setsText } from './progress'

  interface Props {
    muscles: Muscle[]
    height?: number
    /** Hervorgehobene Muskelgruppe. */
    selected?: string
    /** Antippen eines Muskels. Dieselbe Auswahl muss es auch als Knöpfe geben, denn das Bild lässt sich nur antippen. */
    onpick?: (name: string) => void
  }
  const { muscles, height = 260, selected = '', onpick }: Props = $props()

  const figures = [
    { label: 'Vorne', viewBox: '20 60 684 1310', ...front },
    { label: 'Hinten', viewBox: '744 60 684 1310', ...back },
  ]
  const byName = $derived(new Map(muscles.map((m) => [m.name, m])))
  const label = (f: (typeof figures)[number]) =>
    `${f.label}: ${Object.keys(f.muscles).map((name) => `${name} ${setsText(byName.get(name)?.sets ?? 0)}`).join(', ')}`

  function pick(event: MouseEvent) {
    const name = event.target instanceof Element ? event.target.closest('[data-muscle]')?.getAttribute('data-muscle') : ''
    if (name) onpick?.(name)
  }
</script>

<div>
  {#each figures as f (f.label)}
    <figure>
      <!-- Für Tastatur und Vorlesen gibt es dieselbe Auswahl als Liste. -->
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
      <svg viewBox={f.viewBox} {height} role="img" aria-label={label(f)} class={{ pickable: onpick }} onclick={pick}>
        <path d={f.outline} />
        {#each Object.entries(f.muscles) as [name, d] (name)}
          <path class={['muscle', `heat-${byName.get(name)?.level ?? 0}`, { selected: name === selected }]} data-muscle={name} {d} />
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
    gap: 6px;
    min-width: 0;
    margin: 0;
  }
  figcaption {
    color: var(--text-soft);
    font-size: 13px;
  }
  svg {
    max-width: 100%;
    /* Kopf, Hände, Knie und Füße zählen nicht und treten deshalb zurück. */
    fill: #525a70;
  }
  .pickable .muscle {
    cursor: pointer;
    /* Breiter Rand ohne Farbe: So trifft man auch schmale Muskeln und die Lücken dazwischen. */
    stroke: transparent;
    stroke-width: 16;
    pointer-events: all;
  }
  .pickable .selected {
    stroke: #fff;
    stroke-width: 7;
  }
  .heat-0 {
    fill: var(--heat-0);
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
