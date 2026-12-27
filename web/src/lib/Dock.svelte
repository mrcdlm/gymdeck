<script lang="ts">
  import { navigate, router } from './router.svelte'
  import { plansView, views } from './views'

  // Auf einer Unterseite bleibt der Punkt markiert, von dem sie kommt.
  const current = $derived(router.view === plansView ? plansView.parent : router.view.path)
</script>

<nav class="glass" aria-label="Ansichten">
  {#each views as view (view.path)}
    <a href={view.path} aria-current={current === view.path ? 'page' : undefined} onclick={navigate}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={view.icon} /></svg>
      {view.label}
    </a>
  {/each}
</nav>

<style>
  nav {
    position: fixed;
    left: 50%;
    bottom: calc(10px + env(safe-area-inset-bottom));
    transform: translateX(-50%);
    z-index: 1;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    width: min(100vw - 20px, 480px);
    padding: 5px;
    border-radius: 26px;
    /* Fast deckend: Was darunter durchläuft, soll die Beschriftung nicht stören. */
    background: rgb(14 18 36 / 0.97);
  }
  a {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    height: 52px;
    border-radius: 21px;
    color: var(--text-soft);
    font-size: clamp(10px, 2.9vw, 12px);
    line-height: 1.2;
    text-decoration: none;
    -webkit-tap-highlight-color: transparent;
    transition: background-color 0.15s;
  }
  a[aria-current] {
    background: rgb(255 255 255 / 0.18);
    color: var(--text);
    font-weight: 600;
  }
  svg {
    width: 21px;
    height: 21px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
