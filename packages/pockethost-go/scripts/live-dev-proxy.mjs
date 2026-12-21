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
// Usage: node scripts/live-dev-proxy.mjs
//   PORT=8099  UPSTREAM=https://mothership.pockethost.io  LIVE_DIR=<path to pb_admin_ext/live>
import { readFile } from 'node:fs/promises'
import http from 'node:http'
import https from 'node:https'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const PORT = Number(process.env.PORT || 8099)
const UPSTREAM = new URL(process.env.UPSTREAM || 'https://mothership.pockethost.io')
const LIVE_DIR = path.resolve(process.env.LIVE_DIR || path.join(here, '../mothershipapp/app/pb_admin_ext/live'))
const LOCAL = `http://127.0.0.1:${PORT}`
const client = UPSTREAM.protocol === 'https:' ? https : http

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
  })
