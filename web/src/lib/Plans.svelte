<script lang="ts">
  import { message } from './api'
  import Exercises from './Exercises.svelte'
  import { gym, manage } from './gym.svelte'
  import ProgramEditor from './ProgramEditor.svelte'
  import { newId, type Program } from './workout'

  let error = $state('')
  let busy = $state(false)
  let confirm = $state('')

  async function run(task: () => Promise<unknown>) {
    error = confirm = ''
    busy = true
    try {
      await task()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  function edit(p: Program) {
    gym.draft = $state.snapshot(p)
    scrollTo(0, 0)
  }
  const create = () => edit({ id: newId(), name: 'Neues Programm', schedule: 'rotation', active: false, days: [{ id: newId(), name: 'Einheit 1', weekday: 0, exercises: [] }] })

  function copy(p: Program) {
    const days = $state.snapshot(p.days).map((d) => ({ ...d, id: newId(), exercises: d.exercises.map((e) => ({ ...e, id: newId() })) }))
    edit({ id: newId(), name: `${p.name} (Kopie)`.slice(0, 80), schedule: p.schedule, active: false, days })
  }
</script>

{#if gym.draft}
  {#key gym.draft.id}<ProgramEditor draft={gym.draft} />{/key}
{:else if gym.overview}
  <section class="glass card" aria-labelledby="programme">
    <h2 id="programme">Programme</h2>
    <p class="error" role="alert">{error}</p>
    <ul class="rows">
      {#each gym.overview.programs as p (p.id)}
        <li>
          <span>{p.name}<small>{p.active ? 'Aktiv · ' : ''}{p.days.map((d) => d.name).join(', ') || 'Noch keine Einheit'}</small></span>
          <div class="buttons" role="group" aria-label={p.name}>
            <button onclick={() => edit(p)}>Bearbeiten</button>
            {#if !p.active}<button disabled={busy} onclick={() => run(() => manage('POST', `/programs/${p.id}/activate`))}>Aktivieren</button>{/if}
            <button onclick={() => copy(p)}>Kopieren</button>
            {#if confirm === p.id}
              <button class="danger" disabled={busy} onclick={() => run(() => manage('DELETE', `/programs/${p.id}`))}>Wirklich löschen</button>
            {:else}
              <button onclick={() => (confirm = p.id)}>Löschen</button>
            {/if}
          </div>
        </li>
      {:else}
        <li>Noch kein Programm.</li>
      {/each}
    </ul>
    <div class="buttons">
      <button class="primary" onclick={create}>Neues Programm</button>
      <button disabled={busy} onclick={() => run(() => manage('POST', '/programs/template'))}>Startvorlage hinzufügen</button>
    </div>
    <p>Trainings bleiben erhalten, auch wenn du ein Programm löschst.</p>
  </section>
  <Exercises />
{:else}
  <section class="glass card">
    <p>{gym.sync === 'offline' ? 'Pläne lassen sich nur mit Verbindung bearbeiten.' : 'Wird geladen …'}</p>
  </section>
{/if}

<style>
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .buttons button {
    padding: 8px 14px;
  }
</style>
