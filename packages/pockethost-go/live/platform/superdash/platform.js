// Keeps the Platform page up to date.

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
  const { api, put, say, time, wrong } = live
  const SHOWN = 48 // how many points a graph shows

  const counted = {} // the graphs' points
  let countedAt = 0, recountedAt = 0
  function onPlatform(p, byHand) {
    const counts = { ...p.statusCounts, users: p.totalUsers }
    for (const [key, n] of Object.entries(counts)) {
      put(key, n)
      if ((counted[key] ??= []).push(n || 0) > SHOWN) counted[key].shift()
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

  function tick() {
    if (countedAt && !recount.disabled) say('counted', recountedAt ? `Counted again in the database ${liveAgo(recountedAt)}.` : `Last change: ${liveAgo(countedAt)}.`)
    if (grownAt) say('grown', `The last 30 days, in UTC. Loaded ${liveAgo(grownAt)}.`)
  }

  live.follow({ 'mothership/live/platform': (p) => { onPlatform(p); tick() } }, loadGrowth)
  setInterval(tick, 1000)
}
