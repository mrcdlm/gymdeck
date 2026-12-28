<script lang="ts">
  import Badge from './Badge.svelte'
  import { kg, parseCount, parseKg, planText, unit } from './format'
  import { gym } from './gym.svelte'
  import { type Exercise, type Goal, type Last, suggest, visibleSets, type WorkoutExercise, type WorkoutSet, workingSets } from './workout'

  interface Props {
    workoutId: string
    item: WorkoutExercise
    exercise: Exercise | undefined
    goal: Goal | undefined
    last: Last | undefined
    onadd: (set: { weightG: number; value: number; warmup: boolean }) => void
    onedit: (set: WorkoutSet, values: Partial<Pick<WorkoutSet, 'weightG' | 'value' | 'deleted'>>) => void
  }
  const { workoutId, item, exercise, goal, last, onadd, onedit }: Props = $props()

  const kind = $derived(exercise?.kind ?? 'weight')
  const step = $derived(exercise?.stepG || 1000)
  // Übungen auf Zeit haben meist kein Gewicht. Mit Gewichtsstufe schon, z. B. Unterarmstütz mit Scheibe.
  const weighted = $derived(kind !== 'time' || (exercise?.stepG ?? 0) > 0)
  const valueStep = $derived(kind === 'time' ? 5 : 1)

  const done = $derived(visibleSets(item))
  const open = $derived(Math.max(0, item.sets - workingSets(item).length))
  const next = $derived(suggest(item, kind, goal, last))

  let warmup = $state(false)
  /** Eingaben für den nächsten Satz. null = Vorschlag. */
  let typedKg = $state<string | null>(null)
  let typedValue = $state<string | null>(null)
  let problem = $state('')
  let kgField = $state<HTMLInputElement>()
  let valueField = $state<HTMLInputElement>()

  const suggestedKg = $derived(next.weightG === null ? null : warmup ? Math.round(next.weightG / 2 / step) * step : next.weightG)
  const kgText = $derived(typedKg ?? (suggestedKg === null ? '' : kg(suggestedKg)))
  const valueText = $derived(typedValue ?? String(next.value))

  function clear() {
    typedKg = typedValue = null
    problem = ''
    warmup = false
  }

  function stepKg(by: number) {
    typedKg = kg(Math.min(2_000_000, Math.max(0, (parseKg(kgText) ?? 0) + by * step)))
    problem = ''
  }

  function stepValue(by: number) {
    typedValue = String(Math.max(0, (parseCount(valueText) ?? next.value) + by * valueStep))
    problem = ''
  }

  function finish() {
    const weightG = weighted ? parseKg(kgText) : 0
    const value = parseCount(valueText)
    if (weightG === null) {
      problem = 'Trag noch das Gewicht ein.'
      kgField?.focus()
    } else if (value === null) {
      problem = `Trag noch ein, wie viele ${kind === 'time' ? 'Sekunden' : 'Wiederholungen'} es waren.`
      valueField?.focus()
    } else {
      const set = { weightG, value, warmup }
      clear()
      onadd(set)
    }
  }

  /** Übernimmt eine Korrektur. Ungültiges springt auf den alten Wert zurück. */
  function correct(field: HTMLInputElement, set: WorkoutSet, key: 'weightG' | 'value') {
    const value = key === 'weightG' ? parseKg(field.value) : parseCount(field.value)
    if (value !== null && value !== set[key]) onedit(set, { [key]: value })
    field.value = key === 'weightG' ? kg(set.weightG) : String(set.value)
  }

  const number = (i: number) => done.slice(0, i + 1).filter((s) => !s.warmup).length
  const nameOf = (s: WorkoutSet, i: number) => (s.warmup ? 'Aufwärmsatz' : `Satz ${number(i)}`)
  const waiting = $derived(done.filter((s) => gym.isWaiting(workoutId, s.id)).length)
  const planned = $derived(`${planText({ ...item, sets: 1 }, kind).slice(4)}`)
</script>

{#snippet check()}
  <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l5 5 9-10" /></svg>
{/snippet}

<section class={['glass', { unweighted: !weighted }]} aria-label="Sätze">
  <div class="row head" aria-hidden="true">
    <span>Satz</span>
    {#if weighted}<span>{kind === 'weight' ? 'kg' : '+ kg'}</span>{/if}
    <span>{unit(kind)}</span>
    <span></span>
  </div>

  {#each done as s, i (s.id)}
    <div class="row">
      <span class="no">{s.warmup ? 'W' : number(i)}</span>
      {#if weighted}
        <input value={kg(s.weightG)} inputmode="decimal" autocomplete="off" aria-label="kg {nameOf(s, i)}" onchange={(e) => correct(e.currentTarget, s, 'weightG')} />
      {/if}
      <input value={s.value} inputmode="numeric" autocomplete="off" aria-label="{unit(kind)} {nameOf(s, i)}" onchange={(e) => correct(e.currentTarget, s, 'value')} />
      <button
        class={['check done', { waiting: gym.isWaiting(workoutId, s.id) }]}
        aria-pressed="true"
        aria-label="{nameOf(s, i)} erledigt"
        onclick={() => onedit(s, { deleted: true })}
      >
        {@render check()}
      </button>
    </div>
  {/each}

  {#if open > 0 || warmup}
    <form
      onsubmit={(e) => {
        e.preventDefault()
        finish()
      }}
      novalidate
    >
      <div class="row active">
        <span class="no">{warmup ? 'W' : workingSets(item).length + 1}</span>
        {#if weighted}
          <input
            bind:this={kgField}
            value={kgText}
            oninput={(e) => (typedKg = e.currentTarget.value)}
            onfocus={(e) => e.currentTarget.select()}
            inputmode="decimal"
            autocomplete="off"
            aria-label="kg nächster Satz"
          />
        {/if}
        <input
          bind:this={valueField}
          value={valueText}
          oninput={(e) => (typedValue = e.currentTarget.value)}
          onfocus={(e) => e.currentTarget.select()}
          inputmode="numeric"
          autocomplete="off"
          aria-label="{unit(kind)} nächster Satz"
        />
        <button class="check" aria-label="{warmup ? 'Aufwärmsatz' : `Satz ${workingSets(item).length + 1}`} erledigt">{@render check()}</button>
      </div>
      <div class="row steps">
        <span></span>
        {#if weighted}
          <div>
            <button type="button" onclick={() => stepKg(-1)} aria-label="{kg(step)} kg weniger">−</button>
            <button type="button" onclick={() => stepKg(1)} aria-label="{kg(step)} kg mehr">+</button>
          </div>
        {/if}
        <div>
          <button type="button" onclick={() => stepValue(-1)} aria-label="{valueStep} {unit(kind)} weniger">−</button>
          <button type="button" onclick={() => stepValue(1)} aria-label="{valueStep} {unit(kind)} mehr">+</button>
        </div>
        <span></span>
      </div>
    </form>
  {/if}

  {#each { length: Math.max(0, open - (warmup ? 0 : 1)) }, i}
    <div class="row later">
      <span class="no">{workingSets(item).length + i + (warmup ? 1 : 2)}</span>
      {#if weighted}<span>{suggestedKg === null || warmup ? '' : kg(suggestedKg)}</span>{/if}
      <span>{goal?.values[workingSets(item).length + i + (warmup ? 0 : 1)] ?? planned}</span>
      <span></span>
    </div>
  {/each}

  <p class="error" role="alert">{problem}</p>
  {#if waiting}
    <p>
      <Badge
        kind="note"
        text={gym.storage === 'saved'
          ? `${waiting === 1 ? '1 Satz ist' : `${waiting} Sätze sind`} nur auf diesem Gerät.`
          : gym.storage === 'saving'
            ? 'Wird gespeichert …'
            : 'Noch nicht gespeichert.'}
      />
    </p>
  {/if}
  {#if !warmup && workingSets(item).length === 0}
    <button class="extra" onclick={() => (warmup = true)}>Aufwärmsatz davor</button>
  {:else if warmup}
    <button class="extra" onclick={clear}>Doch kein Aufwärmsatz</button>
  {/if}
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
  }
  form {
    gap: 8px;
  }
  .row {
    display: grid;
    grid-template-columns: 30px minmax(0, 1fr) minmax(0, 1fr) 52px;
    gap: 10px;
    align-items: center;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }
  .unweighted .row {
    grid-template-columns: 30px minmax(0, 1fr) 52px;
  }
  .head {
    color: var(--text-soft);
    font-size: 13px;
  }
  .head span:first-child,
  .no {
    text-align: left;
  }
  .no {
    color: var(--text-soft);
  }
  input {
    min-height: 48px;
    padding: 4px;
    background: rgb(255 255 255 / 0.08);
    font-size: 19px;
    font-weight: 500;
    text-align: center;
  }
  .active input {
    border-color: var(--accent);
  }
  .later {
    min-height: 32px;
    color: var(--text-soft);
  }
  .check {
    width: 52px;
    min-height: 52px;
    padding: 0;
    border: 0;
    border-radius: 14px;
    background: var(--accent);
    color: #0e1224;
  }
  .check.done {
    background: var(--cardio);
    color: #0f2a20;
  }
  /* Noch nicht übertragen: nur Umriss, dazu steht ein Satz unter der Tabelle. */
  .check.waiting {
    border: 2px dashed var(--cardio);
    background: transparent;
    color: var(--cardio);
  }
  svg {
    width: 24px;
    height: 24px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .steps div {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px;
  }
  .steps button {
    min-height: 52px;
    padding: 0;
    border-radius: 14px;
    font-size: 26px;
    font-weight: 300;
    line-height: 1;
    /* Schnelles Tippen soll nicht zoomen. */
    touch-action: manipulation;
  }
  .extra {
    align-self: flex-start;
  }
</style>
