<script>
  import InfoTip from './InfoTip.svelte'
  import { verdictLabel } from './recognition.js'

  let { verdict = null, loggerOk = true, compact = false } = $props()
  const tone = { active: 'active', 'likely-background': 'bg', unknown: 'unknown', silent: 'silent' }
  const label = $derived(verdictLabel(verdict, loggerOk))
  const cls = $derived(loggerOk ? tone[verdict?.status] || 'unknown' : 'unconfirmed')
  const title = $derived(!loggerOk ? 'Нет свежей статистики. Активность и тишину подтвердить нельзя.'
    : [...(verdict?.reasons || []), 'Оценка по соединениям. Действия человека не видны.'].join(' · '))
</script>

<InfoTip text={title}>
  <span class="vb {cls}" class:compact>
    <span class="dot"></span>{label}
  </span>
</InfoTip>

<style>
  .vb {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    padding: 3px 10px;
    border-radius: 999px;
    white-space: nowrap;
  }
  .vb.compact {
    font-size: 11px;
    padding: 1px 8px;
    gap: 5px;
  }
  .vb .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
    flex: 0 0 auto;
  }
  .vb.compact .dot {
    width: 6px;
    height: 6px;
  }
  .vb.active {
    color: var(--color-coral);
    background: var(--color-coral-dim);
  }
  .vb.bg {
    color: var(--color-warn);
    background: color-mix(in srgb, var(--color-warn) 15%, transparent);
  }
  .vb.silent {
    color: var(--color-muted);
    background: var(--color-s2);
  }
  .vb.unconfirmed {
    color: var(--color-danger);
    background: color-mix(in srgb, var(--color-danger) 15%, transparent);
  }
  .vb.unknown {
    color: var(--color-warn);
    background: color-mix(in srgb, var(--color-warn) 12%, transparent);
    border: 1px dashed color-mix(in srgb, var(--color-warn) 45%, transparent);
  }
</style>
