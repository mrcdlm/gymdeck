<script lang="ts">
  import { passCardio } from './handover'
  import MusclesCard from './MusclesCard.svelte'
  import Next from './Next.svelte'
  import { liveProgress } from './progress.svelte'
  import { visit } from './router.svelte'
  import StrengthCard from './StrengthCard.svelte'
  import WeekCard from './WeekCard.svelte'
  import WeightCard from './WeightCard.svelte'

  const progress = liveProgress()

  function addCardio() {
    passCardio('new')
    visit('/ausdauer')
  }
</script>

<div class="columns twelve">
  <div class="stack">
    <Next compact />
    <div class="quick" role="group" aria-label="Schnell eintragen">
      <button onclick={() => visit('/koerper')}><span aria-hidden="true">+</span> Gewicht</button>
      <button onclick={addCardio}><span aria-hidden="true">+</span> Ausdauer</button>
    </div>
  </div>
  <WeekCard />
  <WeightCard />
  {#if progress.data?.exercises.length}
    <StrengthCard exercises={progress.data.exercises} compact />
    <MusclesCard muscles={progress.data.muscles} compact />
  {/if}
</div>

<style>
  .quick {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .quick button {
    gap: 8px;
    min-height: 52px;
  }
  /* Links Training und Woche, rechts das Gewicht über beide Zeilen, darunter Kraft und Muskeln. */
  @media (min-width: 1024px) {
    .columns {
      grid-template-rows: 1fr;
      align-items: stretch;
    }
    .columns > :global(*) {
      grid-column: 1 / 8;
    }
    .stack {
      grid-template-rows: 1fr auto;
    }
    .columns > :global([aria-labelledby='gewicht']) {
      grid-area: 1 / 8 / 3 / 13;
    }
    .columns > :global([aria-labelledby='muskeln']) {
      grid-column: 8 / 13;
    }
  }
</style>
