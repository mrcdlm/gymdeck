<script lang="ts">
  import { navigate, router } from './router.svelte'
  import { calendarView, progressView } from './views'
</script>

<nav class="glass" aria-label="Fortschritt">
  {#each [{ v: progressView, label: 'Auswertung' }, { v: calendarView, label: calendarView.label }] as { v, label } (v.path)}
    <a href={v.path} aria-current={router.view === v ? 'page' : undefined} onclick={navigate}>{label}</a>
  {/each}
</nav>

<style>
  nav {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 4px;
    width: min(100%, 420px);
    padding: 4px;
    border-radius: 999px;
  }
  a {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 44px;
    border-radius: 999px;
    color: var(--text-soft);
    text-decoration: none;
  }
  a[aria-current] {
    background: rgb(255 255 255 / 0.2);
    color: var(--text);
    font-weight: 500;
  }
</style>
