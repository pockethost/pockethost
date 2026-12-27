<%# stats.js fills in every data-n and data-text. %>
<%
const ui = require('ui')

const n = (key) => ui.html(`<span data-n="${key}">…</span>`)
const subscribers = [['totalFreeSubscribers', 'Free'], ['totalProSubscribers', 'Premium'], ['totalProMonthSubscribers', 'Premium monthly'],
  ['totalProYearSubscribers', 'Premium yearly'], ['totalLegacySubscribers', 'Legacy'], ['totalFounderSubscribers', 'Founder'], ['totalFlounderSubscribers', 'Flounder']]
const windows = ['LastHour', 'Last24Hours', 'Last7Days', 'Last30Days']
-%>
<div role="alert" data-live-problem hidden></div>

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

<script src="<%= asset('/live/live.js') %>" defer></script>
<script src="<%= asset('/platform-stats/stats.js') %>" defer></script>
