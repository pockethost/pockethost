/// <reference path="../pb_data/types.d.ts" />
// The public addresses each edge's outgoing connections come from, from its heartbeats: `outgoing_ipv4` and
// `outgoing_ipv6` ('' when the edge has none). The edge_regions view gives them to signed-in customers, so an owner
// can add them to a service that only accepts known addresses, before moving an instance there.
migrate(
  (app) => {
    const edges = app.findCollectionByNameOrId('edges')
    for (const [id, name] of [
      ['edgeout0004', 'outgoing_ipv4'],
      ['edgeout0006', 'outgoing_ipv6'],
    ]) {
      edges.fields.add(
        new Field({
          autogeneratePattern: '',
          hidden: false,
          id,
          max: 45,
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
      'edges.runtime AS runtime, edges.pocketone AS pocketone, edges.pocketbase AS pocketbase, ' +
      'edges.outgoing_ipv4 AS outgoing_ipv4, edges.outgoing_ipv6 AS outgoing_ipv6 ' +
      'FROM edges JOIN regions ON regions.id = edges.region'
    app.save(view)
  },
  (app) => {
    const view = app.findCollectionByNameOrId('edge_regions')
    view.viewQuery =
      'SELECT edges.id AS id, regions.id AS region, regions.name AS name, regions.country AS country, ' +
      'edges.runtime AS runtime, edges.pocketone AS pocketone, edges.pocketbase AS pocketbase ' +
      'FROM edges JOIN regions ON regions.id = edges.region'
    app.save(view)

    const edges = app.findCollectionByNameOrId('edges')
    for (const name of ['outgoing_ipv4', 'outgoing_ipv6']) {
      const f = edges.fields.getByName(name)
      if (f) edges.fields.removeById(f.id)
    }
    app.save(edges)
  }
)
