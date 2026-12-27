<script lang="ts">
  import { onMount } from 'svelte'
  import { message } from './api'
  import { formatBytes, formatTime } from './device'
  import { authed, session, type User } from './session.svelte'

  interface System {
    version: string
    startedAt: string
    memoryBytes: number
    databaseBytes: number
    lastBackup: string | null
    backups: number
    totpAvailable: boolean
    oidc: boolean
    passwordLogin: boolean
    untrustedProxy: boolean
    yourIp: string
  }

  type Action = 'reset' | 'admin' | 'delete'

  let system = $state<System | null>(null)
  let users = $state<User[]>([])
  let error = $state('')
  let notice = $state('')
  let busy = $state(false)
  let invite = $state('')
  let password = $state('')
  /** Konto, das gerade bearbeitet wird. */
  let selected = $state('')
  let action = $state<Action>('reset')
  let fresh = $state<{ name: string; password: string } | null>(null)

  async function load() {
    ;[system, users] = await Promise.all([authed<System>('GET', '/admin/system'), authed<User[]>('GET', '/users')])
  }
  onMount(() => {
    load().catch((err: unknown) => (error = message(err)))
  })

  async function run(task: () => Promise<unknown>, done = '') {
    error = notice = ''
    busy = true
    try {
      await task()
      await load()
      notice = done
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  const createInvite = () =>
    run(async () => {
      invite = location.origin + (await authed<{ path: string }>('POST', '/invites')).path
    })
  const backup = () => run(() => authed('POST', '/admin/backup'), 'Backup angelegt.')

  function toggle(id: string) {
    selected = selected === id ? '' : id
    action = 'reset'
    password = ''
  }

  const explain: Record<Action, (u: User) => string> = {
    reset: () =>
      // Ohne Passwort-Login bleibt Pocket ID verknüpft, sonst käme man nicht mehr hinein.
      `Erzeugt ein neues Passwort, entfernt den zweiten Faktor${session.server.oidc && session.server.passwordLogin ? ' und die Verknüpfung mit Pocket ID' : ''} und meldet alle Geräte ab.`,
    admin: (u) => (u.admin ? 'Entzieht den Zugang zur Verwaltung.' : 'Erlaubt den Zugang zur Verwaltung, auch zu allen Konten.'),
    delete: () => 'Löscht das Konto mit allen Daten. Das lässt sich nicht rückgängig machen.',
  }

  function apply(event: SubmitEvent, u: User) {
    event.preventDefault()
    const secret = password.normalize('NFC')
    const done = { reset: '', admin: `Rechte von ${u.name} geändert.`, delete: `${u.name} ist gelöscht.` }[action]
    void run(async () => {
      fresh = null
      if (action === 'reset') {
        const r = await authed<{ password: string }>('POST', `/users/${u.id}/reset`, { password: secret })
        fresh = { name: u.name, password: r.password }
      } else if (action === 'admin') await authed('POST', `/users/${u.id}/admin`, { password: secret, admin: !u.admin })
      else await authed('POST', `/users/${u.id}/delete`, { password: secret })
      selected = password = ''
    }, done)
  }
</script>

<p class="error" role="alert">{error}</p>
<p class="notice" role="status" aria-label="Meldung">{notice}</p>

{#if session.user && !session.user.totp}
  <section class="glass card">
    <p><strong>Tipp:</strong> Schalte für dieses Admin-Konto in den Einstellungen den zweiten Faktor ein.</p>
  </section>
{/if}

<section class="glass card" aria-labelledby="benutzer">
  <h2 id="benutzer">Benutzer</h2>
  {#if fresh}
    <p>Neues Passwort für {fresh.name}, wird <strong>nur jetzt</strong> angezeigt:</p>
    <p class="mono">{fresh.password}</p>
  {/if}
  <ul class="rows">
    {#each users as u (u.id)}
      <li>
        <span>{u.name}<small>{u.admin ? 'Admin' : 'Benutzer'} · Zweiter Faktor {u.totp ? 'an' : 'aus'}</small></span>
        {#if u.id !== session.user?.id}
          <button onclick={() => toggle(u.id)} aria-expanded={selected === u.id}>Verwalten</button>
        {:else}
          <small>Du</small>
        {/if}
        {#if selected === u.id}
          <form onsubmit={(e) => apply(e, u)}>
            <label>
              Aktion
              <select bind:value={action}>
                <option value="reset">Zugang zurücksetzen</option>
                <option value="admin">{u.admin ? 'Admin-Rechte entziehen' : 'Zum Admin machen'}</option>
                <option value="delete">Konto löschen</option>
              </select>
              <small>{explain[action](u)}</small>
            </label>
            <label>Dein Passwort <input type="password" bind:value={password} required autocomplete="current-password" /></label>
            <button class={{ danger: action === 'delete' }} disabled={busy}>{action === 'delete' ? 'Endgültig löschen' : 'Ausführen'}</button>
          </form>
        {/if}
      </li>
    {/each}
  </ul>
  {#if invite}
    <label>Einladungslink, gilt einmal und 48 Stunden <input value={invite} readonly onfocus={(e) => e.currentTarget.select()} /></label>
  {/if}
  <button onclick={createInvite} disabled={busy}>Einladen</button>
</section>

{#if system}
  <section class="glass card" aria-labelledby="system">
    <h2 id="system">System</h2>
    <dl>
      <div><dt>Version</dt><dd>{system.version}</dd></div>
      <div><dt>Läuft seit</dt><dd>{formatTime(system.startedAt)}</dd></div>
      {#if system.memoryBytes}<div><dt>RAM</dt><dd>{formatBytes(system.memoryBytes)}</dd></div>{/if}
      <div><dt>Datenbank</dt><dd>{formatBytes(system.databaseBytes)}</dd></div>
      <div><dt>Letztes Backup</dt><dd>{system.lastBackup ? formatTime(system.lastBackup) : 'noch keines'}</dd></div>
      <div><dt>Backups</dt><dd>{system.backups}</dd></div>
    </dl>
    <button onclick={backup} disabled={busy}>Backup jetzt anlegen</button>
  </section>

  <section class="glass card" aria-labelledby="sicherheit">
    <h2 id="sicherheit">Sicherheit</h2>
    <dl>
      <div><dt>Deine IP</dt><dd>{system.yourIp}</dd></div>
      <div><dt>Zweiter Faktor</dt><dd>{system.totpAvailable ? 'verfügbar' : 'GYMDECK_SECRET_KEY fehlt'}</dd></div>
      <div><dt>Passwort-Login</dt><dd>{system.passwordLogin ? 'an' : 'aus'}</dd></div>
      <div><dt>Pocket ID</dt><dd>{system.oidc ? 'eingerichtet' : 'nicht eingerichtet'}</dd></div>
    </dl>
    {#if system.untrustedProxy}
      <p class="warning">
        <strong>Achtung:</strong> Die Anfrage kommt über einen Proxy, dem gymdeck nicht vertraut. Trage <code>{system.yourIp}</code> als
        <code>TRUSTED_PROXIES</code> in der .env ein. Sonst bremsen Fehlversuche von Fremden auch dich.
      </p>
    {/if}
  </section>
{/if}

<style>
  li form {
    flex-basis: 100%;
  }
  dl {
    width: 100%;
    margin: 0;
  }
  dl div {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 8px 0;
  }
  dl div + div {
    border-top: 1px solid var(--glass-border);
  }
  dt {
    color: var(--text-soft);
  }
  dd {
    margin: 0;
    text-align: right;
    overflow-wrap: anywhere;
    font-variant-numeric: tabular-nums;
  }
  .warning {
    color: var(--hint);
  }
</style>
