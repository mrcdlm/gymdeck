<script lang="ts">
  import { ApiError, message } from './api'
  import { longDate } from './format'
  import { gym, sync } from './gym.svelte'
  import { authed, refresh } from './session.svelte'
  import { count, fileName, groups, type Preview, select } from './transfer'

  let error = $state('')
  let notice = $state('')
  let busy = $state(false)
  /** Datei zum Weitergeben. iOS öffnet das Teilen-Menü nur direkt nach einem Tipp, deshalb ein zweiter Schritt. */
  let ready = $state.raw<File | null>(null)

  let file = $state.raw<File | null>(null)
  let input = $state<HTMLInputElement>()
  let preview = $state<Preview | null>(null)
  let mapping = $state<Record<string, string>>({})
  let chosen = $state.raw<ReadonlySet<string>>(new Set())
  let programs = $state(true)

  const exercises = $derived(gym.overview?.exercises ?? [])
  const same = $derived(preview?.workouts.filter((w) => w.status === 'same').length ?? 0)
  const newPrograms = $derived(preview?.programs.filter((p) => p.status === 'new').map((p) => p.name) ?? [])
  const extras = $derived(newPrograms.length + (preview?.exercises.length ?? 0) > 0)
  const nothing = $derived(chosen.size === 0 && !(extras && programs))

  async function run(task: () => Promise<unknown>) {
    error = notice = ''
    busy = true
    try {
      await task()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  const canShare = (f: File) => typeof navigator.canShare === 'function' && navigator.canShare({ files: [f] })

  const download = (path: string) =>
    run(async () => {
      ready = null
      // Was nur auf diesem Gerät liegt, soll mit in die Datei.
      if (gym.waiting) await sync(false)
      let response: Response
      try {
        response = await fetch(`/api/export/${path}`, { signal: AbortSignal.timeout(60_000) })
      } catch {
        throw new ApiError(0, 'Der Server ist nicht erreichbar.')
      }
      if (response.status === 401) await refresh()
      if (!response.ok) throw new ApiError(response.status, 'Der Export hat nicht geklappt')
      const name = fileName(response.headers.get('Content-Disposition'), path)
      const made = new File([await response.blob()], name, { type: path.endsWith('.csv') ? 'text/csv' : 'application/json' })
      if (gym.waiting) notice = 'Achtung: Ein Training auf diesem Gerät ist noch nicht übertragen und fehlt in der Datei.'
      // Nur Geräte mit Touch: Am Rechner ist ein normaler Download üblich.
      if (matchMedia('(pointer: coarse)').matches && canShare(made)) ready = made
      else save(made)
    })

  function save(f: File) {
    const url = URL.createObjectURL(f)
    const link = document.createElement('a')
    link.href = url
    link.download = f.name
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  }

  async function share(f: File) {
    try {
      await navigator.share({ files: [f] })
      ready = null
    } catch (err) {
      // Abbrechen ist kein Fehler.
      if (!(err instanceof DOMException && err.name === 'AbortError')) save(f)
    }
  }

  function form(options: object) {
    const f = new FormData()
    f.append('options', JSON.stringify(options))
    f.append('file', file!)
    return f
  }

  async function look() {
    const next = await authed<Preview>('POST', '/import/preview', form({ mapping }))
    chosen = select(next.workouts, preview?.workouts ?? [], chosen)
    for (const u of next.unknown) mapping[u.name] ??= u.suggestion
    preview = next
  }

  function reset() {
    file = preview = null
    mapping = {}
    chosen = new Set()
    programs = true
    if (input) input.value = ''
  }

  const open = () =>
    run(async () => {
      const picked = input?.files?.[0]
      if (!picked) return
      reset()
      // Gleich lesen: iOS gibt eine Datei aus der Cloud später evtl. nicht mehr her.
      file = new File([await picked.arrayBuffer()], picked.name)
      await look()
    })

  function assign(name: string, id: string) {
    mapping[name] = id
    void run(look)
  }

  function toggle(ids: string[], on: boolean) {
    const next = new Set(chosen)
    for (const id of ids) {
      if (on) next.add(id)
      else next.delete(id)
    }
    chosen = next
  }

  const apply = () =>
    run(async () => {
      const workouts = Object.fromEntries(preview!.workouts.filter((w) => chosen.has(w.id)).map((w) => [w.id, w.status]))
      try {
        const done = await authed<{ workouts: number; programs: number; exercises: number }>('POST', '/import', form({ mapping, programs: extras && programs, workouts }))
        reset()
        notice = `Übernommen: ${[
          count(done.workouts, 'Training', 'Trainings'),
          done.exercises ? count(done.exercises, 'Übung', 'Übungen') : '',
          done.programs ? count(done.programs, 'Programm', 'Programme') : '',
        ]
          .filter(Boolean)
          .join(', ')}.`
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) await look()
        throw err
      }
      await sync()
    })
</script>

<p class="error" role="alert">{error}</p>
<p class="notice" role="status" aria-label="Meldung">{notice}</p>

<section class="glass card" aria-labelledby="export">
  <h2 id="export">Export</h2>
  <p>Die JSON-Datei enthält alle Übungen, Pläne und Trainings und lässt sich hier wieder einlesen. Die CSV-Datei ist für Excel.</p>
  <div class="buttons">
    <button onclick={() => download('gymdeck.json')} disabled={busy}>Alles als JSON</button>
    <button onclick={() => download('workouts.csv')} disabled={busy}>Trainings als CSV</button>
  </div>
  {#if ready}
    {const made = $derived(ready)}
    <button class="primary" onclick={() => share(made)}>{made.name} sichern</button>
  {/if}
</section>

<section class="glass card" aria-labelledby="import">
  <h2 id="import">Import</h2>
  <p>Wähle eine JSON- oder CSV-Datei. Vor dem Übernehmen siehst du genau, was passiert.</p>
  <label>
    Datei
    <input type="file" accept=".json,.csv,application/json,text/csv" bind:this={input} onchange={open} disabled={busy} />
  </label>
  {#if busy}<p role="status">Moment …</p>{/if}
</section>

{#if preview}
  {#if preview.problems.length}
    <section class="glass card" aria-labelledby="fehler">
      <h2 id="fehler">Fehler in der Datei</h2>
      <p>Es wurde nichts übernommen. Korrigiere die Datei und wähle sie noch einmal.</p>
      <ul class="rows">
        {#each preview.problems as p, i (i)}
          <li><span>{p.text}{#if p.line}<small>Zeile {p.line}</small>{/if}</span></li>
        {/each}
      </ul>
    </section>
  {/if}

  {#if preview.unknown.length}
    <section class="glass card" aria-labelledby="unbekannt">
      <h2 id="unbekannt">Unbekannte Übungen</h2>
      <p>Diese Namen kennt gymdeck nicht. Ordne sie einer Übung zu oder lege sie neu an.</p>
      {#each preview.unknown as u (u.name)}
        <label>
          {u.name}
          <select value={mapping[u.name] ?? ''} onchange={(e) => assign(u.name, e.currentTarget.value)} disabled={busy}>
            <option value="">Neu anlegen</option>
            {#each exercises as e (e.id)}<option value={e.id}>{e.name}{e.archived ? ' (ausgeblendet)' : ''}</option>{/each}
          </select>
          <small>In {count(u.workouts, 'Training', 'Trainings')}</small>
        </label>
      {/each}
    </section>
  {/if}

  {#if !preview.problems.length}
    <section class="glass card" aria-labelledby="vorschau">
      <h2 id="vorschau">Vorschau</h2>
      {#each preview.notes as note, i (i)}<p class="hint">{note}</p>{/each}
      {#if extras}
        <label class="check">
          <input type="checkbox" bind:checked={programs} />
          <span>
            Übungen und Pläne aus der Datei anlegen
            <small>{[...newPrograms, ...preview.exercises].join(', ')}</small>
          </span>
        </label>
      {/if}
      {#each groups(preview.workouts) as g (g.title)}
        {const all = $derived(g.workouts.every((w) => chosen.has(w.id)))}
        <div class="group" role="group" aria-label={g.title}>
          <label class="check">
            <input
              type="checkbox"
              checked={all}
              indeterminate={!all && g.workouts.some((w) => chosen.has(w.id))}
              onchange={(e) =>
                toggle(
                  g.workouts.map((w) => w.id),
                  e.currentTarget.checked,
                )}
            />
            <span><strong>{g.title}</strong><small>{count(g.workouts.length, 'Training', 'Trainings')}</small></span>
          </label>
          {#if g.hint}<p class="hint">{g.hint}</p>{/if}
          <details open={g.workouts.length <= 10}>
            <summary>Einzeln ansehen</summary>
            {#each g.workouts as w (w.id)}
              <label class="check">
                <input type="checkbox" checked={chosen.has(w.id)} onchange={(e) => toggle([w.id], e.currentTarget.checked)} />
                <span>{longDate(w.date)}<small>{w.name} · {count(w.exercises, 'Übung', 'Übungen')}, {count(w.sets, 'Satz', 'Sätze')}</small></span>
              </label>
            {/each}
          </details>
        </div>
      {/each}
      {#if same}<p>{count(same, 'Training ist', 'Trainings sind')} schon vorhanden und {same === 1 ? 'bleibt' : 'bleiben'}, wie {same === 1 ? 'es ist' : 'sie sind'}.</p>{/if}
      <div class="buttons">
        <button class="primary" onclick={apply} disabled={busy || nothing}>{nothing ? 'Nichts zu übernehmen' : chosen.size ? `${count(chosen.size, 'Training', 'Trainings')} übernehmen` : 'Übernehmen'}</button>
        <button onclick={reset} disabled={busy}>Abbrechen</button>
      </div>
    </section>
  {/if}
{/if}

<style>
  input[type='file']::file-selector-button {
    margin-right: 10px;
    padding: 4px 12px;
    border: 1px solid rgb(255 255 255 / 0.3);
    border-radius: 999px;
    background: none;
    color: inherit;
    font: inherit;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .check {
    flex-direction: row;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 44px;
    color: var(--text);
    font-size: 16px;
  }
  .check span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .check small {
    display: block;
  }
  .group {
    width: 100%;
    padding-top: 10px;
    border-top: 1px solid var(--glass-border);
  }
  .hint {
    color: var(--hint);
    font-size: 14px;
  }
  summary {
    display: flex;
    align-items: center;
    min-height: 44px;
    color: var(--accent);
    cursor: pointer;
  }
</style>
