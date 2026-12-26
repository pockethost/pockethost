// Keeps the Live page up to date: it follows the mothership's realtime topics, and switches between the tabs without
// loading the page again. The topics are in cmd/pockethost/mothership_live*.go.

/** "12 seconds ago", for a time in milliseconds. */
const liveAgo = (at) => {
  const s = Math.max(0, Math.round((Date.now() - at) / 1000))
  if (!at || Number.isNaN(s)) return 'never'
  if (s < 5) return 'just now'
  if (s < 120) return `${s} seconds ago`
  if (s < 7200) return `${Math.round(s / 60)} minutes ago`
  if (s < 172800) return `${Math.round(s / 3600)} hours ago`
  return new Date(at).toLocaleString()
}

const liveCount = (n, one) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`

const liveSvg = (name, attrs, ...children) => {
  const e = document.createElementNS('http://www.w3.org/2000/svg', name)
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v)
  e.append(...children)
  return e
}

/** Draws a small graph of the last values into box: an area for one list, or a line for each of several. */
const liveSpark = (box, lists, names) => {
  const width = 100, height = 40, most = Math.max(...lists.flat(), 0)
  if (!lists[0].length) return box.replaceChildren()
  const line = (values) => (values.length > 1 ? values : [values[0], values[0]])
    .map((v, i, all) => `${((i / (all.length - 1)) * width).toFixed(2)},${(height - 2 - (most ? v / most : 0) * (height - 4)).toFixed(2)}`).join(' ')
  const says = names ? names.map((n, i) => `${n}: ${lists[i].join(', ')}`).join('. ') : lists[0].join(', ')
  const svg = liveSvg('svg', { viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: 'none', 'aria-hidden': 'true' }, liveSvg('title', {}, says))
  if (lists.length === 1) svg.append(liveSvg('polygon', { points: `0,${height} ${line(lists[0])} ${width},${height}` }))
  lists.forEach((values, i) => svg.append(liveSvg('polyline', { points: line(values), class: `line-${i}` })))
  box.replaceChildren(svg)
}

{
  const SHOWN = 48 // how many points a graph shows
  const TOPICS = { edges: 'edges/*', platform: 'mothership/live/platform', stats: 'mothership/live/view-stats', requests: 'mothership/live/requests' }

  const panels = Object.fromEntries([...document.querySelectorAll('[data-live]')].map((p) => [p.dataset.live, p]))
  const put = (key, value) => {
    for (const e of document.querySelectorAll(`[data-n="${key}"]`)) e.textContent = value == null ? '—' : Number(value).toLocaleString()
  }
  const say = (key, text) => { document.querySelector(`[data-text="${key}"]`).textContent = text }
  const keep = (list, value) => { if (list.push(value) > SHOWN) list.shift() }
  const time = (value) => Date.parse(String(value).replace(' ', 'T'))

  const problem = document.querySelector('[data-live-problem]')
  const wrong = (text) => {
    problem.textContent = text
    problem.hidden = !text
  }

  // ---- the API, as the signed-in superuser ----

  let token = '', tokenUntil = 0
  async function api(path, body) {
    if (Date.now() > tokenUntil) {
      const res = await fetch('/_/live/token', { method: 'POST' })
      if (res.status === 401) throw Object.assign(new Error('You are signed out. Load the page again to sign in.'), { signedOut: true })
      if (!res.ok) throw new Error(`The mothership refused this page's sign-in (${res.status}).`)
      token = (await res.json()).token
      tokenUntil = Date.now() + 45000 // it lasts a minute
    }
    const res = await fetch(path, {
      method: body ? 'POST' : 'GET',
      headers: { Authorization: token, ...(body && { 'Content-Type': 'application/json' }) },
      body: body && JSON.stringify(body),
    })
    if (!res.ok) throw new Error(`The mothership refused a request (${res.status}).`)
    return res.status === 204 ? null : res.json()
  }

  // ---- edges ----

  // A heartbeat changes last_seen, and the mothership marking an edge stale doesn't. While the page is open a heartbeat's
  // time is when it arrived here, so a clock that's off colors nothing.
  function edgeChanged(record, live) {
    const { edges, warm } = liveMap
    const edge = edges.get(record.id) ?? { beatAt: 0, beats: 0, requests: [], errors: [] }
    const beat = edge.record?.last_seen !== record.last_seen, first = !edge.record
    edge.record = record
    edges.set(record.id, edge)
    if (!beat) return
    edge.beatAt = live && !first ? Date.now() : Math.min(time(record.last_seen) || 0, Date.now())
    if (!record.last_seen) return
    edge.beats++
    keep(edge.requests, record.stats?.requests || 0)
    keep(edge.errors, record.stats?.errors || 0)
    warm(record.id, record.stats?.countries)
  }

  async function loadEdges() {
    const { items } = await api('/api/collections/edges/records?perPage=1000&skipTotal=1&sort=edge_id')
    for (const id of [...liveMap.edges.keys()]) if (!items.some((r) => r.id === id)) liveMap.forget(id)
    for (const record of items) edgeChanged(record, false)
  }

  // ---- live requests ----

  const batches = [] // { at, total, drawn }, of the last 5 seconds
  function onRequests(batch) {
    if (!Array.isArray(batch.events)) return
    batches.push({ at: performance.now(), total: Number(batch.total) || 0, drawn: batch.events.length })
    liveMap.shoot(batch.events)
  }
  function requestRate() {
    while (batches.length && performance.now() - batches[0].at > 5000) batches.shift()
    if (!following) return ''
    if (!batches.length) return 'Waiting for the edges to send live requests. It takes up to 10 seconds.'
    const each = (key) => {
      const n = batches.reduce((sum, b) => sum + b[key], 0) / 5
      return n >= 10 ? Math.round(n).toLocaleString() : n.toFixed(1)
    }
    return `Live requests: ${each('total')} a second in the whole fleet, ${each('drawn')} of them drawn.`
  }

  // ---- platform ----

  const counted = {} // the graphs' points
  let countedAt = 0, recountedAt = 0
  function onPlatform(p, byHand) {
    const counts = { ...p.statusCounts, users: p.totalUsers }
    for (const [key, n] of Object.entries(counts)) {
      put(key, n)
      keep((counted[key] ??= []), n || 0)
      const box = document.querySelector(`[data-spark="${key}"]`)
      if (box) liveSpark(box, [counted[key]])
    }
    put('verified', p.verifiedUsers)
    put('unverified', p.unverifiedUsers)
    countedAt = time(p.updatedAt)
    recountedAt = byHand ? countedAt : 0
  }

  // The last 30 days in UTC, as the database counts them.
  let grownAt = 0
  async function loadGrowth() {
    const { items } = await api('/api/collections/growth_by_day/records?perPage=40&skipTotal=1&sort=-created_day')
    const byDay = new Map(items.map((r) => [String(r.created_day).slice(0, 10), r]))
    const days = Array.from({ length: 30 }, (_, i) => {
      const day = new Date(Date.now() - (29 - i) * 86400000).toISOString().slice(0, 10), r = byDay.get(day)
      return { day, users: Number(r?.users_count) || 0, instances: Number(r?.instances_count) || 0 }
    })
    const kinds = ['users', 'instances'], width = 900, height = 160, step = width / days.length
    const most = Math.max(1, ...days.flatMap((d) => [d.users, d.instances]))
    const svg = liveSvg('svg', { viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: 'none', role: 'img', 'aria-label': 'New users and instances on each of the last 30 days' })
    days.forEach((d, i) => {
      svg.append(liveSvg('g', {}, liveSvg('title', {}, `${d.day}: ${liveCount(d.users, 'user')}, ${liveCount(d.instances, 'instance')}`),
        liveSvg('rect', { class: 'hit', x: i * step, y: 0, width: step, height }),
        ...kinds.map((kind, k) => {
          const h = (d[kind] / most) * height
          return liveSvg('rect', { class: kind, x: i * step + step * (0.14 + k * 0.37), y: height - h, width: step * 0.35, height: h })
        })))
    })
    const from = document.createElement('span'), to = document.createElement('span'), axis = document.createElement('div')
    from.textContent = days[0].day
    to.textContent = days.at(-1).day
    axis.append(from, to)
    document.querySelector('[data-growth]').replaceChildren(svg, axis)
    put('growthUsers', days.reduce((n, d) => n + d.users, 0))
    put('growthInstances', days.reduce((n, d) => n + d.instances, 0))
    grownAt = Date.now()
  }

  const recount = document.querySelector('[data-recount]')
  recount.addEventListener('click', async () => {
    recount.disabled = true
    wrong('')
    say('counted', 'Counting in the database…')
    try {
      onPlatform(await api('/api/admin/live/platform/refresh', {}), true)
      await loadGrowth()
    } catch (e) {
      wrong(e.message)
    }
    recount.disabled = false
    tick()
  })

  // ---- stats ----

  let viewedAt = 0
  function onStats(v) {
    for (const [key, n] of Object.entries(v)) if (key !== 'updatedAt') put(key, n)
    viewedAt = time(v.updatedAt)
  }

  // ---- following the topics ----

  // Subscribing to the requests is what makes the edges send them, so it's done only while the map is shown.
  let tab, client = '', following = false, asking = Promise.resolve()
  function follow() {
    asking = asking.then(async () => {
      if (!client) return
      const requests = tab === 'map'
      await api('/api/realtime', { clientId: client, subscriptions: [TOPICS.edges, TOPICS.platform, TOPICS.stats, ...(requests ? [TOPICS.requests] : [])] })
      following = requests
    })
    return asking.catch((e) => { asking = Promise.resolve(); throw e })
  }

  const lost = "The mothership doesn't answer, so this page is out of date."
  let retry = 0
  function connect() {
    const stream = new EventSource('/api/realtime')
    const on = (topic, fn) => stream.addEventListener(topic, (e) => fn(JSON.parse(e.data)))
    const again = (e) => {
      stream.close()
      client = ''
      following = false
      if (e.signedOut) return wrong(e.message)
      wrong(`${e.message} Trying again…`)
      setTimeout(connect, Math.min(30000, 1000 * 2 ** retry++))
    }
    // The browser connects again by itself when the stream ends, which the server does every half hour.
    on('PB_CONNECT', async ({ clientId }) => {
      client = clientId
      try {
        await follow()
        await Promise.all([loadEdges(), loadGrowth()])
        retry = 0
        wrong('')
        tick()
      } catch (e) {
        if (client === clientId) again(e)
      }
    })
    stream.addEventListener('error', () => {
      client = ''
      following = false
      if (stream.readyState === EventSource.CLOSED) again(new Error(lost))
      else setTimeout(() => { if (!client && stream.readyState === EventSource.CONNECTING) wrong(`${lost} Trying again…`) }, 4000)
    })
    on(TOPICS.edges, ({ action, record }) => {
      if (action === 'delete') liveMap.forget(record.id)
      else edgeChanged(record, true)
      if (tab === 'map') liveMap.draw(requestRate())
    })
    on(TOPICS.platform, (p) => onPlatform(p))
    on(TOPICS.stats, onStats)
    on(TOPICS.requests, onRequests)
  }

  // ---- tabs, and what changes with the clock ----

  function tick() {
    if (tab === 'map') liveMap.draw(requestRate())
    if (countedAt && !recount.disabled) say('counted', recountedAt ? `Counted again in the database ${liveAgo(recountedAt)}.` : `Last change: ${liveAgo(countedAt)}.`)
    if (grownAt) say('grown', `The last 30 days, in UTC. Loaded ${liveAgo(grownAt)}.`)
    if (viewedAt) say('viewed', `The mothership counts these every minute, last ${liveAgo(viewedAt)}.`)
  }

  // The dashboard's own tabs are links to three addresses of this page.
  const tabOf = (path) => {
    const [, name] = /^\/_\/live(?:\/(\w*))?\/?$/.exec(path) ?? []
    return name === undefined ? (/^\/_\/live\/?$/.test(path) ? 'map' : undefined) : name || 'map'
  }
  const links = [...document.querySelectorAll('main nav a')].filter((a) => panels[tabOf(a.pathname)])
  function show(name) {
    tab = name
    for (const [key, panel] of Object.entries(panels)) panel.hidden = key !== name
    for (const a of links) {
      if (tabOf(a.pathname) !== name) a.removeAttribute('aria-current')
      else a.setAttribute('aria-current', 'page')
    }
    if (name === 'map') liveMap.open()
    else liveMap.close()
    tick()
  }
  const change = (name) => {
    const title = links.find((a) => tabOf(a.pathname) === name)?.textContent
    if (title) document.title = title + document.title.slice(document.title.indexOf(' - '))
    show(name)
    follow().catch((e) => wrong(e.message))
  }
  for (const a of links) {
    a.addEventListener('click', (e) => {
      if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
      e.preventDefault()
      if (tabOf(a.pathname) === tab) return
      history.pushState(null, '', a.href)
      change(tabOf(a.pathname))
    })
  }
  addEventListener('popstate', () => { if (panels[tabOf(location.pathname)]) change(tabOf(location.pathname)) })

  show(tabOf(location.pathname))
  connect()
  setInterval(tick, 1000)
}
