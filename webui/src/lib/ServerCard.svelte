<script>
  import { boardHref, serverLabel } from './server.svelte.js'
  import { fmtBytes, hhmmssMSK } from './format.js'
  import Spark from './Spark.svelte'

  let { server, res, status, selected, since } = $props()
  const labels = {
    loading: 'Загрузка…', down: 'Нет связи', stalled: 'Сбор не подтверждён',
    database: 'Сводка недоступна', stale: 'Данные устарели', live: 'Сбор идёт',
  }
  const label = $derived(serverLabel(server))
  const live = $derived(status === 'live')
  const summary = $derived.by(() => {
    const series = []
    let total = 0
    for (const c of res.data?.clients || []) {
      total += Number(c.total || 0)
      c.series?.forEach((value, i) => { series[i] = (series[i] || 0) + value })
    }
    return { total, series }
  })
  const stamp = new Intl.DateTimeFormat('ru-RU', {
    day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', timeZone: 'Europe/Moscow',
  })
  const latest = $derived(Date.parse(res.data?.last_traffic_at))
  const heartbeat = $derived(Date.parse(res.data?.logger_updated_at))
</script>

<a
  class="server" class:selected
  href={boardHref(selected ? '' : server)}
  aria-current={selected ? 'true' : undefined}
  title={selected ? 'Показать все серверы' : 'Показать клиентов · ' + label}
>
  <span class="line"><strong>{label}</strong>
    <span class="light" class:live class:down={status === 'down'} class:pending={status === 'loading'}></span>
  </span>
  <span class="state" class:problem={!live && status !== 'loading'}>
    {labels[status]}{#if live && Number.isFinite(heartbeat)}{' · '}{hhmmssMSK(new Date(heartbeat))}{/if}
  </span>
  {#if live}
    <span class="line measure">
      {#if summary.total}
        <b class="mono">{fmtBytes(summary.total)}</b>
        <span class="trend"><Spark values={summary.series} color="var(--color-accent)" h={23} fill /></span>
      {:else}
        <b>Нет трафика</b>
      {/if}
    </span>
    <span class="meta">{#if Number.isFinite(latest)}Последний трафик · {stamp.format(latest)}{:else if !summary.total}Нет записей{:else}За {since}{/if}</span>
  {:else}
    <span class="line measure">{status === 'loading' ? 'Проверяем…' : 'Нет свежих данных'}</span>
    <span class="meta">{#if status === 'stalled' && Number.isFinite(heartbeat)}Сбор · {stamp.format(heartbeat)}{:else if res.lastUpdatedAt}Ответ · {hhmmssMSK(new Date(res.lastUpdatedAt))}{:else}{res.err || 'Ожидаем данные'}{/if}</span>
  {/if}
</a>

<style>
  .server {
    display: flex;
    flex-direction: column;
    padding: 13px 15px;
    min-width: 0;
    border-radius: 12px;
    border: 1px solid var(--color-border2);
    background: var(--color-s1);
  }
  .server:hover { border-color: var(--color-accent); background: var(--color-s2); }
  .server.selected { border-color: var(--color-accent); background: var(--color-accent-dim); }
  .line { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  strong { font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
  .light { flex: 0 0 8px; height: 8px; border-radius: 50%; background: var(--color-warn); }
  .light.live { background: var(--color-ok); }
  .light.down { background: var(--color-danger); }
  .light.pending { background: var(--color-muted); }
  .measure { min-height: 27px; padding-top: 10px; margin-top: auto; font-size: 14px; }
  b { font-weight: 500; font-size: 16px; }
  b.mono { white-space: nowrap; letter-spacing: -0.035em; }
  .trend { min-width: 0; width: 40%; }
  .state, .meta { display: block; font-size: 12px; color: var(--color-dim); font-variant-numeric: tabular-nums; margin-top: 2px; }
  .problem { color: var(--color-warn); }
  @media (max-width: 640px) {
    .server { padding: 10px; }
    strong, b { font-size: 14px; }
    .state, .meta { font-size: 11px; }
  }
</style>
