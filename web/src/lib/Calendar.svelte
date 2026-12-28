<script lang="ts">
  import { message } from './api'
  import { type Calendar, countText, loadCalendar, withLocal } from './calendar'
  import { type Cardio, cardioText, distanceText, durationText, types } from './cardio'
  import { addMonths, monthDays, monthName } from './dates'
  import { longDate, today } from './format'
  import { gym, openWorkout } from './gym.svelte'
  import { passCardio } from './handover'
  import Marks from './Marks.svelte'
  import ProgressTabs from './ProgressTabs.svelte'
  import { visit } from './router.svelte'

  const now = today()
  let month = $state(now.slice(0, 7))
  /** Angetippter Tag, leer = ganzer Monat. */
  let day = $state('')
  let server = $state.raw<Calendar | null>(null)
  let error = $state('')
  let attempt = $state(0)

  const days = $derived(monthDays(month))
  const shown = $derived(withLocal(server, gym.workouts, `${month}-01`, `${month}-31`))
  const workouts = $derived(new Set(shown.workouts.map((w) => w.date)))
  const cardio = $derived(new Set(shown.cardio.map((c) => c.date)))
  const active = $derived(new Set([...workouts, ...cardio]).size)

  type Entry = { date: string } & ({ workout: Calendar['workouts'][number] } | { cardio: Cardio })
  const entries = $derived(
    [...shown.workouts.map((w): Entry => ({ date: w.date, workout: w })), ...shown.cardio.map((c): Entry => ({ date: c.date, cardio: c }))]
      .filter((e) => !day || e.date === day)
      .sort((a, b) => b.date.localeCompare(a.date)),
  )

  $effect(() => {
    void attempt
    const wanted = month
    server = null
    error = ''
    loadCalendar(`${wanted}-01`, `${wanted}-${String(monthLength(wanted)).padStart(2, '0')}`).then(
      (c) => wanted === month && (server = c),
      (err: unknown) => wanted === month && (error = message(err)),
    )
  })

  const monthLength = (m: string) => monthDays(m).filter((d) => d.startsWith(m)).length

  function turn(by: number) {
    month = addMonths(month, by)
    day = ''
  }

  function openCardio(c: Cardio) {
    passCardio(c)
    visit('/ausdauer')
  }

  async function open(id: string) {
    try {
      await openWorkout(id)
      visit('/training')
    } catch (err) {
      error = message(err)
    }
  }

  const describe = (date: string) => [workouts.has(date) && 'Gym', cardio.has(date) && 'Ausdauer'].filter(Boolean).join(' und ') || (date > now ? '' : 'Pause')
</script>

<ProgressTabs />
<div class="columns twelve">
  <section class="tile card" aria-labelledby="monat">
    <div class="head">
      <button aria-label="Voriger Monat" onclick={() => turn(-1)}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg></button>
      <h2 id="monat" aria-live="polite">{monthName(month)}</h2>
      <button aria-label="Nächster Monat" disabled={month >= now.slice(0, 7)} onclick={() => turn(1)}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 5l7 7-7 7" /></svg></button>
    </div>
    <div class="grid">
      {#each ['Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa', 'So'] as name (name)}<span class="weekday" aria-hidden="true">{name}</span>{/each}
      {#each days as date (date)}
        {#if date.startsWith(month)}
          {const text = $derived(describe(date))}
          <button
            class={['day', { today: date === now }]}
            aria-label="{longDate(date)}{text ? `: ${text}` : ''}"
            aria-pressed={day === date}
            disabled={!workouts.has(date) && !cardio.has(date)}
            onclick={() => (day = day === date ? '' : date)}
          >
            {Number(date.slice(8))}
            <Marks gym={workouts.has(date)} cardio={cardio.has(date)} />
          </button>
        {:else}
          <span></span>
        {/if}
      {/each}
    </div>
    <p class="legend"><Marks gym cardio={false} /> Gym <Marks gym={false} cardio /> Ausdauer</p>
  </section>

  <section class="tile card" aria-labelledby="eintraege">
    <h2 id="eintraege">{day ? longDate(day) : `Einheiten im ${monthName(month).split(' ')[0]}`}</h2>
    {#if day}
      <button onclick={() => (day = '')}>Ganzen Monat zeigen</button>
    {:else if active}
      <p class="soft">{countText(shown.workouts.length, shown.cardio.length)} · {active === 1 ? '1 aktiver Tag' : `${active} aktive Tage`}</p>
    {/if}
    <p class="error" role="alert">{error}</p>
    {#if error}<button onclick={() => attempt++}>Erneut versuchen</button>{/if}
    <ul class="rows">
      {#each entries as e ('workout' in e ? e.workout.id : e.cardio.id)}
        <li>
          {#if 'workout' in e}
            <button class="tap" aria-label="{e.workout.name} vom {longDate(e.date)} öffnen" onclick={() => open(e.workout.id)}>
              <Marks gym cardio={false} />
              <span>{e.workout.name}<small>{longDate(e.date)}</small></span>
              <span class="value">{e.workout.sets === 1 ? '1 Satz' : `${e.workout.sets} Sätze`}</span>
            </button>
          {:else}
            {const c = $derived(e.cardio)}
            <button class="tap" aria-label="{types[c.type]} vom {longDate(e.date)} öffnen" onclick={() => openCardio(c)}>
              <Marks gym={false} cardio />
              <span>{types[c.type]}<small>{longDate(e.date)}</small></span>
              <span class="value">{c.distanceM ? distanceText(c.distanceM) : c.durationS ? durationText(c.durationS) : cardioText(c)}</span>
            </button>
          {/if}
        </li>
      {:else}
        {#if server}<li>In diesem Monat ist nichts eingetragen.</li>{:else if !error}<li>Moment …</li>{/if}
      {/each}
    </ul>
  </section>
</div>

<style>
  @media (min-width: 1024px) {
    section {
      grid-column: span 7;
    }
    section:last-child {
      grid-column: span 5;
    }
    .grid .day {
      min-height: 72px;
    }
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
  }
  .head button {
    width: 44px;
    padding: 0;
  }
  svg {
    width: 20px;
    height: 20px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 4px;
    width: 100%;
  }
  .weekday {
    color: var(--text-soft);
    font-size: 13px;
    text-align: center;
  }
  .day {
    flex-direction: column;
    gap: 3px;
    min-height: 52px;
    padding: 4px 0;
    border-color: transparent;
    border-radius: 12px;
    background: var(--raised);
  }
  .day:disabled {
    background: none;
    color: var(--text-soft);
    opacity: 1;
    cursor: default;
  }
  .day.today {
    border: 2px solid var(--text);
    color: var(--text);
    font-weight: 700;
  }
  .day[aria-pressed='true'] {
    background: var(--pressed);
  }
  .legend {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text-soft);
    font-size: 13px;
  }
  .legend :global(.marks:not(:first-child)) {
    margin-left: 12px;
  }
  .soft {
    color: var(--text-soft);
  }
</style>
