<script lang="ts">
  import { runtimeOfEdge } from '$util/regions'
  import { runningVersion } from '$util/runningVersion'

  interface Props {
    /** The instance's edge record id (`instance.edge`) */
    edge: string | undefined
    /** The instance's record version (`instance.version`), shown where the edge runs Docker or hasn't reported */
    version: string
  }

  let { edge, version }: Props = $props()

  let runtime = $derived(runtimeOfEdge(edge))
  let running = $derived(runningVersion(version, $runtime))
</script>

{#if running.pocketone}<img
    src="/images/pocketone-logo.svg"
    alt="PocketOne"
    title="PocketOne {running.label}"
    class="inline-block w-3.5 h-3.5 mr-1 align-[-2px]"
  />{/if}{running.label}
