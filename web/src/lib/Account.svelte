<script lang="ts">
  import { onMount } from 'svelte'
  import { message } from './api'
  import { deviceName, formatTime } from './device'
  import { takePocketIdResult } from './pocketid'
  import { authed, refresh, session, signOut, type User } from './session.svelte'

  interface Device {
    id: string
    current: boolean
    lastSeenAt: string
    userAgent: string
    ip: string
  }

  let devices = $state<Device[]>([])
  let users = $state<User[]>([])
  const returned = takePocketIdResult()
  let error = $state(returned && !returned.ok ? returned.text : '')
  let notice = $state(returned?.ok ? returned.text : '')
  let busy = $state(false)

  let password = $state({ current: '', next: '', repeat: '' })
  let totp = $state<{ password: string; code: string; secret: string; uri: string; recovery: string[] }>({
    password: '',
    code: '',
    secret: '',
    uri: '',
    recovery: [],
  })
  let invite = $state('')
  /** Konto, das beim zweiten Tippen gelöscht wird. */
  let confirmDelete = $state('')

  const normal = (s: string) => s.normalize('NFC')

  /** Führt eine Aktion aus und zeigt Fehler oder Erfolg an einer Stelle. */
  async function run(action: () => Promise<unknown>, done = '') {
    error = notice = ''
    busy = true
    try {
      await action()
      notice = done
    } catch (err) {
      error = message(err)
    } finally {
      busy = false
    }
  }

  async function load() {
    devices = await authed<Device[]>('GET', '/sessions')
    if (session.user?.admin) users = await authed<User[]>('GET', '/users')
  }
  onMount(() => {
    load().catch((err: unknown) => (error = message(err)))
  })

  function submit(action: () => Promise<unknown>, done = '') {
    return (event: SubmitEvent) => {
      event.preventDefault()
      void run(action, done)
    }
  }

  const changePassword = submit(async () => {
    if (password.next !== password.repeat) {
      throwText('Die neuen Passwörter sind verschieden')
    }
    await authed('POST', '/account/password', { current: normal(password.current), next: normal(password.next) })
    password = { current: '', next: '', repeat: '' }
    await load()
  }, 'Passwort geändert. Alle anderen Geräte sind abgemeldet.')

  const startTotp = submit(async () => {
    const r = await authed<{ secret: string; uri: string }>('POST', '/account/totp', { password: normal(totp.password) })
    totp = { ...totp, ...r, password: '', recovery: [] }
  })
  const confirmTotp = submit(async () => {
    const r = await authed<{ recoveryCodes: string[] }>('POST', '/account/totp/confirm', { code: totp.code })
    totp = { password: '', code: '', secret: '', uri: '', recovery: r.recoveryCodes }
    await refresh()
  }, 'Der zweite Faktor ist aktiv.')
  const disableTotp = submit(async () => {
    await authed('POST', '/account/totp/disable', { password: normal(totp.password) })
    totp = { password: '', code: '', secret: '', uri: '', recovery: [] }
    await refresh()
  }, 'Der zweite Faktor ist ausgeschaltet.')

  let pocketPassword = $state('')
  const linkPocketId = submit(async () => {
    const r = await authed<{ redirect: string }>('POST', '/account/oidc', { password: normal(pocketPassword) })
    location.assign(r.redirect)
  })
  const unlinkPocketId = submit(async () => {
    await authed('POST', '/account/oidc/unlink', { password: normal(pocketPassword) })
    pocketPassword = ''
    await refresh()
  }, 'Die Verknüpfung mit Pocket ID ist entfernt.')

  const endDevice = (id: string) =>
    run(async () => {
      await authed('DELETE', `/sessions/${id}`)
      await load()
    }, 'Gerät abgemeldet.')
  const endOthers = () =>
    run(async () => {
      await authed('DELETE', '/sessions')
      await load()
    }, 'Alle anderen Geräte sind abgemeldet.')

  const createInvite = () =>
    run(async () => {
      invite = location.origin + (await authed<{ path: string }>('POST', '/invites')).path
    })
  function removeUser(id: string) {
    if (confirmDelete !== id) {
      confirmDelete = id
      return
    }
    confirmDelete = ''
    void run(async () => {
      await authed('DELETE', `/users/${id}`)
      await load()
    }, 'Konto gelöscht.')
  }
</script>

<script lang="ts" module>
  import { ApiError } from './api'

  function throwText(text: string): never {
    throw new ApiError(422, text)
  }
</script>

<p class="error" role="alert">{error}</p>
<p class="notice" role="status" aria-label="Meldung">{notice}</p>

<section class="glass" aria-labelledby="konto">
  <h2 id="konto">Konto</h2>
  <p>Angemeldet als <strong>{session.user?.name}</strong></p>
  <button onclick={() => run(signOut)} disabled={busy}>Abmelden</button>
</section>

<section class="glass" aria-labelledby="faktor">
  <h2 id="faktor">Zweiter Faktor</h2>
  {#if totp.recovery.length}
    <p>Bewahre diese Wiederherstellungscodes sicher auf. Jeder gilt einmal und sie werden <strong>nur jetzt</strong> angezeigt.</p>
    <ul class="codes">
      {#each totp.recovery as code (code)}<li>{code}</li>{/each}
    </ul>
    <button onclick={() => (totp.recovery = [])}>Ich habe sie gesichert</button>
  {:else if session.user?.totp}
    <p>Aktiv. Beim Anmelden wird zusätzlich ein Code aus deiner Authenticator-App abgefragt.</p>
    <form onsubmit={disableTotp}>
      <label>Passwort <input type="password" bind:value={totp.password} required autocomplete="current-password" /></label>
      <button disabled={busy}>Ausschalten</button>
    </form>
  {:else if totp.secret}
    <p>Öffne den Link auf dem Gerät mit deiner Authenticator-App oder gib den Schlüssel dort von Hand ein.</p>
    <a class="button" href={totp.uri}>In Authenticator-App öffnen</a>
    <p class="secret">{totp.secret.replace(/(.{4})(?=.)/g, '$1 ')}</p>
    <form onsubmit={confirmTotp}>
      <label>
        Code aus der App
        <input bind:value={totp.code} required inputmode="numeric" autocomplete="one-time-code" />
      </label>
      <button class="primary" disabled={busy}>Einschalten</button>
    </form>
  {:else if session.server.totpAvailable}
    <p>Empfohlen: Schützt dein Konto auch dann, wenn jemand dein Passwort kennt.</p>
    <form onsubmit={startTotp}>
      <label>Passwort <input type="password" bind:value={totp.password} required autocomplete="current-password" /></label>
      <button class="primary" disabled={busy}>Einrichten</button>
    </form>
  {:else}
    <p>Nicht verfügbar: Auf dem Server fehlt <code>GYMDECK_SECRET_KEY</code>.</p>
  {/if}
</section>

{#if session.server.oidc}
  <section class="glass" aria-labelledby="pocketid">
    <h2 id="pocketid">Pocket ID</h2>
    <p>{session.server.oidcLinked ? 'Verknüpft. Du kannst dich mit Pocket ID anmelden.' : 'Verknüpfe dein Konto, um dich mit Pocket ID anzumelden.'}</p>
    <form onsubmit={session.server.oidcLinked ? unlinkPocketId : linkPocketId}>
      <label>Passwort <input type="password" bind:value={pocketPassword} required autocomplete="current-password" /></label>
      <button disabled={busy}>{session.server.oidcLinked ? 'Verknüpfung entfernen' : 'Pocket ID verknüpfen'}</button>
    </form>
  </section>
{/if}

<section class="glass" aria-labelledby="passwort">
  <h2 id="passwort">Passwort ändern</h2>
  <form onsubmit={changePassword}>
    <input type="text" value={session.user?.name} autocomplete="username" hidden readonly />
    <label>Aktuelles Passwort <input type="password" bind:value={password.current} required autocomplete="current-password" /></label>
    <label>
      Neues Passwort
      <input type="password" bind:value={password.next} required minlength="12" autocomplete="new-password" />
      <small>Mindestens 12 Zeichen</small>
    </label>
    <label>Neues Passwort wiederholen <input type="password" bind:value={password.repeat} required autocomplete="new-password" /></label>
    <button disabled={busy}>Ändern</button>
  </form>
</section>

<section class="glass" aria-labelledby="geraete">
  <h2 id="geraete">Geräte</h2>
  <ul>
    {#each devices as d (d.id)}
      <li>
        <span>{deviceName(d.userAgent)}<small>{d.current ? 'Dieses Gerät' : `Zuletzt ${formatTime(d.lastSeenAt)}`} · {d.ip}</small></span>
        {#if !d.current}<button onclick={() => endDevice(d.id)} disabled={busy}>Abmelden</button>{/if}
      </li>
    {/each}
  </ul>
  {#if devices.length > 1}<button onclick={endOthers} disabled={busy}>Alle anderen abmelden</button>{/if}
</section>

{#if session.user?.admin}
  <section class="glass" aria-labelledby="benutzer">
    <h2 id="benutzer">Benutzer</h2>
    <ul>
      {#each users as u (u.id)}
        <li>
          <span>{u.name}<small>{u.admin ? 'Admin' : 'Benutzer'} · Zweiter Faktor {u.totp ? 'an' : 'aus'}</small></span>
          {#if u.id !== session.user.id}
            <button class={{ danger: confirmDelete === u.id }} onclick={() => removeUser(u.id)} disabled={busy}>
              {confirmDelete === u.id ? 'Mit allen Daten löschen?' : 'Löschen'}
            </button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if invite}
      <label>Einladungslink, gilt einmal und 48 Stunden <input value={invite} readonly onfocus={(e) => e.currentTarget.select()} /></label>
    {/if}
    <button onclick={createInvite} disabled={busy}>Einladen</button>
  </section>
{/if}

<style>
  section {
    padding: 22px 24px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
  }
  section > :global(form),
  section > label,
  ul {
    width: 100%;
  }
  h2 {
    font-size: 20px;
    font-weight: 500;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 0;
  }
  li + li {
    border-top: 1px solid var(--glass-border);
  }
  li span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  li small {
    display: block;
  }
  .codes {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  }
  .codes li {
    border: 0;
    padding: 4px 0;
  }
  .codes,
  .secret {
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
    user-select: all;
  }
</style>
