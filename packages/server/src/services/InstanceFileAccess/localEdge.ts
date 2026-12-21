/**
 * Whether an instance's files are on this edge: placed on it, or with no edge at all (records from before edges, which
 * sfo-2 serves). A moved instance runs on another edge; its folder here, if any, is stale.
 */
export function instanceOnEdge(instance: { edge?: string }, edgeRecordId: string): boolean {
  return !instance.edge || instance.edge === edgeRecordId
}

export function movedInstanceMessage(subdomain: string): string {
  return `${subdomain} is in another region, so SFTP can't reach it. Update it with \`pockethost deploy\` (https://pockethost.io/docs/cli).`
}
