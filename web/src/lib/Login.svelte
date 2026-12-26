<script lang="ts">
  import { ApiError, message } from './api'
  import { takePocketIdResult } from './pocketid'
  import { go } from './router.svelte'
  import { session, signIn } from './session.svelte'

  // Das Token der Einladung steht hinter der Raute und erreicht den Server erst beim Absenden.
  const token = location.pathname === '/einladung' ? location.hash.slice(1) : ''

  const mode = $derived(session.phase === 'setup' ? 'setup' : token ? 'invite' : 'login')
  const title = $derived({ setup: 'Einrichten', invite: 'Konto anlegen', login: 'Anmelden' }[mode])

  let name = $state('')
  let password = $state('')
  let repeat = $state('')
  let code = $state('')
  let askCode = $state(false)
  let busy = $state(false)
  let error = $state(takePocketIdResult()?.text ?? '')

  const showPassword = $derived(mode !== 'login' || session.server.passwordLogin)

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    error = ''
    if (mode !== 'login' && password !== repeat) {
      error = 'Die Passwörter sind verschieden.'
      return
    }
    busy = true
    const secret = password.normalize('NFC')
    try {
      if (mode === 'setup') await signIn('/setup', { code, name, password: secret })
      else if (mode === 'invite') await signIn('/invite/accept', { token, name, password: secret })
      else await signIn('/login', { name, password: secret, code })
      if (location.pathname === '/einladung') go('/')
    } catch (err) {
      if (err instanceof ApiError && err.codeRequired) askCode = true
      else error = message(err)
    } finally {
      busy = false
    }
  }

  const focus = (el: HTMLElement) => el.focus()
</script>

<svelte:head><title>{title} · gymdeck</title></svelte:head>

<main>
  <h1>{title}</h1>
  <form class="glass" onsubmit={submit}>
    {#if mode === 'setup'}
      <p>Willkommen bei gymdeck. Der Einrichtungscode steht im Log des Containers.</p>
      <label>Einrichtungscode <input bind:value={code} required autocomplete="off" autocapitalize="characters" spellcheck="false" /></label>
    {:else if mode === 'invite'}
      <p>Du wurdest eingeladen. Wähle einen Benutzernamen und ein Passwort.</p>
    {/if}

    {#if showPassword}
      <label>
        Benutzername
        <input bind:value={name} required autocomplete="username" autocapitalize="none" autocorrect="off" spellcheck="false" />
      </label>
      <label>
        Passwort
        <input
          type="password"
          bind:value={password}
          required
          autocomplete={mode === 'login' ? 'current-password' : 'new-password'}
          minlength={mode === 'login' ? undefined : 12}
        />
        {#if mode !== 'login'}<small>Mindestens 12 Zeichen</small>{/if}
      </label>
      {#if mode !== 'login'}
        <label>Passwort wiederholen <input type="password" bind:value={repeat} required autocomplete="new-password" /></label>
      {/if}
      {#if askCode && mode === 'login'}
        <label>
          Code aus der Authenticator-App
          <input bind:value={code} required autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" {@attach focus} />
          <small>Oder ein Wiederherstellungscode</small>
        </label>
      {/if}
    {/if}

    <p class="error" role="alert">{error}</p>
    {#if showPassword}<button class="primary" disabled={busy}>{busy ? 'Moment …' : title}</button>{/if}
    {#if mode === 'login' && session.server.oidc}
      <a class="button" href="/auth/login">Mit Pocket ID anmelden</a>
    {/if}
  </form>
</main>

<style>
  main {
    min-height: 100dvh;
    max-width: 440px;
    margin: 0 auto;
    padding: calc(24px + env(safe-area-inset-top)) 18px calc(24px + env(safe-area-inset-bottom));
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: var(--gap);
  }
  h1 {
    font-size: 34px;
    font-weight: 400;
    letter-spacing: -0.02em;
    padding: 0 4px;
  }
  form {
    padding: 22px 24px;
  }
</style>
