<script>
  import Icon from './Icon.svelte'
  import ServiceMark from './ServiceMark.svelte'
  import ProfileActivity from './ProfileActivity.svelte'
  import { peopleFor, kinds, humanBytes, nameOf, describe, lastMinute, elapsed } from './recognition.js'
  import { hhmmMSK } from './format.js'

  let { sources, minutes, changeWindow, demo = false, auto = true, toggleAuto, scope = '', changeServer } = $props()
  let filter = $state('all')
  let sampleServer = $state('')
  const server = $derived(demo ? sampleServer : scope)
  let query = $state('')
  let selected = $state(null)
  let profile = $state('')
  let dialog = $state(null)
  let width = $state(1400)
  const narrow = $derived(width < 1060)
  const allPeople = $derived(peopleFor(sources, server, query))
  const rows = $derived(allPeople.filter(p => filter === 'all' || p.kind === filter))
  const focus = $derived(rows.find(p => p.key === selected) || rows[0])
  const device = $derived(focus?.devices.find(d => d.id === profile) || focus?.top)
  const healthy = $derived(sources.filter(s => s.status === 'live'))
  const waiting = $derived(sources.some(s => s.status === 'loading'))
  const warnings = $derived(sources.filter(s => s.status !== 'live' && s.status !== 'loading'))
  const fresh = $derived(Math.max(0, ...healthy.map(s => s.asOf)))
  const tabs = $derived([['all','Все'], ...Object.entries(kinds).filter(([k]) => k !== 'unavailable' || filter === k || allPeople.some(p => p.kind === k)).map(([k, v]) => [k, v.label])])
  const statusText = { down:'Нет связи', stale:'Данные устарели', stalled:'Сбор остановлен или задерживается', database:'Сводка недоступна' }

  function pick(p) {
    selected = p.key
    profile = ''
    if (narrow && dialog && !dialog.open) dialog.showModal()
  }
  function selectServer(e) {
    filter = 'all'
    if (demo) sampleServer = e.currentTarget.value
    else changeServer(e.currentTarget.value)
  }
  $effect(() => {
    if ((!narrow || !focus || selected !== focus.key) && dialog?.open) dialog.close()
  })

  function tone(s) {
    const list = ['#9bb2ff', '#e3b2fb', '#ffbc91', '#86d7d2', '#f4a8c1', '#9cd29b']
    return list[Array.from(s).reduce((a,b) => a+b.charCodeAt(0),0)%list.length]
  }
</script>

<svelte:window bind:innerWidth={width} />

{#snippet avatar(p)}
  <span class="avatar" style:--tone={tone(p.title)} aria-hidden="true">
    {#if p.router}<Icon name="router" size={20} />{:else}{p.title.slice(0,1)}{/if}
  </span>
{/snippet}

{#snippet activity(p)}
  {@const d = p.top}
  {@const other = !query && p.kind === 'app' && d.items.find(x => x.kind === 'app' && x.service !== d.lead?.service)}
  {@const volume = d.lead ? d.lead.down + d.lead.up : d.total}
  {@const latest = lastMinute(d)}
  {@const peak = Math.max(1,...d.series)}
  <button class="person gridrow" class:selected={!narrow && focus?.key === p.key}
    aria-pressed={!narrow && focus?.key === p.key} onclick={() => pick(p)} style:--signal={kinds[p.kind].color}>
    <span class="who">
      {@render avatar(p)}
      <span class="copy">
        <strong>{p.title}{#if p.devices.length>1}<small class="plus">+{p.devices.length-1}</small>{/if}</strong>
        <span class="sub"><Icon name={d.device_kind || 'lock'} size={13} />{d.device} · {d.label}</span>
      </span>
    </span>
    <span class="what">
      <ServiceMark item={d.lead} kind={p.kind} />
      <span class="copy">
        <strong>{nameOf(d.lead,p.kind)}{#if other}<span class="extra"> + {other.service}</span>{/if}</strong>
        <span class="sub"><i class="sig"></i>{p.kind === 'background' ? 'Фон · ' : ''}{describe(d.lead,p.kind)}</span>
      </span>
    </span>
    <span class="spark" aria-hidden="true">
      {#each d.series as b}
        <i style:height={(b ? 14 + Math.sqrt(b/peak)*86 : 7) + '%'} class:absent={!b}></i>
      {/each}
    </span>
    <span class="nums">
      <span class="vol">{p.kind==='unavailable' || p.kind==='silent' ? '—' : humanBytes(volume)}</span>
      <span class="sub time" class:recent={latest && elapsed(d) < 3 && p.kind==='app'}>{latest ? hhmmMSK(latest) : ''}</span>
    </span>
    <span class="chev"><Icon name="chevron" size={16} /></span>
  </button>
{/snippet}

{#snippet details()}
  {#if focus && device}
    {#key device.id + '/' + minutes + '/' + query}
      <ProfileActivity person={focus} {device} {minutes} {demo} choose={(d) => { selected=focus.key; profile=d.id }} />
    {/key}
  {/if}
{/snippet}

<div class="board">
  <header>
    <div class="heading">
      <h1>Активность</h1>
      {#if demo}<span class="demo">Демо</span>{/if}
      <span class="health" class:degraded={healthy.length!==sources.length}>
        <i></i>На связи {healthy.length} из {sources.length}
      </span>
    </div>
    <div class="settings">
      <span class="timestamp">{fresh ? hhmmMSK(fresh) + ' МСК' : waiting ? 'Обновление…' : 'Нет данных'}</span>
      {#if sources.length > 1}
        <select aria-label="Сервер" value={server} onchange={selectServer}>
          <option value="">Все серверы</option>
          {#each sources as s}<option value={s.id}>{s.label}</option>{/each}
        </select>
      {/if}
      <div class="window" role="group" aria-label="Интервал">
        {#each [5,15,30] as w}
          <button aria-pressed={minutes===w} onclick={() => changeWindow(w)}>{w} мин</button>
        {/each}
      </div>
      {#if !demo}
        <button class="reload" class:on={auto} aria-pressed={auto} aria-label={auto ? 'Выключить автообновление' : 'Включить автообновление'} title={auto ? 'Данные обновляются каждые 30 секунд' : 'Автообновление выключено'} onclick={toggleAuto}>
          <Icon name="refresh" size={15}/>{auto ? '30 с' : 'Пауза'}
        </button>
      {/if}
    </div>
  </header>
  {#if warnings.length}
    <div class="warn" role="status">{#each warnings as s}<span>{s.label} · {statusText[s.status] || 'Нет данных'}</span>{/each}</div>
  {/if}
  <section class="layout">
    <div class="pane">
      <div class="filters">
        <div class="tabs" role="group" aria-label="Тип активности">
          {#each tabs as [k,label]}
            <button aria-pressed={filter===k} onclick={() => { filter=k; profile=''; selected=null }}>
              {label}<span>{k==='all' ? allPeople.length : allPeople.filter(p => p.kind===k).length}</span>
            </button>
          {/each}
        </div>
        <label class="find"><Icon name="search" size={16} /><input type="search" bind:value={query} placeholder="Имя или сервис" aria-label="Поиск по имени, устройству или сервису" /></label>
      </div>
      <div class="gridrow labels"><span>Кто</span><span>Что видно</span><span class="scol">{minutes} минут</span><span class="r">Трафик</span></div>
      {#each rows as p (p.key)}
        {@render activity(p)}
      {:else}
        <div class="empty">
          {#if waiting}Собираю сводку…
          {:else if query || filter!=='all'}Ничего не найдено
            <button onclick={() => {query='';filter='all'}}>Сбросить фильтры</button>
          {:else if warnings.some(s => !server || s.id === server)}Нет данных с выбранных серверов
          {:else}Нет профилей в этом интервале{/if}
        </div>
      {/each}
    </div>
    {#if !narrow && focus}
      <aside class="pane" aria-label="Подробности">{@render details()}</aside>
    {/if}
  </section>
  <footer>
    <Icon name="info" size={15} />
    <span>{demo ? 'Данные для примера. ' : ''}График и объём относятся к первому сервису. Нажмите на имя, чтобы посмотреть другие соединения. Содержимое и действия человека не видны.</span>
  </footer>
</div>
<dialog bind:this={dialog} aria-label="Подробности">
  <button class="close" aria-label="Закрыть" onclick={() => dialog.close()}><Icon name="close"/></button>
  {#if narrow}{@render details()}{/if}
</dialog>

<style>
  .board {--line:#28313f;--sub:#94a3b8;--card:#141b25;--accent:#ff9164;--ink:#f0f3f8;color:var(--ink);font-variant-numeric:tabular-nums;width:100%;margin:auto}
  header,.heading,.settings,.health,.window,.filters,.tabs,.tabs button,.find,.who,.what,.sub,.reload,footer,.avatar,.close {display:flex;align-items:center}
  header,.filters {justify-content:space-between;gap:14px;flex-wrap:wrap}
  header {margin:0 0 23px}
  .heading {gap:16px}
  h1 {font-size:clamp(25px,2.1vw,33px);letter-spacing:-.04em;font-weight:650;line-height:1.28;margin:0}
  .demo {font-size:11px;letter-spacing:.045em;font-weight:650;text-transform:uppercase;border-radius:6px;color:#ffc39b;background:#ff8c561c;padding:4px 8px}
  .health,.timestamp {color:#a7b5c8;font-size:13px;white-space:nowrap;gap:8px}
  .health i,.sig {display:inline-block;width:7px;height:7px;background:#58d9b2;border-radius:100%;flex-shrink:0}
  .health.degraded i {background:#f1bb70}
  .timestamp {margin-right:5px}
  .settings {gap:10px;flex-wrap:wrap}
  select,.window,.find,.reload {background:var(--card);border:1px solid #303b4a;border-radius:9px;min-height:37px}
  select {padding:0 9px;color:#dfe6f2;font-weight:500;max-width:180px;cursor:pointer}
  .window {padding:3px;gap:2px}
  button {border:0;cursor:pointer;color:inherit;background:none;line-height:1.4;padding:0}
  button:focus-visible,select:focus-visible,.find:focus-within {outline:2px solid #8cc6ff;outline-offset:-2px}
  .window button {color:var(--sub);padding:5px 11px;font-size:13px;line-height:19px;border-radius:6px}
  .window button:hover,.tabs button:hover {color:#fff}
  .window button[aria-pressed=true] {color:var(--ink);background:#303c4e;font-weight:600;box-shadow:0 1px 3px #0002}
  .reload {gap:6px;padding:0 10px;color:var(--sub)}
  .reload.on {color:#85b9fb}
  .layout {display:grid;grid-template-columns:minmax(0,1fr) clamp(350px,30%,465px);align-items:start;gap:20px}
  .pane,dialog {min-width:0;background:var(--card);border:1px solid var(--line);border-radius:16px;}
  .pane:first-child {overflow:hidden;container-type:inline-size}
  .pane:only-child {grid-column:1/-1}
  aside {position:sticky;top:76px}
  .filters {padding:16px 21px;gap:14px 12px}
  .tabs {gap:5px;flex-wrap:wrap}
  .tabs button {color:#b4c0d0;gap:6px;font-size:13px;min-height:33px;padding:6px 9px;border-radius:8px;white-space:nowrap;font-weight:520}
  .tabs button span {color:#8e9cb1;font-size:12px}
  .tabs button[aria-pressed=true] {background:#ff895721;color:#ffa479}
  .tabs button[aria-pressed=true] span {color:inherit}
  .find {padding:0 10px;gap:6px;color:#94a3b8;min-height:34px;background:#101620}
  .find input {background:none;border:none;outline:0;color:#dde6f0;width:135px;font-size:13px;padding:0}
  .find input::placeholder {color:#8e9fb7}
  .gridrow {display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.12fr) minmax(82px,.54fr) minmax(78px,.42fr) 12px;gap:15px;align-items:center;text-align:left;width:100%;padding:0 22px}
  .labels {font-size:12px;color:#95a5ba;line-height:37px;border-top:1px solid var(--line);background:#111821;font-weight:500}
  .r,.nums {text-align:right}
  .person {min-height:78px;border-top:1px solid var(--line);transition:background .12s}
  .person:hover {background:#1b2533}
  .person.selected {background:linear-gradient(90deg,#ff916415,#ff916408);box-shadow:inset 3px 0 var(--accent)}
  .who,.what,.copy {min-width:0}
  .who,.what {gap:12px}
  .avatar {flex:0 0 37px;height:37px;border-radius:50%;font-weight:620;font-size:16px;justify-content:center;color:var(--tone);background:color-mix(in srgb,var(--tone) 14%,transparent)}
  strong {display:block;font-size:15px;font-weight:590;line-height:21px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;letter-spacing:-.015em}
  .plus {display:inline-block;padding:0 5px;line-height:17px;border-radius:5px;background:#ffffff0d;font-size:11px;vertical-align:1px;color:#abb8ca;margin-left:6px}
  .extra {font-size:13px;font-weight:470;color:#a9bbd2;margin-left:3px}
  .sub {gap:5px;color:#9dadc3;font-size:12.5px;line-height:18px;margin-top:3px;white-space:nowrap;display:block;overflow:hidden;text-overflow:ellipsis}
  .sub :global(svg) {display:inline;vertical-align:-2px;margin-right:4px}
  .sig {width:6px;height:6px;vertical-align:2px;background:var(--signal);margin-right:6px}
  .vol {font-size:14px;font-weight:550;white-space:nowrap;color:#e3eaf3}
  .time {font-variant-numeric:tabular-nums}
  .time.recent {color:var(--signal)}
  .spark {height:29px;display:flex;align-items:end;gap:2px;justify-content:center}
  .spark i {flex:1;max-width:10px;min-width:1px;border-radius:2px;background:var(--signal);opacity:.85}
  .spark i.absent {background:#394657}
  .chev {color:#56667c}
  .person.selected .chev {color:var(--accent)}
  .empty {padding:70px 20px;text-align:center;color:#b1bfce;font-size:15px}
  .empty button {color:var(--accent);display:block;margin:12px auto}
  .warn {display:flex;gap:15px;flex-wrap:wrap;margin-bottom:16px;color:#f1bb70}
  footer {align-items:start;gap:8px;font-size:12px;line-height:18px;color:#95a3b7;margin:15px 3px}
  footer :global(svg) {flex-shrink:0;margin-top:2px}
  dialog {--card:#141b25;--line:#28313f;--sub:#94a3b8;--ink:#eff4fc;--accent:#ff9164;padding:0;position:fixed;inset:auto 0 0;margin:0 auto;width:min(100%,560px);max-width:100%;max-height:92dvh;background:var(--card);color:var(--ink);overscroll-behavior:contain;border-radius:20px 20px 0 0;padding-bottom:env(safe-area-inset-bottom)}
  dialog::backdrop {background:#010710a8;backdrop-filter:blur(2px)}
  .close {position:absolute;right:13px;top:14px;justify-content:center;width:34px;height:34px;border-radius:9px;background:#222d3c;z-index:1}
  @container (max-width:790px) {
    .filters {padding:13px 15px}
    .tabs {gap:0}
    .tabs button {padding:5px 7px;font-size:12px}
    .gridrow {padding:0 16px;gap:11px;grid-template-columns:minmax(0,1fr) minmax(0,1.2fr) 82px 74px 12px}
    .who,.what {gap:8px}
    .find input {width:128px}
    .spark {gap:1px}
    .sub {font-size:12px}
  }
  @container (max-width:675px) {
    .filters {align-items:stretch;gap:9px}
    .tabs {overflow-x:auto;flex-wrap:nowrap;scrollbar-width:none;flex:1 0 100%;max-width:100%;gap:3px}
    .tabs button {padding:6px 8px;min-height:36px}
    .find {flex:1 0 100%;min-height:38px}
    .find input {width:100%;font-size:16px}
    .gridrow {grid-template-columns:minmax(0,1fr) minmax(0,1.16fr) 75px 10px}
    .spark,.scol {display:none}
  }
  @container (max-width:510px) {
    .extra {display:none}
    .filters {padding:10px 11px 13px}
    .tabs {flex-wrap:wrap;gap:1px;justify-content:space-between}
    .tabs button {font-size:11.5px;gap:3px;padding:5px}
    .tabs button span {font-size:11px}
    .gridrow {padding:0 13px;grid-template-columns:minmax(0,1fr) minmax(0,1.08fr) 67px;gap:7px}
    .avatar,.chev {display:none}
    .what :global(.brandmark) {display:none}
    .sub {font-size:11.5px;line-height:15px;margin-top:4px;overflow-wrap:anywhere;white-space:normal}
    .person {min-height:78px;padding-block:9px}
    .who,.what,.nums {align-self:start;padding-top:2px}
    .nums {line-height:21px}
    .vol {font-size:12px}
    strong {font-size:13.5px}
    .labels {line-height:32px}
    .who .sub :global(svg) {display:none}
  }
  @container (max-width:352px) {
    .tabs button:not([aria-pressed=true]) span {display:none}
  }
  @media(max-width:1059px) {
    .layout {grid-template-columns:minmax(0,1fr)}
    .heading {gap:10px}
    header {margin-bottom:16px}
  }
  @media(max-width:640px) {
    .settings {gap:6px;width:100%}
    .window {order:4;flex:1 0 100%}
    .window button {flex-grow:1;min-height:32px}
    select {flex:1;font-size:14px}
    .timestamp {order:2;margin:0 0 0 auto;font-size:12px}
    .reload {order:3;min-height:36px;font-size:12px}
    .health {font-size:12px;margin-left:auto}
    .heading {flex-wrap:wrap;width:100%}
    .pane {border-radius:12px}
    .demo {font-size:10px;padding:3px 6px}
    footer {margin:12px 0}
  }
</style>
