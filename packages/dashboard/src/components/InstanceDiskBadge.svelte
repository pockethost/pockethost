<script lang="ts">
  import { client } from '$src/pocketbase-client'

  interface Props {
    /** The instance's record id */
    instanceId: string
  }

  let { instanceId }: Props = $props()

  type Stats = Awaited<ReturnType<ReturnType<typeof client>['getInstanceStats']>>
  let stats = $state<Stats>(undefined)

  $effect(() => {
    const id = instanceId
    stats = undefined
    client()
      .getInstanceStats(id)
      .then((s) => {
        if (id === instanceId) stats = s
      })
  })

  const formatBytes = (n: number) => {
    if (n < 1024) return `${n} B`
    const units = ['KB', 'MB', 'GB', 'TB']
    let v = n / 1024
    let i = 0
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024
      i++
    }
    return `${v < 10 ? v.toFixed(1) : Math.round(v)} ${units[i]}`
  }

  const ago = (date: string) => {
    const t = Date.parse(date.replace(' ', 'T'))
    if (Number.isNaN(t)) return ''
    const h = Math.max(0, (Date.now() - t) / 3_600_000)
    if (h < 1) return 'less than an hour ago'
    if (h < 24) return `${Math.round(h)} h ago`
    const d = Math.round(h / 24)
    return `${d} ${d === 1 ? 'day' : 'days'} ago`
  }
</script>

{#if stats?.disk_measured}
  <span
    class="inline-flex items-center h-6 px-2 rounded-full text-xs font-medium leading-none text-white/60 border border-white/10 bg-white/5 gap-1.5 shrink-0"
    title={`Measured ${ago(stats.disk_measured)}. Measured daily.`}
  >
    Disk {formatBytes(stats.disk_bytes ?? 0)}
  </span>
{/if}
