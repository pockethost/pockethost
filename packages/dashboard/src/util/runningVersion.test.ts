import { describe, expect, it } from 'vitest'
import { runningVersion } from './runningVersion'

describe('runningVersion', () => {
  it('shows the edge PocketOne and PocketBase versions on pocker', () => {
    expect(runningVersion('0.43.*', { runtime: 'pocker', pocketone: '0.0.1-alpha.13', pocketbase: '0.43.3' })).toEqual({
      pocketone: true,
      label: '0.0.1-alpha.13 (0.43.3)',
    })
  })

  it('shows the record version on docker (sfo-2)', () => {
    expect(runningVersion('0.22.*', { runtime: 'docker', pocketone: '', pocketbase: '' })).toEqual({
      pocketone: false,
      label: 'v0.22.*',
    })
  })

  it('falls back to the record version until the edge reports', () => {
    expect(runningVersion('0.43.*', undefined).label).toBe('v0.43.*')
    expect(runningVersion('0.43.*', { runtime: '', pocketone: '', pocketbase: '' }).label).toBe('v0.43.*')
  })

  it('shows PocketOne alone when the edge sends no PocketBase version', () => {
    expect(runningVersion('0.43.*', { runtime: 'pocker', pocketone: '0.0.1', pocketbase: '' }).label).toBe('0.0.1')
  })
})
