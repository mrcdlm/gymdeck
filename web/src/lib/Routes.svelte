<script lang="ts">
  import { message } from './api'
  import { type Cardio, cardioText, distanceText, durationText, types } from './cardio'
  import { longDate } from './format'
  import { unpack } from './route'
  import RouteMap from './RouteMap.svelte'
  import { navigate, visit } from './router.svelte'
  import { authed } from './session.svelte'

  /** Leer: alle Strecken. */
  const { id }: { id: string } = $props()
  const FEW = 10
  type Entry = Cardio & { lines: string[] }
  let list = $state.raw<Entry[] | null>(null)
  let error = $state('')
  let all = $state(false)
  const routes = $derived(list?.map((e) => ({ id: e.id, lines: e.lines.map(unpack) })) ?? [])
  const name = (e: Entry) => `${types[e.type]} vom ${longDate(e.date)}`

  async function load() {
    error = ''
    try {
      list = id ? [await authed<Entry>('GET', `/routes/${encodeURIComponent(id)}`)] : await authed<Entry[]>('GET', '/routes')
    } catch (err) {
      error = message(err)
    }
  }
  void load()
</script>

<p class="error" role="alert">{error}</p>
{#if list?.length}
  {const first = $derived(list[0]!)}
  <RouteMap {routes} single={!!id} label={id ? name(first) : `${list.length} Strecken`} onpick={(picked) => visit(`/karte/${picked}`)} />
  {#if id}
    <section class="glass card" aria-labelledby="einheit">
      <h2 id="einheit">{types[first.type]}</h2>
      <p>{longDate(first.date)}{first.time ? `, ${first.time} Uhr` : ''}<br />{cardioText(first)}{#if first.note}<br />{first.note}{/if}</p>
      <a class="button" href="/karte" onclick={navigate}>Alle Strecken</a>
    </section>
  {:else}
    <section class="glass card" aria-labelledby="strecken">
      <h2 id="strecken">Hier warst du unterwegs</h2>
      <ul class="rows">
        {#each all ? list : list.slice(0, FEW) as e (e.id)}
          <li>
            <a class="tap" href="/karte/{e.id}" onclick={navigate}>
              <span>{types[e.type]}<small>{longDate(e.date)}{e.note ? ` · ${e.note}` : ''}</small></span>
              <span class="value">{e.distanceM ? distanceText(e.distanceM) : durationText(e.durationS ?? 0)}</span>
            </a>
          </li>
        {/each}
      </ul>
      {#if !all && list.length > FEW}<button onclick={() => (all = true)}>Alle {list.length} zeigen</button>{/if}
    </section>
  {/if}
{:else if list}
  <section class="glass card">
    <p>Noch keine Strecke. Sie kommen mit dem Export aus Apple Health, wenn die Uhr draußen aufgezeichnet hat.</p>
    <a class="button" href="/daten" onclick={navigate}>Zum Import</a>
  </section>
{:else}
  <section class="glass card">
    {#if error}<button onclick={load}>Erneut versuchen</button>{:else}<p role="status">Moment …</p>{/if}
  </section>
{/if}
