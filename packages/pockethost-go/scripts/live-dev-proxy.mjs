#!/usr/bin/env node
// Develop the mothership admin's Live page (mothershipapp/app/pb_admin_ext/live) against a running mothership,
// without rebuilding or redeploying it.
//
// Serves on http://127.0.0.1:$PORT and passes every request to $UPSTREAM, except:
//   GET /_/extensions.js         built from the local live/main.js on each request (wrapped as PocketBase wraps it)
//   GET /_/extensions/live/...   files from the local live/ folder
// Edit main.js or style.css, reload the tab. Sign in at http://127.0.0.1:$PORT/_/ with a superuser of $UPSTREAM.
// Everything else (admin UI, REST, realtime) is the upstream's, so writes made from the page go to the upstream.
// Only the live extension is loaded; the upstream's other admin extensions (llm, vacuum, branding) are not.
//
// FAKE_LIVE=1 also writes made-up batches on the live requests topic (mothership/live/requests) into the realtime
// stream every second, as the edges would (edge/live.go), so the Live map's request animation can be worked on before
// any edge sends real ones. FAKE_LIVE_EDGES lists the edge ids to use (default: one per region the map knows).
//
// Usage: node scripts/live-dev-proxy.mjs
//   PORT=8099  UPSTREAM=https://mothership.pockethost.io  LIVE_DIR=<path to pb_admin_ext/live>  FAKE_LIVE=1
import { readFile } from 'node:fs/promises'
import http from 'node:http'
import https from 'node:https'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const PORT = Number(process.env.PORT || 8099)
const UPSTREAM = new URL(process.env.UPSTREAM || 'https://mothership.pockethost.io')
const LIVE_DIR = path.resolve(process.env.LIVE_DIR || path.join(here, '../../server/src/mothership-app/pb_admin_ext/live'))
const LOCAL = `http://127.0.0.1:${PORT}`
const client = UPSTREAM.protocol === 'https:' ? https : http
const FAKE_LIVE = process.env.FAKE_LIVE === '1'
const FAKE_LIVE_TOPIC = 'mothership/live/requests'
const FAKE_LIVE_EDGES = (
  process.env.FAKE_LIVE_EDGES ||
  'ams-1,atl-1,blr-1,bom-1,cdg-1,del-1,dfw-1,ewr-1,fra-1,hnl-1,icn-1,itm-1,jnb-1,lax-1,lhr-1,mad-1,man-1,mel-1,' +
    'mex-1,mia-1,nrt-1,ord-1,sao-1,scl-1,sea-1,sfo,sgp-1,sjc-1,sto-1,syd-1'
).split(',')

const TYPES = {
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.json': 'application/json',
  '.map': 'application/json',
}
const NO_STORE = { 'cache-control': 'no-store' }

function log(...args) {
  console.log(new Date().toISOString().slice(11, 19), ...args)
}

async function serveLocal(req, res, pathname) {
  try {
    if (pathname === '/_/extensions.js') {
      const main = await readFile(path.join(LIVE_DIR, 'main.js'), 'utf8')
      res.writeHead(200, { 'content-type': 'text/javascript', ...NO_STORE })
      res.end(`await (async function(){${main}})();`)
      return
    }
    const rel = decodeURIComponent(pathname.slice('/_/extensions/live/'.length))
    const file = path.resolve(LIVE_DIR, rel)
    if (!file.startsWith(LIVE_DIR + path.sep)) {
      res.writeHead(403).end()
      return
    }
    const body = await readFile(file)
    res.writeHead(200, { 'content-type': TYPES[path.extname(file)] || 'application/octet-stream', ...NO_STORE })
    res.end(body)
  } catch (err) {
    log('local', pathname, String(err))
    res.writeHead(err.code === 'ENOENT' ? 404 : 500, { 'content-type': 'text/plain' }).end(String(err))
  }
}

// fakeBatch is one edge's made-up second: mostly local requests, some forwarded, a few 4xx and 5xx.
function fakeBatch(edgeId) {
  const pick = (a) => a[Math.floor(Math.random() * a.length)]
  const n = Math.floor(Math.random() * Math.random() * 40)
  const events = []
  const routes = {}
  for (let i = 0; i < n; i++) {
    const to = Math.random() < 0.6 ? edgeId : pick(FAKE_LIVE_EDGES)
    const r = Math.random()
    const status = r < 0.02 ? 502 : r < 0.1 ? 404 : 200
    routes[to] = (routes[to] || 0) + 1
    if (events.length < 20) events.push({ at: Date.now(), from: edgeId, to, status, ms: 20 + Math.floor(Math.random() * 200) })
  }
  return { edge_id: edgeId, since: Date.now() - 1000, until: Date.now(), total: n, routes, events, fake: true }
}

// injectFakeLive writes whole SSE messages only: the upstream's bytes are passed on up to each message's end ("\n\n"),
// and fake messages go between them.
function injectFakeLive(upRes, res) {
  let pending = ''
  let n = 0
  const timer = setInterval(() => {
    for (const id of FAKE_LIVE_EDGES) {
      res.write(`id:fake${n++}\nevent:${FAKE_LIVE_TOPIC}\ndata:${JSON.stringify(fakeBatch(id))}\n\n`)
    }
  }, 1000)
  upRes.setEncoding('utf8')
  upRes.on('data', (chunk) => {
    pending += chunk
    const end = pending.lastIndexOf('\n\n')
    if (end >= 0) {
      res.write(pending.slice(0, end + 2))
      pending = pending.slice(end + 2)
    }
  })
  upRes.on('end', () => {
    clearInterval(timer)
    res.end(pending)
  })
  res.on('close', () => clearInterval(timer))
}

function proxy(req, res) {
  const headers = { ...req.headers, host: UPSTREAM.host }
  delete headers.origin
  delete headers.referer
  const up = client.request(
    { protocol: UPSTREAM.protocol, hostname: UPSTREAM.hostname, port: UPSTREAM.port || undefined, method: req.method, path: req.url, headers },
    (upRes) => {
      const out = { ...upRes.headers }
      if (out.location) out.location = out.location.replace(UPSTREAM.origin, LOCAL)
      res.writeHead(upRes.statusCode || 502, out)
      if (FAKE_LIVE && req.method === 'GET' && new URL(req.url, LOCAL).pathname === '/api/realtime') {
        injectFakeLive(upRes, res)
        return
      }
      upRes.pipe(res)
    }
  )
  up.on('error', (err) => {
    log('upstream', req.method, req.url, String(err))
    if (!res.headersSent) res.writeHead(502, { 'content-type': 'text/plain' })
    res.end(`upstream error: ${err}`)
  })
  res.on('close', () => up.destroy()) // the browser went away (e.g. a closed realtime stream)
  req.pipe(up)
}

http
  .createServer((req, res) => {
    const pathname = new URL(req.url, LOCAL).pathname
    if (req.method === 'GET' && (pathname === '/_/extensions.js' || pathname.startsWith('/_/extensions/live/'))) {
      serveLocal(req, res, pathname)
      return
    }
    proxy(req, res)
  })
  .listen(PORT, '127.0.0.1', () => {
    log(`live dev proxy on ${LOCAL}/_/#/live -> ${UPSTREAM.origin}, live extension from ${LIVE_DIR}`)
    if (FAKE_LIVE) log(`FAKE_LIVE: made-up batches on ${FAKE_LIVE_TOPIC} for ${FAKE_LIVE_EDGES.length} edges`)
  })
