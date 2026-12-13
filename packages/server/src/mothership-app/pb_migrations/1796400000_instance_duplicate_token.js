/// <reference path="../pb_data/types.d.ts" />
// Duplicate into another region: `duplicateToken` is set on a copy made on another edge than its original's. That
// edge pulls the original's files from the original's edge with it; the original's edge asks the mothership whether
// the token matches before it hands them over. Hidden: only superusers (the mothership, the edges) read it.
migrate(
  (app) => {
    const instances = app.findCollectionByNameOrId('instances')
    instances.fields.add(
      new Field({
        autogeneratePattern: '',
        hidden: true,
        id: 'duptok00001',
        max: 64,
        min: 0,
        name: 'duplicateToken',
        pattern: '',
        presentable: false,
        primaryKey: false,
        required: false,
        system: false,
        type: 'text',
      })
    )
    app.save(instances)
  },
  (app) => {
    const instances = app.findCollectionByNameOrId('instances')
    const f = instances.fields.getByName('duplicateToken')
    if (f) instances.fields.removeById(f.id)
    app.save(instances)
  }
)
