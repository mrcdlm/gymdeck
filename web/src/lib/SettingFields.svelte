<script lang="ts">
  import { tick } from 'svelte'
  import { gym } from './gym.svelte'
  import { MAX_SETTINGS, type Setting, settingNames } from './workout'

  /** Frei benannte Einstellungen bearbeiten. Die Vorschläge sind nur Abkürzungen, jeder Name ist erlaubt. */
  let { list = $bindable() }: { list: Setting[] } = $props()

  const names = $derived(settingNames(gym.overview?.exercises ?? [], list))
  let box = $state<HTMLElement>()

  async function add(name: string) {
    list = [...list, { name, value: '' }]
    await tick()
    const fields = box?.querySelectorAll<HTMLInputElement>('li:last-child input')
    fields?.[name ? 1 : 0]?.focus()
  }
</script>

<div bind:this={box}>
  {#if list.length}
    <ul>
      {#each list as s, i (i)}
        <li>
          <input bind:value={s.name} maxlength="40" autocomplete="off" placeholder="Name" aria-label="Name der Einstellung {i + 1}" />
          <input bind:value={s.value} maxlength="40" autocomplete="off" placeholder="Wert" aria-label="Wert der Einstellung {i + 1}" />
          <button type="button" aria-label="{s.name || `Einstellung ${i + 1}`} entfernen" onclick={() => (list = list.filter((x) => x !== s))}>×</button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if list.length < MAX_SETTINGS}
    <div class="add">
      {#each names as name (name)}<button type="button" onclick={() => add(name)}>+ {name}</button>{/each}
      <button type="button" onclick={() => add('')}>+ Eigene</button>
    </div>
  {/if}
</div>

<style>
  div {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr) 44px;
    gap: 8px;
    align-items: center;
  }
  li button {
    padding: 0;
    font-size: 22px;
    font-weight: 300;
  }
  .add {
    flex-flow: row wrap;
    gap: 8px;
  }
  .add button {
    padding: 8px 14px;
  }
</style>
