import { test } from 'node:test'
import assert from 'node:assert/strict'
import { sourceStatus } from './sourceStatus.js'

const data = { as_of: '2026-01-01T10:00:00Z', logger_updated_at: '2026-01-01T09:59:40Z', logger_ok: true, db_ok: true, clients: [] }
const loaded = { data, lastUpdatedAt: 1000 }

test('a failed refresh must override a healthy cached snapshot', () => {
  assert.equal(sourceStatus(loaded, 1000), 'live')
  assert.equal(sourceStatus({ ...loaded, err: 'HTTP 502' }, 1001), 'down')
  assert.equal(sourceStatus({ ...loaded, data: { ...data, db_ok: false } }, 1002), 'database')
})

test('paused and legacy snapshots age out without another poll', () => {
  assert.equal(sourceStatus(loaded, 70999), 'live')
  assert.equal(sourceStatus(loaded, 71000), 'stale')
  assert.equal(sourceStatus({ ...loaded, data: { logger_ok: true, db_ok: true } }, 91000), 'stale')
  assert.equal(sourceStatus({ ...loaded, data: { ...data, logger_updated_at: null } }, 1000), 'stalled')
})
