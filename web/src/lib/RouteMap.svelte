<script lang="ts">
  import { onMount } from 'svelte'
  import type { MapRoute, RouteMap } from './map'
  import { outline } from './route'
  import { authed } from './session.svelte'

  /** single: genau eine Strecke mit Start und Ziel, gleich in 3D. Sonst alle von oben, antippbar über onpick. */
  const { routes, single = false, label, onpick = () => {} }: { routes: MapRoute[]; single?: boolean; label: string; onpick?: (id: string) => void } = $props()
  const [WIDTH, HEIGHT] = [640, 400]

  let container = $state<HTMLElement>()
  let map = $state.raw<RouteMap | null>(null)
  /** Lädt noch, zeigt die Karte oder nur den Umriss. */
  let phase = $state<'loading' | 'map' | 'outline'>('loading')
  let note = $state('')
  // svelte-ignore state_referenced_locally
  let tilted = $state(single)
  let terrain = $state(false)

  onMount(() => {
    let closed = false
    void (async () => {
      try {
        const files = await authed<{ base: boolean; terrain: boolean }>('GET', '/map')
        if (!files.base) {
          note = 'Auf dem Server liegen noch keine Kartendaten, deshalb siehst du nur den Umriss.'
          phase = 'outline'
          return
        }
        terrain = files.terrain
        const { openMap } = await import('./map')
        if (closed) return
        const opened = await openMap({
          container: container!,
          routes,
          terrain,
          tilted,
          single,
          onpick,
          onerror: () => (note = 'Ein Teil der Karte konnte nicht geladen werden.'),
        })
        if (closed) opened?.close()
        else if (opened) {
          map = opened
          phase = 'map'
        } else {
          note = 'Hier gibt es keine Kartendaten, deshalb siehst du nur den Umriss.'
          phase = 'outline'
        }
      } catch {
        note = 'Die Karte lässt sich gerade nicht anzeigen, deshalb siehst du nur den Umriss.'
        phase = 'outline'
      }
    })()
    return () => {
      closed = true
      map?.close()
    }
  })

  function tilt() {
    tilted = !tilted
    map?.tilt(tilted)
  }
</script>

<figure class="glass">
  {#if phase === 'outline'}
    <svg viewBox="0 0 {WIDTH} {HEIGHT}" role="img" aria-label="Umriss: {label}">
      {#each outline(
        routes.flatMap((r) => r.lines),
        WIDTH,
        HEIGHT,
        30,
      ) as points, i (i)}<polyline {points} />{/each}
    </svg>
  {:else}
    <div class="frame">
      <div class="map" role="region" aria-label="Karte: {label}" aria-busy={phase === 'loading'} bind:this={container}></div>
      {#if map}
        <div class="controls">
          <button onclick={tilt} aria-pressed={tilted} aria-label="Schräge Ansicht">3D</button>
          <button onclick={() => map?.zoom(1)} aria-label="Näher">+</button>
          <button onclick={() => map?.zoom(-1)} aria-label="Weiter weg">−</button>
          <button onclick={() => map?.fit()} aria-label="Alles zeigen"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5" /></svg></button>
        </div>
      {:else}<p role="status">Moment …</p>{/if}
    </div>
  {/if}
  <figcaption>
    {#if note}<span role="status">{note}</span>{/if}
    {#if phase === 'map'}
      <small>
        Karte: © <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener">OpenStreetMap</a>
        {#if terrain}· Gelände: © <a href="https://mapterhorn.com/attribution" target="_blank" rel="noopener">Mapterhorn</a>{/if}
        · <a href="/lizenzen.txt" target="_blank" rel="noopener">Lizenzen</a>
      </small>
    {/if}
  </figcaption>
</figure>

<style>
  figure {
    margin: 0;
    overflow: hidden;
  }
  .frame {
    position: relative;
    /* Darunter bleibt immer etwas Platz, damit man am iPhone neben der Karte scrollen kann. */
    height: clamp(300px, 58dvh, 620px);
    background: #1c2742;
  }
  .map {
    position: absolute;
    inset: 0;
    overflow: hidden;
    -webkit-tap-highlight-color: transparent;
  }
  /* Nur was MapLibre wirklich braucht. Sein eigenes Stylesheet enthält Bilder, die unsere CSP nicht erlaubt. */
  .map :global(.maplibregl-canvas) {
    position: absolute;
    top: 0;
    left: 0;
    touch-action: none;
    cursor: grab;
    user-select: none;
    -webkit-user-select: none;
  }
  .map :global(.maplibregl-canvas:active) {
    cursor: grabbing;
  }
  .map :global(.maplibregl-control-container) {
    display: none;
  }
  .frame p {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
  }
  .controls {
    position: absolute;
    right: 10px;
    bottom: 10px;
    display: grid;
    gap: 8px;
  }
  .controls button {
    width: 48px;
    height: 48px;
    padding: 0;
    background: rgb(14 18 36 / 0.82);
    font-size: 18px;
  }
  .controls button[aria-pressed='true'] {
    border-color: transparent;
    background: var(--accent);
    color: #0e1224;
    font-weight: 500;
  }
  .controls svg {
    width: 22px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  figure > svg {
    display: block;
    width: 100%;
  }
  polyline {
    fill: none;
    stroke: var(--cardio);
    stroke-width: 4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  figcaption {
    display: grid;
    gap: 4px;
    padding: 10px 18px 12px;
    color: var(--text-soft);
    font-size: 14px;
  }
  figcaption:empty {
    display: none;
  }
  a {
    color: inherit;
  }
</style>
