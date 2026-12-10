import { createLatencyWindow, pingRegion } from './regionPing'

export type RegionMonitorOptions = {
  /** Called after every ping with the region's average over its last `window` pings (undefined = none yet). */
  onPing: (region: string, average: number | undefined) => void
  /** Called after each full round, counting from 1. */
  onRound?: (round: number) => void
  /** Pings in flight at once, so they don't queue behind each other and skew the numbers. */
  concurrency?: number
  /** Each region is pinged about this often. */
  roundMs?: number
  window?: number
  /** Stop after this many rounds. Default: run until stopped. */
  maxRounds?: number
}

/**
 * Pings every region over and over, pausing while the tab is hidden, until the returned function is called. Browser
 * only.
 */
export const monitorRegions = (regions: string[], opts: RegionMonitorOptions): (() => void) => {
  const { onPing, onRound, concurrency = 4, roundMs = 2000, window = 10, maxRounds = Infinity } = opts
  const win = createLatencyWindow(window)
  let alive = true
  const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

  const run = async () => {
    for (let round = 1; alive && round <= maxRounds; ) {
      if (document.hidden) {
        await sleep(500)
        continue
      }
      const start = performance.now()
      const queue = [...regions]
      await Promise.all(
        Array.from({ length: concurrency }, async () => {
          for (let r = queue.shift(); r && alive; r = queue.shift()) {
            const ms = await pingRegion(r)
            if (alive) onPing(r, win.add(r, ms))
          }
        })
      )
      if (!alive) return
      onRound?.(round)
      round++
      await sleep(Math.max(0, roundMs - (performance.now() - start)))
    }
  }
  run()
  return () => {
    alive = false
  }
}
