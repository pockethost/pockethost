// What the live pages share: small helpers, the API as the signed-in superuser, and following topics (Go's live.Topic).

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

const live = (() => {
  const problem = document.querySelector('[data-live-problem]')
  const wrong = (text) => {
    problem.textContent = text
    problem.hidden = !text
  }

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

  const lost = "The mothership doesn't answer, so this page is out of date."

  /**
   * Follows topics: { name: fn } calls fn with the topic's last value, and then each new one. load, if there is one, runs
   * each time the page connects, for what the topics don't have.
   */
  function follow(topics, load) {
    let client = '', retry = 0
    const connect = () => {
      const stream = new EventSource('/api/realtime')
      const again = (e) => {
        stream.close()
        client = ''
        if (e.signedOut) return wrong(e.message)
        wrong(`${e.message} Trying again…`)
        setTimeout(connect, Math.min(30000, 1000 * 2 ** retry++))
      }
      // The browser connects again by itself when the stream ends, which the server does every half hour.
      stream.addEventListener('PB_CONNECT', async (e) => {
        const { clientId } = JSON.parse(e.data)
        client = clientId
        try {
          await api('/api/realtime', { clientId, subscriptions: Object.keys(topics) })
          await load?.()
          retry = 0
          wrong('')
        } catch (e) {
          if (client === clientId) again(e)
        }
      })
      stream.addEventListener('error', () => {
        client = ''
        if (stream.readyState === EventSource.CLOSED) again(new Error(lost))
        else setTimeout(() => { if (!client && stream.readyState === EventSource.CONNECTING) wrong(`${lost} Trying again…`) }, 4000)
      })
      for (const [name, fn] of Object.entries(topics)) stream.addEventListener(name, (e) => fn(JSON.parse(e.data)))
    }
    connect()
  }

  return {
    api, follow, wrong,
    /** Puts a number in the page's elements with data-n="key". */
    put(key, value) {
      for (const e of document.querySelectorAll(`[data-n="${key}"]`)) e.textContent = value == null ? '—' : Number(value).toLocaleString()
    },
    /** Puts text in the page's element with data-text="key". */
    say(key, text) { document.querySelector(`[data-text="${key}"]`).textContent = text },
    time: (value) => Date.parse(String(value).replace(' ', 'T')),
  }
})()
