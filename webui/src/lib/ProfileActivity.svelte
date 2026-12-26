<script>
  import Icon from './Icon.svelte'
  import ServiceMark from './ServiceMark.svelte'
  import { setSince } from './store.svelte.js'
  import { clientHref } from './server.svelte.js'
  import { hhmmMSK } from './format.js'
  import { kinds, nameOf, describe, humanBytes, lastMinute } from './recognition.js'

  let { person, device, minutes, demo, choose } = $props()
  let selectedItem = $state('')
  let selectedTime = $state(null)
  const keyOf = (item) => item.service + '\u0000' + item.role
  const canRead = $derived(device.kind !== 'unavailable')
  const item = $derived(device.items.find(x => keyOf(x)===selectedItem) || device.lead)
  const unpacked = $derived(device.items.reduce((s,x) => s+x.up+x.down,0))
  const missing = $derived(device.verdict?.activity?.unattributed_bytes || 0)
  const isLead = $derived(item === device.lead)
  const kind = $derived(isLead ? device.kind : (item.kind || 'unclear'))
  const last = $derived(item?.last || lastMinute(device))
  const up = $derived(item?.up ?? device.up)
  const down = $derived(item?.down ?? device.down)
  const series = $derived(item?.series || device.series)
  const peak = $derived(Math.max(1,...series))
  const end = $derived(Math.floor(device.asOf / 60) * 60)
  const at = (i) => end - (series.length - 1 - i) * 60
  const selectedBar = $derived(selectedTime === null ? -1 : series.findIndex((_,i) => at(i) === selectedTime))
  const roles = {
    sync:'Обмен с облачным хранилищем может идти автоматически.',
    update:'Адрес используется для загрузки обновлений. Устройство может делать это автоматически.',
    system:'Проверка сертификатов выполняется системой в фоне.',
    media:'Домен раздаёт медиаданные. Загрузка может быть автоматической.',
    push:'Канал уведомлений может работать при заблокированном экране.',
    cdn:'По серверу доставки трудно определить, какое приложение запросило данные.',
    dns:'Видно обращение к службе имён. Открытие сайта не подтверждено.',
    proxy:'Промежуточный узел скрывает конечный сервис.',
    telemetry:'Сбор статистики может идти в фоне.',
    ads:'Реклама может загружаться автоматически.',
  }
  const explanation = $derived.by(() => {
    if (!canRead) return 'Свежих данных нет. Активность этого профиля пока неизвестна.'
    if (kind === 'silent') return 'В выбранном интервале wgflow не зафиксировал трафик. Устройство могло использовать другое подключение.'
    if (kind === 'unclear' && item === device.items[0] && device.verdict?.reasons?.length) return device.verdict.reasons[0]
    if (roles[item?.role]) return roles[item.role]
    if (kind === 'unclear') return item?.service ? 'Данных мало, чтобы определить активность приложения.' : 'У профиля нет подтверждённого домена для этого трафика.'
    return 'В соединениях профиля виден этот домен и заметный объём трафика. Что именно делал человек, неизвестно.'
  })
</script>

<section style:--signal={kinds[kind].color}>
  <header>
    <div class="eyebrow">{person.router ? 'Общая сеть' : 'Подробности'}</div>
    <h2>{person.title}</h2>
    {#if person.devices.length > 1}
      <div class="profiles">
        {#each person.devices as d (d.id)}
          <button aria-pressed={device.id === d.id} onclick={() => choose(d)} title={d.name}>
            <span class="profile-name"><Icon name={d.device_kind || 'lock'} size={14} />{d.device} · {d.label}</span>
            <span class="profile-service" style:--mark={kinds[d.kind].color}>{nameOf(d.lead,d.kind)}</span>
          </button>
        {/each}
      </div>
    {:else}
      <div class="subtitle"><Icon name={device.device_kind || 'lock'} size={15} />{device.device} · {device.label}</div>
    {/if}
    {#if person.router}
      <p class="notice">Устройства за роутером используют общий профиль. Кто именно подключался, не видно.</p>
    {/if}
  </header>

  <div class="focus">
    <div class="intro">
      <ServiceMark {item} {kind} size={43}/>
      <div class="title">
        <h3>{nameOf(item,kind)}</h3>
        <div class="hint">{describe(item,kind)}</div>
      </div>
      {#if last}<span class="time">{hhmmMSK(last)}</span>{/if}
    </div>
    {#if canRead && device.total}
      <div class="rates">
        <div><span><Icon name="arrowdown" size={14}/> Получено</span><strong>{humanBytes(down)}</strong></div>
        <div><span><Icon name="arrowup" size={14}/> Отправлено</span><strong>{humanBytes(up)}</strong></div>
      </div>
      <div class="chart">
        <div class="legend">
          {#if selectedBar>=0}
            {hhmmMSK(at(selectedBar))} · {humanBytes(series[selectedBar])}
          {:else}
            Пик за минуту · {humanBytes(peak)}
          {/if}
        </div>
        <div class="bars" role="group" aria-label="Трафик по минутам">
          {#each series as value,i}
            <button title={hhmmMSK(at(i)) + ' · ' + humanBytes(value)}
              aria-label={hhmmMSK(at(i)) + ' · ' + humanBytes(value)}
              aria-pressed={selectedBar === i}
              onclick={() => selectedTime=selectedBar===i?null:at(i)}>
              <span class:empty={!value} style:height={(value ? Math.max(5,100*value/peak) : 2)+'%'}></span>
            </button>
          {/each}
        </div>
        <div class="axis"><span>{hhmmMSK(end-minutes*60)}</span><span>{hhmmMSK(end)} МСК</span></div>
      </div>
    {/if}
  </div>

  <div class="evidence">
    <div class="reason"><Icon name="info" size={16}/>Почему так</div>
    {#if item?.host}<code>{item.host}</code>{/if}
    <p>{explanation}</p>
    {#if item?.service && missing > device.total / 2}
      <p class="uncertain">У {humanBytes(missing)} из {humanBytes(device.total)} нет привязки к сервису.</p>
    {/if}
    {#if device.encrypted_dns && canRead}<p>Часть запросов DNS зашифрована.</p>{/if}
  </div>
  {#if canRead && device.items.length}
    <div class="breakdown">
      <div class="between"><b>Трафик профиля</b><span>{humanBytes(device.total)}</span></div>
      {#each device.items as x (keyOf(x))}
        <button class="service" class:current={keyOf(item)===keyOf(x)} aria-pressed={keyOf(item)===keyOf(x)}
          onclick={() => {selectedItem=keyOf(x);selectedTime=null}}>
          <ServiceMark item={x} kind={x.kind} size={24}/>
          <span class="label">{x.service || 'Без подтверждения'}{#if x.role && device.items.some(y => x !== y && y.service === x.service)} · {describe(x,x.kind)}{/if}</span>
          <span class="amount">{humanBytes(x.up+x.down)}</span><Icon name="chevron" size={13}/>
        </button>
      {/each}
      {#if device.total>unpacked}
        <div class="between rest"><span>Остальные</span><span>{humanBytes(device.total-unpacked)}</span></div>
      {/if}
    </div>
  {/if}
  {#if !demo}
    <a class="open" href={clientHref(device.name,device.server)} onclick={() => setSince(minutes + 'm')}>Открыть профиль <span>{device.name}</span><Icon name="out" size={16}/></a>
  {/if}
</section>

<style>
  section {padding:22px;min-width:0;font-variant-numeric:tabular-nums}
  h2,h3,p {margin:0;line-height:1.3}
  .eyebrow {color:var(--sub);font-size:11px;text-transform:uppercase;letter-spacing:.105em;font-weight:650}
  h2 {margin-top:7px;letter-spacing:-.03em;font-size:23px;font-weight:620;overflow-wrap:anywhere}
  .subtitle,.profiles,.profiles button,.intro,.rates,.rates span,.axis,.reason,.between,.service,.open {display:flex;align-items:center}
  .subtitle {font-size:13px;margin-top:6px;gap:6px;color:#b1bfce}
  .profiles {gap:6px;margin:12px 0 0;flex-wrap:wrap}
  button {background:none;border:none;color:inherit;cursor:pointer;font:inherit;padding:0}
  .profiles button {min-width:0;flex-direction:column;align-items:flex-start;border-radius:7px;color:#adbbcf;padding:7px 9px;border:1px solid #334053;font-size:12px;gap:3px}
  .profile-name {display:flex;align-items:center;gap:5px;overflow-wrap:anywhere}
  .profile-service {max-width:100%;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;color:#d4deed}
  .profile-service::before {content:'';display:inline-block;width:6px;height:6px;background:var(--mark);border-radius:50%;margin:0 9px 2px 4px}
  .uncertain {color:#efc087}
  .profiles button[aria-pressed=true] {border-color:#638aba80;color:#badaff;background:#6caff517}
  .profiles button:hover,.open:hover {color:#fff}
  .notice {margin-top:12px;background:#d7ad5512;color:#edc58b;font-size:12.5px;line-height:1.5;border-radius:8px;padding:10px 12px}
  .focus,.breakdown {border-top:1px solid var(--line);margin-top:19px;padding-top:18px}
  .intro {gap:12px}
  .title {min-width:0;flex:1}
  h3 {font-size:18px;font-weight:610;letter-spacing:-.02em;overflow-wrap:anywhere}
  .hint,.time,.rates span {font-size:13px;color:var(--sub)}
  .hint {margin-top:3px}
  .time {color:var(--signal);align-self:flex-start;margin-top:3px}
  .rates {gap:18px;margin:19px 0 18px}
  .rates div {flex:1}
  .rates span {gap:4px;font-size:12px}
  .rates :global(svg) {color:var(--signal)}
  strong {display:block;font-size:20px;font-weight:600;letter-spacing:-.025em;margin-top:4px}
  .chart {padding:12px 14px 10px;background:#0e151e;border-radius:11px;border:1px solid #222e3d}
  .legend,.axis {color:#94a6bb;font-size:11px}
  .legend {font-size:12px;color:#b7c8db}
  .bars {height:69px;display:flex;position:relative;gap:3px;margin:9px 0 6px;background:repeating-linear-gradient(to top,#ffffff0f 0 1px,transparent 1px 33.333%);}
  .bars button {height:100%;display:flex;align-items:flex-end;justify-content:center;flex:1;min-width:0}
  .bars button span {display:block;width:100%;max-width:38px;border-radius:3px 3px 1px 1px;background:linear-gradient(to top,color-mix(in srgb,var(--signal) 45%,transparent),var(--signal))}
  .bars button:hover,.bars button[aria-pressed=true] {background:#fff1;border-radius:4px}
  .bars button[aria-pressed=true] span {background:#fff}
  .bars button span.empty {background:#344356}
  .axis,.between {justify-content:space-between}
  .evidence {margin-top:17px}
  .reason,.between {font-size:13.5px;font-weight:590;gap:6px}
  .reason :global(svg) {color:var(--sub)}
  code {display:block;overflow-wrap:anywhere;margin-top:9px;font-size:12px;color:#a6cfff}
  p {color:#a7b6ca;font-size:13px;margin-top:7px;line-height:1.55}
  .between {font-size:13px;margin-bottom:8px}
  .between b {font-weight:600}
  .between span {font-weight:480;color:#a7b6c8}
  .service {width:calc(100% + 12px);margin:0 -6px;border-radius:8px;text-align:left;gap:8px;font-size:13px;color:#ccd8e7;padding:7px 6px}
  .service:hover,.service.current {background:#ffffff09;color:#fff}
  .service :global(svg:last-child) {color:#7d8ca2;flex-shrink:0}
  .service .label,.open span {overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
  .amount {margin-left:auto;font-size:12px;color:#bac7d6;white-space:nowrap}
  .rest {padding:8px 26px 0 32px;font-size:12px}
  .open {justify-content:center;color:#ffab85;gap:6px;font-size:13px;font-weight:550;margin-top:16px;padding:10px 9px;white-space:nowrap;border:1px solid #e8855b42;border-radius:9px}
  .open :global(svg) {flex-shrink:0}
  @media(max-width:1059px){header {padding-right:35px}}
  @media(max-width:480px){section {padding:18px} .profiles button {min-height:36px}.service {min-height:44px}}
</style>
