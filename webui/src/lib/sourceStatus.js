// Treat the web response and capture heartbeat independently. Time spent in
// the tab ages a snapshot even while auto-refresh is paused. Compare server
// timestamps on the server's clock, not the viewer's wall clock.
export const CAPTURE_STALE_MS = 90_000

export function sourceStatus({ data, err, lastUpdatedAt }, now) {
  if (err) return 'down'
  if (!data) return 'loading'
  if (data.db_ok !== true) return 'database'
  if (data.logger_ok !== true) return 'stalled'
  const elapsed = Math.max(0, now - lastUpdatedAt)
  if (elapsed >= CAPTURE_STALE_MS) return 'stale'
  // Older loggers only supplied the booleans. Still expire their snapshots.
  if ('logger_updated_at' in data) {
    const age = Date.parse(data.as_of) - Date.parse(data.logger_updated_at)
    if (!Number.isFinite(age) || age < -5000) return 'stalled'
    if (age + elapsed >= CAPTURE_STALE_MS) return 'stale'
  }
  return 'live'
}
