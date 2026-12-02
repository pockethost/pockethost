/**
 * Instance endpoints are for the signed-in dashboard user. Each handler authenticates with `resolveInstanceCaller`
 * (instance/lib/instanceCaller.ts).
 */
routerAdd('PUT', '/api/instance/{id}', (e) => {
  return require(`${__hooks}/mothership`).HandleInstanceUpdate(e)
})
routerAdd('POST', '/api/instance', (e) => {
  return require(`${__hooks}/mothership`).HandleInstanceCreate(e)
})
routerAdd('POST', '/api/instance/{id}/duplicate', (e) => {
  return require(`${__hooks}/mothership`).HandleInstanceDuplicate(e)
})
routerAdd('DELETE', '/api/instance/{id}', (e) => {
  return require(`${__hooks}/mothership`).HandleInstanceDelete(e)
})
// POST /api/instances/runtime/reset and the idle reset at start are Go: cmd/pockethost/mothership_edges.go.
// The instances record rules (autoVacuum, selectable versions, custom domains, edge moves) are Go:
// cmd/pockethost/mothership_instance_rules.go.
