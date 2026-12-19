<script lang="ts">
  import { client } from '$src/pocketbase-client'
  import { mkCleanup } from '$util/componentCleanup'
  import { StreamNames, type InstanceLogFields } from '@pockethost/server/common'
  import { onMount, tick } from 'svelte'
  import { derived, writable } from 'svelte/store'
  import { instance } from '../store'

  /** Stops a log watch. */
  type Unsubscribe = () => void

  $: ({ id } = $instance)

  const logColor = (type: StreamNames) => {
    if (type === StreamNames.StdOut) return 'text-neutral-content'
    if (type === StreamNames.StdErr) return 'text-error'
    return 'text-info'
  }

  const logText = (log: any) => {
    try {
      const parsed = JSON.parse(log.message)
      return parsed.split('\n').join('<br>')
    } catch (e) {
      return log.message.split('\n').join('<br>')
    }
  }

  const handleFullScreenModal = () => {
    const modal = document.getElementById('loggingFullscreenModal') as HTMLDialogElement
    modal?.showModal()
  }

  let logElement: Element
  let logElementPopup: Element
  let autoScroll: boolean = true

  const scrollToBottom = (node: Element) => {
    if (node) {
      node.scroll({ top: node.scrollHeight, behavior: 'smooth' })
    }
  }

  $: if ($logs && autoScroll) {
    tick().then(() => {
      if (logElement) scrollToBottom(logElement)
      if (logElementPopup) scrollToBottom(logElementPopup)
    })
  }

  const logs = writable<InstanceLogFields[]>([])

  /** All lines, or only error output (stderr). */
  let filter: 'all' | 'errors' = 'all'
  $: shown = filter === 'errors' ? $logs.filter((log) => log.stream === StreamNames.StdErr) : $logs

  /** A log line's time as the reader's local date and time, to the second. */
  const shortTime = (time: string) => {
    const t = Date.parse(time)
    if (Number.isNaN(t)) return time
    return new Date(t).toLocaleString(undefined, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    })
  }
  const onDestroy = mkCleanup()
  const instanceId = derived(instance, (instance) => instance.id)

  onMount(async () => {
    let unwatch: Unsubscribe | undefined
    const unsub = instanceId.subscribe((id) => {
      unwatch?.()
      logs.set([])
      unwatch = client().watchInstanceLog($instance, (newLog) => {
        logs.update((currentLogs) => {
          return [
            ...currentLogs,
            {
              time: `<no time>`,
              stream: StreamNames.StdOut,
              message: `<no message>`,
              ...newLog,
            },
          ]
        })
      })
    })
    onDestroy(unsub)
    onDestroy(() => unwatch?.())
  })
</script>

<div>
  <dialog
    id="loggingFullscreenModal"
    class="backdrop-blur bg-neutral-800 rounded-lg border border-white/10 p-6 max-w-[90vw] h-[90vh]"
  >
    <div class="relative max-w-[90vw] h-[90vh]">
      <wa-button class="absolute top-4 right-4" variant="neutral" size="s" onclick={() => (autoScroll = !autoScroll)}>
        AutoScroll
        <wa-icon slot="end" name={autoScroll ? 'arrow-down' : 'xmark'}></wa-icon>
      </wa-button>
      <h3 class="font-bold text-lg pb-4">Instance Logging</h3>

      <div
        class="h-[70vh] overflow-y-scroll flex flex-col font-mono bg-black/40 rounded p-2"
        bind:this={logElementPopup}
      >
        {#each shown as log}
          <div class="px-4 text-[16px] flex align-center" data-prefix=">">
            <div>
              <span class="mr-1 text-light font-mono">{shortTime(log.time)}</span>
              <span class="mr-1 text-white font-mono {logColor(log.stream)}">{@html logText(log)}</span>
            </div>
          </div>
        {/each}
      </div>
    </div>

    <form method="dialog" class="mt-4">
      <wa-button type="submit" variant="neutral" size="s">close</wa-button>
    </form>
  </dialog>

  <div class="mockup-code relative">
    <div class="flex flex-row absolute top-4 right-4 gap-1 z-10">
      <div class="flex rounded-lg border border-white/10 bg-[#1c1c1c] p-0.5 text-sm mr-1">
        {#each [['all', 'All'], ['errors', 'Errors']] as [value, label] (value)}
          <button
            type="button"
            class="px-3 py-1 rounded-md transition-colors {filter === value
              ? 'bg-white/10 text-white'
              : 'text-white/55 hover:text-white'}"
            onclick={() => (filter = value as 'all' | 'errors')}
          >
            {label}
          </button>
        {/each}
      </div>
      <wa-button variant="neutral" size="s" onclick={() => (autoScroll = !autoScroll)}>
        AutoScroll
        <wa-icon slot="end" name={autoScroll ? 'arrow-down' : 'xmark'}></wa-icon>
      </wa-button>
      <wa-button variant="neutral" size="s" onclick={handleFullScreenModal}>
        Fullscreen
        <wa-icon slot="end" name="up-right-and-down-left-from-center"></wa-icon>
      </wa-button>
    </div>
    <div class="h-[50vh] flex flex-col overflow-y-scroll" bind:this={logElement}>
      {#if filter === 'errors' && !shown.length}
        <p class="px-4 text-sm text-white/45">No errors in the loaded log lines.</p>
      {/if}
      {#each shown as log}
        <div class="px-4 text-[16px] font-mono flex align-center" data-prefix=">">
          <div>
            <span class="mr-1 text-light font-mono">{shortTime(log.time)}</span>
            <span class="mr-1 text-white font-mono {logColor(log.stream)}">{@html logText(log)}</span>
          </div>
        </div>
      {/each}
    </div>
  </div>
</div>
