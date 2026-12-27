<script lang="ts">
  import { clock } from './format'
  import { rest } from './rest.svelte'

  let now = $state(Date.now())
  // now hinkt beim Start kurz hinterher, deshalb höchstens die ganze Pause.
  const left = $derived(rest.current ? Math.min(rest.current.total, (rest.current.until - now) / 1000) : 0)
  const active = $derived(rest.current !== null)
  const over = $derived(active && left <= 0)

  $effect(() => {
    if (!active) return
    const tick = () => (now = Date.now())
    tick()
    const timer = setInterval(tick, 250)
    document.addEventListener('visibilitychange', tick)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', tick)
    }
  })

  // Bildschirm während der Pause anlassen, wenn der Browser es kann. Im Hintergrund gibt er die Sperre
  // von selbst frei, deshalb beim Zurückkehren neu anfordern.
  $effect(() => {
    if (!active || over || !('wakeLock' in navigator)) return
    let lock: WakeLockSentinel | undefined
    let ended = false
    const request = async () => {
      if (document.visibilityState !== 'visible') return
      try {
        const fresh = await navigator.wakeLock.request('screen')
        if (ended) await fresh.release()
        else lock = fresh
      } catch {
        // Zum Beispiel im Stromsparmodus. Der Timer stimmt trotzdem.
      }
    }
    void request()
    document.addEventListener('visibilitychange', request)
    return () => {
      ended = true
      document.removeEventListener('visibilitychange', request)
      void lock?.release().catch(() => undefined)
    }
  })
</script>

{#if rest.current}
  <section class={['glass', { over }]} aria-label="Pause">
    <div class="time">
      <span>{over ? 'Pause vorbei' : 'Pause'}</span>
      <strong role="timer">{over ? `+${clock(Math.floor(-left))}` : clock(left)}</strong>
    </div>
    <div class="track" aria-hidden="true"><div style:width="{Math.min(100, Math.max(0, 100 - (left / rest.current.total) * 100))}%"></div></div>
    <div class="buttons">
      {#if !over}<button onclick={() => rest.extend(30)} aria-label="Pause um 30 Sekunden verlängern">+30 s</button>{/if}
      <button onclick={() => rest.stop()}>{over ? 'Okay' : 'Beenden'}</button>
    </div>
    <p class="hidden" role="status" aria-label="Pausentimer">{over ? 'Pause vorbei' : ''}</p>
  </section>
{/if}

<style>
  section {
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: 8px 14px;
    padding: 12px 16px;
  }
  .time {
    display: flex;
    flex-direction: column;
    min-width: 76px;
    color: var(--text-soft);
    font-size: 13px;
  }
  strong {
    color: var(--text);
    font-size: 32px;
    font-weight: 300;
    line-height: 1.15;
    font-variant-numeric: tabular-nums;
  }
  .over {
    border-color: var(--hint);
  }
  .over .time {
    color: var(--hint);
  }
  .track {
    height: 6px;
    overflow: hidden;
    border-radius: 999px;
    background: rgb(255 255 255 / 0.15);
  }
  .track div {
    height: 100%;
    background: var(--accent);
  }
  .over .track div {
    background: var(--hint);
  }
  .buttons {
    display: flex;
    gap: 6px;
  }
  button {
    padding: 8px 12px;
  }
  .hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
</style>
