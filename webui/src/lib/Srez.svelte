<script>
  import { fmtBytes, hhmmMSK } from './format.js'
  import { createResource } from './resource.svelte.js'
  import { aggVerdict, personOf } from './verdict.js'
  import { nameOf, describe, verdictLabel } from './recognition.js'
  import { sourceStatus } from './sourceStatus.js'
  import { trackRefreshTick } from './store.svelte.js'
  import StaleBanner from './StaleBanner.svelte'

  // The Срез drawer. It assembles ONE plain-text verdict block, renders that
  // exact string, and copies that exact string — so the screen and the clipboard
  // can never disagree, and the honesty caveat always travels inside the copied
  // text. Verdicts are refused-as-confident when logger_ok is false.
  // `names` is a comma-joined string (not an array) so an unchanged client list
  // compares equal across refresh ticks and doesn't refire the load effect.
  let { clock, open = false, onClose = () => {}, names = '', server = '' } = $props()

  let win = $state('5m')
  let copied = $state(false)
  let copyErr = $state(false)
  let snapWin = $state('')
  let drawerEl = $state(null)
  const res = createResource()
  const snap = $derived(res.data)
  const live = $derived(sourceStatus(res, clock) === 'live')

  // Move focus into the drawer on open and hand it back on close (no full focus
  // trap — this is a single-owner home panel, Escape + backdrop are enough).
  let prevFocus = null
  $effect(() => {
    if (open && drawerEl) {
      prevFocus = document.activeElement
      drawerEl.focus()
      return () => {
        prevFocus?.focus?.()
        prevFocus = null
      }
    }
  })

  const CAVEAT = 'Оценка по видимым соединениям VPN. Содержимое и действия человека не видны. Объёмы приблизительные.'

  $effect(() => {
    trackRefreshTick()
    const w = win
    const n = names
    if (open) load(w, n)
  })

  async function load(w, clients) {
    // A new window must never show the old window's text under its label —
    // blank first (the copy button copies exactly what's on screen).
    if (snapWin && snapWin !== w) {
      res.reset()
      snapWin = ''
    }
    const u = new URLSearchParams({ since: w })
    if (clients) u.set('clients', clients)
    const applied = await res.load('/api/snapshot?' + u.toString())
    if (applied) snapWin = w
  }

  const WL = { '5m': '5 минут', '10m': '10 минут', '15m': '15 минут', '30m': '30 минут' }
  const windowLabel = (w) => WL[w] || 'окно ' + w
  const deviceLabel = (n) => (n.indexOf('-') > 0 ? n.slice(n.indexOf('-') + 1) : n)

  function deviceDoing(c) {
    const a = c.verdict?.activity
    if (!a || a.kind === 'silent' || a.kind === 'unavailable') return verdictLabel(c.verdict, live)
    const item = a.items?.[0]
    if (!item) return c.verdict?.reasons?.[0] || 'Сервис не определён'
    const primary = [nameOf(item, a.kind), describe(item, a.kind), hhmmMSK(item.last)].join(' · ')
    const rest = a.items.slice(1).filter(x => x.kind === 'app' && x.service !== item.service)
    return [primary, ...new Set(rest.map(x => x.service))].join(' · ')
  }

  const text = $derived.by(() => {
    if (!snap) return ''
    const out = []
    if (!live) return 'Нет свежих данных. Активность и тишину подтвердить нельзя.'
    if (server) out.push('Сервер · ' + server)
    out.push(`Срез на ${hhmmMSK(snap.generated_at)} МСК, последние ${windowLabel(snapWin)}.`, '')
    const groups = new Map()
    for (const c of snap.clients || []) {
      const person = c.person || personOf(c.name)
      const key = c.device_kind === 'router' ? 'gateway:' + c.name : 'person:' + person.toLowerCase()
      if (!groups.has(key)) groups.set(key, { person, devices: [], total: 0 })
      const g = groups.get(key)
      g.devices.push(c)
      g.total += c.total
    }
    const people = [...groups.values()].sort((a,b) => b.total - a.total)
    if (!people.length) out.push('Нет устройств с трафиком в окне.')
    for (const { person, devices, total } of people) {
      devices.sort((a, b) => b.total - a.total)
      out.push(`${person} · ${verdictLabel(aggVerdict(devices), live)} · ${fmtBytes(total)}`)
      // "(шифрованный DNS)" travels inside the copied text: the reader must
      // know the domain list for that device is incomplete, not exhaustive.
      for (const c of devices) out.push(`  ${deviceLabel(c.name)}  ${fmtBytes(c.total)} · ${deviceDoing(c)}${c.encrypted_dns ? ' (шифрованный DNS)' : ''}`)
      if (devices.some(d => d.device_kind === 'router')) out.push('  Общая сеть. Устройства за роутером не различимы.')
      out.push('─'.repeat(44))
    }
    out.push('', CAVEAT)
    return out.join('\n')
  })

  function flash() {
    copied = true
    setTimeout(() => (copied = false), 1500)
  }
  async function copy() {
    // Never touch `err` here — that would replace the Срез with an error.
    try {
      await navigator.clipboard.writeText(text)
      flash()
      return
    } catch {}
    try {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.focus()
      ta.select()
      const ok = document.execCommand('copy')
      document.body.removeChild(ta)
      if (ok) return flash()
    } catch {}
    copyErr = true
    setTimeout(() => (copyErr = false), 2500)
  }
</script>

<svelte:window onkeydown={(e) => open && e.key === 'Escape' && onClose()} />

{#if open}
  <div class="backdrop" onclick={onClose} role="presentation"></div>
  <div class="drawer" role="dialog" aria-modal="true" aria-label="Срез" tabindex="-1" bind:this={drawerEl}>
    <header>
      <div class="title serif">Срез <span>· последние {win}</span></div>
      <div class="acts">
        <button class="ic" title="Обновить" onclick={() => load(win, names)} aria-label="Обновить">↻</button>
        <button class="copy" class:done={copied} onclick={copy} disabled={!text || !live}>{copied ? 'Скопировано' : 'Копировать'}</button>
        <button class="ic" title="Закрыть" onclick={onClose} aria-label="Закрыть">✕</button>
      </div>
    </header>
    <div class="seg">
      {#each ['5m', '10m', '15m', '30m'] as w}
        <button class:on={win === w} onclick={() => (win = w)}>{w}</button>
      {/each}
    </div>
    {#if snap && !snap.logger_ok}
      <div class="warn">⚠ Логгер не подтверждён — выводы ненадёжны, тишина не доказана.</div>
    {/if}
    {#if copyErr}
      <div class="copyhint">Не удалось скопировать автоматически — выделите текст и ⌘/Ctrl+C.</div>
    {/if}
    {#if res.err && !snap}
      <p class="err">Не удалось получить срез. ({res.err})</p>
    {:else if !snap}
      <p class="dim">Загрузка…</p>
    {:else}
      {#if res.stale}
        <div class="stalepad"><StaleBanner lastUpdatedAt={res.lastUpdatedAt} err={res.err} /></div>
      {/if}
      <pre class="srez">{text}</pre>
    {/if}
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.45);
    z-index: 40;
  }
  .drawer {
    position: fixed;
    top: 0;
    right: 0;
    height: 100vh;
    height: 100dvh; /* iOS Safari: real visible height, not the toolbar-inflated 100vh */
    width: min(460px, 94vw);
    background: var(--color-s1);
    border-left: 1px solid var(--color-border);
    z-index: 41;
    display: flex;
    flex-direction: column;
    box-shadow: -16px 0 40px rgba(0, 0, 0, 0.35);
    overscroll-behavior: contain;
  }
  .drawer:focus {
    outline: none; /* programmatic focus target only; a ring around the whole drawer is noise */
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 14px 16px;
    padding-top: max(14px, env(safe-area-inset-top));
    padding-right: max(16px, env(safe-area-inset-right));
    border-bottom: 1px solid var(--color-border);
  }
  .title {
    font-size: 18px;
    font-weight: 500;
  }
  .title span {
    color: var(--color-muted);
    font-size: 12px;
    font-family: var(--font-mono);
  }
  .acts {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .ic {
    background: transparent;
    border: 1px solid var(--color-border);
    border-radius: 7px;
    color: var(--color-dim);
    width: 30px;
    height: 30px;
    cursor: pointer;
    font-size: 14px;
  }
  .ic:hover {
    color: var(--color-text);
    background: var(--color-s2);
  }
  .copy {
    background: var(--color-coral);
    color: #fff;
    border: 0;
    border-radius: 7px;
    padding: 6px 14px;
    cursor: pointer;
    font-size: 13px;
    font-weight: 500;
  }
  .copy.done {
    background: var(--color-ok);
  }
  .copy:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .seg {
    display: inline-flex;
    margin: 12px 16px 0;
    border: 1px solid var(--color-border);
    border-radius: 8px;
    width: max-content;
  }
  .seg button {
    background: transparent;
    border: 0;
    color: var(--color-dim);
    padding: 5px 12px;
    cursor: pointer;
    font-family: var(--font-mono);
    font-size: 12px;
  }
  .seg button.on {
    background: var(--color-coral-dim);
    color: var(--color-coral);
  }
  .warn {
    margin: 12px 16px 0;
    background: color-mix(in srgb, var(--color-warn) 16%, transparent);
    border: 1px solid color-mix(in srgb, var(--color-warn) 40%, transparent);
    color: var(--color-warn);
    border-radius: 8px;
    padding: 8px 11px;
    font-size: 12px;
  }
  .srez {
    flex: 1;
    overflow: auto;
    overscroll-behavior: contain;
    margin: 12px 0 0;
    padding: 4px 16px calc(18px + env(safe-area-inset-bottom));
    padding-right: max(16px, env(safe-area-inset-right));
    font-family: var(--font-mono);
    font-size: 12px;
    line-height: 1.55;
    color: var(--color-text);
    white-space: pre-wrap;
    word-break: break-word;
  }
  .copyhint {
    margin: 10px 16px 0;
    color: var(--color-muted);
    font-size: 11.5px;
  }
  .stalepad {
    margin: 12px 16px 0;
  }
  .err {
    color: var(--color-danger);
    padding: 0 16px;
  }
  .dim {
    color: var(--color-muted);
    padding: 0 16px;
  }
</style>
