<script lang="ts">
  import { message } from './api'
  import { longDate } from './format'
  import { openWorkout } from './gym.svelte'
  import { measures, percentText, type Point, pointText, scoreParts, scoreText, type Strength } from './progress'
  import { visit } from './router.svelte'
  import { authed } from './session.svelte'
  import StrengthChart from './StrengthChart.svelte'

  const { id }: { id: string } = $props()
  const FEW = 10
  let data = $state.raw<{ name: string; strength: Strength | null; points: Point[] } | null>(null)
  let error = $state('')
  let all = $state(false)
  const s = $derived(data?.strength)
  const newest = $derived(data?.points.toReversed() ?? [])

  async function load() {
    error = ''
    try {
      data = await authed('GET', `/progress/exercises/${encodeURIComponent(id)}`)
    } catch (err) {
      error = message(err)
    }
  }
  void load()

  async function open(workout: string) {
    error = ''
    try {
      await openWorkout(workout)
      visit('/training')
    } catch (err) {
      error = message(err)
    }
  }
</script>

<p class="error" role="alert">{error}</p>
{#if data}
  <section class="glass card" aria-labelledby="verlauf">
    <h2 id="verlauf">{data.name}</h2>
    {#if s}
      {const [value, unit] = $derived(scoreParts(s.measure, s.last.score))}
      <div>
        <p class="big">{value} <span>{unit}</span></p>
        <p class="soft">{measures[s.measure]}</p>
      </div>
      {#if data.points.length > 1}<StrengthChart points={data.points} measure={s.measure} />{/if}
      <ul class="rows">
        {#if s.changePct !== null}<li><span>Seit {longDate(s.first.date)}</span><span class="value">{percentText(s.changePct)}</span></li>{/if}
        <li><span>Bestwert<small>{pointText(s.best, s.kind)} · {longDate(s.best.date)}</small></span><span class="value">{scoreText(s.measure, s.best.score)}</span></li>
      </ul>
    {:else}
      <p class="soft">Mit dieser Übung hast du noch nicht trainiert.</p>
    {/if}
  </section>

  {#if s}
    <section class="glass card" aria-labelledby="trainings">
      <h2 id="trainings">Bester Satz je Training</h2>
      <ul class="rows">
        {#each all ? newest : newest.slice(0, FEW) as p (p.workoutId)}
          <li>
            <button class="tap" aria-label="{p.day} vom {longDate(p.date)} öffnen" onclick={() => open(p.workoutId)}>
              <span>{pointText(p, s.kind)}<small>{p.day} · {longDate(p.date)}</small></span>
              <span class="value">{scoreText(s.measure, p.score)}</span>
            </button>
          </li>
        {/each}
      </ul>
      {#if !all && newest.length > FEW}<button onclick={() => (all = true)}>Alle {newest.length} zeigen</button>{/if}
    </section>
  {/if}
{:else}
  <section class="glass card">
    {#if error}<button onclick={load}>Erneut versuchen</button>{:else}<p role="status">Moment …</p>{/if}
  </section>
{/if}

<style>
  .big {
    font-size: 48px;
    font-weight: 300;
    letter-spacing: -0.02em;
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .big span {
    font-size: 20px;
    letter-spacing: 0;
  }
  .soft {
    color: var(--text-soft);
  }
</style>
