<script lang="ts">
  import { message } from './api'
  import { kg, parseKg } from './format'
  import { gym, manage, saveExercise } from './gym.svelte'
  import SettingFields from './SettingFields.svelte'
  import { cleanSettings, type Exercise, newId, type Setting } from './workout'

  const kinds = { weight: 'Gewicht × Wiederholungen', bodyweight: 'Körpergewicht', time: 'Zeit' }
  let form = $state<Exercise | null>(null)
  let step = $state('')
  let settings = $state<Setting[]>([])
  let error = $state('')
  let busy = $state(false)

  const all = $derived(gym.overview?.exercises ?? [])
  const isNew = $derived(form !== null && !all.some((e) => e.id === form?.id))

  function edit(e: Exercise) {
    if (form?.id === e.id) {
      form = null
      return
    }
    form = $state.snapshot(e)
    step = kg(e.stepG)
    settings = $state.snapshot(e.settings ?? [])
    error = ''
  }
  const create = () => edit({ id: newId(), name: '', kind: 'weight', stepG: 5000, muscles: [], archived: false })

  async function run(task: () => Promise<unknown>) {
    error = ''
    busy = true
    try {
      await task()
      form = null
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  function save(event: SubmitEvent) {
    event.preventDefault()
    if (!form) return
    const stepG = parseKg(step)
    if (stepG === null || stepG > 100_000) {
      error = 'Die Gewichtsstufe muss zwischen 0 und 100 kg liegen.'
      return
    }
    const clean = cleanSettings(settings)
    if (!clean) {
      error = 'Gib jeder Einstellung einen Namen.'
      return
    }
    const body = { ...$state.snapshot(form), stepG, settings: clean }
    void run(() => saveExercise(body))
  }

  const toggleMuscle = (name: string, on: boolean) => {
    if (form) form.muscles = on ? [...form.muscles, name] : form.muscles.filter((m) => m !== name)
  }
</script>

{#snippet editor(f: Exercise)}
  <form onsubmit={save}>
    <label>Name <input bind:value={f.name} required maxlength="80" autocomplete="off" /></label>
    <label>
      Satzart
      <select bind:value={f.kind}>
        {#each Object.entries(kinds) as [value, label] (value)}<option {value}>{label}</option>{/each}
      </select>
    </label>
    <label>
      Gewichtsstufe in kg
      <input bind:value={step} inputmode="decimal" autocomplete="off" />
      <small>Um so viel geht es nach oben, wenn du alle Sätze schaffst.</small>
    </label>
    <fieldset>
      <legend>Muskelgruppen</legend>
      {#each gym.overview?.muscles ?? [] as m (m)}
        <label class="check"><input type="checkbox" checked={f.muscles.includes(m)} onchange={(e) => toggleMuscle(m, e.currentTarget.checked)} />{m}</label>
      {/each}
    </fieldset>
    <fieldset class="settings">
      <legend>Einstellungen, z. B. Sitzhöhe oder Griff</legend>
      <SettingFields bind:list={settings} />
      <small>Beim Training stehen sie groß über den Sätzen, in jedem Plan.</small>
    </fieldset>
    <p class="error" role="alert">{error}</p>
    <div class="buttons">
      <button class="primary" disabled={busy}>Speichern</button>
      {#if isNew}
        <button type="button" onclick={() => (form = null)}>Abbrechen</button>
      {:else if f.archived}
        <button type="button" disabled={busy} onclick={() => run(() => saveExercise({ ...$state.snapshot(f), archived: false }))}>Wieder verwenden</button>
      {:else}
        <button type="button" disabled={busy} onclick={() => run(() => manage('DELETE', `/exercises/${f.id}`))}>Löschen</button>
      {/if}
    </div>
    {#if !isNew && !f.archived}<small>Gibt es schon Trainings damit, wird die Übung nur ausgeblendet.</small>{/if}
  </form>
{/snippet}

{#snippet rows(list: Exercise[])}
  <ul class="rows">
    {#each list as e (e.id)}
      <li>
        <span>{e.name}<small>{e.muscles.join(', ') || 'Ohne Muskelgruppe'}</small></span>
        <button aria-expanded={form?.id === e.id} aria-label="{e.name} ändern" onclick={() => edit(e)}>Ändern</button>
        {#if form?.id === e.id}{@render editor(form)}{/if}
      </li>
    {/each}
  </ul>
{/snippet}

<section class="glass card" aria-labelledby="uebungen">
  <h2 id="uebungen">Übungen</h2>
  {#if isNew && form}{@render editor(form)}{:else}<button onclick={create}>Neue Übung</button>{/if}
  {@render rows(all.filter((e) => !e.archived))}
  {#if all.some((e) => e.archived)}
    <h2>Ausgeblendet</h2>
    {@render rows(all.filter((e) => e.archived))}
  {/if}
</section>

<style>
  form {
    flex-basis: 100%;
    width: 100%;
  }
  fieldset {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    margin: 0;
    padding: 0;
    border: 0;
  }
  .settings {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }
  .settings legend {
    margin-bottom: 8px;
  }
  legend {
    padding: 0;
    color: var(--text-soft);
    font-size: 14px;
  }
  .check {
    flex-direction: row;
    align-items: center;
    min-height: 44px;
    font-size: 16px;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
