<script>
  import ActivityBoard from '../lib/ActivityBoard.svelte'
  import { createResource } from '../lib/resource.svelte.js'
  import { activityHref, servers, onServer, serverLabel } from '../lib/server.svelte.js'
  import { sourceStatus } from '../lib/sourceStatus.js'
  import { setAutoRefresh, setSince, trackRefreshTick, ui } from '../lib/store.svelte.js'

  let { clock, scope } = $props()
  const minutes = $derived(['5m','15m','30m'].includes(ui.since) ? Number.parseInt(ui.since) : 15)
  const feeds = (servers.list.length ? servers.list : [{ name: '' }]).map(({name}) => ({ id: name, res: createResource() }))
  let previous
  $effect(() => {
    trackRefreshTick()
    for (const { id, res } of feeds) {
      if (previous !== minutes) res.reset()
      res.load(onServer(id, '/api/clients?since=' + minutes + 'm'))
    }
    previous = minutes
  })
  const sources = $derived(feeds.map(({ id, res }) => ({
    id, label: serverLabel(id) || 'Локальный', status: sourceStatus(res, clock),
    asOf: Date.parse(res.data?.as_of) / 1000 || 0, clients: res.data?.clients || [],
  })))
</script>

<ActivityBoard {sources} {minutes} {scope} changeServer={(s) => location.hash = activityHref(s)}
  changeWindow={(n) => setSince(n + 'm')} auto={ui.autoRefresh} toggleAuto={() => setAutoRefresh(!ui.autoRefresh)} />
