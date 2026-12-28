<script lang="ts">
  import MusclesCard from './MusclesCard.svelte'
  import { liveProgress } from './progress.svelte'
  import ProgressTabs from './ProgressTabs.svelte'
  import { navigate } from './router.svelte'
  import StrengthCard from './StrengthCard.svelte'
  import VolumeCard from './VolumeCard.svelte'

  const live = liveProgress()
</script>

<ProgressTabs />
<p class="error" role="alert">{live.error}</p>
{#if live.data?.workouts.length}
  {const volume = $derived(live.data.workouts.some((w) => w.volumeG))}
  <div class={['columns', { two: volume }]}>
    <StrengthCard exercises={live.data.exercises} />
    <MusclesCard muscles={live.data.muscles} />
    {#if volume}<VolumeCard progress={live.data} />{/if}
  </div>
{:else if live.data}
  <section class="glass card">
    <p>Nach deinem ersten Training siehst du hier, wie du stärker wirst.</p>
    <a class="button" href="/training" onclick={navigate}>Zum Training</a>
  </section>
{:else}
  <section class="glass card">
    {#if live.error}<button onclick={live.retry}>Erneut versuchen</button>{:else}<p role="status">Moment …</p>{/if}
  </section>
{/if}

<style>
  /* Kraft und Volumen nebeneinander, die Muskeln darunter über die ganze Breite. */
  @media (min-width: 1024px) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
    }
    .two {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
