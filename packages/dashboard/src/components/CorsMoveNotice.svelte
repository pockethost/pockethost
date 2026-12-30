<script lang="ts">
  import { corsOrigins } from '$lib/corsOrigins'
  import type { InstanceFields } from '@pockethost/server/common'

  /**
   * The move wizard, before the migration is completed: the copy has a PH_CORS_ORIGINS list. The old server applies the
   * list only to requests that reach it through another region, so a website missing from it can work today and stop
   * once the copy takes over. Shows nothing when every website may call the instance.
   */
  interface Props {
    copy: InstanceFields
  }
  let { copy }: Props = $props()

  let origins = $derived(corsOrigins(copy.secrets))
</script>

{#if origins.length > 0}
  <div class="rounded-lg border border-warning/50 bg-warning/10 p-3 flex flex-col gap-2" data-testid="cors-move-notice">
    <p class="text-sm text-white/70">
      {copy.subdomain} only lets these websites call it from a browser (its <code>PH_CORS_ORIGINS</code> secret):
    </p>
    <ul class="list-disc ml-5 text-sm text-white break-all">
      {#each origins as origin (origin)}<li>{origin}</li>{/each}
    </ul>
    <p class="text-sm text-white/70">
      The new region applies this list to every visitor. The old server doesn't, so a website that's missing can work
      today and stop working after the move. Before you complete the migration, add every website that calls your app in
      <a href="/instances/{copy.id}/secrets" target="_blank" class="text-primary hover:underline"
        >{copy.subdomain}'s Secrets</a
      >.
      <a href="/docs/cors" target="_blank" class="text-primary hover:underline">CORS origins</a>
    </p>
  </div>
{/if}
