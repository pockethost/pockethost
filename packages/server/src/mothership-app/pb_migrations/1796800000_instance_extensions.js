/// <reference path="../pb_data/types.d.ts" />
// The operator's per-instance extension settings, in pocketone.yaml's shape: `{"mcp": {"enabled": false}}`. The edge
// passes them to Pocker as the instance's `extensions.<name>` (fleet/mapping.go); firewall stays computed there.
// Hidden: only superusers (the mothership, the edges, the operator) read or write it.
migrate(
  (app) => {
    const instances = app.findCollectionByNameOrId('instances')
    instances.fields.add(
      new Field({
        hidden: true,
        id: 'instext00001',
        maxSize: 0,
        name: 'extensions',
        presentable: false,
        required: false,
        system: false,
        type: 'json',
      })
    )
    app.save(instances)
  },
  (app) => {
    const instances = app.findCollectionByNameOrId('instances')
    const f = instances.fields.getByName('extensions')
    if (f) instances.fields.removeById(f.id)
    app.save(instances)
  }
)
