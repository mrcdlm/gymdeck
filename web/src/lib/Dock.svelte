<script lang="ts">
  import { navigate, router } from './router.svelte'
  import { views } from './views'
</script>

<nav class="glass" aria-label="Ansichten">
  {#each views as view (view.path)}
    <a href={view.path} aria-label={view.label} aria-current={router.view === view ? 'page' : undefined} onclick={navigate}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={view.icon} /></svg>
    </a>
  {/each}
</nav>

<style>
  nav {
    position: fixed;
    left: 50%;
    bottom: calc(12px + env(safe-area-inset-bottom));
    transform: translateX(-50%);
    display: flex;
    gap: clamp(0px, 0.8vw, 4px);
    padding: 6px;
    border-radius: 999px;
    background: rgb(14 18 36 / 0.72);
  }
  a {
    display: grid;
    place-items: center;
    /* Auf sehr schmalen Geräten etwas schmaler, damit alle sieben passen. */
    width: min(44px, (100vw - 34px) / 7);
    height: 44px;
    border-radius: 999px;
    color: var(--text);
    -webkit-tap-highlight-color: transparent;
    transition: background-color 0.15s;
  }
  a[aria-current] {
    background: rgb(255 255 255 / 0.24);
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
