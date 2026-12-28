<script lang="ts">
  import { untrack } from 'svelte'
  import Account from './lib/Account.svelte'
  import Admin from './lib/Admin.svelte'
  import AppleHealth from './lib/AppleHealth.svelte'
  import Badge from './lib/Badge.svelte'
  import Body from './lib/Body.svelte'
  import Calendar from './lib/Calendar.svelte'
  import Cardio from './lib/Cardio.svelte'
  import Data from './lib/Data.svelte'
  import Dock from './lib/Dock.svelte'
  import ExerciseProgress from './lib/ExerciseProgress.svelte'
  import { gym, open, resume, sync } from './lib/gym.svelte'
  import Login from './lib/Login.svelte'
  import Overview from './lib/Overview.svelte'
  import Plans from './lib/Plans.svelte'
  import Progress from './lib/Progress.svelte'
  import { navigate, router } from './lib/router.svelte'
  import Routes from './lib/Routes.svelte'
  import { refresh, session } from './lib/session.svelte'
  import Training from './lib/Training.svelte'
  import { adminView, calendarView, dataView, exerciseView, healthView, mapView, plansView, routeView, settingsView, start } from './lib/views'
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
    <section class="tile">
      <p class="error" role="alert">Der Server ist nicht erreichbar.</p>
      <button onclick={refresh}>Erneut versuchen</button>
    </section>
  </main>
{:else if session.phase === 'app'}
  {#if !workout}<Dock />{/if}
  <main class={{ narrow: workout || view.parent }}>
    {#if workout}
      {#if status}<p role="status"><Badge kind="note" text={status} /></p>{/if}
      <p class="error" role="alert">{gym.problem}</p>
      {#key workout.id}<Workout {workout} />{/key}
    {:else}
      <header>
        {#if view.parent}<a class="button round" href={view.parent} aria-label="Zurück" onclick={navigate}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg></a>{/if}
        <h1>{view === start ? `Hallo ${session.user?.name ?? ''}` : view.title}</h1>
        <p class={{ status }} role="status">{#if status}<Badge kind="note" text={status} />{/if}</p>
        {#if !view.parent}<a class="button round gear" href={settingsView.path} aria-label={settingsView.label} onclick={navigate}><svg viewBox="0 0 24 24" aria-hidden="true"><path d={settingsView.icon} /></svg></a>{/if}
      </header>
      <p class="error" role="alert">{gym.problem}</p>
      {#if view === adminView}
        <Admin />
      {:else if view === plansView}
        <Plans />
      {:else if view === dataView}
        <Data />
      {:else if view === healthView}
        <AppleHealth />
      {:else if view.path === '/training'}
        <Training />
      {:else if view.path === '/ausdauer'}
        <Cardio />
      {:else if view === mapView || view === routeView}
        {#key router.route}<Routes id={router.route} />{/key}
      {:else if view.path === '/koerper'}
        <Body />
      {:else if view === settingsView}
        <Account />
      {:else if view.path === '/fortschritt'}
        <Progress />
      {:else if view === calendarView}
        <Calendar />
      {:else if view === exerciseView}
        {#key router.exercise}<ExerciseProgress id={router.exercise} />{/key}
      {:else}
        <Overview />
      {/if}
    {/if}
  </main>
{/if}

<style>
  main {
    max-width: 1440px;
    margin: 0 auto;
    padding: calc(28px + env(safe-area-inset-top)) calc(18px + env(safe-area-inset-right))
      calc(92px + env(safe-area-inset-bottom)) calc(18px + env(safe-area-inset-left));
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }
  /* Formulare und das laufende Training werden in voller Breite unübersichtlich. */
  .narrow {
    max-width: 720px;
  }
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 4px;
  }
  h1 {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
    font-size: 32px;
    font-weight: 500;
    letter-spacing: -0.02em;
    line-height: 1.1;
  }
  .round {
    flex: none;
    width: 44px;
    padding: 0;
  }
  .round svg {
    width: 21px;
    height: 21px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  /* Am Desktop steht das Zahnrad in der Menüzeile, und unten ist kein Dock. */
  @media (min-width: 1024px) {
    main {
      padding: 24px 24px 40px;
    }
    .gear {
      display: none;
    }
  }
  /* Am iPhone unter der Überschrift, sonst bliebe für sie kaum Platz. */
  @media (max-width: 599px) {
    header {
      flex-wrap: wrap;
    }
    .status {
      flex-basis: 100%;
      order: 1;
    }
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
