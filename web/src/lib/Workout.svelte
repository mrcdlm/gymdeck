<script lang="ts">
  import { tick } from 'svelte'
  import Badge from './Badge.svelte'
  import { goalBadge } from './badge'
  import ExerciseSelect from './ExerciseSelect.svelte'
  import { goalText, longDate, setText, shortDate, today } from './format'
  import { change, gym, sync } from './gym.svelte'
  import Rest from './Rest.svelte'
  import { rest } from './rest.svelte'
  import Sets from './Sets.svelte'
  import Settings from './Settings.svelte'
  import Summary from './Summary.svelte'
  import {
    activeExercises,
    afterSet,
    defaultPlan,
    endTime,
    isDone,
    isRunning,
    move,
    newId,
    nextExercise,
    type Workout,
    visibleSets,
    workingSets,
    type WorkoutSet,
  } from './workout'

  const { workout }: { workout: Workout } = $props()

  const list = $derived(activeExercises(workout))
  const running = $derived(isRunning(workout))
  // Ein laufendes Training beginnt bei der ersten offenen Übung, ein altes mit der Liste.
  // svelte-ignore state_referenced_locally
  let currentId = $state(isRunning(workout) ? (nextExercise(workout, '')?.id ?? '') : '')
  const current = $derived(list.find((e) => e.id === currentId))
  const exercise = $derived(current && gym.exercise(current.exerciseId))
  const kind = $derived(exercise?.kind ?? 'weight')
  const goal = $derived(current && running ? gym.goal(workout.id, current.id) : undefined)
  const badge = $derived(goalBadge(goal))
  const last = $derived(current && running ? gym.overview?.last[current.exerciseId] : undefined)
  const next = $derived(running ? nextExercise(workout, currentId) : undefined)
  const partners = $derived(current?.superset ? list.filter((e) => e !== current && e.superset === current.superset) : [])
  const anySet = $derived(list.some((e) => visibleSets(e).length > 0))

  let now = $state(Date.now())
  let heading = $state<HTMLElement>()
  let confirmDelete = $state(false)
  let finished = $state(false)

  $effect(() => {
    if (!running) return
    const timer = setInterval(() => (now = Date.now()), 10_000)
    return () => clearInterval(timer)
  })
  const minutes = $derived(Math.max(0, Math.floor(((workout.endedAt ? Date.parse(workout.endedAt) : now) - Date.parse(workout.startedAt ?? '')) / 60_000)))

  const nameOf = (exerciseId: string) => gym.exercise(exerciseId)?.name ?? 'Unbekannte Übung'

  /** Wechselt zur Übung oder mit '' zur Liste und beginnt oben. */
  async function show(id: string) {
    if (id === currentId) return
    currentId = id
    confirmDelete = false
    await tick()
    scrollTo(0, 0)
    heading?.focus({ preventScroll: true })
  }

  function edit(id: string, work: (e: Workout['exercises'][number], touch: (item: { id: string; changedAt: number }) => void) => void) {
    change(workout.id, (w, touch) => {
      const e = w.exercises.find((x) => x.id === id)
      if (e) work(e, touch)
    })
  }

  function addSet(id: string, set: Pick<WorkoutSet, 'weightG' | 'value' | 'warmup'>) {
    edit(id, (e, touch) => {
      e.done.push({ id: newId(), ...set, deleted: false, changedAt: 0 })
      touch(e.done.at(-1)!)
    })
    if (!running || set.warmup) return
    const then = afterSet(workout, id)
    rest.start(then.rest)
    void show(then.id)
  }

  const editSet = (id: string, set: WorkoutSet, values: Partial<WorkoutSet>) =>
    edit(id, (e, touch) => {
      const s = e.done.find((x) => x.id === set.id)
      if (s) touch(Object.assign(s, values))
    })

  const setCount = (id: string, by: number) => edit(id, (e, touch) => touch(Object.assign(e, { sets: Math.min(20, Math.max(1, e.sets + by)) })))

  /** Vorgaben für eine Übung, die nicht im Plan des Tages steht: wie im aktiven Programm, sonst Standard. */
  function planFor(exerciseId: string) {
    const planned = gym.activeProgram?.days.flatMap((d) => d.exercises).find((e) => e.exerciseId === exerciseId)
    const { id: _, ...plan } = planned ? $state.snapshot(planned) : { id: '', ...defaultPlan(exerciseId) }
    return { ...plan, superset: 0 }
  }

  const swap = (id: string, exerciseId: string) => edit(id, (e, touch) => touch(Object.assign(e, { ...planFor(exerciseId), superset: e.superset })))

  function add(exerciseId: string) {
    const id = newId()
    change(workout.id, (w, touch) => {
      w.exercises.push({ id, ...planFor(exerciseId), removed: false, changedAt: 0, done: [] })
      touch(w.exercises.at(-1)!)
    })
    void show(id)
  }

  function removeExercise(id: string) {
    edit(id, (e, touch) => touch(Object.assign(e, { removed: true })))
    void show('')
  }

  function reorder(id: string, by: number) {
    change(workout.id, (w, touch) => {
      const active = activeExercises(w)
      w.exercises = [...move(active, active.findIndex((e) => e.id === id), by), ...w.exercises.filter((e) => e.removed)]
      for (const e of activeExercises(w)) touch(e)
    })
  }

  const editWorkout = (values: Partial<Pick<Workout, 'note' | 'date' | 'endedAt' | 'deleted'>>) => change(workout.id, (w, touch) => touch(Object.assign(w, values)))

  function close() {
    gym.selected = ''
    scrollTo(0, 0)
  }

  function finish() {
    editWorkout({ endedAt: endTime(workout) })
    rest.stop()
    // Das Training bleibt offen und zeigt oben den Abschluss.
    finished = true
    scrollTo(0, 0)
    heading?.focus({ preventScroll: true })
    void sync()
  }

  function discard() {
    if (!confirmDelete) {
      confirmDelete = true
      return
    }
    if (running) rest.stop()
    // Danach gibt es das Training nicht mehr, also nichts mehr daraus lesen.
    editWorkout({ deleted: true })
    close()
    void sync()
  }

  function setDate(field: HTMLInputElement) {
    // Beim Tippen am Rechner entsteht leicht ein Jahr wie 0026.
    if (field.value >= '1970-01-01' && field.value <= today()) editWorkout({ date: field.value })
    else field.value = workout.date
  }
</script>

<svelte:head><title>{current ? nameOf(current.exerciseId) : workout.dayName} · gymdeck</title></svelte:head>

<div class="top">
  <button class="back" aria-label="Zurück" onclick={close}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg></button>
  <span class="pill">{workout.dayName} · {running ? `${minutes} min` : longDate(workout.date)}</span>
</div>

{#if current}
  <header>
    <p>Übung {list.indexOf(current) + 1} von {list.length}</p>
    <div class="name">
      <h1 bind:this={heading} tabindex="-1">{nameOf(current.exerciseId)}</h1>
      {#if badge}<Badge {...badge} onColor />{/if}
    </div>
    <p class="goal">{running ? 'Ziel heute' : 'Geplant'}: {goalText(current, goal, kind)}</p>
    {#if goal?.lowered}<p>Drei Trainings ohne Fortschritt: Bau mit weniger Gewicht neu auf.</p>{/if}
    {#if partners.length}<p>Supersatz mit {partners.map((e) => nameOf(e.exerciseId)).join(' und ')}</p>{/if}
    {#if current.note}<p>{current.note}</p>{/if}
  </header>

  {#if running && exercise?.settings?.length}{#key exercise.id}<Settings {exercise} />{/key}{/if}
  <Rest />
  {#key current.id}
    {const id = $derived(current.id)}
    <Sets
      workoutId={workout.id}
      item={current}
      {exercise}
      {goal}
      {last}
      onadd={(set) => addSet(id, set)}
      onedit={(set, values) => editSet(id, set, values)}
    />
  {/key}

  {#if last}
    <section class="glass last" aria-label="Letztes Mal">
      <p>Letztes Mal · {shortDate(last.date)}</p>
      <ul>
        {#each last.sets as s, i (i)}<li>{setText(s, kind)}</li>{/each}
      </ul>
    </section>
  {/if}

  {#if running && exercise && !exercise.settings?.length}{#key exercise.id}<Settings {exercise} />{/key}{/if}

  {#key current.id}<details class="glass">
    <summary>{running ? 'Nur heute ändern' : 'Ändern'}</summary>
    <div class="buttons">
      <button onclick={() => setCount(current.id, 1)}>Ein Satz mehr</button>
      <button onclick={() => setCount(current.id, -1)} disabled={current.sets <= Math.max(1, workingSets(current).length)}>Ein Satz weniger</button>
      <button onclick={() => removeExercise(current.id)}>Übung weglassen</button>
    </div>
    {#if visibleSets(current).length === 0}
      <ExerciseSelect label="Tauschen gegen" onpick={(x) => swap(current.id, x)} />
    {/if}
  </details>{/key}
{:else}
  <header>
    <h1 bind:this={heading} tabindex="-1">{workout.dayName}</h1>
    {#if workout.startedAt && !running}<p>{minutes} min</p>{/if}
  </header>
  <Rest />
  {#if !running && list.some((e) => workingSets(e).length > 0)}<Summary {workout} {finished} />{/if}
  <section class="glass card" aria-label="Übungen">
    <ul class="rows">
      {#each list as e, i (e.id)}
        {const k = $derived(gym.exercise(e.exerciseId)?.kind ?? 'weight')}
        {const mark = $derived(running && !visibleSets(e).length ? goalBadge(gym.goal(workout.id, e.id)) : undefined)}
        <li>
          <button class="exercise" onclick={() => show(e.id)}>
            <span class="name"><span>{nameOf(e.exerciseId)}</span>{#if mark}<Badge {...mark} />{/if}</span>
            <small>
              {#if visibleSets(e).length}
                {workingSets(e).map((s) => setText(s, k)).join(', ') || 'Nur aufgewärmt'}
              {:else if running}
                {goalText(e, gym.goal(workout.id, e.id), k)}
              {:else}
                Ausgelassen
              {/if}
            </small>
          </button>
          <span class={['count', { done: isDone(e) }]}>{workingSets(e).length}/{e.sets}{#if isDone(e)}<svg viewBox="0 0 24 24" role="img" aria-label="fertig"><path d="M5 12l5 5 9-10" /></svg>{/if}</span>
          {#if running}
            <button class="move" aria-label="{nameOf(e.exerciseId)} nach oben" disabled={i === 0} onclick={() => reorder(e.id, -1)}>↑</button>
          {/if}
        </li>
      {:else}
        <li>Noch keine Übung. Wähle unten die erste aus.</li>
      {/each}
    </ul>
    <ExerciseSelect label="Übung hinzufügen" onpick={add} />
  </section>
  <section class="glass card" aria-label="Angaben">
    <label>Notiz <input value={workout.note} maxlength="2000" autocomplete="off" onchange={(e) => editWorkout({ note: e.currentTarget.value.trim() })} /></label>
    <label>Datum <input type="date" value={workout.date} max={today()} required onchange={(e) => setDate(e.currentTarget)} /></label>
    <button class={{ danger: confirmDelete }} onclick={discard}>
      {confirmDelete ? 'Wirklich löschen' : running ? 'Training verwerfen' : 'Training löschen'}
    </button>
  </section>
{/if}

<nav class="glass" aria-label="Training">
  {#if current}
    <button onclick={() => show('')}>Übungen</button>
    {#if running}
      <button class="primary" onclick={() => show(next?.id ?? '')}>{next ? `Weiter: ${nameOf(next.exerciseId)}` : 'Zum Abschluss'}</button>
    {:else}
      <button class="primary" onclick={close}>Fertig</button>
    {/if}
  {:else if running}
    {#if next}<button onclick={() => show(next.id)}>Weiter</button>{/if}
    <button class="primary" disabled={!anySet} onclick={finish}>Training abschließen</button>
  {:else}
    <button class="primary" onclick={close}>Fertig</button>
  {/if}
</nav>

<style>
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .back {
    width: 44px;
    padding: 0;
  }
  svg {
    width: 20px;
    height: 20px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .pill {
    padding: 6px 12px;
    border-radius: 999px;
    background: rgb(14 18 36 / 0.6);
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  header {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 0 4px;
    color: var(--text-soft);
    font-size: 15px;
  }
  h1 {
    color: var(--text);
    font-size: 34px;
    font-weight: 400;
    letter-spacing: -0.02em;
    line-height: 1.15;
    overflow-wrap: anywhere;
    hyphens: auto;
    outline: none;
  }
  .goal {
    color: var(--accent);
    font-size: 17px;
    font-variant-numeric: tabular-nums;
  }
  /* Passt die Markierung nicht neben den Namen, steht sie als Ganzes darunter. */
  .name {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    max-width: 100%;
  }
  .name > span {
    min-width: 0;
  }
  .last {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 14px 16px;
    color: var(--text-soft);
    font-size: 14px;
  }
  .last ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .last li {
    padding: 4px 10px;
    border-radius: 999px;
    background: rgb(255 255 255 / 0.1);
    color: var(--text);
    font-variant-numeric: tabular-nums;
  }
  details {
    padding: 4px 16px;
  }
  details[open] {
    padding-bottom: 16px;
  }
  summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 44px;
    list-style: none;
    cursor: pointer;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary::after {
    content: '+';
    font-size: 24px;
    font-weight: 300;
  }
  details[open] summary::after {
    content: '−';
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 12px;
  }
  .rows > li {
    flex-wrap: nowrap;
  }
  .exercise {
    flex: 1;
    flex-direction: column;
    align-items: flex-start;
    justify-content: center;
    min-width: 0;
    padding: 4px 0;
    border: 0;
    border-radius: 8px;
    background: none;
    text-align: left;
    overflow-wrap: anywhere;
  }
  .rows > li > .count {
    flex: none;
    color: var(--text-soft);
    font-variant-numeric: tabular-nums;
  }
  .count svg {
    width: 18px;
    height: 18px;
    margin-left: 6px;
    stroke-width: 2.6;
    vertical-align: -3px;
  }
  .rows > li > .count.done {
    color: var(--cardio);
  }
  .move {
    flex: none;
    width: 44px;
    padding: 0;
  }
  nav {
    position: fixed;
    right: calc(12px + env(safe-area-inset-right));
    bottom: calc(12px + env(safe-area-inset-bottom));
    left: calc(12px + env(safe-area-inset-left));
    z-index: 1;
    display: flex;
    gap: 8px;
    max-width: 560px;
    margin: 0 auto;
    padding: 8px;
    background: rgb(14 18 36 / 0.8);
  }
  nav button {
    flex: 1;
    min-height: 52px;
    border-radius: 16px;
  }
  nav .primary {
    flex: 2;
    min-width: 0;
    line-height: 1.2;
  }
</style>
