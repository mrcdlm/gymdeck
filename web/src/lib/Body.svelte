<script lang="ts">
  import { ApiError, message } from './api'
  import { bodyKg, changeText, trendText, longDate, parseKg, shortDate, today } from './format'
  import { append, loadPages, type Page } from './pages'
  import { authed } from './session.svelte'
  import { wide } from './wide'
  import WeightChart from './WeightChart.svelte'
  import type { Trend, Week } from './weightchart'

  let list = $state.raw<(Page<Week> & { trend: Trend | null }) | null>(null)
  let date = $state(today())
  /** Eingabe. null = Vorschlag. */
  let typed = $state<string | null>(null)
  let confirm = $state(false)
  let field = $state<HTMLInputElement>()
  let error = $state('')
  let busy = $state(false)

  const latest = $derived(list?.entries[0])
  /** Was für den gewählten Tag schon dasteht und beim Speichern ersetzt wird. */
  const before = $derived(list?.entries.flatMap((w) => w.days).find((d) => d.date === date))

  /** Vorschlag: der Wert dieses Tages, sonst der letzte. Meistens fehlt dann nur ein Tipp auf − oder +. */
  const suggested = $derived(before ?? latest?.days.reduce((a, b) => (b.date > a.date ? b : a)))
  const weight = $derived(typed ?? (suggested ? bodyKg(suggested.weightG, 3) : ''))

  function step(by: number) {
    typed = bodyKg(Math.min(500_000, Math.max(0, (parseKg(weight) ?? 0) + by)), 3)
  }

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
    typed = null
    date = today()
    confirm = false
  }

  /** Holt einen Tag zum Ändern oder Löschen nach oben ins Formular. */
  function pick(day: Week['days'][number]) {
    date = day.date
    typed = null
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

<div class={['columns twelve', { chart: latest }]}>
    <section class="tile card" aria-labelledby="eintragen">
      <h2 id="eintragen">Gewicht eintragen</h2>
      <form onsubmit={save}>
        <div class="weight">
          <button type="button" aria-label="0,1 kg weniger" disabled={!weight} onclick={() => step(-100)}>−</button>
          <label>
            Gewicht in kg
            <input
              bind:this={field}
              value={weight}
              oninput={(e) => (typed = e.currentTarget.value)}
              onfocus={(e) => e.currentTarget.select()}
              inputmode="decimal"
              autocomplete="off"
              required
            />
          </label>
          <button type="button" aria-label="0,1 kg mehr" disabled={!weight} onclick={() => step(100)}>+</button>
        </div>
        <label>Tag <input type="date" bind:value={date} max={today()} required onchange={() => (confirm = false)} /></label>
        {#if before}<small>Für diesen Tag stehen schon {bodyKg(before.weightG)} kg da. Speichern ersetzt den Wert.</small>{/if}
        <p class="error" role="alert">{error}</p>
        <div class="buttons">
          <button class="primary" disabled={busy}>Speichern</button>
          {#if before}<button type="button" class={{ danger: confirm }} disabled={busy} onclick={() => remove(before.date)}>{confirm ? 'Wirklich löschen' : 'Löschen'}</button>{/if}
        </div>
      </form>
    </section>

    {#if list && latest}
      <section class="tile card tile-body mean" aria-labelledby="schnitt">
        <h2 id="schnitt">Wochendurchschnitt</h2>
        <div>
          <p class="big">{bodyKg(latest.meanG)} <span>kg</span></p>
          <p class="soft">Woche ab {shortDate(latest.monday)}{latest.changeG === null ? '' : ` · ${changeText(latest.changeG)} zur Woche davor`}</p>
          {#if list.trend}<p class="soft">{trendText(list.trend.perWeekG)}</p>{/if}
        </div>
        <WeightChart weeks={list.entries} trend={list.trend} height={wide.current ? 320 : 170} />
      </section>
    {/if}

  <section class="tile card fold" aria-labelledby="wochen">
    <h2 id="wochen">Alle Werte</h2>
    {#if list}
      {#each list.entries as w, i (w.monday)}
        <details open={i === 0}>
          <summary>
            <span>Woche ab {shortDate(w.monday)}{w.monday.slice(0, 4)}</span>
            <span class="value">Ø {bodyKg(w.meanG)} kg</span>
          </summary>
          <ul class="rows">
            {#each w.days as d (d.date)}
              <li>
                <button class="tap" aria-label="{bodyKg(d.weightG)} kg vom {longDate(d.date)} ändern" onclick={() => pick(d)}>
                  <span>{longDate(d.date)}</span>
                  <span class="value">{bodyKg(d.weightG)} kg</span>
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
  .soft {
    color: var(--text-soft);
  }
  .weight {
    display: grid;
    grid-template-columns: 60px minmax(0, 1fr) 60px;
    align-items: end;
    gap: 10px;
  }
  .weight button {
    min-height: 56px;
    padding: 0;
    border-radius: 12px;
    font-size: 26px;
    font-weight: 500;
    line-height: 1;
    /* Schnelles Tippen soll nicht zoomen. */
    touch-action: manipulation;
  }
  .weight input {
    min-height: 56px;
    font-size: 24px;
    text-align: center;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .buttons .primary {
    flex: 1;
  }
  /* Am Desktop links der Verlauf, rechts die Eingabe und darunter alle Werte. */
  @media (min-width: 1024px) {
    .columns {
      grid-template-rows: auto 1fr;
    }
    .columns > * {
      grid-column: span 6;
    }
    .chart > * {
      grid-column: 8 / 13;
    }
    .chart > .mean {
      grid-area: 1 / 1 / 3 / 8;
    }
  }
  details {
    width: 100%;
  }
  details + details {
    margin-top: -14px;
    border-top: 1px solid var(--line);
  }
  details .rows {
    padding: 0 0 8px 12px;
  }
</style>
