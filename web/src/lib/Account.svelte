<script lang="ts">
  import { onMount } from 'svelte'
  import { message } from './api'
  import { deviceName, formatTime } from './device'
  import { forget, gym, sync } from './gym.svelte'
  import { navigate } from './router.svelte'
  import { takePocketIdResult } from './pocketid'
  import { authed, refresh, session, signOut } from './session.svelte'

  interface Device {
    id: string
    current: boolean
    lastSeenAt: string
    userAgent: string
    ip: string
  }

  let devices = $state<Device[]>([])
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

  // Erst übertragen, dann abmelden. Nur was danach noch offen ist, bleibt auf dem Gerät.
  const leave = () =>
    run(async () => {
      if (gym.waiting) await sync()
      await signOut(forget)
    })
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

</script>

<script lang="ts" module>
  import { ApiError } from './api'

  function throwText(text: string): never {
    throw new ApiError(422, text)
  }
</script>

<p class="error" role="alert">{error}</p>
<p class="notice" role="status" aria-label="Meldung">{notice}</p>

<section class="glass card" aria-labelledby="konto">
  <h2 id="konto">Konto</h2>
  <p>Angemeldet als <strong>{session.user?.name}</strong></p>
  <button onclick={leave} disabled={busy}>Abmelden</button>
</section>

<nav class="glass card" aria-label="Weitere Seiten">
  <ul class="rows">
    <li><a class="tap" href="/plaene" onclick={navigate}><span>Pläne und Übungen</span></a></li>
    <li><a class="tap" href="/daten" onclick={navigate}><span>Export und Import<small>Alles herunterladen oder aus einer Datei übernehmen</small></span></a></li>
    <li><a class="tap" href="/apple-health" onclick={navigate}><span>Apple Health<small>Ausdauer von der Apple Watch übernehmen</small></span></a></li>
    {#if session.user?.admin}<li><a class="tap" href="/verwaltung" onclick={navigate}><span>Verwaltung<small>Benutzer, Systemstatus und Backup</small></span></a></li>{/if}
  </ul>
</nav>

<section class="glass fold" aria-labelledby="faktor">
  <details>
    <summary><h2 id="faktor">Zweiter Faktor</h2><span class="value">{session.user?.totp ? 'Aktiv' : 'Aus'}</span></summary>
    <div class="card">
      {#if totp.recovery.length}
        <p>Bewahre diese Wiederherstellungscodes sicher auf. Jeder gilt einmal und sie werden <strong>nur jetzt</strong> angezeigt.</p>
        <ul class="rows codes mono">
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
        <p class="mono">{totp.secret.replace(/(.{4})(?=.)/g, '$1 ')}</p>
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
    </div>
  </details>
</section>

{#if session.server.oidc}
  <section class="glass fold" aria-labelledby="pocketid">
    <details>
      <summary><h2 id="pocketid">Pocket ID</h2><span class="value">{session.server.oidcLinked ? 'Verknüpft' : 'Aus'}</span></summary>
      <div class="card">
        <p>{session.server.oidcLinked ? 'Verknüpft. Du kannst dich mit Pocket ID anmelden.' : 'Verknüpfe dein Konto, um dich mit Pocket ID anzumelden.'}</p>
        <form onsubmit={session.server.oidcLinked ? unlinkPocketId : linkPocketId}>
          <label>Passwort <input type="password" bind:value={pocketPassword} required autocomplete="current-password" /></label>
          <button disabled={busy}>{session.server.oidcLinked ? 'Verknüpfung entfernen' : 'Pocket ID verknüpfen'}</button>
        </form>
      </div>
    </details>
  </section>
{/if}

<section class="glass fold" aria-labelledby="passwort">
  <details>
    <summary><h2 id="passwort">Passwort ändern</h2></summary>
    <div class="card">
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
    </div>
  </details>
</section>

<section class="glass fold" aria-labelledby="geraete">
  <details>
    <summary><h2 id="geraete">Geräte</h2><span class="value">{devices.length || ''}</span></summary>
    <div class="card">
      <ul class="rows">
        {#each devices as d (d.id)}
          <li>
            <span>{deviceName(d.userAgent)}<small>{d.current ? 'Dieses Gerät' : `Zuletzt ${formatTime(d.lastSeenAt)}`} · {d.ip}</small></span>
            {#if !d.current}<button onclick={() => endDevice(d.id)} disabled={busy}>Abmelden</button>{/if}
          </li>
        {/each}
      </ul>
      {#if devices.length > 1}<button onclick={endOthers} disabled={busy}>Alle anderen abmelden</button>{/if}
    </div>
  </details>
</section>

<style>
  .codes {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  }
  .codes li {
    border: 0;
    padding: 4px 0;
  }
</style>
