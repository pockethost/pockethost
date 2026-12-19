/** What an edge's instances run, from its heartbeats (the `edge_regions` view's runtime columns). */
export type EdgeRuntime = { runtime: string; pocketone: string; pocketbase: string }

/** The version an instance runs, as the dashboard shows it; `pocketone` marks a PocketOne label (with its logo). */
export type RunningVersion = { pocketone: boolean; label: string }

/**
 * On a pocker edge that reports its versions, an instance runs that edge's PocketOne, built on one PocketBase release:
 * "0.0.1-alpha.13 (0.43.3)". Anywhere else (sfo-2's Docker server, an instance with no edge, an edge that hasn't
 * reported yet) it runs the PocketBase release its record names: "v0.22.*".
 */
export const runningVersion = (version: string, edge: EdgeRuntime | undefined): RunningVersion =>
  edge?.runtime === 'pocker' && edge.pocketone
    ? { pocketone: true, label: edge.pocketbase ? `${edge.pocketone} (${edge.pocketbase})` : edge.pocketone }
    : { pocketone: false, label: `v${version}` }
