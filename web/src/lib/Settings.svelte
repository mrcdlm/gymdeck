<script lang="ts">
  import { setSettings } from './gym.svelte'
  import SettingFields from './SettingFields.svelte'
  import { cleanSettings, type Exercise, type Setting } from './workout'

  /** Einstellungen einer Übung beim Training: groß zum Ablesen, mit einem Tipp zu ändern. */
  const { exercise }: { exercise: Exercise } = $props()

  const list = $derived(exercise.settings ?? [])
  let draft = $state<Setting[] | null>(null)
  let error = $state('')

  function edit() {
    draft = $state.snapshot(list)
    error = ''
  }

  function save(event: SubmitEvent) {
    event.preventDefault()
    const clean = cleanSettings(draft ?? [])
    if (!clean) {
      error = 'Gib jeder Einstellung einen Namen.'
      return
    }
    setSettings(exercise.id, clean)
    draft = null
  }
</script>

<section class="glass" aria-label="Einstellungen">
  {#if draft}
    <form onsubmit={save}>
      <p>Einstellungen für {exercise.name}<small>Sie gelten in jedem Plan.</small></p>
      <SettingFields bind:list={draft} />
      <p class="error" role="alert">{error}</p>
      <div class="buttons">
        <button class="primary">Speichern</button>
        <button type="button" onclick={() => (draft = null)}>Abbrechen</button>
      </div>
    </form>
  {:else if list.length}
    <div class="show">
      <dl>
        {#each list as s, i (i)}
          <div>
            {#if s.value}<dt>{s.name}</dt><dd>{s.value}</dd>{:else}<dt class="only">{s.name}</dt>{/if}
          </div>
        {/each}
      </dl>
      <button aria-label="Einstellungen ändern" onclick={edit}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 20l1-4L16 5l3 3L8 19zM14 7l3 3" /></svg>
      </button>
    </div>
  {:else}
    <button class="empty" onclick={edit}>Sitzhöhe, Griff & Co. merken<span aria-hidden="true">+</span></button>
  {/if}
</section>

<style>
  form {
    padding: 16px;
  }
  small {
    display: block;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .show {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 12px 10px 16px;
  }
  .show button {
    flex: none;
    width: 44px;
    padding: 0;
  }
  svg {
    width: 20px;
    height: 20px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 6px 24px;
    min-width: 0;
    margin: 0;
  }
  dl div {
    min-width: 0;
  }
  dt {
    color: var(--text-soft);
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  dd,
  .only {
    margin: 0;
    color: var(--text);
    font-size: 26px;
    font-weight: 300;
    line-height: 1.2;
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  .only {
    font-size: 20px;
  }
  .empty {
    justify-content: space-between;
    width: 100%;
    min-height: 52px;
    padding: 4px 16px;
    border: 0;
    border-radius: inherit;
    background: none;
    text-align: left;
  }
  .empty span {
    font-size: 24px;
    font-weight: 300;
  }
</style>
