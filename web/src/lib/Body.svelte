<script lang="ts">
  import { ApiError, message } from './api'
  import { changeText, decimal, kg, longDate, parseKg, shortDate, today } from './format'
  import { append, loadPages, type Page } from './pages'
  import { authed } from './session.svelte'

  interface Week {
    monday: string
    meanG: number
    /** Zur vorigen Woche mit Werten, null = es gibt keine. */
    changeG: number | null
    days: { date: string; weightG: number }[]
  }

  let list = $state.raw<Page<Week> | null>(null)
  let date = $state(today())
  let weight = $state('')
  let confirm = $state('')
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

  const load = async () => (list = await loadPages<Week>('/body-weight', 0, list?.entries.length || 1))
  const older = async () => (list = append(list!, await loadPages<Week>('/body-weight', list!.entries.length), (w) => w.monday))
  void run(load)

  function save(event: SubmitEvent) {
    event.preventDefault()
    void run(async () => {
      const weightG = parseKg(weight)
      if (weightG === null) throw new ApiError(422, 'Trag das Gewicht in kg ein, zum Beispiel 80,5')
      await authed('PUT', `/body-weight/${date}`, { weightG })
      weight = ''
      date = today()
      await load()
    })
  }

  function remove(day: string) {
    if (confirm !== day) {
      confirm = day
      return
    }
    void run(async () => {
      await authed('DELETE', `/body-weight/${day}`)
      confirm = ''
      await load()
    })
  }
</script>

<p class="error" role="alert">{error}</p>

{#if latest}
  <section class="glass card" aria-labelledby="schnitt">
    <h2 id="schnitt">Wochendurchschnitt</h2>
    <p class="big">{decimal(latest.meanG / 1000, 1)} <span>kg</span></p>
    <p>Woche ab {shortDate(latest.monday)}{latest.changeG === null ? '' : ` · ${changeText(latest.changeG)} zum vorigen Wochenschnitt`}</p>
  </section>
{/if}

<section class="glass card" aria-labelledby="eintragen">
  <h2 id="eintragen">Gewicht eintragen</h2>
  <form onsubmit={save}>
    <div class="fields">
      <label>Gewicht in kg <input bind:value={weight} inputmode="decimal" autocomplete="off" required /></label>
      <label>Tag <input type="date" bind:value={date} max={today()} required /></label>
    </div>
    {#if before}<small>Für diesen Tag stehen schon {kg(before.weightG)} kg da. Speichern ersetzt den Wert.</small>{/if}
    <button class="primary" disabled={busy}>Speichern</button>
  </form>
</section>

<section class="glass card" aria-labelledby="wochen">
  <h2 id="wochen">Wochen</h2>
  {#if list}
    {#each list.entries as w, i (w.monday)}
      <details open={i === 0}>
        <summary>
          <span class="week">Ab {shortDate(w.monday)}{w.monday.slice(0, 4)}</span>
          <span class="mean">Ø {decimal(w.meanG / 1000, 1)} kg{#if w.changeG !== null}<small>{changeText(w.changeG)}</small>{/if}</span>
        </summary>
        <ul class="rows">
          {#each w.days as d (d.date)}
            <li>
              <span>{kg(d.weightG)} kg<small>{longDate(d.date)}</small></span>
              <button class={{ danger: confirm === d.date }} disabled={busy} aria-label="{longDate(d.date)} {confirm === d.date ? 'wirklich löschen' : 'löschen'}" onclick={() => remove(d.date)}>
                {confirm === d.date ? 'Wirklich löschen' : 'Löschen'}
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

<style>
  .big {
    font-size: 56px;
    font-weight: 300;
    letter-spacing: -0.02em;
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .big span {
    font-size: 20px;
    letter-spacing: 0;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 14px;
  }
  details {
    width: 100%;
  }
  details + details {
    border-top: 1px solid var(--glass-border);
  }
  summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 52px;
    cursor: pointer;
  }
  .week {
    color: var(--accent);
  }
  .mean {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .mean small {
    display: block;
  }
</style>
