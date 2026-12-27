<script lang="ts">
  import { message } from './api'
  import Exercises from './Exercises.svelte'
  import { gym, manage } from './gym.svelte'
  import ProgramEditor from './ProgramEditor.svelte'
  import { newId, type Program } from './workout'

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

  function edit(p: Program) {
    gym.draft = $state.snapshot(p)
    scrollTo(0, 0)
  }
  const create = () => edit({ id: newId(), name: 'Neues Programm', schedule: 'rotation', active: false, days: [{ id: newId(), name: 'Einheit 1', weekday: 0, exercises: [] }] })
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
          <button class="tap" aria-label="{p.name} öffnen" onclick={() => edit(p)}>
            <span>{p.name}<small>{p.days.map((d) => d.name).join(', ') || 'Noch keine Einheit'}</small></span>
            {#if p.active}<span class="value">Aktiv</span>{/if}
          </button>
        </li>
      {:else}
        <li>Noch kein Programm.</li>
      {/each}
    </ul>
    <div class="buttons">
      <button class="primary" onclick={create}>Neues Programm</button>
      <button disabled={busy} onclick={() => run(() => manage('POST', '/programs/template'))}>Startvorlage hinzufügen</button>
    </div>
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
