import test from 'node:test'
import assert from 'node:assert/strict'
import { peopleFor, lastMinute } from './recognition.js'

const now = 1_800_000_000
const source = (id, clients, status = 'live') => ({ id, label: id, status, asOf: now, clients })
const profile = (name, kind, items = []) => ({
  name, person: 'Alex', device_kind: 'phone', series: [0, 7, 0],
  total: 7, verdict: { activity: { kind, items } },
})
const video = { service: 'YouTube', kind: 'app', series: [0, 5, 0], last: now - 60 }
const chat = { service: 'Telegram', kind: 'app', series: [2, 0, 0], last: now - 120 }

test('a spare profile stays separate, and sharing a name does not merge a router with its owner', () => {
  const name = 'alex-iphone'
  const sources = [
    source('old', [profile(name, 'silent')]),
    source('new', [{ ...profile(name, 'app', [video]), person:'alex' },
      { ...profile('router', 'app', [chat]), device_kind: 'router' }]),
  ]
  const all = peopleFor(sources, '', '')
  assert.equal(all.length, 2)
  assert.equal(all[0].devices.length, 2)
  assert.equal(all[0].top.server, 'new')
  assert.equal(all[1].router, true)
  assert.equal(peopleFor(sources, 'old', '')[0].kind, 'silent')
})

test('service search selects that service, its transfer and its own last minute', () => {
  const sources = [source('one', [profile('alex-phone', 'app', [video, chat])])]
  const [{ top }] = peopleFor(sources, '', ' TeleGram ')
  assert.equal(top.lead, chat)
  assert.equal(lastMinute(top), chat.last)
  assert.deepEqual(top.series, chat.series)
  assert.equal(top.items.length, 2)
})

test('failed or stale source cannot confirm a service or silence even via a spare profile', () => {
  for (const status of ['down', 'stale', 'database', 'stalled']) {
    const sources = [source('one', [profile('alex-phone', 'app', [video])], status),
      source('other', [profile('alex-phone', 'silent')])]
    const [{ top, kind }] = peopleFor(sources, '', '')
    assert.equal(kind, 'unavailable')
    assert.equal(lastMinute(top), 0)
    assert.equal(top.total, 0)
    assert.deepEqual(top.series, [])
    assert.deepEqual(peopleFor(sources, '', 'YouTube'), [])
  }
})
