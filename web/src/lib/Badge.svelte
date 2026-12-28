<script lang="ts">
  import type { BadgeIcon, BadgeInfo, BadgeKind } from './badge'

  interface Props extends BadgeInfo {
    /** Steht auf einer gefüllten Kachel: dunkle Fläche statt Rand. */
    onColor?: boolean
    /** In schmalen Karten nur das Zeichen. Vorgelesen wird der Text trotzdem. Die Karte braucht container-type. */
    short?: boolean
  }
  const { kind, text, icon, onColor = false, short = false }: Props = $props()

  const icons: Record<BadgeIcon, string> = {
    star: 'M12 3l2.7 5.8 6.3.8-4.6 4.4 1.2 6.3L12 17.2l-5.6 3.1 1.2-6.3L3 9.6l6.3-.8z',
    up: 'M12 20V5M5 12l7-7 7 7',
    down: 'M12 4v15M5 12l7 7 7-7',
    check: 'M5 12l5 5 9-10',
    mark: 'M12 4v10M12 19.5v.1',
    cross: 'M6 6l12 12M18 6L6 18',
  }
  const usual: Partial<Record<BadgeKind, BadgeIcon>> = { best: 'star', good: 'up', note: 'mark', bad: 'cross' }
  const shape = $derived(icon ?? usual[kind])
</script>

<span class={['badge', kind, { onColor, short }]}>
  {#if shape}<svg class={shape} viewBox="0 0 24 24" aria-hidden="true"><path d={icons[shape]} /></svg>{/if}<span>{text}</span>
</span>

<style>
  .badge {
    --kind: var(--text-soft);
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 5px;
    padding: 1px 8px;
    border: 1px solid var(--kind);
    border-radius: 8px;
    color: var(--kind);
    font-size: 13px;
    font-weight: 500;
    letter-spacing: 0;
    line-height: 20px;
    white-space: nowrap;
    vertical-align: middle;
  }
  .good {
    --kind: var(--cardio);
  }
  .note {
    --kind: var(--hint);
  }
  .bad {
    --kind: var(--danger);
  }
  .best {
    --kind: var(--hint);
    border-color: transparent;
    background: var(--hint);
    color: #2e2800;
  }
  /* Gefüllte Kacheln setzen --text-soft dunkel, hier gelten wieder die hellen Werte. */
  .onColor {
    border-color: transparent;
    background: var(--bg);
    color: var(--kind);
  }
  svg {
    flex: none;
    width: 13px;
    height: 13px;
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .star {
    fill: currentColor;
    stroke-width: 1;
  }
  @container (max-width: 420px) {
    .short {
      padding: 1px 4px;
    }
    .short span {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  }
</style>
