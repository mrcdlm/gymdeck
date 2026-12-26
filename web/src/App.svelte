<script lang="ts">
  import Account from './lib/Account.svelte'
  import Admin from './lib/Admin.svelte'
  import Dock from './lib/Dock.svelte'
  import Login from './lib/Login.svelte'
  import { router } from './lib/router.svelte'
  import { refresh, session } from './lib/session.svelte'
  import { adminView, start } from './lib/views'

  let online = $state(navigator.onLine)
  // Der Server schützt die Verwaltung selbst. Hier geht es nur darum, keine leere Seite zu zeigen.
  const view = $derived(router.view === adminView && !session.user?.admin ? start : router.view)

  void refresh()

  function connected() {
    online = true
    void refresh()
  }
</script>

<svelte:window ononline={connected} onoffline={() => (online = false)} />
<svelte:document onvisibilitychange={() => document.visibilityState === 'visible' && void refresh()} />
<svelte:head><title>{view.title} · gymdeck</title></svelte:head>

{#if session.phase === 'setup' || session.phase === 'login'}
  <Login />
{:else if session.phase === 'unreachable'}
  <main>
    <h1>gymdeck</h1>
    <section class="glass">
      <p role="alert">Der Server ist nicht erreichbar.</p>
      <button onclick={refresh}>Erneut versuchen</button>
    </section>
  </main>
{:else if session.phase === 'app'}
  <main>
    <header>
      <h1>{view.title}</h1>
      <p class="status" role="status">{online ? '' : 'Offline'}</p>
    </header>
    {#if view === adminView}
      <Admin />
    {:else}
      <section class="glass">
        <p>{view.text}</p>
      </section>
      {#if view.path === '/einstellungen'}<Account />{/if}
    {/if}
  </main>
  <Dock />
{/if}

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
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    padding: 22px 24px;
    color: var(--text-soft);
  }
</style>
