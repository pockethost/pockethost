/// <reference path="../pb_data/types.d.ts" />
// What each edge's instances run, from its heartbeats (edge.Runtime): `runtime` is docker (sfo-2: each instance runs
// its own PocketBase release, its record's version) or pocker (every instance runs the edge's PocketOne,
// `pocketone`, built on PocketBase `pocketbase`). The edge_regions view gives customers the three, so the dashboard
// shows the version an instance really runs.
migrate(
  (app) => {
    const edges = app.findCollectionByNameOrId('edges')
    for (const [id, name] of [
      ['edgert00001', 'runtime'],
      ['edgert00002', 'pocketone'],
      ['edgert00003', 'pocketbase'],
    ]) {
      edges.fields.add(
        new Field({
          autogeneratePattern: '',
          hidden: false,
          id,
          max: 40,
          min: 0,
          name,
          pattern: '',
          presentable: false,
          primaryKey: false,
          required: false,
          system: false,
          type: 'text',
        })
      )
    }
    app.save(edges)

    const view = app.findCollectionByNameOrId('edge_regions')
    view.viewQuery =
      'SELECT edges.id AS id, regions.id AS region, regions.name AS name, regions.country AS country, ' +
      'edges.runtime AS runtime, edges.pocketone AS pocketone, edges.pocketbase AS pocketbase ' +
      'FROM edges JOIN regions ON regions.id = edges.region'
    app.save(view)
  },
  (app) => {
    const view = app.findCollectionByNameOrId('edge_regions')
    view.viewQuery =
      'SELECT edges.id AS id, regions.id AS region, regions.name AS name, regions.country AS country ' +
      'FROM edges JOIN regions ON regions.id = edges.region'
    app.save(view)

    const edges = app.findCollectionByNameOrId('edges')
    for (const name of ['runtime', 'pocketone', 'pocketbase']) {
      const f = edges.fields.getByName(name)
      if (f) edges.fields.removeById(f.id)
    }
    app.save(edges)
  }
)
