<script lang="ts">
  import Badge from './Badge.svelte'
  import { shortDate } from './format'
  import { isBest, percentText, pointText, scoreText, type Strength, strongest } from './progress'
  import { navigate } from './router.svelte'
  import Spark from './Spark.svelte'

  /** compact: für die Übersicht, nur die drei größten Steigerungen. */
  const { exercises, compact = false }: { exercises: Strength[]; compact?: boolean } = $props()
  const FEW = 6
  let all = $state(false)
  const shown = $derived(compact ? strongest(exercises) : all ? exercises : exercises.slice(0, FEW))
</script>

<section class="glass card" aria-labelledby="kraft">
  {#if compact}
    <a class="title" href="/fortschritt" onclick={navigate}><h2 id="kraft">Kraft</h2></a>
  {:else}
    <h2 id="kraft">Kraft</h2>
    <p class="soft">Geschätztes Maximum für eine Wiederholung, Veränderung seit dem ersten Training</p>
  {/if}
  <ul class="rows">
    {#each shown as e (e.id)}
      <li>
        <a class="tap" href="/kraft/{e.id}" onclick={navigate}>
          <span>{#each e.name.split('/') as part, i (i)}{#if i}/<wbr />{/if}{part}{/each}{#if isBest(e)}&nbsp;<Badge kind="best" text="Bestwert" short />{/if}<small>{pointText(e.last, e.kind)} · {shortDate(e.last.date)}</small></span>
          <Spark values={e.trail} />
          <span class="value">{scoreText(e.measure, e.last.score)}{#if e.changePct !== null}<small class={{ up: e.changePct > 0 }}>{percentText(e.changePct)}</small>{/if}</span>
        </a>
      </li>
    {/each}
  </ul>
  {#if !compact && !all && exercises.length > FEW}<button onclick={() => (all = true)}>Alle {exercises.length} Übungen zeigen</button>{/if}
</section>

<style>
  /* Für die Markierung: In schmalen Karten zeigt sie nur den Stern. */
  section {
    container-type: inline-size;
  }
  .soft {
    color: var(--text-soft);
  }
  .value {
    min-width: 62px;
    text-align: right;
  }
  .up {
    color: var(--cardio);
  }
</style>
