<script lang="ts">
  import { back, front } from './bodypaths'
  import { type Muscle, setsText } from './progress'

  interface Props {
    muscles: Muscle[]
    /** Ausgewählte Muskelgruppe. */
    selected?: string
    /** Muskelgruppe unter dem Mauszeiger, hier oder in der Liste daneben. */
    hovered?: string
    /** Antippen eines Muskels. Dieselbe Auswahl muss es auch als Knöpfe geben, denn das Bild lässt sich nur antippen. */
    onpick?: (name: string) => void
    onhover?: (name: string) => void
  }
  const { muscles, selected = '', hovered = '', onpick, onhover }: Props = $props()

  const figures = [
    { label: 'Vorne', viewBox: '20 60 684 1310', ...front },
    { label: 'Hinten', viewBox: '744 60 684 1310', ...back },
  ]
  const byName = $derived(new Map(muscles.map((m) => [m.name, m])))
  const heat = (name: string) => `heat-${byName.get(name)?.level ?? 0}`
  const label = (f: (typeof figures)[number]) =>
    `${f.label}: ${Object.keys(f.muscles).map((name) => `${name} ${setsText(byName.get(name)?.sets ?? 0)}`).join(', ')}`

  let box = $state<HTMLElement>()
  /** Kästchen am Mauszeiger. Nur über der Figur, in der Liste stehen Name und Zahl schon da. */
  let tip = $state<{ name: string; x: number; y: number }>()

  const nameAt = (event: MouseEvent) => (event.target instanceof Element && event.target.closest('[data-muscle]')?.getAttribute('data-muscle')) || ''

  function pick(event: MouseEvent) {
    const name = nameAt(event)
    if (name) onpick?.(name)
  }

  function hover(event: PointerEvent) {
    if (!onhover || event.pointerType !== 'mouse' || !box) return
    const name = nameAt(event)
    const { left, top, width } = box.getBoundingClientRect()
    // Das Kästchen ist höchstens so breit wie der Name und bleibt in der Kachel.
    tip = name ? { name, x: Math.min(Math.max(event.clientX - left, 90), width - 90), y: event.clientY - top } : undefined
    onhover(name)
  }

  function leave() {
    tip = undefined
    onhover?.('')
  }
</script>

<div bind:this={box}>
  {#each figures as f (f.label)}
    {const shapes = $derived(f.muscles as Record<string, string>)}
    <figure>
      <!-- Für Tastatur und Vorlesen gibt es dieselbe Auswahl als Liste. -->
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
      <svg viewBox={f.viewBox} role="img" aria-label={label(f)} class={{ pickable: onpick }} onclick={pick} onpointermove={hover} onpointerleave={leave}>
        <path d={f.outline} />
        {#each Object.entries(shapes) as [name, d] (name)}<path class={['muscle', heat(name)]} {d} />{/each}
        <!-- Noch einmal obenauf, sonst verdecken Nachbarn den Rand. -->
        {#if hovered !== selected && shapes[hovered]}<path class={['muscle hovered', heat(hovered)]} d={shapes[hovered]} />{/if}
        {#if shapes[selected]}<path class={['muscle selected', heat(selected)]} d={shapes[selected]} />{/if}
        {#if onpick}
          <!-- Unsichtbar zum Antippen: erst breite Ränder für Lücken und schmale Muskeln, darüber die Formen selbst, damit kein Rand den Nachbarn trifft. -->
          {#each Object.entries(shapes) as [name, d] (name)}<path class="edge" data-muscle={name} {d} />{/each}
          {#each Object.entries(shapes) as [name, d] (name)}<path class="hit" data-muscle={name} {d} />{/each}
        {/if}
      </svg>
      <figcaption aria-hidden="true">{f.label}</figcaption>
    </figure>
  {/each}
  {#if tip}<span class="tip" aria-hidden="true" style:left="{tip.x}px" style:top="{tip.y}px">{tip.name}<b>{setsText(byName.get(tip.name)?.sets ?? 0)}</b></span>{/if}
</div>

<style>
  div {
    position: relative;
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
    height: var(--map-height, 220px);
    max-width: 100%;
    /* Kopf, Hände, Knie und Füße zählen nicht und treten deshalb zurück. */
    fill: var(--figure);
  }
  .muscle {
    /* Feine Fuge zwischen den Muskeln. */
    stroke: var(--tile);
    stroke-width: 4;
    stroke-linejoin: round;
    paint-order: stroke;
    transition:
      fill 150ms,
      stroke 150ms;
  }
  .hovered {
    stroke: var(--text-soft);
    stroke-width: 8;
  }
  .selected {
    stroke: var(--text);
    stroke-width: 8;
  }
  .edge,
  .hit {
    fill: transparent;
    pointer-events: fill;
    cursor: pointer;
  }
  .edge {
    stroke: transparent;
    stroke-width: 16;
    pointer-events: all;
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
  .tip {
    position: absolute;
    z-index: 1;
    padding: 4px 10px;
    border-radius: 8px;
    background: var(--bg);
    font-size: 13px;
    white-space: nowrap;
    pointer-events: none;
    transform: translate(-50%, calc(-100% - 10px));
  }
  b {
    margin-left: 8px;
    font-weight: 500;
  }
</style>
