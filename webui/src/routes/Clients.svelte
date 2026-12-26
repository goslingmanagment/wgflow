<script>
  import { setGroup, trackRefreshTick, ui } from '../lib/store.svelte.js'
  import { fmtBytes, fmtRate, sinceSeconds, verdictColor, deviceGlyph, roleLabel, hhmmMSK } from '../lib/format.js'
  import { createResource } from '../lib/resource.svelte.js'
  import { aggVerdict, personOf, VERDICT_ORDER } from '../lib/verdict.js'
  import { describe, nameOf } from '../lib/recognition.js'
  import Mix from '../lib/Mix.svelte'
  import Spark from '../lib/Spark.svelte'
  import Icon from '../lib/Icon.svelte'
  import HealthPill from '../lib/HealthPill.svelte'
  import StaleBanner from '../lib/StaleBanner.svelte'
  import VerdictBadge from '../lib/VerdictBadge.svelte'
  import InfoTip from '../lib/InfoTip.svelte'
  import Srez from '../lib/Srez.svelte'
  import { activityHref, clientHref, onServer, serverLabel, servers } from '../lib/server.svelte.js'
  import { sourceStatus } from '../lib/sourceStatus.js'
  import ServerCard from '../lib/ServerCard.svelte'

  let { scope = '', clock } = $props()

  const EDNS_TIP = 'Клиент использует шифрованный DNS (DoH/DoT) — DNS-журнал неполон, атрибуция доменов может занижаться.'

  let search = $state('')
  let sort = $state('total')
  let srezOpen = $state(false)
  // One snapshot per server. The URL filters rows without new requests;
  // each device carries its server, and its link pins that server (clientHref).
  const multi = servers.list.length > 1
  // One resource per server (the list is fixed once the page mounts): each loads,
  // coalesces and goes stale on its own, so a slow or dead server neither holds
  // up nor blanks the others, and a failed refresh keeps its last rows.
  const sources = (multi ? servers.list.map((s) => s.name) : [servers.current]).map((server) => ({ server, res: createResource() }))
  const single = sources[0].res

  let lastWindow
  $effect(() => {
    trackRefreshTick()
    const q = '/api/clients?since=' + ui.since
    for (const { server, res } of sources) {
      // Retain a failed refresh, never a response from a different window.
      if (lastWindow !== ui.since) res.reset()
      res.load(multi ? onServer(server, q) : q)
    }
    lastWindow = ui.since
  })

  const cards = $derived(sources.map(({ server, res }) => ({ server, res, status: sourceStatus(res, clock) })))
  const visible = $derived(cards.filter((s) => !scope || s.server === scope))
  const ready = $derived(cards.filter((s) => s.status === 'live').length)
  const data = $derived.by(() => {
    if (!visible.some((s) => s.res.data)) return null
    const clients = []
    for (const { server, res, status } of visible) {
      const current = status === 'live'
      for (const c of res.data?.clients || []) {
        // Old totals stay visible with their timestamp, but old activity
        // classifications must not read as a current activity or silence.
        clients.push({ ...c, server, loggerOk: current, verdict: current ? c.verdict : {
          status: 'unknown', reasons: ['Нет актуальных данных с сервера'],
        } })
      }
    }
    return { clients }
  })
  const loadErr = $derived(visible.every((s) => s.res.err) ? visible[0].res.err : null)
  const rowKey = (c) => c.server + '\u0000' + c.name

  let manualOpen = $state(new Set())

  const rows = $derived.by(() => {
    const needle = search.trim().toLowerCase()
    let r = (data?.clients || []).filter(
      (c) => !needle || c.name.toLowerCase().includes(needle) || (c.person || '').toLowerCase().includes(needle) || (multi && (c.server.toLowerCase().includes(needle) || serverLabel(c.server).toLowerCase().includes(needle))),
    )
    r = [...r].sort((a, b) => (sort === 'name' ? a.name.localeCompare(b.name) : b.total - a.total))
    return r
  })

  // Group devices into people (server-resolved `person`, from clients.yaml or the
  // prefix fallback). Auto-expand when a person's devices disagree — the case the
  // owner most wants to see (phone active while the laptop is silent).
  const grouped = $derived.by(() => {
    const m = Object.create(null)
    for (const c of rows) {
      const p = c.person || personOf(c.name)
      // Case-insensitive: one server may name a person from clients.yaml
      // ("Diana") and another from the device prefix ("diana").
      const k = c.device_kind === 'router' ? 'gateway:' + rowKey(c) : 'person:' + p.toLowerCase()
      if (!m[k]) m[k] = { key: k, person: p, devices: [], total: 0, cats: {} }
      else if (m[k].person === p.toLowerCase() && p !== p.toLowerCase()) m[k].person = p
      m[k].devices.push(c)
      m[k].total += c.total
      for (const x of c.cats || []) m[k].cats[x.category] = (m[k].cats[x.category] || 0) + Number(x.bytes || 0)
    }
    return Object.values(m)
      .map((g) => ({
        key: g.key,
        person: g.person,
        devices: [...g.devices].sort((a, b) => b.total - a.total),
        total: g.total,
        cats: Object.entries(g.cats)
          .map(([category, bytes]) => ({ category, bytes }))
          .sort((a, b) => b.bytes - a.bytes),
        verdict: aggVerdict(g.devices),
        loggerOk: g.devices.every((d) => d.loggerOk),
        servers: [...new Set(g.devices.map((d) => d.server))],
        disagree: devicesDisagree(g.devices),
      }))
      .sort((a, b) => (sort === 'name' ? a.person.localeCompare(b.person) : b.total - a.total))
  })
  // One physical device can have a profile on several servers (diana-iphone on
  // nl3 and on the old server). Judge each device by its liveliest profile, so
  // an idle spare profile does not read as "this device is silent".
  function devicesDisagree(devices) {
    const best = new Map()
    for (const d of devices) {
      const s = d.verdict?.status
      if (!best.has(d.name) || (VERDICT_ORDER[s] || 0) > (VERDICT_ORDER[best.get(d.name)] || 0)) best.set(d.name, s)
    }
    return new Set(best.values()).size > 1
  }
  function isOpen(g) {
    return manualOpen.has(g.key) || g.disagree || g.devices.length === 1
  }
  function toggle(person) {
    const s = new Set(manualOpen)
    s.has(person) ? s.delete(person) : s.add(person)
    manualOpen = s
  }
  const secs = $derived(sinceSeconds(ui.since))
</script>

<div class="head">
  <h1 class="serif">Клиенты
    {#if multi}
      <span class="count" class:partial={ready < cards.length}>Свежие данные · {ready}/{cards.length}</span>
    {:else}
      <HealthPill />
    {/if}
  </h1>
  <div class="tools">
    <button class:on={sort === 'total'} onclick={() => (sort = 'total')}>По трафику</button>
    <button class:on={sort === 'name'} onclick={() => (sort = 'name')}>По имени</button>
    <span class="srch"><Icon name="search" size={15} /><input placeholder="Поиск" aria-label="Поиск по клиенту или серверу" bind:value={search} /></span>
    <!-- Срез reads one server: the one selected in the header. -->
    <button class="srez-btn" onclick={() => (srezOpen = true)}>Срез{multi ? ' · ' + serverLabel(servers.current) : ''}</button>
    <a class="activity-link" href={activityHref(scope)}><Icon name="activity" size={16}/> Активность</a>
  </div>
</div>

{#if multi}
  <nav class="fleet" aria-label="Фильтр по серверу">
    {#each cards as card (card.server)}
      <ServerCard {...card} selected={card.server === scope} since={ui.since} />
    {/each}
  </nav>
{/if}

<!-- names as a pre-joined string: a fresh array every refresh would retrigger
     the Срез effect (double /api/snapshot per tick); an equal string doesn't. -->
<!-- Срез reads the selected server, so it gets that server's devices only. -->
{#key servers.current}
  <Srez
    open={srezOpen}
    {clock}
    server={multi ? serverLabel(servers.current) : ''}
    onClose={() => (srezOpen = false)}
    names={(data?.clients || [])
      .filter((c) => c.server === servers.current)
      .map((c) => c.name)
      .join(',')}
  />
{/key}

{#if loadErr && !data}
  <p class="err">Не удалось загрузить список клиентов ({loadErr}).</p>
{:else if !data}
  <p class="dim">Загрузка клиентов…</p>
{:else}
  {#if !multi && single.stale}
    <StaleBanner lastUpdatedAt={single.lastUpdatedAt} err={single.err} />
  {/if}
  {#each visible as s (s.server)}
    {#if s.status === 'down' && multi}
      <div class="outage" role="alert">
        {serverLabel(s.server)} не отвечает ({s.res.err}). {#if s.res.data}Данные на {hhmmMSK(new Date(s.res.lastUpdatedAt))} МСК.{:else}Клиенты этого сервера пока не показаны.{/if}
      </div>
    {:else if s.status === 'database'}
      <div class="outage" role="alert">{serverLabel(s.server)} · база трафика недоступна. Объёмы могут быть неполными.</div>
    {:else if s.status === 'stalled' || s.status === 'stale'}
      <div class="outage" role="alert">{serverLabel(s.server)} · данные устарели. Активность клиентов неизвестна.</div>
    {/if}
  {/each}
  <div class="cnt">
    <span class="grp">
      <button class:on={ui.group === 'person'} onclick={() => setGroup('person')}>Люди</button>
      <button class:on={ui.group === 'device'} onclick={() => setGroup('device')}>Профили</button>
    </span>
    {#if scope}<a class="clear" href="#/clients">{serverLabel(scope)} ×</a>{/if}
    {#if ui.group === 'person'}Людей {grouped.length} · {/if}Профилей {rows.length} · за {ui.since}
  </div>

  {#snippet deviceRow(c, sub)}
    <a class="row" class:sub href={clientHref(c.name, c.server)}>
      <div class="nm">
        <span class="dot" style="background:{verdictColor(c.verdict?.status)}"></span>
        <div class="tx">
          <div class="name">{#if deviceGlyph(c.device_kind)}<span class="dev" title={c.device_kind}>{deviceGlyph(c.device_kind)}</span>{/if}{c.name}{#if multi}<span class="srvtag" title={c.server}>{serverLabel(c.server)}</span>{/if} <VerdictBadge verdict={c.verdict} loggerOk={c.loggerOk} compact />{#if c.encrypted_dns}
              <InfoTip text={EDNS_TIP}><span class="edns">DoH/DoT</span></InfoTip>{/if}</div>
          {#if c.loggerOk && c.verdict?.activity}
            {@const a = c.verdict.activity}
            {@const lead = a.items?.[0]}
            <div class="site" title={lead?.host || ''}>
              {nameOf(lead,a.kind)}{#if lead}<span class="role">{describe(lead,a.kind)}</span>{/if}
            </div>
          {:else if c.loggerOk && c.current_service}
            <div class="site">Последнее соединение · {c.current_service}
              {#if roleLabel(c.current_role)}<span class="role">{roleLabel(c.current_role)}</span>{/if}
            </div>
          {/if}
        </div>
      </div>
      <div class="spk"><Spark values={c.series || []} color="var(--color-coral)" h={22} /></div>
      <div class="rate mono">{fmtRate(c.total, secs)}<small>Mbit/s</small></div>
      <div class="vol mono">{fmtBytes(c.total)}</div>
      <div class="mix"><Mix cats={c.cats} /></div>
    </a>
  {/snippet}

  <div class="ledger">
    <div class="rowh">
      <span>{ui.group === 'person' ? 'Человек · профиль' : 'Профиль · сервис'}</span><span>График</span><span class="r">Скорость</span><span class="r">Объём</span><span>Категории</span>
    </div>
    {#if ui.group === 'person'}
      {#each grouped as g (g.key)}
        <div class="pgroup">
          <button class="phead" onclick={() => toggle(g.key)}>
            <div class="nm">
              <span class="dot" style="background:{verdictColor(g.verdict?.status)}"></span>
              <div class="tx">
                <div class="name"><span class="pname serif">{g.person}</span> <VerdictBadge verdict={g.verdict} loggerOk={g.loggerOk} compact /></div>
                <div class="site"><span class="muted">{g.devices.length} устр. {g.devices.map((d) => deviceGlyph(d.device_kind)).filter(Boolean).join(' ')}{#if multi}{' · ' + g.servers.map(serverLabel).join(', ')}{/if}{#if g.disagree}{' · устройства расходятся'}{/if}</span></div>
              </div>
            </div>
            <div class="spk caret">{isOpen(g) ? '▾' : '▸'}</div>
            <div class="rate"></div>
            <div class="vol mono">{fmtBytes(g.total)}</div>
            <div class="mix"><Mix cats={g.cats} /></div>
          </button>
          {#if isOpen(g)}
            {#each g.devices as c (rowKey(c))}{@render deviceRow(c, true)}{/each}
          {/if}
        </div>
      {/each}
      {#if grouped.length === 0}<p class="dim pad">{search ? 'Ничего не найдено.' : 'Нет профилей за этот период.'}</p>{/if}
    {:else}
      {#each rows as c (rowKey(c))}{@render deviceRow(c, false)}{/each}
      {#if rows.length === 0}<p class="dim pad">{search ? 'Ничего не найдено.' : 'Нет профилей за этот период.'}</p>{/if}
    {/if}
  </div>
{/if}

<style>
  .fleet {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(204px, 100%), 1fr));
    gap: 10px;
    margin-bottom: 16px;
  }
  .count {
    font: 12px var(--font-sans);
    color: var(--color-dim);
  }
  .count.partial { color: var(--color-warn); }
  .clear { color: var(--color-accent); padding: 3px 6px; border-radius: 6px; background: var(--color-accent-dim); }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 14px;
  }
  h1 {
    font-size: 22px;
    font-weight: 500;
    margin: 0;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    min-width: 0;
    align-items: center;
    gap: 8px;
  }
  .activity-link {display:flex;gap:6px;align-items:center;border:1px solid #68daba4f;color:#77debb;border-radius:8px;background:#48bf9a10;padding:6px 11px;font-size:13px;font-weight:560}
  .activity-link:hover {background:#48bf9a26}
  .tools button {
    background: transparent;
    border: 1px solid var(--color-border);
    border-radius: 7px;
    color: var(--color-dim);
    padding: 6px 10px;
    cursor: pointer;
    font-size: 12px;
  }
  .tools button.on {
    background: var(--color-coral-dim);
    color: var(--color-coral);
    border-color: transparent;
  }
  .tools .srez-btn {
    background: var(--color-coral);
    color: #fff;
    border: 0;
    border-radius: 7px;
    padding: 6px 14px;
    cursor: pointer;
    font-size: 13px;
    font-weight: 500;
  }
  .tools .srez-btn:hover {
    filter: brightness(1.05);
  }
  .srch {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--color-border);
    border-radius: 7px;
    padding: 0 9px;
    color: var(--color-muted);
  }
  .srch input {
    background: transparent;
    border: 0;
    outline: none;
    padding: 7px 0;
    width: 120px;
  }
  .cnt {
    color: var(--color-muted);
    font-size: 12px;
    margin-bottom: 8px;
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .grp {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .grp button {
    background: transparent;
    border: 1px solid var(--color-border);
    border-radius: 6px;
    color: var(--color-dim);
    padding: 2px 9px;
    cursor: pointer;
    font-size: 11px;
  }
  .grp button.on {
    background: var(--color-coral-dim);
    color: var(--color-coral);
    border-color: transparent;
  }
  .outage {
    background: color-mix(in srgb, var(--color-warn) 16%, transparent);
    border: 1px solid color-mix(in srgb, var(--color-warn) 40%, transparent);
    color: var(--color-warn);
    border-radius: 9px;
    padding: 9px 12px;
    font-size: 12.5px;
    margin-bottom: 10px;
  }
  .srvtag {
    margin-left: 6px;
    font-size: 10px;
    font-weight: 400;
    padding: 1px 6px;
    border-radius: 4px;
    color: var(--color-dim);
    background: var(--color-s3);
    white-space: nowrap;
  }
  .dev {
    margin-right: 5px;
    font-size: 12px;
  }
  /* DoH/DoT chip: same pill idiom as VerdictBadge, tinted with the dns cyan.
     It marks "the DNS log is incomplete for this client", not a verdict. */
  .edns {
    display: inline-flex;
    align-items: center;
    font-size: 10px;
    padding: 1px 8px;
    border-radius: 999px;
    margin-left: 4px;
    color: #56b6c2;
    background: color-mix(in srgb, #56b6c2 14%, transparent);
    white-space: nowrap;
  }
  .ledger {
    background: var(--color-s1);
    border: 1px solid var(--color-border);
    border-radius: 12px;
    overflow: hidden;
  }
  .rowh,
  .row,
  .phead {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 56px 84px 84px 118px;
    gap: 12px;
    align-items: center;
    padding: 11px 16px;
  }
  .phead {
    width: 100%;
    border: 0;
    border-bottom: 1px solid var(--color-border);
    background: transparent;
    color: inherit;
    cursor: pointer;
    text-align: left;
    font: inherit;
  }
  .phead:hover {
    background: var(--color-s2);
  }
  .pname {
    font-size: 15px;
    font-weight: 500;
  }
  .caret {
    color: var(--color-muted);
    font-size: 11px;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .row.sub {
    padding-left: 32px;
    background: color-mix(in srgb, var(--color-bg) 35%, transparent);
  }
  .row.sub .name {
    font-size: 13px;
  }
  .pgroup:last-child .row:last-child {
    border-bottom: 0;
  }
  .rowh {
    font-size: 11px;
    color: var(--color-muted);
    border-bottom: 1px solid var(--color-border);
  }
  .rowh .r {
    text-align: right;
  }
  .row {
    border-bottom: 1px solid var(--color-border);
    color: inherit;
  }
  .row:last-child {
    border-bottom: 0;
  }
  .row:hover {
    background: var(--color-s2);
  }
  .nm {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .nm .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex: 0 0 8px;
  }
  .tx {
    min-width: 0;
  }
  .name {
    overflow-wrap: anywhere;
    font-weight: 500;
    font-size: 14px;
  }
  .site {
    font-size: 12px;
    color: var(--color-dim);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 1px;
  }
  .site .role {
    margin-left: 5px;
    color: var(--color-dim);
    background: var(--color-s3);
    border-radius: 4px;
    padding: 0 5px;
    font-size: 11px;
  }
  .muted {
    color: var(--color-muted);
  }
  .spk {
    display: flex;
    align-items: center;
    min-width: 0;
  }
  .rate {
    text-align: right;
    font-size: 14px;
    font-weight: 500;
  }
  .rate small {
    display: block;
    font-size: 10px;
    color: var(--color-muted);
    font-weight: 400;
  }
  .vol {
    text-align: right;
    color: var(--color-dim);
    font-size: 13px;
  }
  .err {
    color: var(--color-danger);
  }
  .dim {
    color: var(--color-muted);
  }
  .pad {
    padding: 16px;
  }

  /* ---- Phones: reflow each 5-col ledger row into a compact card ----
     name (+verdict +site) on the left, rate over volume on the right, the
     category mix as a full-width bar underneath; the sparkline is dropped. */
  @media (max-width: 640px) {
    .fleet { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
    .tools { width: 100%; display: grid; grid-template-columns: auto auto minmax(0, 1fr); }
    .tools .srez-btn { grid-column: 1 / 3; grid-row: 2; justify-self: start; }
    .activity-link {grid-column:3;grid-row:2;justify-self:end}
    .tools .srch { min-width: 0; }
    .tools button { padding: 6px 8px; }
    .rowh {
      display: none;
    }
    .row,
    .phead {
      grid-template-columns: minmax(0, 1fr) auto;
      column-gap: 12px;
      row-gap: 1px;
      padding: 11px 14px;
    }
    .row {
      grid-template-areas:
        'nm rate'
        'nm vol'
        'mix mix';
    }
    .phead {
      grid-template-areas:
        'nm caret'
        'nm vol'
        'mix mix';
    }
    .nm {
      grid-area: nm;
    }
    .rate {
      grid-area: rate;
    }
    .vol {
      grid-area: vol;
    }
    .mix {
      grid-area: mix;
      margin-top: 7px;
    }
    .row .spk {
      display: none;
    }
    .phead .rate {
      display: none;
    }
    .phead .spk.caret {
      grid-area: caret;
      justify-content: flex-end;
    }
    .row.sub {
      padding-left: 22px;
    }
    .srch {
      flex: 1 1 auto;
    }
    .srch input {
      width: 100%;
    }
  }
</style>
