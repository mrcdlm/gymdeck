<script lang="ts">
  import { message } from './api'
  import { type Cardio, type CardioForm, cardioText, emptyForm, fromForm, toForm, types } from './cardio'
  import { longDate, today } from './format'
  import { append, loadPages, type Page } from './pages'
  import { authed } from './session.svelte'
  import { newId } from './workout'

  let list = $state.raw<Page<Cardio> | null>(null)
  let form = $state<CardioForm | null>(null)
  let confirm = $state(false)
  let error = $state('')
  let busy = $state(false)

  const isNew = $derived(form !== null && !list?.entries.some((e) => e.id === form?.id))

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

  function edit(next: CardioForm | null) {
    form = next
    confirm = false
    error = ''
  }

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
      <button type="button" onclick={() => edit(null)}>Abbrechen</button>
      {#if !isNew}<button type="button" class={{ danger: confirm }} disabled={busy} onclick={() => remove(f.id)}>{confirm ? 'Wirklich löschen' : 'Löschen'}</button>{/if}
    </div>
  </form>
{/snippet}

<section class="glass card" aria-labelledby="einheiten">
  <h2 id="einheiten">Einheiten</h2>
  {#if !form}<p class="error" role="alert">{error}</p>{/if}
  {#if form && isNew}
    {@render editor(form)}
  {:else if list}
    <button class="primary" onclick={() => edit(emptyForm(newId(), today(), list?.entries[0]?.type ?? 'run'))}>Eintragen</button>
  {/if}
  {#if list}
    <ul class="rows">
      {#each list.entries as e (e.id)}
        <li>
          <span>
            {types[e.type]}
            <small>{longDate(e.date)}{e.time ? `, ${e.time} Uhr` : ''}</small>
            <small>{cardioText(e)}</small>
            {#if e.note}<small>{e.note}</small>{/if}
          </span>
          <button aria-expanded={form?.id === e.id} aria-label="{types[e.type]} vom {longDate(e.date)} ändern" onclick={() => edit(form?.id === e.id ? null : toForm(e))}>Ändern</button>
          {#if form?.id === e.id}{@render editor(form)}{/if}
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

<style>
  form {
    flex-basis: 100%;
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
