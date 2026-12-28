<script lang="ts">
  import { message } from './api'
  import { type Cardio, type CardioForm, cardioText, distanceText, durationText, emptyForm, fromForm, toForm, types } from './cardio'
  import { longDate, today } from './format'
  import { takeCardio } from './handover'
  import Marks from './Marks.svelte'
  import { append, loadPages, type Page } from './pages'
  import { navigate } from './router.svelte'
  import { authed } from './session.svelte'
  import { newId } from './workout'

  let list = $state.raw<Page<Cardio> | null>(null)
  let form = $state<CardioForm | null>(null)
  let isNew = $state(false)
  /** Einheit, die gerade geändert wird */
  let opened = $state.raw<Cardio | undefined>()
  let confirm = $state(false)
  let error = $state('')
  let busy = $state(false)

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

  const load = async () => (list = await loadPages<Cardio>('/cardio', 0, list?.entries.length || 1))
  const older = async () => (list = append(list!, await loadPages<Cardio>('/cardio', list!.entries.length), (e) => e.id))
  void run(load)

  /** Öffnet das Formular für eine Einheit, ohne e für eine neue. */
  function edit(e?: Cardio) {
    opened = e
    isNew = !e
    form = e ? toForm(e) : emptyForm(newId(), today(), list?.entries[0]?.type ?? 'run')
    confirm = false
    error = ''
    scrollTo(0, 0)
  }

  const wanted = takeCardio()
  if (wanted) edit(wanted === 'new' ? undefined : wanted)

  function save(event: SubmitEvent) {
    event.preventDefault()
    const f = $state.snapshot(form)
    if (!f) return
    void run(async () => {
      await authed('PUT', `/cardio/${f.id}`, fromForm(f))
      form = null
      await load()
    })
  }

  function remove(id: string) {
    if (!confirm) {
      confirm = true
      return
    }
    void run(async () => {
      await authed('DELETE', `/cardio/${id}`)
      form = null
      await load()
    })
  }
</script>

{#snippet editor(f: CardioForm)}
  <h2 id="formular">{isNew ? 'Neue Einheit' : 'Einheit ändern'}</h2>
  {#if opened?.route}<a class="button" href="/karte/{opened.id}" onclick={navigate}>Strecke auf der Karte</a>{/if}
  <form onsubmit={save} aria-label={isNew ? 'Neue Einheit' : 'Einheit ändern'}>
    <label>
      Art
      <select bind:value={f.type}>
        {#each Object.entries(types) as [value, label] (value)}<option {value}>{label}</option>{/each}
      </select>
    </label>
    <div class="fields">
      <label>Datum <input type="date" bind:value={f.date} max={today()} required /></label>
      <label>Beginn <input type="time" bind:value={f.time} /></label>
    </div>
    <fieldset>
      <legend>Dauer</legend>
      <label>Std. <input bind:value={f.hours} inputmode="numeric" autocomplete="off" /></label>
      <label>Min. <input bind:value={f.minutes} inputmode="numeric" autocomplete="off" /></label>
      <label>Sek. <input bind:value={f.seconds} inputmode="numeric" autocomplete="off" /></label>
    </fieldset>
    <label>Strecke in km <input bind:value={f.km} inputmode="decimal" autocomplete="off" /></label>
    <div class="fields">
      <label>Puls im Schnitt <input bind:value={f.avgHr} inputmode="numeric" autocomplete="off" /></label>
      <label>Höchster Puls <input bind:value={f.maxHr} inputmode="numeric" autocomplete="off" /></label>
    </div>
    <label>Notiz <input bind:value={f.note} maxlength="2000" autocomplete="off" /></label>
    <small>Dauer oder Strecke genügt, alles andere darf leer bleiben.</small>
    <p class="error" role="alert">{error}</p>
    <div class="buttons">
      <button class="primary" disabled={busy}>Speichern</button>
      <button type="button" onclick={() => (form = null)}>Abbrechen</button>
      {#if !isNew}<button type="button" class={{ danger: confirm }} disabled={busy} onclick={() => remove(f.id)}>{confirm ? 'Wirklich löschen' : 'Löschen'}</button>{/if}
    </div>
  </form>
{/snippet}

<div class="columns twelve">
  {#if form}
    <section class="tile card" aria-labelledby="formular">{@render editor(form)}</section>
  {:else}
    <section class="tile card" aria-labelledby="neu">
      <h2 id="neu">Neue Einheit</h2>
      <button class="primary wide" disabled={!list} onclick={() => edit()}>Einheit eintragen</button>
    </section>
  {/if}

  <section class="tile card" aria-labelledby="einheiten">
    <h2 id="einheiten">Bisherige Einheiten</h2>
    {#if !form}<p class="error" role="alert">{error}</p>{/if}
    {#if list}
      {#if list.entries.some((e) => e.route)}<a class="button" href="/karte" onclick={navigate}>Alle Strecken auf der Karte</a>{/if}
      <ul class="rows">
        {#each list.entries as e (e.id)}
          <li>
            <button class="tap" aria-label="{types[e.type]} vom {longDate(e.date)} ändern" onclick={() => edit(e)}>
              <span>
                <span class="name"><Marks gym={false} cardio />{types[e.type]}</span>
                <small>{longDate(e.date)}{e.time ? `, ${e.time} Uhr` : ''}</small>
                <small>{cardioText({ ...e, ...(e.distanceM ? { distanceM: null } : { durationS: null }) })}</small>
                {#if e.note}<small>{e.note}</small>{/if}
              </span>
              <span class="value">{e.distanceM ? distanceText(e.distanceM) : durationText(e.durationS ?? 0)}</span>
            </button>
          </li>
        {:else}
          <li>Noch nichts eingetragen.</li>
        {/each}
      </ul>
      {#if list.more}<button onclick={() => run(older)} disabled={busy}>Ältere laden</button>{/if}
    {:else if busy}
      <p role="status">Moment …</p>
    {:else}
      <button onclick={() => run(load)}>Erneut versuchen</button>
    {/if}
  </section>
</div>

<style>
  @media (min-width: 1024px) {
    section {
      grid-column: span 5;
    }
    section:last-child {
      grid-column: span 7;
    }
  }
  .name {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .wide {
    width: 100%;
  }
  .fields,
  fieldset {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 14px;
  }
  fieldset {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 10px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 6px;
    color: var(--text-soft);
    font-size: 14px;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
