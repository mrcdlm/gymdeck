<script lang="ts">
  import { gym } from './gym.svelte'

  interface Props {
    label: string
    onpick: (id: string) => void
    /** Schon gewählte Übung. Ohne sie steht oben nur ein Hinweis. */
    value?: string
  }
  const { label, onpick, value = '' }: Props = $props()
  const list = $derived((gym.overview?.exercises ?? []).filter((e) => !e.archived || e.id === value))
</script>

<label>
  {label}
  <select
    {value}
    onchange={(e) => {
      const id = e.currentTarget.value
      if (!value) e.currentTarget.value = ''
      if (id && id !== value) onpick(id)
    }}
  >
    {#if !value}<option value="">Übung wählen …</option>{/if}
    {#each list as e (e.id)}<option value={e.id}>{e.name}</option>{/each}
  </select>
</label>
