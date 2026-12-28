<script lang="ts">
  import { navigate, router } from './router.svelte'
  import { settingsView, start, views } from './views'

  // Auf einer Unterseite bleibt der Punkt markiert, von dem sie kommt.
  const current = $derived(router.view.dock ?? router.view.path)
</script>

<!-- Am iPhone das Dock unten, am Desktop dieselbe Leiste als Menüzeile oben. -->
<div class="bar">
  <a class="brand" href={start.path} onclick={navigate}>gymdeck</a>
  <nav aria-label="Ansichten">
    {#each views as view (view.path)}
      <a href={view.path} aria-current={current === view.path ? 'page' : undefined} onclick={navigate}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d={view.icon} /></svg>
        {view.label}
      </a>
    {/each}
  </nav>
  <a class="gear" href={settingsView.path} aria-label={settingsView.label} aria-current={current === settingsView.path ? 'page' : undefined} onclick={navigate}>
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d={settingsView.icon} /></svg>
  </a>
</div>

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
    border-radius: var(--radius);
    background: var(--tile);
    /* Trennt das Dock von den Kacheln, die darunter durchlaufen. */
    outline: 6px solid var(--bg);
  }
  a {
    border-radius: 12px;
    color: var(--text-soft);
    text-decoration: none;
    -webkit-tap-highlight-color: transparent;
    transition:
      background-color 150ms,
      color 150ms;
  }
  nav a {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    height: 52px;
    font-size: 12px;
    line-height: 1.2;
  }
  a[aria-current] {
    background: var(--raised);
    color: var(--text);
    font-weight: 600;
  }
  .brand,
  .gear {
    display: none;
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
  /* Auf sehr schmalen Geräten bekommt „Fortschritt“ mehr Platz als „Körper“. */
  @media (max-width: 359px) {
    nav {
      grid-template-columns: repeat(5, auto);
    }
  }
  @media (hover: hover) {
    a:hover {
      color: var(--text);
    }
    nav a:hover,
    .gear:hover {
      background: var(--raised);
    }
  }

  @media (min-width: 1024px) {
    .bar {
      display: grid;
      grid-template-columns: 1fr auto 1fr;
      align-items: center;
      max-width: 1440px;
      margin: 0 auto;
      padding: 16px 24px 0;
    }
    .brand {
      display: block;
      justify-self: start;
      padding: 8px 4px;
      color: var(--text);
      font-size: 22px;
      font-weight: 700;
      letter-spacing: -0.02em;
    }
    nav {
      position: static;
      transform: none;
      display: flex;
      gap: 4px;
      width: auto;
      outline: none;
    }
    nav a {
      flex-direction: row;
      gap: 8px;
      height: 44px;
      padding: 0 16px;
      font-size: 16px;
    }
    /* Gleich breit, egal welcher Punkt fett ist. */
    nav a[aria-current] {
      font-weight: 500;
    }
    .gear {
      display: flex;
      align-items: center;
      justify-content: center;
      justify-self: end;
      width: 44px;
      height: 44px;
    }
  }
</style>
