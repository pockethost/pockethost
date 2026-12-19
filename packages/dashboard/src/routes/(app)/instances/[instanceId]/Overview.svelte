<script lang="ts">
  import CodeSample from '$components/CodeSample.svelte'
  import { bash } from 'svelte-highlight/languages'
  import { INSTANCE_URL } from '$lib/appEnv'
  import { flagOf } from '$util/regionGroups'
  import { regionOfEdge, runtimeOfEdge } from '$util/regions'
  import { runningVersion } from '$util/runningVersion'
  import { instance } from './store'

  const url = INSTANCE_URL($instance)
  $: base = `/instances/${$instance.id}`
  $: region = regionOfEdge($instance.edge)
  $: runtime = runtimeOfEdge($instance.edge)
  $: running = runningVersion($instance.version, $runtime)

  $: tiles = [
    {
      label: 'Region',
      value: $region ? `${flagOf($region.country)} ${$region.name || $region.id}` : '—',
      href: undefined as string | undefined,
    },
    { label: running.pocketone ? 'PocketOne' : 'PocketBase', value: running.label, href: undefined },
    { label: 'Custom domain', value: $instance.cname || 'None', href: `${base}/domain` },
    { label: 'Dev mode', value: $instance.dev ? 'On' : 'Off', href: `${base}/dev` },
  ]

  const steps = [
    { id: 'install', label: 'Install', code: `npm i pocketbase`, language: bash },
    {
      id: 'connect',
      label: 'Connect',
      code: `import PocketBase from 'pocketbase'\n\nconst pb = new PocketBase('${url}')`,
      language: undefined,
    },
    {
      id: 'query',
      label: 'First query',
      code: `const records = await pb.collection('posts').getFullList({\n  sort: '-created',\n})`,
      language: undefined,
    },
  ]
  let activeStep = 'connect'
  $: step = steps.find((s) => s.id === activeStep) ?? steps[0]!
</script>

<div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
  {#each tiles as tile (tile.label)}
    <svelte:element
      this={tile.href ? 'a' : 'div'}
      href={tile.href}
      class="overview-tile"
      class:overview-tile--link={!!tile.href}
    >
      <p class="text-xs text-white/45">{tile.label}</p>
      <p class="mt-1 text-sm font-medium text-white truncate">{tile.value}</p>
    </svelte:element>
  {/each}
</div>

<section class="overview-panel mt-6">
  <div class="flex flex-wrap items-center justify-between gap-3 px-5 pt-4">
    <div>
      <h2 class="text-base font-semibold text-white">Connect from your app</h2>
      <p class="text-sm text-white/50">With the PocketBase JavaScript SDK.</p>
    </div>
    <div class="flex rounded-lg border border-white/10 p-0.5 text-sm">
      {#each steps as s (s.id)}
        <button
          type="button"
          class="px-3 py-1 rounded-md transition-colors {activeStep === s.id
            ? 'bg-white/10 text-white'
            : 'text-white/55 hover:text-white'}"
          onclick={() => (activeStep = s.id)}
        >
          {s.label}
        </button>
      {/each}
    </div>
  </div>
  <div class="p-5">
    {#key step.id}
      {#if step.language}
        <CodeSample code={step.code} language={step.language} />
      {:else}
        <CodeSample code={step.code} />
      {/if}
    {/key}
  </div>
</section>

<div class="grid md:grid-cols-3 gap-3 mt-6">
  <a href={`${base}/logs`} class="overview-tile overview-tile--link">
    <p class="text-sm font-medium text-white"><wa-icon name="scroll" class="mr-1.5 opacity-60"></wa-icon>Logs</p>
    <p class="mt-1 text-xs text-white/45">Live output, including console.log from hooks.</p>
  </a>
  <a href="https://pocketbase.io/docs/api-records/" target="_blank" class="overview-tile overview-tile--link">
    <p class="text-sm font-medium text-white">
      <wa-icon name="book" class="mr-1.5 opacity-60"></wa-icon>PocketBase Web APIs
    </p>
    <p class="mt-1 text-xs text-white/45">Records, auth and files over REST.</p>
  </a>
  <a href="https://www.npmjs.com/package/pocketbase" target="_blank" class="overview-tile overview-tile--link">
    <p class="text-sm font-medium text-white"><wa-icon name="box" class="mr-1.5 opacity-60"></wa-icon>JS SDK</p>
    <p class="mt-1 text-xs text-white/45">The pocketbase package on npm.</p>
  </a>
</div>

<style>
  .overview-tile {
    display: block;
    padding: 0.875rem 1rem;
    border-radius: 0.75rem;
    border: 1px solid rgb(255 255 255 / 0.08);
    background: rgb(255 255 255 / 0.025);
    min-width: 0;
  }

  .overview-tile--link {
    transition:
      border-color 150ms,
      background-color 150ms;
  }

  .overview-tile--link:hover {
    border-color: rgb(255 255 255 / 0.18);
    background: rgb(255 255 255 / 0.05);
  }

  .overview-panel {
    border-radius: 0.75rem;
    border: 1px solid rgb(255 255 255 / 0.08);
    background: rgb(17 17 17 / 0.8);
  }
</style>
