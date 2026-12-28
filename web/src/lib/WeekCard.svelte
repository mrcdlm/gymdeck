<script lang="ts">
  import { type Calendar, countText, loadCalendar, withLocal } from './calendar'
  import { weekOf } from './dates'
  import { longDate, today } from './format'
  import { gym } from './gym.svelte'
  import Marks from './Marks.svelte'
  import { navigate } from './router.svelte'

  const now = today()
  const week = weekOf(now)
  const [from, to] = [week[0]!, week[6]!]
  let server = $state.raw<Calendar | null>(null)
  let failed = $state(false)
  const shown = $derived(withLocal(server, gym.workouts, from, to))

  loadCalendar(from, to).then(
    (c) => (server = c),
    () => (failed = true),
  )
</script>

<section class="glass card" aria-labelledby="woche">
  <a class="title" href="/kalender" onclick={navigate}><h2 id="woche">Diese Woche</h2></a>
  <ul>
    {#each week as date, i (date)}
      {const g = $derived(shown.workouts.some((w) => w.date === date))}
      {const c = $derived(shown.cardio.some((e) => e.date === date))}
      <li class={{ today: date === now, later: date > now }} aria-label="{longDate(date)}: {[g && 'Gym', c && 'Ausdauer'].filter(Boolean).join(' und ') || (date > now ? 'noch offen' : 'Pause')}">
        <span aria-hidden="true">{['Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa', 'So'][i]}<b>{Number(date.slice(8))}</b></span>
        <Marks gym={g} cardio={c} />
      </li>
    {/each}
  </ul>
  <p>{countText(shown.workouts.length, shown.cardio.length) || (server ? 'Noch nichts eingetragen' : '')}</p>
  {#if failed}<small>Ausdauer lässt sich gerade nicht laden.</small>{/if}
</section>

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 4px;
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 8px 0;
    border: 2px solid transparent;
    border-radius: 12px;
    background: rgb(255 255 255 / 0.06);
    font-size: 14px;
  }
  li span {
    display: flex;
    flex-direction: column;
    align-items: center;
    color: var(--text-soft);
    font-size: 13px;
    line-height: 1.3;
  }
  b {
    font-size: 16px;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
  }
  .today {
    border-color: var(--text);
  }
  .today b {
    color: var(--text);
    font-weight: 700;
  }
  .later {
    background: none;
    color: var(--text-soft);
  }
</style>
