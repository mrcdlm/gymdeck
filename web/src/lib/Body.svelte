<script lang="ts">
  import { ApiError, message } from './api'
  import { changeText, trendText, decimal, kg, longDate, parseKg, shortDate, today } from './format'
  import { append, loadPages, type Page } from './pages'
  import { authed } from './session.svelte'
  import WeightChart from './WeightChart.svelte'
  import type { Trend, Week } from './weightchart'

  let list = $state.raw<(Page<Week> & { trend: Trend | null }) | null>(null)
  let date = $state(today())
  let weight = $state('')
  let confirm = $state(false)
  let field = $state<HTMLInputElement>()
  let error = $state('')
  let busy = $state(false)

  const latest = $derived(list?.entries[0])
  /** Was für den gewählten Tag schon dasteht und beim Speichern ersetzt wird. */
  const before = $derived(list?.entries.flatMap((w) => w.days).find((d) => d.date === date))

  async function run(task: () => Promise<unknown>) {
    error = ''
    busy = true
    try {
      await task()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  const load = async () => (list = await loadPages<Week, { trend: Trend | null }>('/body-weight', 0, list?.entries.length || 1))
  const older = async () => (list = append(list!, await loadPages<Week>('/body-weight', list!.entries.length), (w) => w.monday))
  void run(load)

  function save(event: SubmitEvent) {
    event.preventDefault()
    void run(async () => {
      const weightG = parseKg(weight)
      if (weightG === null) throw new ApiError(422, 'Trag das Gewicht in kg ein, zum Beispiel 80,5')
      await authed('PUT', `/body-weight/${date}`, { weightG })
      reset()
      await load()
    })
  }

  function reset() {
    weight = ''
    date = today()
    confirm = false
  }

  /** Holt einen Tag zum Ändern oder Löschen nach oben ins Formular. */
  function pick(day: Week['days'][number]) {
    date = day.date
    weight = kg(day.weightG)
    confirm = false
    error = ''
    scrollTo(0, 0)
    field?.focus({ preventScroll: true })
  }

  function remove(day: string) {
    if (!confirm) {
      confirm = true
      return
    }
    void run(async () => {
      await authed('DELETE', `/body-weight/${day}`)
      reset()
      await load()
    })
  }
</script>

<div class="columns">
  <div class="stack">
    <section class="glass card" aria-labelledby="eintragen">
      <h2 id="eintragen">Gewicht eintragen</h2>
      <form onsubmit={save}>
        <div class="fields">
          <label>Gewicht in kg <input bind:this={field} bind:value={weight} inputmode="decimal" autocomplete="off" required /></label>
          <label>Tag <input type="date" bind:value={date} max={today()} required onchange={() => (confirm = false)} /></label>
        </div>
        {#if before}<small>Für diesen Tag stehen schon {kg(before.weightG)} kg da. Speichern ersetzt den Wert.</small>{/if}
        <p class="error" role="alert">{error}</p>
        <div class="buttons">
          <button class="primary" disabled={busy}>Speichern</button>
          {#if before}<button type="button" class={{ danger: confirm }} disabled={busy} onclick={() => remove(before.date)}>{confirm ? 'Wirklich löschen' : 'Löschen'}</button>{/if}
        </div>
      </form>
    </section>

    {#if list && latest}
      <section class="glass card" aria-labelledby="schnitt">
        <h2 id="schnitt">Wochendurchschnitt</h2>
        <div>
          <p class="big">{decimal(latest.meanG / 1000, 1)} <span>kg</span></p>
          <p class="soft">Woche ab {shortDate(latest.monday)}{latest.changeG === null ? '' : ` · ${changeText(latest.changeG)} zur Woche davor`}</p>
          {#if list.trend}<p class="soft">{trendText(list.trend.perWeekG)}</p>{/if}
        </div>
        <WeightChart weeks={list.entries} trend={list.trend} />
      </section>
    {/if}
  </div>

  <section class="glass card fold" aria-labelledby="wochen">
    <h2 id="wochen">Alle Werte</h2>
    {#if list}
      {#each list.entries as w, i (w.monday)}
        <details open={i === 0}>
          <summary>
            <span>Woche ab {shortDate(w.monday)}{w.monday.slice(0, 4)}</span>
            <span class="value">Ø {decimal(w.meanG / 1000, 1)} kg</span>
          </summary>
          <ul class="rows">
            {#each w.days as d (d.date)}
              <li>
                <button class="tap" aria-label="{kg(d.weightG)} kg vom {longDate(d.date)} ändern" onclick={() => pick(d)}>
                  <span>{longDate(d.date)}</span>
                  <span class="value">{kg(d.weightG)} kg</span>
                </button>
              </li>
            {/each}
          </ul>
        </details>
      {:else}
        <p>Noch nichts eingetragen.</p>
      {/each}
      {#if list.more}<button onclick={() => run(older)} disabled={busy}>Ältere laden</button>{/if}
    {:else if busy}
      <p role="status">Moment …</p>
    {:else}
      <button onclick={() => run(load)}>Erneut versuchen</button>
    {/if}
  </section>
</div>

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
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 14px;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .buttons .primary {
    flex: 1;
  }
  details {
    width: 100%;
  }
  details + details {
    border-top: 1px solid var(--glass-border);
  }
  details .rows {
    padding: 0 0 8px 12px;
  }
</style>
