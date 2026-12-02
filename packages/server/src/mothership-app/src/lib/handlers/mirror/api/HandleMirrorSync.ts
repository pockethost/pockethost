import { resetInstancesIdle } from '../../instance/bootstrap/resetInstancesIdle'
import { applyLiveInstances } from '../lib/applyLiveInstances'

// POST /api/mirror: an edge reports its live instances. The full dump is GET /api/mirror, served in Go.
export const HandleMirrorSync = (e: core.RequestEvent) => {
  const { body } = e.requestInfo()

  if (body.resetIdle) {
    resetInstancesIdle($app)
  }

  const liveInstances = Array.isArray(body.instances) ? body.instances : []
  // these writes skip record hooks; the live add-on's counts catch up on their per-minute recount (Go)
  const updated = applyLiveInstances($app, liveInstances)

  return e.json(200, { updated })
}
