import { InstanceStatus } from '@pockethost/server/common'
import { describe, expect, it } from 'vitest'
import { isInstanceFullyOff, isInstanceShuttingDown } from './instancePower'

describe('instance power state', () => {
  it('treats a powered-off instance that failed to start as off, not shutting down', () => {
    const instance = { power: false, status: InstanceStatus.Failed }
    expect(isInstanceShuttingDown(instance)).toBe(false)
    expect(isInstanceFullyOff(instance)).toBe(true)
  })

  it('treats a powered-off instance whose process is still up as shutting down', () => {
    for (const status of [
      InstanceStatus.Running,
      InstanceStatus.Starting,
      InstanceStatus.Port,
      InstanceStatus.Vacuuming,
    ]) {
      expect(isInstanceShuttingDown({ power: false, status })).toBe(true)
      expect(isInstanceFullyOff({ power: false, status })).toBe(false)
    }
  })

  it('treats idle and unknown as off', () => {
    for (const status of [InstanceStatus.Idle, InstanceStatus.Unknown]) {
      expect(isInstanceShuttingDown({ power: false, status })).toBe(false)
      expect(isInstanceFullyOff({ power: false, status })).toBe(true)
    }
  })

  it('never reports a powered-on instance as off or shutting down', () => {
    expect(isInstanceShuttingDown({ power: true, status: InstanceStatus.Failed })).toBe(false)
    expect(isInstanceFullyOff({ power: true, status: InstanceStatus.Idle })).toBe(false)
  })
})
