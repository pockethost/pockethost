/// <reference path="../pb_data/types.d.ts" />
// instance_stats: an instance's owner may read its row (disk used, last request served) for the dashboard's Overview.
// Writes stay with superusers (the edges).
migrate(
  (app) => {
    const stats = app.findCollectionByNameOrId('instance_stats')
    stats.listRule = 'instance.instance_owners_via_instance.user ?= @request.auth.id'
    stats.viewRule = 'instance.instance_owners_via_instance.user ?= @request.auth.id'
    app.save(stats)
  },
  (app) => {
    const stats = app.findCollectionByNameOrId('instance_stats')
    stats.listRule = null
    stats.viewRule = null
    app.save(stats)
  }
)
