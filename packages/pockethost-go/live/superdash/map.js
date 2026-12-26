// The Map tab: the fleet on a map, live requests drawn over it, and the clicked edge's details beside it. live.js gives
// it the edges and the requests. It draws only what it's given, and asks nobody for anything but OpenStreetMap's pictures.
const liveMap = (() => {
  // Region names are airport codes, and these are the airports' coordinates. A new region needs a row here.
  const regions = {
    ams: [52.31, 4.76], atl: [33.64, -84.43], blr: [13.2, 77.71], bom: [19.09, 72.87], cdg: [49.01, 2.55], del: [28.56, 77.1],
    dfw: [32.9, -97.04], ewr: [40.69, -74.17], fra: [50.04, 8.56], hnl: [21.32, -157.92], icn: [37.46, 126.44], itm: [34.79, 135.44],
    jnb: [-26.14, 28.25], lax: [33.94, -118.41], lhr: [51.47, -0.45], mad: [40.49, -3.57], man: [53.35, -2.28], mel: [-37.67, 144.84],
    mex: [19.44, -99.07], mia: [25.79, -80.29], nrt: [35.77, 140.39], ord: [41.98, -87.9], sao: [-23.43, -46.47], scl: [-33.39, -70.79],
    sea: [47.45, -122.31], sfo: [37.62, -122.38], sgp: [1.36, 103.99], sjc: [37.36, -121.93], sto: [59.65, 17.92], syd: [-33.95, 151.18],
  }
  const countries = {
    AR: [-38.4, -63.6], AT: [47.5, 14.5], AU: [-25.3, 133.8], BE: [50.5, 4.5], BR: [-14.2, -51.9], CA: [56.1, -106.3], CH: [46.8, 8.2],
    CL: [-35.7, -71.5], CN: [35.9, 104.2], CO: [4.6, -74.3], CZ: [49.8, 15.5], DE: [51.2, 10.4], DK: [56.3, 9.5], EG: [26.8, 30.8],
    ES: [40.5, -3.7], FI: [61.9, 25.7], FR: [46.2, 2.2], GB: [55.4, -3.4], GR: [39.1, 21.8], HK: [22.3, 114.2], ID: [-0.8, 113.9],
    IE: [53.4, -8.2], IL: [31.0, 34.8], IN: [20.6, 78.9], IR: [32.4, 53.7], IT: [41.9, 12.6], JP: [36.2, 138.3], KR: [35.9, 127.8],
    MX: [23.6, -102.5], MY: [4.2, 101.9], NG: [9.1, 8.7], NL: [52.1, 5.3], NO: [60.5, 8.5], NZ: [-40.9, 174.9], PH: [12.9, 121.8],
    PL: [51.9, 19.1], PT: [39.4, -8.0], RO: [45.9, 24.9], RU: [61.5, 105.3], SA: [23.9, 45.1], SE: [60.1, 18.6], SG: [1.35, 103.8],
    TH: [15.9, 100.9], TR: [38.9, 35.2], TW: [23.7, 121.0], UA: [48.4, 31.2], US: [39.8, -98.5], VN: [14.1, 108.3], ZA: [-30.6, 22.9],
  }

  const root = document.querySelector('.live-map')
  const part = (name) => root.querySelector(`[data-${name}]`)
  const el = (name, className, ...children) => {
    const e = document.createElement(name)
    if (className) e.className = className
    e.append(...children)
    return e
  }
  // the edges send counts as [name, count] pairs
  const byCount = (counts) => [...(counts || [])].sort((a, b) => b[1] - a[1])
  const nameOf = (edge) => edge.label || edge.edge_id

  function worldMap(box, options) {
    const map = L.map(box, { worldCopyJump: true, ...options })
    map.attributionControl.setPrefix(false)
    L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      referrerPolicy: 'origin', // their rules ask for a Referer: the dashboard's address, not the page's
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap</a> contributors',
    }).addTo(map)
    return map
  }

  // ---- the fleet ----

  // Edges beat every 10 seconds. The mothership marks one stale after 30 seconds without a heartbeat and offline after
  // 60, and so does the map.
  const states = { ok: 'sending heartbeats', risk: 'at risk', down: 'with no heartbeat' }
  const stateOf = (edge) => {
    const age = Date.now() - edge.beatAt
    if (edge.record.status === 'offline' || !(age <= 60000)) return 'down'
    if (edge.record.status === 'stale' || age > 30000) return 'risk'
    return 'ok'
  }

  const edges = new Map() // the edges' records by id, with when each last beat: live.js's, given to update()
  const dots = new Map()
  let fleet, fitted = false, selected = ''

  function openFleet() {
    if (fleet) return fleet.invalidateSize(false)
    fleet = worldMap(part('fleet'), { center: [25, 10], zoom: 2, minZoom: 1, maxZoom: 10 })
    fleet.on('click', () => select(''))
  }

  function drawDots() {
    if (!fleet) return
    for (const [id, dot] of dots) {
      if (edges.has(id)) continue
      dot.remove()
      dots.delete(id)
    }
    for (const [id, edge] of edges) {
      const at = regions[edge.record.region]
      if (!at) continue
      let dot = dots.get(id)
      if (!dot) {
        dot = L.circleMarker(at, { weight: 2, fillOpacity: 0.95 }).addTo(fleet)
        dot.bindTooltip(el('span'), { direction: 'top', offset: [0, -6] })
        dot.on('click', (e) => {
          L.DomEvent.stopPropagation(e) // not also a click on the map, which closes the details
          select(selected === id ? '' : id)
        })
        dots.set(id, dot)
      }
      const state = stateOf(edge)
      dot.setLatLng(at).setRadius(id === selected || state !== 'ok' ? 9 : 7)
      dot.getElement().setAttribute('class', `leaflet-interactive live-dot ${state}${id === selected ? ' selected' : ''}`)
      dot.setTooltipContent(el('span', '', el('strong', '', nameOf(edge.record)), ` in ${edge.record.region}`, el('br'), `Last heartbeat: ${liveAgo(edge.beatAt)}`))
      if (state !== 'ok' || id === selected) dot.bringToFront()
    }
    if (!fitted && dots.size) {
      fleet.fitBounds(L.featureGroup([...dots.values()]).getBounds(), { padding: [24, 24] })
      fitted = true
    }
  }

  function drawLegend(requests) {
    const legend = part('legend')
    if (!edges.size) return (legend.textContent = 'Waiting for the edges…')
    const dot = (state) => el('i', `live-dot ${state}`)
    const all = [...edges.values()].sort((a, b) => nameOf(a.record).localeCompare(nameOf(b.record)))
    const lines = [el('div', 'live-counts', ...Object.entries(states).map(([state, says]) =>
      el('span', '', dot(state), `${all.filter((e) => stateOf(e) === state).length} ${says}`)))]
    const wrong = all.filter((e) => stateOf(e) !== 'ok')
    if (wrong.length) {
      lines.push(el('div', 'live-counts', ...wrong.map((e) => el('span', '', dot(stateOf(e)), el('strong', '', nameOf(e.record)), `: last heartbeat ${liveAgo(e.beatAt)}`))))
    }
    const lost = all.filter((e) => !regions[e.record.region]).map((e) => nameOf(e.record))
    if (lost.length) lines.push(el('div', '', `The map has no place for: ${lost.join(', ')}.`))
    if (requests) lines.push(el('div', '', requests))
    if (!selected) lines.push(el('div', '', el('small', '', 'Click an edge to see its details.')))
    legend.replaceChildren(...lines)
  }

  // ---- one edge's details ----

  // Countries grow into view and fade out over 30 seconds, so the picture doesn't jump with every heartbeat.
  const RISE = 2400, FADE = 30000
  const heats = new Map() // by edge: { at, spots: { country: { shown, target } } }
  const views = new Map() // by edge: where its map was left
  const spots = new Map()
  let heat, heatFrame = 0, heatDrawn = 0

  function age(id) {
    const h = heats.get(id), now = performance.now(), dt = now - h.at
    h.at = now
    for (const [code, s] of Object.entries(h.spots)) {
      s.shown += (s.target - s.shown) * Math.min(1, dt / (s.target ? RISE : FADE))
      if (!s.target && s.shown < 0.08) delete h.spots[code]
    }
    return h.spots
  }

  function warm(id, counts) {
    if (!heats.has(id)) heats.set(id, { at: performance.now(), spots: {} })
    const now = age(id)
    for (const s of Object.values(now)) s.target = 0
    for (const [raw, count] of byCount(counts).slice(0, 32)) {
      const code = raw.trim().toUpperCase()
      if (/^[A-Z]{2}$/.test(code)) (now[code] ??= { shown: 0 }).target = Number(count) || 0
    }
  }

  const flag = (code) => String.fromCodePoint(...[...code].map((c) => 0x1f1e6 - 65 + c.charCodeAt(0)))

  function drawHeat(now = performance.now()) {
    heatFrame = selected && !root.closest('[hidden]') ? requestAnimationFrame(drawHeat) : 0
    if (!heatFrame || now - heatDrawn < 48) return
    heatDrawn = now
    const rows = Object.entries(age(selected)).map(([code, s]) => [code, s.shown]).filter(([, n]) => n > 0.08).sort((a, b) => b[1] - a[1])
    const seen = new Set()
    for (const [code, count] of rows.slice(0, 24)) {
      if (!countries[code]) continue
      seen.add(code)
      const strength = count / rows[0][1], radius = 5 + strength * 16, opacity = 0.18 + strength * 0.62
      let spot = spots.get(code)
      if (!spot) {
        const bloom = L.circleMarker(countries[code], { weight: 0, interactive: false }).addTo(heat)
        const core = L.circleMarker(countries[code], { weight: 1.2 }).bindTooltip('', { direction: 'top', sticky: true }).addTo(heat)
        spots.set(code, (spot = { bloom, core }))
      }
      spot.bloom.setRadius(radius * 1.65).setStyle({ fillOpacity: opacity * 0.28 })
      spot.core.setRadius(radius).setStyle({ fillOpacity: opacity }).setTooltipContent(`${code}: about ${Math.round(count)} requests`)
      for (const m of [spot.bloom, spot.core]) m.getElement().classList.add('live-hot')
      for (const m of [spot.bloom, spot.core]) m.getElement().classList.toggle('most', strength >= 0.82)
    }
    for (const [code, spot] of spots) {
      if (seen.has(code)) continue
      spot.bloom.remove()
      spot.core.remove()
      spots.delete(code)
    }
    part('countries').replaceChildren(...(rows.length
      ? rows.slice(0, 4).map(([code, count]) => el('span', '', `${flag(code)} ${code} `, el('strong', '', String(Math.round(count)))))
      : [el('small', '', 'No countries in the last heartbeat.')]))
  }

  function openHeat() {
    if (!heat) {
      heat = worldMap(part('heat'), { minZoom: 1, maxZoom: 18, center: [20, 0], zoom: 1 })
      heat.on('moveend', () => selected && views.set(selected, [heat.getCenter(), heat.getZoom()]))
    }
    heat.invalidateSize(false)
    heat.setView(...(views.get(selected) ?? [[20, 0], 1]), { animate: false })
    if (!heatFrame) drawHeat()
  }

  function drawDetails() {
    const edge = edges.get(selected)
    if (!edge) return
    const { record } = edge, stats = record.stats || {}, errors = stats.errors || 0
    const text = (name, says) => { root.querySelector(`[data-text="${name}"]`).textContent = says }
    text('name', nameOf(record))
    text('edge_id', record.edge_id)
    text('seen', `Last heartbeat: ${liveAgo(edge.beatAt)}.`)
    text('beats', `Heartbeats since you opened this page: ${edge.beats}.`)
    text('requests', liveCount(stats.requests || 0, 'request'))
    text('errors', liveCount(errors, 'error'))
    root.querySelector('[data-text="errors"]').classList.toggle('some', errors > 0)
    for (const badge of root.querySelectorAll('[data-status]')) badge.hidden = badge.dataset.status !== (record.status || 'unknown')
    liveSpark(root.querySelector('[data-spark="edge"]'), [edge.requests, edge.errors], ['Requests', 'Errors'])
    for (const [name, counts] of [['hosts', stats.hosts], ['ips', stats.ips]]) {
      const rows = byCount(counts).slice(0, 5).map(([key, n]) => el('tr', '', el('td', '', key), el('td', '', Number(n).toLocaleString())))
      if (!rows.length) {
        const none = el('td', '', el('small', '', 'None in the last heartbeat.'))
        none.colSpan = 2
        rows.push(el('tr', '', none))
      }
      root.querySelector(`[data-rows="${name}"]`).replaceChildren(...rows)
    }
    document.getElementById('live-raw').textContent = JSON.stringify(stats, null, 2)
  }

  function select(id) {
    if (id === selected) return
    selected = id
    const side = part('edge')
    root.classList.toggle('open', !!id)
    side.inert = !id
    if (id) {
      for (const spot of spots.values()) for (const m of Object.values(spot)) m.remove()
      spots.clear()
      drawDetails()
      openHeat()
      if (side.offsetTop > root.offsetTop + 1) side.scrollIntoView({ behavior: 'smooth' }) // on a phone it's below the map
    }
    drawDots()
  }
  part('close').addEventListener('click', () => select(''))
  // The map gets narrower or wider while the details slide, and Leaflet has to measure it again. On another tab it has no
  // size, and measuring that would move the map.
  new ResizeObserver(([{ contentRect }]) => { if (contentRect.width) fleet?.invalidateSize({ pan: false }) }).observe(part('fleet'))

  // ---- live requests ----

  // The edges send a sample of the requests that entered them, once a second. A request that another edge served is a
  // round trip: a pale blue point goes there, and one in the answer's color comes back. One that the edge served itself
  // is a ring.
  const MOST = 600 // points at once; more are left out
  const OUT = [147, 197, 253]
  const shots = []
  let shotFrame = 0

  const colorOf = (status) => (status >= 500 ? [248, 113, 113] : status >= 400 ? [251, 191, 36] : [74, 222, 128])

  function shoot(events) {
    if (!fleet || document.hidden) return
    const at = {}
    for (const { record } of edges.values()) at[record.edge_id] = regions[record.region]
    const now = performance.now()
    for (const ev of events) {
      if (shots.length >= MOST) break
      const from = at[ev.from], to = at[ev.to]
      if (!from) continue
      const local = !to || ev.to === ev.from
      shots.push({
        from, to, local, color: colorOf(ev.status),
        start: now + Math.random() * 950, // a batch is about a second of requests, spread over the next one
        lasts: local ? 900 : 1400 + Math.min(1400, Math.hypot(to[0] - from[0], to[1] - from[1]) * 10),
      })
    }
    shotFrame ||= requestAnimationFrame(drawShots)
  }

  // The way from a to b bends to one side by a fifth of its length.
  function along(a, b, t) {
    const u = 1 - t, cx = (a.x + b.x) / 2 - (b.y - a.y) * 0.2, cy = (a.y + b.y) / 2 + (b.x - a.x) * 0.2
    return [u * u * a.x + 2 * u * t * cx + t * t * b.x, u * u * a.y + 2 * u * t * cy + t * t * b.y]
  }

  function drawShots(now) {
    const canvas = part('shots'), { clientWidth: w, clientHeight: h } = canvas, dpr = devicePixelRatio || 1
    if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
      canvas.width = Math.round(w * dpr)
      canvas.height = Math.round(h * dpr)
    }
    const g = canvas.getContext('2d')
    g.setTransform(dpr, 0, 0, dpr, 0, 0)
    g.clearRect(0, 0, w, h)
    for (let i = shots.length - 1; i >= 0; i--) if (now - shots[i].start > shots[i].lasts) shots.splice(i, 1)
    for (const s of shots) {
      const t = (now - s.start) / s.lasts
      if (t < 0) continue
      const a = fleet.latLngToContainerPoint(s.from)
      if (s.local) {
        g.beginPath()
        g.arc(a.x, a.y, 6 + t * 16, 0, Math.PI * 2)
        g.strokeStyle = `rgba(${s.color},${(1 - t) * 0.8})`
        g.lineWidth = 2
        g.stroke()
        continue
      }
      const b = fleet.latLngToContainerPoint(s.to), back = t >= 0.5, leg = back ? t * 2 - 1 : t * 2
      for (let k = 6; k >= 0; k--) { // the tail, then the point
        const tk = leg - k * 0.07
        if (tk < 0) continue
        g.beginPath()
        g.arc(...along(a, b, back ? 1 - tk : tk), k ? 2.2 - k * 0.2 : 3.2, 0, Math.PI * 2)
        g.fillStyle = `rgba(${back ? s.color : OUT},${k ? (1 - k / 7) * 0.5 : 1})`
        g.fill()
      }
    }
    shotFrame = shots.length ? requestAnimationFrame(drawShots) : 0
  }

  return {
    edges,
    warm,
    shoot,
    /** The tab was opened. */
    open() {
      openFleet()
      if (selected) openHeat()
    },
    /** The tab was left. */
    close() { shots.length = 0 },
    /** An edge is gone. */
    forget(id) {
      edges.delete(id)
      heats.delete(id)
      if (selected === id) select('')
    },
    /** Draws what changed. requests is the legend's line about them. */
    draw(requests) {
      drawDots()
      drawLegend(requests)
      if (selected) drawDetails()
    },
  }
})()
