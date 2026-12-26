<%# The whole page, with all three tabs in it and one shown: tab. live.js fills in every data-n, data-spark and data-text. %>
<%
const ui = require('ui')
ctx.req.event.get('superdash').allowMap() // OpenStreetMap's pictures, which the page's security policy blocks otherwise

const n = (key) => ui.html(`<span data-n="${key}">…</span>`)
const spark = (key) => ui.html(`<span class="live-spark" data-spark="${key}"></span>`)
const statuses = [['running', 'Running'], ['starting', 'Starting'], ['porting', 'Porting'], ['vacuuming', 'Vacuuming'], ['idle', 'Idle'], ['failed', 'Failed']]
const subscribers = [['totalFreeSubscribers', 'Free'], ['totalProSubscribers', 'Premium'], ['totalProMonthSubscribers', 'Premium monthly'],
  ['totalProYearSubscribers', 'Premium yearly'], ['totalLegacySubscribers', 'Legacy'], ['totalFounderSubscribers', 'Founder'], ['totalFlounderSubscribers', 'Flounder']]
const windows = ['LastHour', 'Last24Hours', 'Last7Days', 'Last30Days']
-%>
<link rel="stylesheet" href="<%= asset('/collections/leaflet-1.9.4/leaflet.css') %>">
<link rel="stylesheet" href="<%= asset('/live/live.css') %>">
<div role="alert" data-live-problem hidden></div>

<section data-live="map" aria-label="Map"<% if (tab !== 'map') { %> hidden<% } %>>
<div class="live-map">
  <div class="live-view">
    <div class="live-tiles" data-fleet></div>
    <canvas class="live-shots" data-shots></canvas>
    <div class="live-legend" data-legend>Waiting for the edges…</div>
  </div>
  <aside class="live-side" aria-label="Edge" data-edge inert>
    <div class="live-edge">
      <div class="live-edge-head">
        <div><h2 data-text="name"></h2><code data-text="edge_id"></code></div>
        <span data-status="online"><%- ui.badge('online', 'ok') %></span>
        <span data-status="stale"><%- ui.badge('stale', 'warn') %></span>
        <span data-status="offline"><%- ui.badge('offline', 'bad') %></span>
        <span data-status="unknown"><%- ui.badge('unknown') %></span>
        <%- ui.button({ icon: 'x', title: 'Close', small: true, type: 'button', 'data-close': true }) %>
      </div>
      <p><small><span data-text="seen"></span><br><span data-text="beats"></span></small></p>
      <h3>Requests in the last heartbeat</h3>
      <p class="live-traffic"><strong data-text="requests"></strong> <strong data-text="errors"></strong></p>
      <span class="live-spark" data-spark="edge"></span>
      <h3>Where the visitors are</h3>
      <div class="live-tiles live-heat" data-heat></div>
      <p class="live-countries" data-countries></p>
      <h3>Busiest hosts</h3>
      <%- ui.table({ columns: ['Host', { label: 'Requests', numeric: true }], rows: [], body: { 'data-rows': 'hosts' } }) %>
      <h3>Busiest IP addresses</h3>
      <%- ui.table({ columns: ['IP address', { label: 'Requests', numeric: true }], rows: [], body: { 'data-rows': 'ips' } }) %>
      <%- ui.details('Everything in the last heartbeat', ui.code('', { id: 'live-raw' })) %>
    </div>
  </aside>
</div>
<p><small>Each dot is an edge, colored by how long ago its last heartbeat arrived. A moving point is a live request: pale blue on its way to the edge that serves it, then green on its way back, or yellow for a 4xx answer and red for a 5xx. A ring is a request that the edge served itself.</small></p>
</section>

<section data-live="platform" aria-label="Platform"<% if (tab !== 'platform') { %> hidden<% } %>>
<%- ui.heading('Instances', ui.button({ label: 'Recount', icon: 'refresh-cw', type: 'button', title: 'Count the instances and users in the database again', 'data-recount': true })) %>
<%- ui.stats(...statuses.map(([key, label]) => ui.stat(label, n(key), spark(key)))) %>
<%- ui.heading('Users') %>
<%- ui.stats(ui.stat('Users', n('users'), spark('users')), ui.stat('Verified', n('verified')), ui.stat('Unverified', n('unverified'))) %>
<p><small data-text="counted">Waiting for the counts…</small></p>
<%- ui.heading('New users and instances by day') %>
<figure class="live-growth">
  <figcaption><span class="users">Users: <%- n('growthUsers') %></span><span class="instances">Instances: <%- n('growthInstances') %></span></figcaption>
  <div data-growth></div>
</figure>
<p><small data-text="grown">Loading the last 30 days…</small></p>
</section>

<section data-live="stats" aria-label="Stats"<% if (tab !== 'stats') { %> hidden<% } %>>
<%- ui.heading('Verified totals') %>
<%- ui.stats(ui.stat('Users', n('totalUsers')), ui.stat('Instances', n('totalInstances'))) %>
<%- ui.heading('Subscribers') %>
<%- ui.stats(...subscribers.map(([key, label]) => ui.stat(label, n(key)))) %>
<%- ui.heading('Activity') %>
<%- ui.table({
  columns: ['', ...['Last hour', 'Last 24 hours', 'Last 7 days', 'Last 30 days'].map((label) => ({ label, numeric: true }))],
  rows: [['New users', 'newUsers'], ['New instances', 'newInstances'], ['Active instances', 'totalInstances']].map(([label, key]) => [label, ...windows.map((w) => n(key + w))]),
}) %>
<p><small>An instance is active in a period if its record changed in it. <span data-text="viewed">Loading the stats…</span></small></p>
</section>

<script src="<%= asset('/collections/leaflet-1.9.4/leaflet.js') %>" defer></script>
<script src="<%= asset('/live/map.js') %>" defer></script>
<script src="<%= asset('/live/live.js') %>" defer></script>
