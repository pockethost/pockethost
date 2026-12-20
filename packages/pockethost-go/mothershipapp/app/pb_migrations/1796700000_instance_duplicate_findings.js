/// <reference path="../pb_data/types.d.ts" />
// Move checks on a copy: the copy's edge runs pocketone check on its files and database before it reports the copy
// ready, and stores the report in `duplicateFindings` (the move wizard shows it). `duplicateCheck` is "requested"
// while the owner waits for the checks to run again after fixing the copy. Both readable by the owner.
migrate(
  (app) => {
    const instances = app.findCollectionByNameOrId('instances')
    instances.fields.add(
      new Field({
        hidden: false,
        id: 'dupfind0001',
        maxSize: 131072,
        name: 'duplicateFindings',
        presentable: false,
        required: false,
        system: false,
        type: 'json',
      })
    )
    instances.fields.add(
      new Field({
        autogeneratePattern: '',
        hidden: false,
        id: 'dupchk00001',
        max: 16,
        min: 0,
        name: 'duplicateCheck',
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
    for (const name of ['duplicateFindings', 'duplicateCheck']) {
      const f = instances.fields.getByName(name)
      if (f) instances.fields.removeById(f.id)
    }
    app.save(instances)
  }
)
