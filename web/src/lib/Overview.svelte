<script lang="ts">
  import { passCardio } from './handover'
  import Next from './Next.svelte'
  import { visit } from './router.svelte'
  import WeekCard from './WeekCard.svelte'
  import WeightCard from './WeightCard.svelte'

  function addCardio() {
    passCardio('new')
    visit('/ausdauer')
  }
</script>

<div class="columns">
  <div class="stack">
    <Next compact />
    <div class="quick" role="group" aria-label="Schnell eintragen">
      <button onclick={() => visit('/koerper')}><span aria-hidden="true">+</span> Gewicht</button>
      <button onclick={addCardio}><span aria-hidden="true">+</span> Ausdauer</button>
    </div>
  </div>
  <WeekCard />
  <WeightCard />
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
</style>
