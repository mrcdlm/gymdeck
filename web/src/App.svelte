<script lang="ts">
  import { untrack } from 'svelte'
  import Account from './lib/Account.svelte'
  import Admin from './lib/Admin.svelte'
  import Body from './lib/Body.svelte'
  import Cardio from './lib/Cardio.svelte'
  import Data from './lib/Data.svelte'
  import Dock from './lib/Dock.svelte'
  import { gym, open, resume, sync } from './lib/gym.svelte'
  import Login from './lib/Login.svelte'
  import Next from './lib/Next.svelte'
  import Plans from './lib/Plans.svelte'
  import { router } from './lib/router.svelte'
  import { refresh, session } from './lib/session.svelte'
  import Training from './lib/Training.svelte'
  import { adminView, dataView, plansView, start } from './lib/views'
  import Workout from './lib/Workout.svelte'

  let online = $state(navigator.onLine)
  // Der Server schützt die Verwaltung selbst. Hier geht es nur darum, keine leere Seite zu zeigen.
  const view = $derived(router.view === adminView && !session.user?.admin ? start : router.view)

  const workout = $derived(view.path === '/training' && gym.selected ? gym.workout(gym.selected) : undefined)

  void refresh()

  // Trainingsdaten gehören immer zum angemeldeten Benutzer. Läuft die Sitzung ab, bleiben sie liegen.
  const userId = $derived(session.phase === 'app' ? session.user?.id : undefined)
  $effect(() => {
    const id = userId
    if (id) untrack(() => void open(id))
  })

  const status = $derived.by(() => {
    const waiting = gym.waiting ? 'Noch nicht übertragen' : ''
    if (!online || gym.sync === 'offline') return ['Offline', waiting].filter(Boolean).join(' · ')
    return gym.sync === 'failed' ? waiting : ''
  })

  function connected() {
    online = true
    void refresh()
    void sync()
  }

  // iOS überträgt nichts im Hintergrund, deshalb bei jeder Rückkehr.
  function returned() {
    if (document.visibilityState !== 'visible') return
    void refresh()
    void resume()
  }
</script>

<svelte:window ononline={connected} onoffline={() => (online = false)} />
<svelte:document onvisibilitychange={returned} />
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
    {#if workout}
      {#if status}<p class="status" role="status">{status}</p>{/if}
      <p class="error" role="alert">{gym.problem}</p>
      {#key workout.id}<Workout {workout} />{/key}
    {:else}
      <header>
        <h1>{view.title}</h1>
        <p class="status" role="status">{status}</p>
      </header>
      <p class="error" role="alert">{gym.problem}</p>
      {#if view === adminView}
        <Admin />
      {:else if view === plansView}
        <Plans />
      {:else if view === dataView}
        <Data />
      {:else if view.path === '/training'}
        <Training />
      {:else if view.path === '/ausdauer'}
        <Cardio />
      {:else if view.path === '/koerper'}
        <Body />
      {:else if view.path === '/einstellungen'}
        <Account />
      {:else}
        {#if view === start}<Next />{/if}
        <section class="glass">
          <p>{view.text}</p>
        </section>
      {/if}
    {/if}
  </main>
  {#if !workout}<Dock />{/if}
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
