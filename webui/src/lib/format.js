// Every fetch gets a hard deadline. The server speaks plain HTTP/1.1 (no TLS),
// so the browser caps us at 6 connections and one is permanently held by the
// SSE stream — a single hung request would queue everything behind it and
// freeze the whole panel. `signal` (optional) lets callers abort earlier.
import { apiURL } from './server.svelte.js'

// Above the panel's 30s wait for a remote server (remotes.go), so a slow remote
// surfaces as the panel's own error, and a heavy 24h window on a busy day has
// time to finish instead of reading as "server did not answer".
const FETCH_TIMEOUT_MS = 35_000
let loginRedirectStarted = false

export async function getJSON(url, signal) {
  const c = new AbortController()
  // Flag-based timeout instead of AbortSignal.timeout/any: older iOS Safari
  // doesn't propagate abort reasons, and we must tell "timed out" (a real
  // error) apart from "superseded" (not an error).
  let timedOut = false
  const timer = setTimeout(() => {
    timedOut = true
    c.abort()
  }, FETCH_TIMEOUT_MS)
  const onOuter = () => c.abort()
  signal?.addEventListener('abort', onOuter, { once: true })
  try {
    const r = await fetch(apiURL(url), { signal: c.signal })
    if (!r.ok) {
      if (r.status === 401 && !loginRedirectStarted) {
        loginRedirectStarted = true
        const next = location.pathname + location.search + location.hash
        location.replace('/login?next=' + encodeURIComponent(next))
      }
      const e = new Error('HTTP ' + r.status)
      e.status = r.status
      throw e
    }
    return await r.json()
  } catch (e) {
    if (timedOut) {
      const t = new Error(`no response in ${FETCH_TIMEOUT_MS / 1000}s`)
      t.name = 'TimeoutError'
      throw t
    }
    throw e
  } finally {
    clearTimeout(timer)
    signal?.removeEventListener('abort', onOuter)
  }
}

const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
export function fmtBytes(v) {
  let f = Number(v) || 0
  let i = 0
  while (f >= 1024 && i < UNITS.length - 1) {
    f /= 1024
    i++
  }
  return (i === 0 ? f.toFixed(0) : f.toFixed(f < 10 ? 2 : 1)) + ' ' + UNITS[i]
}

export function fmtShort(v) {
  let f = Number(v) || 0
  const u = ['', 'K', 'M', 'G', 'T']
  let i = 0
  while (f >= 1000 && i < u.length - 1) {
    f /= 1000
    i++
  }
  return (i === 0 ? f.toFixed(0) : f.toFixed(1)) + u[i]
}

// average Mbit/s over a window of `seconds`
export function fmtRate(bytes, seconds) {
  if (!seconds) return '0'
  const mbit = (Number(bytes) * 8) / seconds / 1e6
  if (mbit > 0 && mbit < .05) return '<0.1'
  return mbit >= 100 ? mbit.toFixed(0) : mbit.toFixed(1)
}

export function sinceSeconds(s) {
  const m = /^(\d+)([smhd])$/.exec(s || '15m')
  if (!m) return 900
  const n = +m[1]
  return n * { s: 1, m: 60, h: 3600, d: 86400 }[m[2]]
}

export function ago(ts) {
  const ms = new Date(ts).getTime()
  // A missing/garbled timestamp must read as "unknown", not "NaNd".
  if (!isFinite(ms)) return '—'
  const d = (Date.now() - ms) / 1000
  if (d < 0) return 'now'
  if (d < 5) return 'now'
  if (d < 60) return Math.floor(d) + 's'
  if (d < 3600) return Math.floor(d / 60) + 'm'
  if (d < 86400) return Math.floor(d / 3600) + 'h'
  return Math.floor(d / 86400) + 'd'
}

export function uptime(startedAt) {
  let d = (Date.now() - new Date(startedAt).getTime()) / 1000
  if (!(d > 0)) return '—'
  const days = Math.floor(d / 86400)
  const h = Math.floor((d % 86400) / 3600)
  if (days > 0) return days + 'd ' + h + 'h'
  const m = Math.floor((d % 3600) / 60)
  return h + 'h ' + m + 'm'
}

// Moscow wall-clock formatters. The owner reads every window "at HH:MM МСК",
// so all absolute times render in Europe/Moscow regardless of the viewer's TZ.
// Moscow is UTC+3 year-round (no DST since 2014), but we resolve it through the
// tz database via Intl rather than hardcoding +3.
const _mskHM = new Intl.DateTimeFormat('ru-RU', { timeZone: 'Europe/Moscow', hour: '2-digit', minute: '2-digit' })
const _mskHMS = new Intl.DateTimeFormat('ru-RU', { timeZone: 'Europe/Moscow', hour: '2-digit', minute: '2-digit', second: '2-digit' })
const _mskHour = new Intl.DateTimeFormat('en-GB', { timeZone: 'Europe/Moscow', hour: 'numeric', hour12: false })

// Accept a Date, unix-seconds number (the series/chart convention), or ISO string.
function toDate(ts) {
  if (ts instanceof Date) return ts
  if (typeof ts === 'number') return new Date(ts * 1000)
  return new Date(ts)
}
export function hhmmMSK(ts) {
  return _mskHM.format(toDate(ts))
}
export function hhmmssMSK(ts) {
  return _mskHMS.format(toDate(ts))
}
// MSK hour 0–23 (handles the Intl "24" midnight quirk).
export function hourMSK(d = new Date()) {
  return Number(_mskHour.format(d)) % 24
}

// "HH:MM" (MSK) -> unix seconds for today in Moscow; if that instant is still in
// the future (e.g. asked 23:00 just after midnight), roll back a day. Powers the
// "после 02:05" anchor. Moscow is +03:00 year-round.
export function mskAnchorUnix(hhmm) {
  const m = /^(\d{1,2}):(\d{2})$/.exec((hhmm || '').trim())
  if (!m) return null
  const ymd = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Moscow', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date())
  const ms = Date.parse(`${ymd}T${m[1].padStart(2, '0')}:${m[2]}:00+03:00`)
  if (isNaN(ms)) return null
  let unix = Math.floor(ms / 1000)
  if (unix > Date.now() / 1000) unix -= 86400
  return unix
}

export function dnsRcodeName(code) {
  const names = {
    0: 'NOERROR',
    1: 'FORMERR',
    2: 'SERVFAIL',
    3: 'NXDOMAIN',
    4: 'NOTIMP',
    5: 'REFUSED',
    6: 'YXDOMAIN',
    7: 'YXRRSET',
    8: 'NXRRSET',
    9: 'NOTAUTH',
    10: 'NOTZONE',
  }
  return names[Number(code)] || 'RCODE ' + code
}

export const CAT_COLORS = {
  google: '#4493f8',
  meta: '#7f77dd',
  // apple: silver/slate-blue, distinct from both `other` grey and `google` blue
  // (was #9aa7b4, a near-twin of `other`).
  apple: '#9fb8d4',
  telegram: '#1baf7a',
  bytedance: '#00b3a4',
  // yandex: crimson, off the coral brand hue (#e06a3f) it used to collide with.
  yandex: '#e5263b',
  twitch: '#9146ff',
  cloudflare: '#f38020',
  aws: '#ff9900',
  discord: '#5865f2',
  games: '#e3b341',
  p2p: '#3fb950',
  // calls: warm accent for STUN/TURN voice/video traffic.
  calls: '#f4845f',
  // proxy: neutral grey with a violet tint — nested tunnels, WARP, Private
  // Relay; deliberately unglamorous, it means "we can only name the wrapper".
  proxy: '#8d86a5',
  // dns: muted cyan (was amber, which collided with the warn color).
  dns: '#56b6c2',
  wildberries: '#d4537e',
  fansly: '#f85149',
  vk: '#4a76a8',
  netflix: '#c0392b',
  spotify: '#1db954',
  microsoft: '#17a2b8',
  cdn: '#8a7f6b',
  // ads: ad/telemetry SDK chatter (the folded «Реклама и аналитика» class).
  // Orchid — deliberately far from meta indigo (#7f77dd), proxy grey-violet
  // (#8d86a5), wildberries pink (#d4537e) and yandex crimson (#e5263b), so a
  // Mix/Donut slice of ad traffic can't be mistaken for any of them.
  ads: '#c678dd',
  // ai: mint-teal. Deliberately LIGHTER than telegram (#1baf7a) and bytedance
  // (#00b3a4) and greener than the dns cyan (#56b6c2) — the green/teal band is
  // crowded, so this one is separated by lightness as well as hue.
  ai: '#2fd4a8',
  // dev: muted steel grey-blue — package registries and git are background
  // infrastructure, so the hue is deliberately quiet; sits between vk's
  // saturated blue (#4a76a8) and the neutral `other` grey.
  dev: '#7d93a8',
  // work: the agency's own tools. Burnt coral — the brand family, dimmed, so it
  // reads as "ours" without stealing the coral accent (#e06a3f) the verdict
  // engine owns.
  work: '#b4633f',
  // twitter/X: near-white with a blue cast, matching the brand's monochrome.
  twitter: '#d9e6f2',
  // pinterest: magenta-pink. NOT the brand's own red (#e60023) — that would sit
  // on top of fansly (#f85149) and netflix (#c0392b); pushed to a free hue away
  // from wildberries' rose (#d4537e) too.
  pinterest: '#ef4fb0',
  other: '#6b7785',
}
export function catColor(c) {
  return CAT_COLORS[c] || '#6b7785'
}

// Role labels: WHAT KIND of endpoint a service is (service.go's role axis), not
// what a person did. Rendered as a small chip beside the service name so
// "picsart.com" and "Apple Push" never read as the same kind of evidence.
export const ROLE_LABELS = {
  ads: 'реклама',
  telemetry: 'аналитика',
  push: 'push',
  cdn: 'cdn',
  media: 'медиа',
  sync: 'синхронизация',
  update: 'обновление',
  system: 'служебный трафик',
  proxy: 'прокси',
  dns: 'dns',
}
export function roleLabel(r) {
  return ROLE_LABELS[r] || ''
}

// Direction glyph for the byte-skew hint. A hint about which way the bytes went,
// never a claim about what was transferred — the server leaves it empty for
// balanced or too-small flows, and so do we.
export function dirGlyph(d) {
  return d === 'upload' ? '↑' : d === 'download' ? '↓' : ''
}

export const DIR_TITLES = {
  upload: 'в основном отдача',
  download: 'в основном приём',
}
export function dirTitle(d) {
  return DIR_TITLES[d] || ''
}

// Verdict status -> dot color. active = the coral active/brand hue; likely-bg =
// warn amber (deliberately not danger-red); silent = muted grey; unknown (the
// rollup DB is unavailable, so no verdict could be computed) = warn amber too —
// an unproven state must never look as calm as proven silence.
export const VERDICT_COLORS = {
  active: 'var(--color-coral)',
  'likely-background': 'var(--color-warn)',
  silent: 'var(--color-muted)',
  unknown: 'var(--color-warn)',
}
export function verdictColor(status) {
  return VERDICT_COLORS[status] || 'var(--color-muted)'
}

// Device-kind glyph for the "which device?" read. Inferred from the peer name;
// empty when unknown so we never guess a wrong icon.
export function deviceGlyph(kind) {
  return kind === 'phone' ? '📱' : kind === 'laptop' ? '💻' : ''
}

export const WINDOWS = [
  { value: '5m', label: '5m' },
  { value: '15m', label: '15m' },
  { value: '30m', label: '30m' },
  { value: '1h', label: '1h' },
  { value: '3h', label: '3h' },
  { value: '6h', label: '6h' },
  { value: '12h', label: '12h' },
  { value: '24h', label: '24h' },
]
