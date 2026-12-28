<script lang="ts">
  import { ApiError, message } from './api'
  import { addMonths } from './dates'
  import { longDate, today } from './format'
  import { gym, sync } from './gym.svelte'
  import { type Health, healthFile, isZip, readHealth, readRoutes, type Routes, skippedText } from './health'
  import { authed, refresh } from './session.svelte'
  import { count, countEntries, doneText, entryText, fileName, groups, type Preview, select } from './transfer'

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

  /** Export aus Apple Health. Er bleibt auf dem Gerät, file enthält nur den Teil für gymdeck. */
  let health = $state.raw<Health | null>(null)
  let zip: File | null = null
  /** Schon gelesene Strecken. Ein anderer Tag liest nur dazu, was fehlt. */
  let routes: Routes = new Map()
  /** Übernommen wird ab diesem Tag. */
  let from = $state('')
  let percent = $state<number | null>(null)

  const exercises = $derived(gym.overview?.exercises ?? [])
  const same = $derived(preview?.entries.filter((e) => e.status === 'same') ?? [])
  const picked = $derived(preview?.entries.filter((e) => chosen.has(e.key)) ?? [])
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
      if (gym.waiting) notice = 'Achtung: Auf diesem Gerät ist noch nicht alles übertragen. Das fehlt in der Datei.'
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
    chosen = select(next.entries, preview?.entries ?? [], chosen)
    for (const u of next.unknown) mapping[u.name] ??= u.suggestion
    preview = next
  }

  function reset() {
    file = preview = health = zip = null
    routes = new Map()
    mapping = {}
    chosen = new Set()
    programs = true
    if (input) input.value = ''
  }

  const open = () =>
    run(async () => {
      const source = input?.files?.[0]
      if (!source) return
      reset()
      if (await isZip(source)) {
        percent = 0
        try {
          health = await readHealth(source, (share) => (percent = Math.floor(share * 100)))
          zip = source
        } finally {
          percent = null
        }
        from = `${addMonths(today().slice(0, 7), -3)}-01`
        await lookAtHealth()
        return
      }
      // Gleich lesen: iOS gibt eine Datei aus der Cloud später evtl. nicht mehr her.
      file = new File([await source.arrayBuffer()], source.name)
      await look()
    })

  async function lookAtHealth() {
    try {
      await readRoutes(zip!, health!, from, routes, (share) => (percent = Math.floor(share * 100)))
    } finally {
      percent = null
    }
    file = new File([healthFile(health!, from, routes)], 'apple-health.json')
    await look()
  }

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
      const entries = Object.fromEntries(picked.map((e) => [e.key, e.status]))
      try {
        const done = await authed<Parameters<typeof doneText>[0]>('POST', '/import', form({ mapping, programs: extras && programs, entries }))
        reset()
        notice = `Übernommen: ${doneText(done)}.`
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
  <p>Die JSON-Datei enthält alles: Übungen, Pläne, Trainings, Ausdauer und Gewicht. Sie lässt sich hier wieder einlesen. Die CSV-Dateien sind für Excel.</p>
  <div class="buttons">
    <button onclick={() => download('gymdeck.json')} disabled={busy}>Alles als JSON</button>
    <button onclick={() => download('workouts.csv')} disabled={busy}>Trainings als CSV</button>
    <button onclick={() => download('cardio.csv')} disabled={busy}>Ausdauer als CSV</button>
    <button onclick={() => download('body_weight.csv')} disabled={busy}>Gewicht als CSV</button>
  </div>
  {#if ready}
    {const made = $derived(ready)}
    <button class="primary" onclick={() => share(made)}>{made.name} sichern</button>
  {/if}
</section>

<section class="glass card" aria-labelledby="import">
  <h2 id="import">Import</h2>
  <p>Wähle eine JSON- oder CSV-Datei oder den Export aus Apple Health (ZIP). Vor dem Übernehmen siehst du genau, was passiert.</p>
  <label>
    Datei
    <input type="file" accept=".json,.csv,.zip,application/json,text/csv,application/zip" bind:this={input} onchange={open} disabled={busy} />
  </label>
  {#if percent !== null}
    <progress max="100" value={percent} aria-label="Export wird gelesen"></progress>
    <p>Der Export wird auf diesem Gerät gelesen: {percent} %. Lass gymdeck so lange geöffnet.</p>
  {:else if busy}<p role="status">Moment …</p>{/if}
  <details>
    <summary>So exportierst du aus Apple Health</summary>
    <ol>
      <li>Öffne am iPhone die App Health und tippe oben rechts auf dein Profilbild.</li>
      <li>Tippe ganz unten auf „Alle Gesundheitsdaten exportieren“. Das kann ein paar Minuten dauern.</li>
      <li>Wähle „In Dateien sichern“ und danach hier die ZIP-Datei aus.</li>
      <li>Lösche die ZIP-Datei anschließend wieder, sie enthält alle deine Gesundheitsdaten.</li>
    </ol>
    <p>gymdeck liest die Datei nur auf deinem Gerät. Übertragen werden nur die Ausdauer-Workouts und deren aufgezeichnete Strecken.</p>
  </details>
</section>

{#if health}
  <section class="glass card" aria-labelledby="health">
    <h2 id="health">Apple Health</h2>
    <label>
      Übernehmen ab
      <input type="date" bind:value={from} max={today()} required disabled={busy} onchange={() => from && run(lookAtHealth)} />
    </label>
    {#if preview && !preview.entries.length && !preview.problems.length}<p>Ab diesem Tag gibt es keine Ausdauer-Workouts.</p>{/if}
    {#if skippedText(health, from).length}
      <p>Nicht übernommen werden:</p>
      <ul class="rows">
        {#each skippedText(health, from) as text (text)}<li><span>{text}</span></li>{/each}
      </ul>
    {/if}
  </section>
{/if}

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

  {#if !preview.problems.length && !(health && !preview.entries.length)}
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
      {#each groups(preview.entries) as g (g.title)}
        {const all = $derived(g.entries.every((e) => chosen.has(e.key)))}
        <div class="group" role="group" aria-label={g.title}>
          <label class="check">
            <input
              type="checkbox"
              checked={all}
              indeterminate={!all && g.entries.some((e) => chosen.has(e.key))}
              onchange={(e) =>
                toggle(
                  g.entries.map((e) => e.key),
                  e.currentTarget.checked,
                )}
            />
            <span><strong>{g.title}</strong><small>{countEntries(g.entries)}</small></span>
          </label>
          {#if g.hint}<p class="hint">{g.hint}</p>{/if}
          <details open={g.entries.length <= 10}>
            <summary>Einzeln ansehen</summary>
            {#each g.entries as w (w.key)}
              <label class="check">
                <input type="checkbox" checked={chosen.has(w.key)} onchange={(e) => toggle([w.key], e.currentTarget.checked)} />
                <span>{longDate(w.date)}<small>{entryText(w)}</small></span>
              </label>
            {/each}
          </details>
        </div>
      {/each}
      {#if same.length}<p>{countEntries(same)} {same.length === 1 ? 'ist schon vorhanden und bleibt unverändert' : 'sind schon vorhanden und bleiben unverändert'}.</p>{/if}
      <div class="buttons">
        <button class="primary" onclick={apply} disabled={busy || nothing}>{nothing ? 'Nichts zu übernehmen' : chosen.size ? `${countEntries(picked)} übernehmen` : 'Übernehmen'}</button>
        <button onclick={reset} disabled={busy}>Abbrechen</button>
      </div>
    </section>
  {/if}
{/if}

<style>
  progress {
    width: 100%;
    accent-color: var(--accent);
  }
  details {
    width: 100%;
  }
  ol {
    display: grid;
    gap: 8px;
    margin: 0 0 12px;
    padding-left: 22px;
  }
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
