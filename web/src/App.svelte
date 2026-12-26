<script lang="ts">
  import Dock from './lib/Dock.svelte'
  import { router } from './lib/router.svelte'

  let online = $state(navigator.onLine)
</script>

<svelte:window ononline={() => (online = true)} onoffline={() => (online = false)} />
<svelte:head><title>{router.view.title} · gymdeck</title></svelte:head>

<main>
  <header>
    <h1>{router.view.title}</h1>
    <p class="status" role="status">{online ? '' : 'Offline'}</p>
  </header>
  <section class="glass">
    <p>{router.view.text}</p>
  </section>
</main>
<Dock />

<style>
  main {
    max-width: 1360px;
    margin: 0 auto;
    padding: calc(28px + env(safe-area-inset-top)) calc(18px + env(safe-area-inset-right))
      calc(96px + env(safe-area-inset-bottom)) calc(18px + env(safe-area-inset-left));
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 0 4px;
  }
  h1 {
    font-size: clamp(34px, 4.2vw, 56px);
    font-weight: 400;
    letter-spacing: -0.02em;
    line-height: 1.1;
  }
  .status:not(:empty) {
    padding: 4px 12px;
    border-radius: 999px;
    background: rgb(14 18 36 / 0.6);
    color: var(--hint);
    font-size: 13px;
  }
  section {
    padding: 22px 24px;
    color: var(--text-soft);
  }
</style>
