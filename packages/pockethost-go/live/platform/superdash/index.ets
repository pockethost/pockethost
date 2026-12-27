<%# platform.js fills in every data-n, data-spark and data-text. %>
<%
const ui = require('ui')

const n = (key) => ui.html(`<span data-n="${key}">…</span>`)
const spark = (key) => ui.html(`<span class="live-spark" data-spark="${key}"></span>`)
const statuses = [['running', 'Running'], ['starting', 'Starting'], ['porting', 'Porting'], ['vacuuming', 'Vacuuming'], ['idle', 'Idle'], ['failed', 'Failed']]
-%>
<link rel="stylesheet" href="<%= asset('/platform/platform.css') %>">
<div role="alert" data-live-problem hidden></div>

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

<script src="<%= asset('/live/live.js') %>" defer></script>
<script src="<%= asset('/platform/platform.js') %>" defer></script>
