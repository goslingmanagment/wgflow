// The labels describe the observed connection. No claim about the person
// opening an app, viewing a specific page or sending a message.
export const kinds = {
  app: { label: 'Сервисы', color: '#58d9b2', rank: 0 },
  background: { label: 'Фон', color: '#a5b4fc', rank: 2 },
  unclear: { label: 'Неясно', color: '#f1bb70', rank: 3 },
  silent: { label: 'Тишина', color: '#8896aa', rank: 5 },
  unavailable: { label: 'Нет данных', color: '#fa9180', rank: 4 },
}

export function kindOf(v) {
  const kind = v?.activity?.kind
  if (Object.hasOwn(kinds, kind)) return kind
  return v?.status === 'silent' ? 'silent' : 'unavailable'
}

export function verdictLabel(v, current = true) {
  if (!current || !v || v.activity?.kind === 'unavailable') return 'Нет данных'
  if (v.status === 'active') return v.activity ? 'Трафик сервиса' : 'Много трафика'
  if (v.status === 'likely-background') return 'Вероятно, фон'
  if (v.status === 'silent') return 'Тишина'
  return 'Неясно'
}

export function nameOf(x, kind) {
  if (kind === 'silent') return 'Нет трафика'
  if (kind === 'unavailable') return 'Нет свежих данных'
  if (!x?.service) return 'Неизвестно'
  return x.service
}

export function describe(x, kind) {
  if (kind === 'silent') return 'За выбранное время'
  if (kind === 'unavailable') return 'Проверьте сбор статистики'
  if (!x?.service) return 'Домен не подтверждён'
  if (kind === 'unclear' && x.up + x.down < 102400) return 'Мало данных'
  if (x.role === 'media') {
    if (x.direction === 'download' && x.minutes >= 2 && x.down >= 2 * 1024 ** 2) return 'Вероятно, медиапоток'
    return 'Медиатрафик'
  }
  if (x.role === 'sync') return x.direction === 'upload' ? 'Синхронизация ↑' : 'Синхронизация'
  if (x.role === 'update') return 'Обновление системы'
  if (x.role === 'system') return 'Проверка сертификатов'
  if (x.role === 'push') return 'Уведомления'
  if (x.role === 'ads' || x.role === 'telemetry') return 'Реклама и аналитика'
  if (x.role === 'dns') return 'Разрешение адресов'
  if (x.role === 'cdn') return 'Сеть доставки контента'
  if (x.role === 'proxy') return 'Прокси-соединение'
  if (kind === 'unclear') return 'Приложение неясно'
  if (x.direction === 'upload') return 'Отправка данных'
  if (x.direction === 'download') return 'Получение данных'
  return 'Обмен данными'
}

export function deviceOf(c) {
  if (c.device_kind === 'router') return c.name
  for (const [pattern, name] of [[/iphone/i, 'iPhone'], [/ipad/i, 'iPad'], [/macbook/i, 'MacBook'], [/android/i, 'Android'], [/(?:^|-)mac$/i, 'Mac'], [/-pc$/i, 'ПК']]) {
    if (pattern.test(c.name)) return name
  }
  return c.device_kind === 'phone' ? 'Телефон' : c.device_kind === 'laptop' ? 'Компьютер' : 'Профиль'
}

export function lastMinute(c) {
  return c?.lead?.last || Date.parse(c?.verdict?.evidence?.last_any_at) / 1000 || 0
}

export function elapsed(c) {
  return Math.max(0, Math.floor(c.asOf / 60) - Math.floor(lastMinute(c) / 60))
}

function compareDevices(a, b) {
  const priority = (c) => c.kind === 'app' && elapsed(c) >= 3 ? 1 : kinds[c.kind].rank
  return priority(a) - priority(b) || lastMinute(b) - lastMinute(a) || b.total - a.total || a.id.localeCompare(b.id)
}

export function peopleFor(sources, server, query) {
  const byPerson = new Map()
  const needle = query.trim().toLowerCase()
  for (const src of sources) {
    if (server && server !== src.id) continue
    for (const c of src.clients) {
      const router = c.device_kind === 'router'
      const raw = c.person || c.name
      const title = raw.charAt(0).toUpperCase() + raw.slice(1)
      // A shared gateway is a network, even if a configured person has its name.
      const id = src.id + '\u0000' + c.name
      const key = router ? 'gateway:' + id : 'person:' + raw.toLowerCase()
      const verdict = src.status === 'live' ? c.verdict : null
      const state = kindOf(verdict)
      const items = state === 'unavailable' ? [] : verdict?.activity?.items || []
      const device = deviceOf(c)
      const match = (s) => s?.toLowerCase().includes(needle)
      const byService = needle && ![title, c.name, device, src.label].some(match)
      const lead = byService ? items.find(i => match(i.service) || match(i.host)) : items[0]
      if (byService && !lead) continue
      const kind = lead?.kind || state
      if (!byPerson.has(key)) byPerson.set(key, { key, title, router, devices: [] })
      byPerson.get(key).devices.push({
        ...c, id, verdict, items, kind, device, lead, server: src.id, label: src.label, asOf: src.asOf,
        series: kind === 'unavailable' ? [] : lead?.series || c.series || [],
        total: kind === 'unavailable' ? 0 : c.total,
      })
    }
  }
  const people = [...byPerson.values()]
  for (const p of people) {
    p.devices.sort(compareDevices)
    p.top = p.devices[0]
    p.kind = p.top.kind
  }
  return people.sort((a,b) => compareDevices(a.top, b.top))
}

export function humanBytes(n) {
  if (!Number.isFinite(n)) return '—'
  let i = 0
  while (n >= 1024 && i < 4) { n /= 1024; i++ }
  const value = n.toLocaleString('ru-RU', { maximumFractionDigits: i && n < 100 ? 1 : 0 })
  return value + ' ' + ['Б', 'КиБ', 'МиБ', 'ГиБ', 'ТиБ'][i]
}
