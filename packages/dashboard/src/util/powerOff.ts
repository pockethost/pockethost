import { client } from '$src/pocketbase-client'
import { isInstanceFullyOff } from '$util/instancePower'
import type { InstanceFields } from '@pockethost/server/common'

/**
 * Powers the instance off (if it's on) and waits until nothing runs, for the actions that need it off (Delete,
 * Duplicate). Throws when it hasn't stopped after `timeoutMs`.
 */
export const powerOffAndWait = async (instance: InstanceFields, timeoutMs = 60_000) => {
  if (isInstanceFullyOff(instance)) return
  const { updateInstance, getInstanceById } = client()
  if (instance.power) await updateInstance({ id: instance.id, fields: { power: false } })
  const deadline = Date.now() + timeoutMs
  for (;;) {
    const now = await getInstanceById(instance.id)
    if (!now || isInstanceFullyOff(now)) return
    if (Date.now() > deadline)
      throw new Error(`${instance.subdomain} didn't stop within ${timeoutMs / 1000}s. Try again.`)
    await new Promise((r) => setTimeout(r, 1000))
  }
}
