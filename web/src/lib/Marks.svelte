<script lang="ts">
  /** Gym ist ein Quadrat, Ausdauer ein Kreis. So geht es auch ohne Farben zu unterscheiden. */
  const { gym, cardio }: { gym: boolean; cardio: boolean } = $props()
</script>

<span class="marks" aria-hidden="true">
  {#if gym}<i class="gym"></i>{/if}
  {#if cardio}<i class="cardio"></i>{/if}
</span>

<style>
  .marks {
    display: inline-flex;
    justify-content: center;
    gap: 4px;
    height: 11px;
  }
  i {
    width: 11px;
    height: 11px;
  }
  .gym {
    border-radius: 3px;
    background: var(--gym);
  }
  .cardio {
    border-radius: 50%;
    background: var(--cardio);
  }
</style>
