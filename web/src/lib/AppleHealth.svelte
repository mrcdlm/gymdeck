<script lang="ts">
  import { message } from './api'
  import { types } from './cardio'
  import { formatTime } from './device'
  import { navigate } from './router.svelte'
  import { authed } from './session.svelte'

  interface Token {
    id: string
    name: string
    createdAt: string
    lastUsedAt: string | null
  }

  const address = `${location.origin}/api/ingest/cardio`

  let tokens = $state.raw<Token[] | null>(null)
  let name = $state('iPhone')
  /** Der neue Schlüssel, nur bis man die Seite verlässt. */
  let fresh = $state('')
  let confirm = $state('')
  let copied = $state('')
  let error = $state('')
  let busy = $state(false)

  async function run(task: () => Promise<unknown>) {
    error = ''
    busy = true
    try {
      await task()
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  const load = async () => (tokens = await authed<Token[]>('GET', '/tokens'))
  void run(load)

  function create(event: SubmitEvent) {
    event.preventDefault()
    void run(async () => {
      fresh = (await authed<{ token: string }>('POST', '/tokens', { name })).token
      await load()
    })
  }

  function remove(id: string) {
    if (confirm !== id) {
      confirm = id
      return
    }
    void run(async () => {
      await authed('DELETE', `/tokens/${id}`)
      confirm = fresh = ''
      await load()
    })
  }

  async function copy(what: string, text: string) {
    try {
      await navigator.clipboard.writeText(text)
      copied = what
    } catch {
      copied = ''
      error = 'Kopieren geht hier nicht. Markiere den Text und kopiere ihn von Hand.'
    }
  }
</script>

{#snippet value(what: string, text: string)}
  <div class="copy">
    <span>{what}<strong class="mono">{text}</strong></span>
    <button onclick={() => copy(what, text)} aria-label="{what} kopieren">{copied === what ? 'Kopiert' : 'Kopieren'}</button>
  </div>
{/snippet}

<p class="error" role="alert">{error}</p>

<section class="glass card" aria-labelledby="schluessel">
  <h2 id="schluessel">Automatisch senden</h2>
  <p>Ein Kurzbefehl auf dem iPhone schickt deine Ausdauer-Workouts von der Apple Watch an gymdeck. Dafür braucht er die Adresse und einen Schlüssel. Der Schlüssel darf nur Workouts abliefern und nichts lesen.</p>
  {#if tokens?.length}
    <ul class="rows">
      {#each tokens as t (t.id)}
        <li>
          <span>{t.name}<small>{t.lastUsedAt ? `Zuletzt empfangen: ${formatTime(t.lastUsedAt)}` : 'Noch nichts empfangen'}</small></span>
          <button class={{ danger: confirm === t.id }} onclick={() => remove(t.id)} disabled={busy} aria-label="Schlüssel {t.name} löschen">{confirm === t.id ? 'Wirklich löschen' : 'Löschen'}</button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if fresh}
    {@render value('Adresse', address)}
    {@render value('Schlüssel', fresh)}
    <p class="hint">Der Schlüssel ist nur jetzt sichtbar. Füge ihn gleich in den Kurzbefehl ein.</p>
  {:else if tokens}
    <form onsubmit={create} aria-label="Neuer Schlüssel">
      <label>Name des Geräts <input bind:value={name} required maxlength="40" autocomplete="off" /></label>
      <button class={{ primary: !tokens.length }} disabled={busy}>Schlüssel erzeugen</button>
    </form>
  {/if}
</section>

<section class="glass fold" aria-labelledby="kurzbefehl">
  <details>
    <summary><h2 id="kurzbefehl">Kurzbefehl einrichten</h2></summary>
    <div class="card">
      <p>Das machst du einmal in Apples App Kurzbefehle. Je nach iOS-Version heißen einzelne Aktionen etwas anders.</p>
      <h3>1. Beginn merken</h3>
      <p>Automation → Neu → Apple Watch-Training: beliebiges Training, „wird gestartet“, „Sofort ausführen“.</p>
      <ol>
        <li>„Datum formatieren“: aktuelles Datum, Format ISO 8601 mit Uhrzeit</li>
        <li>„Datei sichern“: als <code>gymdeck-start.txt</code>, nicht nach dem Ort fragen, überschreiben</li>
      </ol>
      <h3>2. Ende merken</h3>
      <p>Je Sportart eine Automation: Apple Watch-Training, z. B. Laufen, „wird beendet“, „Sofort ausführen“.</p>
      <ol>
        <li>„Datei abrufen“: <code>gymdeck-start.txt</code></li>
        <li>„Datum formatieren“ wie oben</li>
        <li>„An Textdatei anhängen“: <code>gymdeck-offen.txt</code>, neue Zeile, Text <code>Laufen;[Datei];[Datum]</code></li>
      </ol>
      <p>Als Art gehen {Object.values(types).slice(0, -1).join(', ')}. Alles andere, z. B. Tennis, wird „Sonstige“.</p>
      <h3>3. Senden</h3>
      <p>Neuer Kurzbefehl „gymdeck senden“:</p>
      <ol>
        <li>„Datei abrufen“: <code>gymdeck-offen.txt</code>, danach „Text teilen“ nach neuen Zeilen</li>
        <li>„Mit jedem wiederholen“, darin „Text teilen“ am Zeichen <code>;</code>. Teil 1 ist die Art, Teil 2 der Beginn, Teil 3 das Ende.</li>
        <li>„Health-Messungen suchen“: Herzfrequenz, Startdatum zwischen Beginn und Ende. Danach „Statistik berechnen“: Durchschnitt und noch einmal Maximum.</li>
        <li>„Health-Messungen suchen“: Geh- und Laufstrecke (beim Rad: Radfahrstrecke) im selben Zeitraum, Quelle ist die Uhr. Danach „Statistik berechnen“: Summe.</li>
        <li>„Inhalte von URL abrufen“: die Adresse von oben, Methode POST, Header <code>Authorization</code> mit <code>Bearer</code>, Leerzeichen und Schlüssel, Haupttext JSON mit den Textfeldern <code>type</code>, <code>start</code>, <code>end</code>, <code>distance_km</code>, <code>avg_hr</code>, <code>max_hr</code></li>
        <li>„Wenn“ das Ergebnis nicht <code>created</code> enthält: „Ergebnis anzeigen“ und „Kurzbefehl stoppen“. So geht nichts verloren.</li>
        <li>Nach dem Wiederholen: „Datei löschen“ <code>gymdeck-offen.txt</code>, ohne Bestätigung</li>
      </ol>
      <h3>4. Von selbst senden</h3>
      <p>Automation → Neu → App: Wähle eine App, die du täglich öffnest, z. B. Fitness. Bei „Sofort ausführen“ startest du „gymdeck senden“. So ist das iPhone sicher entsperrt, denn gesperrt gibt es keine Gesundheitsdaten.</p>
      <p>Mehrmals senden schadet nicht: gymdeck legt nichts doppelt an und ergänzt nur, was fehlt.</p>
    </div>
  </details>
</section>

<section class="glass card" aria-labelledby="nachholen">
  <h2 id="nachholen">Nachholen</h2>
  <p>Ältere Workouts kommen mit dem Export aus der App Health auf einmal herein.</p>
  <a class="button" href="/daten" onclick={navigate}>Zum Import</a>
</section>

<style>
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
    width: 100%;
  }
  .copy span {
    flex: 1 1 200px;
    min-width: 0;
    font-size: 14px;
  }
  .copy strong {
    display: block;
    color: var(--text);
    font-size: 16px;
    font-weight: 400;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .hint {
    color: var(--hint);
    font-size: 14px;
  }
  h3 {
    margin: 8px 0 0;
    color: var(--text);
    font-size: 16px;
    font-weight: 500;
  }
  ol {
    display: grid;
    gap: 8px;
    margin: 0;
    padding-left: 22px;
  }
  code {
    overflow-wrap: anywhere;
  }
</style>
