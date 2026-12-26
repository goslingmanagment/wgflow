<script>
  import Icon from './Icon.svelte'
  let { item, kind, size = 34 } = $props()
  const brand = $derived(item?.service || '')
  const colors = {
    YouTube: '#ff5961', ChatGPT: '#40d4ae', DeepL: '#80bcff', Telegram: '#56baff',
    iCloud: '#81baff', Apple: '#c4cee1', 'Apple Push': '#c4cee1', GitHub: '#d8e0ec',
    Fansly: '#56c6f7', Instagram: '#fb8dce', Spotify: '#50d88e', Claude: '#fc9864',
  }
  const tone = $derived(colors[brand] || (kind === 'unclear' ? '#e5b065' : kind === 'app' ? '#86c5ff' : '#93a3ba'))
</script>

<span class="brandmark" style:--tone={tone} style:--box={size + 'px'} aria-hidden="true">
  {#if brand === 'YouTube'}
    <svg viewBox="0 0 24 24"><rect x="1" y="4.3" width="22" height="15.4" rx="4.7" fill="#ff424e"/><path d="M10 8.5v7l6-3.5Z" fill="white"/></svg>
  {:else if brand === 'Telegram'}
    <svg viewBox="0 0 24 24"><path d="M2.1 11.1 21 3.8q1.6-.6 1.2 1.3L19 19.3q-.4 1.7-2 1l-5.8-4.1-3.1 2.9.4-5.1L19 6.7 6.7 13.2 2 11.9q-.8-.4.1-.8" fill="currentColor"/></svg>
  {:else if brand === 'DeepL'}
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M6 3.5h11.5A3.5 3.5 0 0 1 21 7v9a3 3 0 0 1-3 3h-2l.5 3-5-3H6a3 3 0 0 1-3-3V7a3.5 3.5 0 0 1 3-3.5Z"/><path d="m7.3 13 4-5.2m-4 5.2 8.7.7"/><g fill="currentColor"><circle cx="7.3" cy="13" r="1.2"/><circle cx="11.3" cy="7.8" r="1.2"/><circle cx="16" cy="13.7" r="1.2"/></g></svg>
  {:else if brand === 'ChatGPT'}
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.6">
      {#each [0,60,120,180,240,300] as a}
        <path transform={'rotate(' + a + ' 12 12)'} d="M8.8 13.85V6.94a5.12 5.12 0 0 1 9.53-2.27L19 5.9"/>
      {/each}
    </svg>
  {:else if brand === 'iCloud'}
    <svg viewBox="0 0 24 24"><path fill="currentColor" d="M6 19a5 5 0 0 1-.7-9.95 6.6 6.6 0 0 1 12.7.7 4.65 4.65 0 1 1 .3 9.25Z"/></svg>
  {:else if brand.startsWith('Apple')}
    <svg viewBox="0 0 24 24" fill="currentColor"><path d="M15.9 1.6c.2 2.1-1.6 4.4-4 4.6-.2-2.2 1.7-4.5 4-4.6ZM4.3 9.8c1.6-3.2 4.5-3.9 6.8-2.8 1.9.9 2.7-.5 5-.5 1.7 0 3.1.7 4.2 2.1-3.6 2.1-3.1 7 .5 8.5-1.6 4.2-3.6 6.2-5.8 5-2.7-1.4-3.6-.2-5.1.2-2.9.8-8.3-7.5-5.6-12.5Z"/></svg>
  {:else if !brand && kind === 'unclear'}
    <svg viewBox="0 0 24 24" stroke="currentColor" fill="none" stroke-width="1.9" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M9.3 9.5a2.7 2.7 0 1 1 4.2 2.2q-1.5.8-1.5 2M12 17v.15"/></svg>
  {:else if brand}
    <b>{brand.slice(0,1).toUpperCase()}</b>
  {:else}
    <Icon name={kind === 'unavailable' ? 'refresh' : 'activity'} size={size * 0.57} />
  {/if}
</span>

<style>
  .brandmark { display: inline-grid; place-items:center; flex:0 0 var(--box); width:var(--box); height:var(--box); color:var(--tone); background:color-mix(in srgb,var(--tone) 11%, transparent); border-radius:calc(var(--box) * .28); }
  svg {width:65%;height:65%}
  b { font-size: calc(var(--box) * .46) }
</style>
