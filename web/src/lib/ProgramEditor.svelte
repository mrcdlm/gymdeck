<script lang="ts">
  import { message } from './api'
  import ExerciseSelect from './ExerciseSelect.svelte'
  import { planText } from './format'
  import { gym, manage } from './gym.svelte'
  import Num from './Num.svelte'
  import { defaultPlan, linkSuperset, move, newId, type Program, type ProgramDay, regroup } from './workout'

  const { draft }: { draft: Program } = $props()

  const weekdays = ['Montag', 'Dienstag', 'Mittwoch', 'Donnerstag', 'Freitag', 'Samstag', 'Sonntag']
  let opened = $state('')
  let error = $state('')
  let busy = $state(false)
  let confirm = $state(false)

  /** Stand auf dem Server, fehlt bei einem neuen Programm. */
  const saved = $derived(gym.overview?.programs.find((p) => p.id === draft.id))

  const kindOf = (id: string) => gym.exercise(id)?.kind ?? 'weight'
  const nameOf = (id: string) => gym.exercise(id)?.name ?? 'Unbekannte Übung'

  function addDay() {
    draft.days.push({ id: newId(), name: `Einheit ${draft.days.length + 1}`, weekday: 0, exercises: [] })
  }

  function copyDay(d: ProgramDay) {
    const copy = $state.snapshot(d)
    copy.exercises = copy.exercises.map((e) => ({ ...e, id: newId() }))
    draft.days.splice(draft.days.indexOf(d) + 1, 0, { ...copy, id: newId(), name: `${d.name} (Kopie)`.slice(0, 80) })
  }

  function addExercise(d: ProgramDay, exerciseId: string) {
    const id = newId()
    d.exercises.push({ id, ...defaultPlan(exerciseId) })
    opened = id
  }

  function copyExercise(d: ProgramDay, i: number) {
    const id = newId()
    const list = $state.snapshot(d.exercises)
    list.splice(i + 1, 0, { ...list[i]!, id, superset: 0 })
    d.exercises = regroup(list)
    opened = id
  }

  const isLinked = (d: ProgramDay, i: number) => i > 0 && d.exercises[i]!.superset !== 0 && d.exercises[i]!.superset === d.exercises[i - 1]!.superset

  async function save() {
    error = ''
    const flipped = draft.days.flatMap((d) => d.exercises).find((e) => e.min > e.max)
    if (flipped) {
      opened = flipped.id
      error = `${nameOf(flipped.exerciseId)}: Die Untergrenze liegt über der Obergrenze.`
      return
    }
    const { id, ...body } = $state.snapshot(draft)
    await run(async () => {
      await manage('PUT', `/programs/${id}`, body)
      close()
    })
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

  function close() {
    gym.draft = null
    scrollTo(0, 0)
  }

  /** Weiter geht es mit der Kopie, auch mit noch nicht gespeicherten Änderungen. Das Original bleibt, wie es gespeichert ist. */
  function copy() {
    const p = $state.snapshot(draft)
    const days = p.days.map((d) => ({ ...d, id: newId(), exercises: d.exercises.map((e) => ({ ...e, id: newId() })) }))
    gym.draft = { ...p, id: newId(), name: `${p.name} (Kopie)`.slice(0, 80), active: false, days }
    scrollTo(0, 0)
  }

  const activate = () => run(() => manage('POST', `/programs/${draft.id}/activate`))

  async function remove() {
    if (!confirm) {
      confirm = true
      return
    }
    await run(async () => {
      await manage('DELETE', `/programs/${draft.id}`)
      close()
    })
  }
</script>

<section class="glass card" aria-label="Programm">
  <label>Name des Programms <input bind:value={draft.name} maxlength="80" autocomplete="off" /></label>
  <label>
    Reihenfolge
    <select bind:value={draft.schedule}>
      <option value="rotation">Im Wechsel</option>
      <option value="weekdays">Feste Wochentage</option>
      <option value="free">Frei</option>
    </select>
  </label>
</section>

{#each draft.days as d, di (d.id)}
  <section class="glass card" aria-label={d.name || 'Einheit'}>
    <label>Name der Einheit <input bind:value={d.name} maxlength="80" autocomplete="off" /></label>
    {#if draft.schedule === 'weekdays'}
      <label>
        Wochentag
        <select bind:value={d.weekday}>
          <option value={0}>Keiner</option>
          {#each weekdays as name, i (name)}<option value={i + 1}>{name}</option>{/each}
        </select>
      </label>
    {/if}

    <ul class="rows">
      {#each d.exercises as e, i (e.id)}
        <li>
          <span>
            {nameOf(e.exerciseId)}
            <small>{planText(e, kindOf(e.exerciseId))}{e.superset ? ' · Supersatz' : ''}</small>
          </span>
          <button aria-expanded={opened === e.id} aria-label="{nameOf(e.exerciseId)} ändern" onclick={() => (opened = opened === e.id ? '' : e.id)}>Ändern</button>
          {#if opened === e.id}
            <div class="edit">
              <ExerciseSelect label="Übung" value={e.exerciseId} onpick={(id) => (e.exerciseId = id)} />
              <div class="numbers">
                <Num label="Sätze" bind:value={e.sets} min={1} max={20} />
                <Num label={kindOf(e.exerciseId) === 'time' ? 'Sek. von' : 'Wdh von'} bind:value={e.min} min={1} max={3600} />
                <Num label="bis" bind:value={e.max} min={1} max={3600} />
                <Num label="Pause (s)" bind:value={e.restS} min={0} max={3600} />
              </div>
              <label>Notiz <input bind:value={e.note} maxlength="500" autocomplete="off" /></label>
              {#if i > 0}
                <label class="check">
                  <input type="checkbox" checked={isLinked(d, i)} onchange={(x) => (d.exercises = linkSuperset($state.snapshot(d.exercises), i, x.currentTarget.checked))} />
                  Supersatz mit {nameOf(d.exercises[i - 1]!.exerciseId)}
                </label>
              {/if}
              <div class="buttons">
                <button disabled={i === 0} onclick={() => (d.exercises = regroup(move($state.snapshot(d.exercises), i, -1)))}>Nach oben</button>
                <button disabled={i === d.exercises.length - 1} onclick={() => (d.exercises = regroup(move($state.snapshot(d.exercises), i, 1)))}>Nach unten</button>
                <button onclick={() => copyExercise(d, i)}>Kopieren</button>
                <button onclick={() => (d.exercises = regroup($state.snapshot(d.exercises).filter((x) => x.id !== e.id)))}>Entfernen</button>
              </div>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    <ExerciseSelect label="Übung hinzufügen" onpick={(id) => addExercise(d, id)} />

    <div class="buttons" role="group" aria-label="{d.name} bearbeiten">
      <button disabled={di === 0} onclick={() => (draft.days = move(draft.days, di, -1))}>Nach oben</button>
      <button disabled={di === draft.days.length - 1} onclick={() => (draft.days = move(draft.days, di, 1))}>Nach unten</button>
      <button onclick={() => copyDay(d)}>Einheit kopieren</button>
      <button onclick={() => (draft.days = draft.days.filter((x) => x.id !== d.id))}>Einheit entfernen</button>
    </div>
  </section>
{/each}

<section class="glass card">
  <button onclick={addDay} disabled={draft.days.length >= 30}>Einheit hinzufügen</button>
  <p>Änderungen gelten ab dem nächsten Training. Bisherige Trainings bleiben, wie sie sind.</p>
  <p class="error" role="alert">{error}</p>
  <div class="buttons">
    <button class="primary" onclick={save} disabled={busy}>Speichern</button>
    <button onclick={() => (gym.draft = null)} disabled={busy}>Verwerfen</button>
  </div>
</section>

{#if saved}
  <section class="glass card" aria-label="Programm verwalten">
    <div class="buttons">
      {#if !saved.active}<button onclick={activate} disabled={busy}>Aktivieren</button>{/if}
      <button onclick={copy} disabled={busy}>Programm kopieren</button>
      <button class={{ danger: confirm }} onclick={remove} disabled={busy}>{confirm ? 'Wirklich löschen' : 'Programm löschen'}</button>
    </div>
    <small>Trainings bleiben erhalten, auch wenn du das Programm löschst.</small>
  </section>
{/if}

<style>
  .edit {
    display: flex;
    flex-basis: 100%;
    flex-direction: column;
    gap: 14px;
  }
  .numbers {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
  }
  .numbers :global(input) {
    padding: 10px 4px;
    text-align: center;
  }
  .numbers :global(label) {
    justify-content: flex-end;
    white-space: nowrap;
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
  .buttons button {
    padding: 8px 14px;
  }
</style>
