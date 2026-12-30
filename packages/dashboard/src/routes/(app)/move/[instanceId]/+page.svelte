<script lang="ts">
  import { goto } from '$app/navigation'
  import { page } from '$app/stores'
  import CorsMoveNotice from '$components/CorsMoveNotice.svelte'
  import DuplicateFindings from '$components/DuplicateFindings.svelte'
  import OutgoingMoveNotice from '$components/OutgoingMoveNotice.svelte'
  import RegionSelect from '$components/RegionSelect.svelte'
  import { findingsState, fixedInAdmin, isOutgoing, sortedFindings } from '$lib/duplicateFindings'
  import { INSTANCE_BARE_HOST, PUBLIC_HTTP_PROTOCOL } from '$lib/appEnv'
  import { copyStalled, migratedTo, moveCopyState } from '$lib/regionMove'
  import { findingForStartError, startError } from '$lib/startFailure'
  import { client } from '$src/pocketbase-client'
  import { instanceHealth } from '$util/instanceHealth'
  import { isInstanceFullyOff } from '$util/instancePower'
  import { freeCopyName, freeSuffixedName, nameProblem } from '$util/instanceName'
  import { flagOf, type Region } from '$util/regionGroups'
  import { edgeRegionMap, isOnDockerServer, outgoingOfEdge, outgoingOfRegion, selectableRegions } from '$util/regions'
  import {
    globalInstancesStore,
    globalInstancesStoreReady,
    patchGlobalInstance,
    upsertGlobalInstance,
  } from '$util/stores'
  import type { InstanceFields, InstanceId, UntrustedInstanceLogFields } from '@pockethost/server/common'
  import { onDestroy, onMount } from 'svelte'
  import { get } from 'svelte/store'

  /**
   * Choose a region for an instance on sfo-2 (the Docker server), step by step: name the copy, power the original off,
   * copy it into the region, check what the move checks found in the copy (fixing the copy until nothing blocks), power
   * both on, check both answer /api/health, test the copy by hand, then migrate (the original is powered off and
   * renamed <name>-legacy; the copy takes the original's name and custom domain) and check it answers under that name.
   * Progress is kept in the URL, so a reload picks up where it was: region= and name= (step 1's choices), copy=<copy
   * id>, checked=1, tested=1, as=<the original's name>, legacy=<its new name>, cname=<its custom domain>, live=1.
   */

  const { deleteInstance, duplicateInstance, getDuplicateOptions, updateInstance, watchInstanceLog } = client()
  const regionMap = edgeRegionMap()
  const regions = selectableRegions()

  // Progress is kept in the URL and in this browser (per original), so leaving the page and coming back resumes it.
  const storageKey = `ph-move:${get(page).params.instanceId}`
  const saved = (): Record<string, string> => {
    try {
      return JSON.parse(localStorage.getItem(storageKey) ?? '{}')
    } catch {
      return {}
    }
  }
  const param = (k: string) => get(page).url.searchParams.get(k) ?? saved()[k] ?? ''
  const saveParams = async (p: Record<string, string>) => {
    localStorage.setItem(storageKey, JSON.stringify({ ...saved(), ...p }))
    const url = new URL(get(page).url)
    for (const [k, v] of Object.entries(p)) url.searchParams.set(k, v)
    await goto(url, { replaceState: true, noScroll: true, keepFocus: true })
  }
  const clearParams = async () => {
    localStorage.removeItem(storageKey)
    const url = new URL(get(page).url)
    url.search = ''
    await goto(url, { replaceState: true, noScroll: true, keepFocus: true })
  }
  const current = (instanceId: string) => get(globalInstancesStore)[instanceId as InstanceId] as InstanceFields

  $: id = $page.params.instanceId as InstanceId
  $: original = $globalInstancesStore[id] as InstanceFields | undefined
  let copyId = param('copy') as InstanceId | ''
  $: copy = copyId ? ($globalInstancesStore[copyId] as InstanceFields | undefined) : undefined
  // Already migrated (in another browser, or by renaming by hand): its copy has the original's name; show it as done
  // rather than resume the copy.
  $: if (!asName && original && $globalInstancesStoreReady) {
    const took = migratedTo($globalInstancesStore, original)
    if (took) {
      copyId = took.id
      asName = took.subdomain
      legacyName = original.subdomain
      tested = true
      live = true
    }
  }
  // Another browser, or cleared storage: pick up the newest copy of this original (before the migration is completed).
  $: if (!copyId && !asName && $globalInstancesStoreReady) {
    const found = Object.values($globalInstancesStore)
      .filter((i) => i.duplicateOf === id && i.duplicateStatus)
      .sort((a, b) => b.created.localeCompare(a.created))[0]
    if (found) {
      copyId = found.id
      void saveParams({ copy: found.id })
    }
  }
  $: onDocker = !!original && isOnDockerServer($regionMap, original.edge) === true

  let tested = param('tested') === '1'
  let asName = param('as')
  let legacyName = param('legacy')
  let movedCname = param('cname')
  let live = param('live') === '1'
  /** The copy's name before it takes the original's. */
  let copyTempName = param('tmp')
  /** The parts of step 8 that have run in this visit (all of them once live). */
  type Part = 'offOriginal' | 'offCopy' | 'renameOriginal' | 'renameCopy' | 'onCopy'
  let parts: Partial<Record<Part, 'running' | 'done'>> = {}
  const part = async (key: Part, f: () => Promise<unknown>) => {
    parts = { ...parts, [key]: 'running' }
    try {
      await f()
    } catch (e) {
      const { [key]: _, ...rest } = parts
      parts = rest
      throw e
    }
    parts = { ...parts, [key]: 'done' }
  }
  /**
   * The original's name when the copy was tested (orig=). Step 8 works from it, so renaming the original by hand while
   * step 8 is on screen doesn't change what it says or does.
   */
  let origName = param('orig')
  $: if (tested && !origName && original) origName = original.subdomain
  /** The original's name: once the copy goes live, the original's record has been renamed. */
  $: displayName = asName || (tested && origName) || original?.subdomain || ''

  // Step 1: region and name
  let region = param('region')
  /** The region was chosen with Next, in this visit or an earlier one. */
  let regionChosen = !!region
  let room: Record<string, boolean> | undefined
  let roomFor = ''
  $: if (original && onDocker && roomFor !== original.id) {
    roomFor = original.id
    getDuplicateOptions(original.id)
      .then((o) => (room = o.regions))
      .catch(() => (room = undefined))
  }
  $: noRoom = !!region && room?.[region] === false

  // Outgoing calls come from other addresses in the new region
  $: callsFrom = outgoingOfEdge(original?.edge)
  $: callsTo = outgoingOfRegion(region)

  let name = param('name')
  let touched = !!name
  let suggestedFor = ''
  // Not over a name that's already there: both would ask about names at once, and one request cancels the other.
  $: if (original && !copyId && !touched && suggestedFor !== original.subdomain) {
    suggestedFor = original.subdomain
    freeCopyName(original.subdomain).then((n) => {
      if (n && !touched) name = n
    })
  }
  /** Why the name can't be used ('' when it's free); undefined while it's being checked. */
  let nameError: string | undefined
  let checkedName = ''
  $: if (name && checkedName !== name) {
    const n = name
    checkedName = n
    nameError = undefined
    nameProblem(n.trim().toLowerCase()).then((problem) => {
      if (checkedName === n) nameError = problem
    })
  }
  let chosen = !!region && !!name
  $: nameDone = chosen || !!copyId

  // Step 2: power the original off
  $: originalOff = !!original && isInstanceFullyOff(original)
  $: offDone = !!copyId || (nameDone && originalOff)

  // Step 3: copy. The list counts as loaded only once the original is in it, so a failed load never reads as a
  // deleted copy.
  $: copyState = moveCopyState(copyId, copy, $globalInstancesStoreReady && !!original)
  $: copyDone = copyState === 'ready'
  $: copyFailed = copyState === 'failed'
  let now = Date.now()
  const tick = setInterval(() => (now = Date.now()), 30_000)
  onDestroy(() => clearInterval(tick))
  /** Still copying after half an hour: offer Start over. */
  $: copyStuck = copyState === 'copying' && copyStalled(copy?.created, now)

  // Step 4: the move checks the copy's edge ran (pocketone check). Done once nothing blocks and the owner pressed
  // Continue (checked=1); a copy made before the checks shipped has no report and skips it.
  let checked = param('checked') === '1'
  $: checkState = findingsState(copy)
  $: checkDone =
    copyDone && (checkState === 'none' || (checked && checkState !== 'blocks' && checkState !== 'checking'))
  /** The copy has to run for findings fixed in its Admin. */
  $: adminFix = sortedFindings(copy?.duplicateFindings).some(fixedInAdmin)
  /** The copy connects to other services, which may only accept known addresses. */
  $: callsOut = (copy?.duplicateFindings?.findings ?? []).some(isOutgoing)
  const markChecked = async () => {
    checked = true
    await saveParams({ checked: '1' })
  }
  const powerOnCopy = () => run(() => setPower(copy!, true))

  // Step 5: power both on
  $: onDone = copyDone && !!original?.power && !!copy?.power

  // Step 6: both answer /api/health (keys: instance id; 'live' for the copy under its new name in step 9)
  type Health = 'checking' | 'ok' | 'failed'
  let health: Record<string, Health> = {}
  /** Per health check: the region the edge says runs the instance (X-PocketHost-Origin-Region; '' when not sent). */
  let originRegion: Record<string, string> = {}
  /** Per health check: the error the instance's log gives for why it didn't start ('' when it gave none). */
  let startErr: Record<string, string> = {}
  /** Whether a check's answer came from the region the instance is placed in. */
  const inRegion = (
    i: InstanceFields | undefined,
    key: string,
    map: Record<string, Region>,
    origins: Record<string, string>
  ) => {
    const want = i?.edge ? map[i.edge] : undefined
    return !!want && origins[key] === want.id
  }
  /** The original doesn't answer /api/health (some apps don't): then the copy isn't required to either. */
  $: originalSilent = !!original && health[original.id] === 'failed'
  $: healthDone =
    onDone &&
    !!original &&
    !!copy &&
    ((health[copy.id] === 'ok' && inRegion(copy, copy.id, $regionMap, originRegion)) || originalSilent)

  // Step 9: the copy answers under the original's name. Advisory: the move is done once the check has an answer
  // either way (step 10 says what to do if the copy isn't answering); it stays done while the owner checks again.
  let liveSettled = false
  $: if (health.live === 'ok' || health.live === 'failed') liveSettled = true
  $: liveDone = liveSettled
  /** Under its new name, the copy answered, but not (or not provably) from its region. */
  $: liveWrongRegion = health.live === 'ok' && !inRegion(copy, 'live', $regionMap, originRegion)

  // Steps 7 and 8 are the manual test and making the copy live. Steps 1 to 6 are read from the instances' live state only
  // until the copy is tested: after that (tested= or as= is set) they stay done, so powering off or renaming an
  // instance by hand while step 8 is on screen doesn't send the customer back to an earlier step.
  $: step = !asName
    ? tested
      ? 8
      : !nameDone
        ? 1
        : !offDone
          ? 2
          : !copyDone
            ? 3
            : !checkDone
              ? 4
              : !onDone
                ? 5
                : !healthDone
                  ? 6
                  : 7
    : !live
      ? 8
      : !liveDone
        ? 9
        : 10

  let busy = false
  let error = ''

  const run = async (f: () => Promise<unknown>) => {
    busy = true
    error = ''
    try {
      await f()
    } catch (e) {
      error = client()
        .parseError(e as Error)
        .join('\n')
    } finally {
      busy = false
    }
  }

  const setPower = async (instance: InstanceFields, power: boolean) => {
    if (instance.power === power) return
    patchGlobalInstance(instance.id, { power })
    try {
      await updateInstance({ id: instance.id, fields: { power } })
    } catch (e) {
      patchGlobalInstance(instance.id, { power: !power })
      throw e
    }
  }

  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

  /** Renaming and moving a custom domain need the instance off and stopped. */
  const waitStopped = async (instanceId: string) => {
    const until = Date.now() + 120_000
    while (Date.now() < until) {
      const i = current(instanceId)
      if (i && isInstanceFullyOff(i)) return
      await sleep(1000)
    }
    throw new Error(`${current(instanceId)?.subdomain ?? 'An instance'} didn't stop within two minutes. Try again.`)
  }

  const choose = (e: Event) => {
    e.preventDefault()
    if (!region || noRoom || nameError !== '') return
    name = name.trim().toLowerCase()
    chosen = true
    regionChosen = true
    copyRemoved = false
    void saveParams({ region, name })
  }

  const powerOff = () => run(() => setPower(original!, false))

  const makeCopy = () =>
    run(async () => {
      const { instance: created } = await duplicateInstance(original!.id, name, region)
      upsertGlobalInstance(created)
      copyId = created.id
      await saveParams({ copy: created.id })
    })

  const powerOn = () =>
    run(async () => {
      await setPower(original!, true)
      await setPower(copy!, true)
    })

  const markTested = async () => {
    tested = true
    origName = original!.subdomain
    await saveParams({ tested: '1', orig: origName })
  }

  /** Step 8 runs only once the customer types the original's name. */
  let typedName = ''

  /** The name the original gets in step 8, shown before it runs. */
  let legacyPreview = ''
  let previewFor = ''
  $: if (step === 8 && !asName && origName && previewFor !== origName) {
    previewFor = origName
    freeSuffixedName(origName, 'legacy').then((n) => (legacyPreview = n))
  }

  /** Until the migration is completed, the customer can throw the copy away and go again (another region, fresh data). */
  const startOver = () =>
    run(async () => {
      const c = current(copyId)
      if (
        c &&
        !confirm(`Delete ${c.subdomain} and start again? Its data is deleted. ${original!.subdomain} isn't changed.`)
      )
        return
      if (c) {
        await setPower(c, false)
        await waitStopped(c.id)
        await deleteInstance({ id: c.id })
        globalInstancesStore.update(({ [c.id]: _, ...rest }) => rest)
      }
      copyRemoved = false
      await reset()
    })

  /** Back to step 1, with nothing saved in the URL or this browser. The instances aren't touched. */
  const reset = async () => {
    copyId = ''
    tested = false
    checked = false
    origName = ''
    asName = ''
    legacyName = ''
    movedCname = ''
    live = false
    copyTempName = ''
    parts = {}
    chosen = false
    touched = false
    suggestedFor = ''
    health = {}
    originRegion = {}
    bothStarted = false
    liveStarted = false
    typedName = ''
    error = ''
    await clearParams()
  }

  // The copy saved in this browser was deleted (on its own page, or in another browser): start again from step 1. Not
  // while Start over runs, which deletes the copy itself.
  let copyRemoved = false
  $: if (copyState === 'gone' && !busy) {
    copyRemoved = true
    void reset()
  }

  // Safe to run again after a failure part way: each part checks what's already done.
  const makeLive = () =>
    run(async () => {
      if (!asName) {
        const legacy = legacyPreview || (await freeSuffixedName(origName, 'legacy'))
        if (!legacy) throw new Error(`No free name for ${origName}-legacy. Please contact support.`)
        if (typedName.trim().toLowerCase() !== origName) return
        asName = origName
        legacyName = legacy
        movedCname = original!.cname ?? ''
        copyTempName = copy!.subdomain
        await saveParams({ as: asName, legacy: legacyName, cname: movedCname, tmp: copyTempName })
      }
      await part('offOriginal', async () => {
        await setPower(current(id), false)
        await waitStopped(id)
      })
      await part('offCopy', async () => {
        await setPower(current(copyId), false)
        await waitStopped(copyId)
      })
      await part('renameOriginal', async () => {
        const o = current(id)
        if (o.subdomain === legacyName && !o.cname) return
        await updateInstance({ id: o.id, fields: { subdomain: legacyName, cname: '' } })
        patchGlobalInstance(o.id, { subdomain: legacyName, cname: '' })
      })
      await part('renameCopy', async () => {
        const c = current(copyId)
        if (c.subdomain === asName && (c.cname ?? '') === movedCname) return
        await updateInstance({ id: c.id, fields: { subdomain: asName, cname: movedCname } })
        patchGlobalInstance(c.id, { subdomain: asName, cname: movedCname })
      })
      await part('onCopy', () => setPower(current(copyId), true))
      live = true
      await saveParams({ live: '1' })
    })

  /** The instance's recent log lines: what the log stream sends in its first ms milliseconds. */
  const recentLog = (i: InstanceFields, ms = 1500) =>
    new Promise<UntrustedInstanceLogFields[]>((resolve) => {
      const lines: UntrustedInstanceLogFields[] = []
      const stop = watchInstanceLog(i, (l) => lines.push(l), 50)
      setTimeout(() => {
        stop()
        resolve(lines)
      }, ms)
    })

  // An instance starts on its first request, so each check retries for up to 15 seconds. When an answer isn't OK, the
  // instance's log is read: an "Instance failed to start" line written since the check began ends it at once, with
  // that error. After a failed check the page keeps probing every 15 seconds (below).
  let destroyed = false
  onDestroy(() => (destroyed = true))
  const instanceUrl = (i: InstanceFields) => `${PUBLIC_HTTP_PROTOCOL}//${INSTANCE_BARE_HOST(i)}`
  const check = async (i: InstanceFields, key: string = i.id) => {
    health = { ...health, [key]: 'checking' }
    startErr = { ...startErr, [key]: '' }
    const until = Date.now() + 15_000
    /**
     * When the check began, in the server's clock (the first answer's Date header), less a little: log lines are
     * compared with it.
     */
    let since = 0
    while (!destroyed && Date.now() < until) {
      try {
        const res = await instanceHealth(i.subdomain, 15_000)
        if (res.ok) {
          originRegion = { ...originRegion, [key]: res.headers.get('X-PocketHost-Origin-Region') ?? '' }
          health = { ...health, [key]: 'ok' }
          return
        }
        if (!since) since = (Date.parse(res.headers.get('Date') ?? '') || Date.now()) - 10_000
        const err = startError(await recentLog(i), since)
        if (err) {
          startErr = { ...startErr, [key]: err }
          health = { ...health, [key]: 'failed' }
          return
        }
      } catch {
        // not up yet
      }
      await sleep(3000)
    }
    health = { ...health, [key]: 'failed' }
  }
  let bothStarted = false
  $: if (step === 6 && !bothStarted && original && copy) {
    bothStarted = true
    void check(original)
    void check(copy)
  }
  let liveStarted = false
  $: if (step === 9 && !liveStarted && copy && copy.subdomain === asName) {
    liveStarted = true
    void check(copy, 'live')
  }
  // While the copy isn't answering (step 6, or after the move), check it again every 15 s so the wizard carries on by
  // itself once the owner's fix is deployed.
  onMount(() => {
    // a quiet probe: the panel stays up until the copy answers, then the full check runs
    const answers = async (i: InstanceFields) => {
      try {
        return (await instanceHealth(i.subdomain, 10_000)).ok
      } catch {
        return false
      }
    }
    const t = setInterval(async () => {
      const i = copy
      if (!i || document.hidden) return
      if (step === 6 && health[i.id] === 'failed' && (await answers(i))) void check(i)
      else if (step === 10 && health.live === 'failed' && (await answers(i))) void check(i, 'live')
    }, 15_000)
    return () => clearInterval(t)
  })
  /** The copy answered, but not (or not provably) from its region. */
  $: wrongRegion =
    !!copy &&
    ((step === 6 && health[copy.id] === 'ok' && !inRegion(copy, copy.id, $regionMap, originRegion)) ||
      (step === 9 && health.live === 'ok' && !inRegion(copy, 'live', $regionMap, originRegion)))
  const recheck = () => {
    if (step === 9 && copy && (health.live === 'failed' || wrongRegion)) return void check(copy, 'live')
    for (const i of [original, copy]) if (i && health[i.id] === 'failed') void check(i)
    if (step === 6 && copy && wrongRegion) void check(copy)
  }

  const steps = [
    'Choose a region and a name for the copy',
    'Power off the original',
    'Copy it into the new region',
    'Check the copy',
    'Power both on',
    'Check that both are running',
    'Test the copy',
    'Complete migration',
    'Check the copy under its new name',
  ]
  /** The region line's text; map and origins are passed so the template re-renders when they change. */
  const regionText = (i: InstanceFields, key: string, map: Record<string, Region>, origins: Record<string, string>) => {
    const want = i.edge ? map[i.edge] : undefined
    const got = origins[key]
    if (!want) return { ok: false, text: 'Region unknown' }
    const label = `${flagOf(want.country)} ${want.name || want.id}`
    if (got === want.id) return { ok: true, text: `Running in ${label}` }
    if (!got) return { ok: false, text: `Expected ${label}; the edge didn't say where it runs` }
    return { ok: false, text: `Expected ${label}, but it answered from ${got}` }
  }
  const healthLabel: Record<Health, string> = { checking: 'Checking…', ok: 'Running', failed: 'Not answering' }
</script>

{#snippet partLine(key: Part, label: string)}
  <li class="flex items-center gap-2 text-sm">
    {#if live || parts[key] === 'done'}
      <wa-icon name="square-check" class="text-green-500"></wa-icon>
    {:else if parts[key] === 'running'}
      <wa-spinner></wa-spinner>
    {:else}
      <wa-icon name="square" variant="regular" class="text-white/40"></wa-icon>
    {/if}
    <span class={live || parts[key] === 'done' ? 'text-white' : 'text-white/70'}>{label}</span>
  </li>
{/snippet}

{#snippet regionLine(i: InstanceFields | undefined, key: string)}
  <!-- An instance that isn't answering has no region to report: no line, so no spinner that never ends. -->
  {#if i && health[key] !== 'failed'}
    {@const r = regionText(i, key, $regionMap, originRegion)}
    <p class="text-sm flex items-center gap-2">
      {#if health[key] !== 'ok'}
        <wa-spinner></wa-spinner>
        <span class="text-white/50">Checking where it runs…</span>
      {:else}
        {#if r.ok}
          <wa-icon name="circle-check" class="text-green-500"></wa-icon>
        {:else}
          <wa-icon name="triangle-exclamation" class="text-warning"></wa-icon>
        {/if}
        <span class={r.ok ? 'text-white/70' : 'text-warning'}>{i.subdomain}: {r.text}</span>
      {/if}
    </p>
  {/if}
{/snippet}

{#snippet deployHow(i: InstanceFields)}
  <p class="text-sm text-white/70">
    To deploy, run these in your project's folder (<a
      href="/docs/cli"
      target="_blank"
      class="text-primary hover:underline">install the PocketHost CLI</a
    > first):
  </p>
  <pre class="text-xs bg-black/40 rounded p-2 text-white/80 overflow-x-auto">pockethost link {instanceUrl(i)}
pockethost deploy</pre>
{/snippet}

{#snippet startFailure(i: InstanceFields, key: string, orig: InstanceFields | undefined)}
  {@const err = startErr[key] ?? ''}
  {@const finding = findingForStartError(err, i.duplicateFindings)}
  <div class="rounded-lg border border-warning/50 bg-warning/10 p-3 flex flex-col gap-3 text-sm text-white/70">
    {#if err}
      <p><strong class="text-white">{i.subdomain} didn't start.</strong> Its log says:</p>
      <pre class="text-xs bg-black/40 rounded p-2 text-white/80 whitespace-pre-wrap break-words">{err}</pre>
      {#if finding}
        <p>
          {finding.what}
          {finding.fix}
          {#if finding.doc}<a href={finding.doc} target="_blank" class="text-primary hover:underline">How to fix it</a
            >{/if}
        </p>
      {/if}
    {:else}
      <p><strong class="text-white">{i.subdomain} isn't answering.</strong></p>
    {/if}
    {#if orig}
      <p>
        {orig.subdomain} works, so {i.subdomain} has to work too before the move can finish. {orig.subdomain} is unchanged
        and still running meanwhile.
      </p>
    {/if}
    <p class="text-white">To get {i.subdomain} working:</p>
    <ol class="list-decimal ml-5 flex flex-col gap-2">
      <li>
        Read its <a href="/instances/{i.id}/logs" target="_blank" class="text-primary hover:underline">Logs</a>.{err
          ? ' The error names the file and line to fix.'
          : ''}
      </li>
      <li>
        For more detail, turn on Dev mode in its
        <a href="/instances/{i.id}" target="_blank" class="text-primary hover:underline">Options</a>. In dev mode a hook
        file that fails to load is skipped and logged, so you can see the rest start.
        {#if orig}Turn Dev mode off again before you continue, unless {orig.subdomain} uses it too.{/if}
      </li>
      <li>
        Fix your project on your computer and deploy it to {i.subdomain}:
        {@render deployHow(i)}
      </li>
    </ol>
    <p>
      {#if orig}
        Leave this page open: it checks {i.subdomain} every 15 seconds and carries on by itself once it answers. Or close
        it and come back here later.
      {:else}
        Leave this page open: it checks {i.subdomain} every 15 seconds and shows when it answers.
      {/if}
    </p>
    <p>
      Not sure what to change? <a href="/support" class="text-primary hover:underline">Contact support</a>{err
        ? ' and include the error above'
        : ''}.
    </p>
  </div>
{/snippet}

{#snippet healthLine(i: InstanceFields | undefined, key: string, label: string)}
  {#if i}
    <p class="text-sm flex items-center gap-2">
      {#if health[key] === 'ok'}
        <wa-icon name="circle-check" class="text-green-500"></wa-icon>
      {:else if health[key] === 'failed'}
        <wa-icon name="triangle-exclamation" class="text-warning"></wa-icon>
      {:else}
        <wa-spinner></wa-spinner>
      {/if}
      <span class="text-white/70">{label}</span>
      <span
        class={health[key] === 'ok' ? 'text-green-500' : health[key] === 'failed' ? 'text-warning' : 'text-white/50'}
        >{healthLabel[health[key] ?? 'checking']}</span
      >
    </p>
  {/if}
{/snippet}

<div class="max-w-2xl mx-auto pb-16">
  <a href="/dashboard" class="text-sm text-white/50 hover:text-white">← Dashboard</a>

  {#if !original}
    <p class="mt-6 text-white/70">{$globalInstancesStoreReady ? "This instance wasn't found." : 'Loading…'}</p>
  {:else}
    <h1 class="text-2xl font-semibold mt-4">Choose a region for {displayName}</h1>
    <p class="text-sm text-white/70 mt-2">
      {displayName} doesn't have a region yet. These steps copy it into the region you choose, on the latest PocketBase, and
      switch it over once you've tested the copy. Until you complete the migration you can start over as often as you like,
      in the same region or another. The original is kept, powered off, until you delete it.
    </p>

    {#if !onDocker && !copyId}
      <p class="mt-6 text-white/70">
        This instance already runs in a region. <a href="/instances/{original.id}" class="text-primary hover:underline"
          >Open it</a
        >.
      </p>
    {:else}
      <ol class="mt-6 flex flex-col gap-3">
        {#each steps as label, i (label)}
          {@const n = i + 1}
          <li
            class="rounded-xl border p-4 {n === step
              ? 'border-white/25 bg-black/40'
              : 'border-white/10 bg-black/20'} {n > step ? 'opacity-50' : ''}"
          >
            <div class="flex items-center gap-3">
              <span
                class="flex items-center justify-center w-6 h-6 rounded-full text-xs font-semibold shrink-0 {n < step
                  ? 'bg-primary text-black'
                  : 'bg-white/10'}"
              >
                {#if n < step}<wa-icon name="check"></wa-icon>{:else}{n}{/if}
              </span>
              <span class="font-semibold">{label}</span>
            </div>

            {#if n === 1 && n < step}
              {@const who = asName ? `${legacyName} → ${asName}` : copy?.subdomain || name}
              {@const where = copy
                ? (copy.edge && $regionMap[copy.edge]?.name) || 'its new region'
                : ($regions ?? []).find((r) => r.id === region)?.name || region}
              {#if who || where}
                <p class="text-sm text-white/60 mt-2 ml-9">
                  {who || 'The copy'}{where ? ` in ${where}` : ''}
                </p>
              {/if}
            {/if}
            {#if n === 4 && n < step && checkState !== 'none'}
              <p class="text-sm text-white/60 mt-2 ml-9">
                {checkState === 'clear'
                  ? 'No known problems found.'
                  : checkState === 'error'
                    ? "The check didn't finish."
                    : 'Nothing that must change. Some findings to look at when you test.'}
              </p>
            {/if}
            {#if n === 6 && n < step}
              <div class="mt-2 ml-9 flex flex-col gap-1">
                {#if copy && health[copy.id]}
                  {@render healthLine(original, original.id, `${asName || original.subdomain} (original)`)}
                  {@render healthLine(copy, copy.id, `${copy.subdomain} (copy)`)}
                  {@render regionLine(copy, copy.id)}
                  {#if originalSilent}
                    <p class="text-sm text-white/60">
                      {asName || original.subdomain} doesn't answer /api/health, so the copy doesn't have to either.
                    </p>
                  {/if}
                {:else}
                  <p class="text-sm text-white/60">Both answered /api/health.</p>
                {/if}
              </div>
            {/if}
            {#if n === 9 && n < step}
              <div class="mt-2 ml-9 flex flex-col gap-1">
                {@render healthLine(copy, 'live', `${asName} (in its new region)`)}
                {@render regionLine(copy, 'live')}
              </div>
            {/if}
            {#if n === 8 && n < step}
              <p class="text-sm text-white/60 mt-2 ml-9">
                {asName} is the copy now{movedCname ? `, with ${movedCname}` : ''}. The original is {legacyName},
                powered off.
              </p>
            {/if}

            {#if n === step}
              <div class="mt-3 ml-9 flex flex-col gap-3">
                {#if n === 1}
                  {#if copyRemoved}
                    <p class="text-sm text-warning">
                      The copy was removed, so the move starts again here. {original.subdomain} wasn't changed.
                    </p>
                  {/if}
                  <form class="flex flex-col gap-3" onsubmit={choose}>
                    <RegionSelect bind:value={region} keep={regionChosen} />
                    {#if noRoom}
                      <p class="text-sm text-warning">
                        There isn't enough disk space in this region for a copy of this instance right now. Please
                        <a href="/support" class="text-primary hover:underline">contact support</a>.
                      </p>
                    {/if}
                    {#if region}
                      <OutgoingMoveNotice from={$callsFrom} to={$callsTo} />
                    {/if}
                    <label class="text-xs font-semibold uppercase tracking-wider text-white/50" for="move-name"
                      >Name of the copy</label
                    >
                    <wa-input
                      id="move-name"
                      type="text"
                      value={name}
                      oninput={(e: Event) => {
                        touched = true
                        name = (e.currentTarget as HTMLInputElement).value
                      }}
                    ></wa-input>
                    {#if name && nameError}
                      <p class="text-sm text-warning">{nameError}</p>
                    {/if}
                    <p class="text-xs text-white/50">
                      This name is temporary: when you migrate, the copy takes the name {original.subdomain}.
                    </p>
                    <wa-button type="submit" variant="brand" disabled={!region || noRoom || nameError !== ''}
                      >Next</wa-button
                    >
                  </form>
                {:else if n === 2}
                  {#if original.power}
                    <p class="text-sm text-white/70">
                      {original.subdomain} has to be off while it's copied. It stops answering requests until you power it
                      on again in step 5.
                    </p>
                    <wa-button variant="brand" loading={busy} disabled={busy} onclick={powerOff}
                      >Power off {original.subdomain}</wa-button
                    >
                  {:else}
                    <p class="text-sm text-white/70">Waiting for {original.subdomain} to stop…</p>
                  {/if}
                {:else if n === 3}
                  {#if !copyId}
                    <p class="text-sm text-white/70">
                      Makes {name} in {($regions ?? []).find((r) => r.id === region)?.name || region} with a copy of {original.subdomain}'s
                      data, files and settings.
                    </p>
                    <p class="text-sm text-white/70">
                      The copy doesn't use up an instance on your plan. While the original is on the old server, the two
                      count as one.
                    </p>
                    <wa-button variant="brand" loading={busy} disabled={busy} onclick={makeCopy}
                      >Make the copy</wa-button
                    >
                  {:else if copyFailed}
                    <p class="text-sm text-warning">The copy failed: {copy?.duplicateError}</p>
                    <p class="text-sm text-white/70">
                      {original.subdomain} wasn't changed. Start over to try again, or
                      <a href="/support" class="text-primary hover:underline">contact support</a>.
                    </p>
                  {:else if copyState === 'unknown'}
                    <p class="text-sm text-warning">
                      {copy?.subdomain} is in a state this page doesn't know ({copy?.duplicateStatus || 'no status'}).
                    </p>
                    <p class="text-sm text-white/70">
                      {original.subdomain} wasn't changed. Start over to try again, or
                      <a href="/support" class="text-primary hover:underline">contact support</a>.
                    </p>
                  {:else if copyState === 'copying'}
                    <p class="text-sm text-white/70">
                      Copying into {copy?.subdomain}… Large instances can take a few minutes. You can leave this page
                      and come back.
                    </p>
                    {#if copyStuck}
                      <p class="text-sm text-white/70">
                        This has taken more than half an hour. You can keep waiting, start over, or
                        <a href="/support" class="text-primary hover:underline">contact support</a>.
                      </p>
                    {/if}
                  {:else}
                    <p class="text-sm text-white/70">Loading the copy…</p>
                  {/if}
                {:else if n === 4 && copy}
                  <DuplicateFindings {copy} adminUrl={instanceUrl(copy)} moving />
                  {#if checkState === 'blocks'}
                    <p class="text-sm text-white/70">
                      Change your project's code, run <code>pocketone check</code> in its folder until nothing is left
                      to change, deploy it to {copy.subdomain}, then press Check again. The next step can't start until
                      nothing here says "Must change".
                    </p>
                    {@render deployHow(copy)}
                    {#if adminFix}
                      <p class="text-sm text-white/70">
                        Fixes in the Admin need {copy.subdomain} running. Power it on, make the change, then press Check again.
                      </p>
                      {#if !copy.power}
                        <wa-button variant="neutral" loading={busy} disabled={busy} onclick={powerOnCopy}
                          >Power on {copy.subdomain}</wa-button
                        >
                      {/if}
                    {/if}
                    <p class="text-sm text-white/60">
                      {original.subdomain} stays off meanwhile. You can power it on from
                      <a href="/instances/{original.id}" class="text-primary hover:underline">its page</a>; the next
                      step powers it on anyway.
                    </p>
                  {:else if checkState !== 'checking'}
                    <wa-button variant="brand" onclick={markChecked}>Continue</wa-button>
                  {/if}
                {:else if n === 5}
                  <p class="text-sm text-white/70">
                    Turns {original.subdomain} back on (unchanged, where it was) and {copy?.subdomain} (in its new region).
                  </p>
                  <p class="text-sm text-white/70">
                    The copy uses the same settings and keys as the original, so its calls are real: scheduled jobs,
                    payments, emails and messages run from both while both are on.
                  </p>
                  <wa-button variant="brand" loading={busy} disabled={busy} onclick={powerOn}>Power both on</wa-button>
                {:else if n === 6}
                  {@render healthLine(original, original.id, `${original.subdomain} (original)`)}
                  {@render healthLine(copy, copy?.id ?? '', `${copy?.subdomain} (copy)`)}
                  {@render regionLine(copy, copy?.id ?? '')}
                {:else if n === 7 && copy}
                  <p class="text-sm text-white/70">
                    Test {copy.subdomain} the way you use {original.subdomain}: sign in to its Admin, check your data
                    and files, and point your app at it. {original.subdomain} keeps running, unchanged. Come back here when
                    you're done.
                  </p>
                  {#if callsOut}
                    <p class="text-sm text-white/70">
                      Try a call to each service that limits access by IP address. It's a real call to the real service.
                    </p>
                  {/if}
                  <CorsMoveNotice {copy} />
                  <div class="flex flex-wrap gap-2">
                    <wa-button variant="neutral" href={instanceUrl(copy)} target="_blank"
                      >Open {copy.subdomain}</wa-button
                    >
                    <wa-button variant="neutral" href="{instanceUrl(copy)}/_/" target="_blank">Open its Admin</wa-button
                    >
                  </div>
                  <wa-button variant="brand" onclick={markTested}>I've tested it</wa-button>
                {:else if n === 8 && copy}
                  {@const legacy = legacyName || legacyPreview || `${displayName}-legacy`}
                  {@const tmp = copyTempName || copy.subdomain}
                  {@const domain = asName ? movedCname : original.cname}
                  <ul class="flex flex-col gap-2">
                    {@render partLine('offOriginal', `Power off ${displayName}`)}
                    {@render partLine('offCopy', `Power off ${tmp} for a few seconds`)}
                    {@render partLine(
                      'renameOriginal',
                      `Rename ${displayName} to ${legacy}${domain ? ` and remove ${domain} from it` : ''}`
                    )}
                    {@render partLine(
                      'renameCopy',
                      `Rename ${tmp} to ${displayName}${domain ? ` and give it ${domain}` : ''}`
                    )}
                    {@render partLine('onCopy', `Power on ${displayName} in its new region`)}
                  </ul>
                  <p class="text-sm text-white/60">Anything written to {displayName} since step 5 isn't in the copy.</p>
                  <CorsMoveNotice {copy} />
                  <div class="rounded-lg border border-red-500/50 bg-red-500/10 p-3 flex flex-col gap-3">
                    <p class="text-sm text-red-300">
                      <strong>This step can't be undone.</strong> Test the copy first.
                    </p>
                    {#if !asName}
                      <label class="text-sm text-white/70" for="move-confirm"
                        >Type <strong class="text-white">{displayName}</strong> to confirm</label
                      >
                      <wa-input
                        id="move-confirm"
                        type="text"
                        autocomplete="off"
                        value={typedName}
                        oninput={(e: Event) => (typedName = (e.currentTarget as HTMLInputElement).value)}
                      ></wa-input>
                    {/if}
                    <wa-button
                      variant="danger"
                      loading={busy}
                      disabled={busy || (!asName && typedName.trim().toLowerCase() !== displayName)}
                      onclick={makeLive}>{asName ? 'Try again' : 'Complete Migration'}</wa-button
                    >
                  </div>
                {:else if n === 9}
                  {@render healthLine(copy, 'live', `${asName} (in its new region)`)}
                  {@render regionLine(copy, 'live')}
                {/if}
                {#if (n === 6 || n === 9) && wrongRegion}
                  <p class="text-sm text-white/70">
                    If this doesn't clear when you check again,
                    <a href="/support" class="text-primary hover:underline">contact support</a>.
                  </p>
                  <wa-button variant="neutral" onclick={recheck}>Check again</wa-button>
                {:else if (n === 6 || n === 9) && Object.values(health).includes('failed')}
                  {@const key = n === 9 ? 'live' : (copy?.id ?? '')}
                  {#if copy && health[key] === 'failed'}
                    {@render startFailure(copy, key, n === 6 ? original : undefined)}
                  {:else}
                    <p class="text-sm text-white/70">
                      Check its Logs tab, then try again. If it still doesn't answer,
                      <a href="/support" class="text-primary hover:underline">contact support</a>.
                    </p>
                  {/if}
                  <wa-button variant="neutral" disabled={busy} onclick={recheck}>Check again</wa-button>
                {/if}
                {#if error}
                  <p class="text-sm text-warning">{error}</p>
                {/if}
                {#if !asName && (copyId ? n > 3 || copyFailed || copyStuck || copyState === 'unknown' : n === 2 || n === 3)}
                  <button
                    type="button"
                    class="self-start text-sm text-white/50 hover:text-white underline cursor-pointer"
                    disabled={busy}
                    onclick={startOver}
                  >
                    {copy
                      ? `Start over: delete ${copy.subdomain} and choose a region again`
                      : 'Start over: choose a region again'}
                  </button>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ol>

      {#if step === 10 && copy}
        <div class="mt-6 flex flex-col gap-3">
          <p class="text-white font-semibold">Migration complete.</p>
          {#if health.live === 'ok' && !liveWrongRegion}
            <p class="text-sm text-white/70">
              {asName} now runs in its new region. The original is {legacyName}, powered off: delete it when you no
              longer need it.
            </p>
          {:else}
            <p class="text-sm text-white/70">
              {asName} is in its new region. The original is {legacyName}, powered off: keep it until {asName} works.
            </p>
            {#if health.live === 'failed'}
              {@render startFailure(copy, 'live', undefined)}
            {:else if health.live === 'ok'}
              <p class="text-sm text-white/70">
                {asName} answered, but not from its region. If this doesn't clear when you check again,
                <a href="/support" class="text-primary hover:underline">contact support</a>.
              </p>
            {/if}
            <wa-button
              variant="neutral"
              loading={health.live === 'checking'}
              disabled={health.live === 'checking'}
              onclick={() => check(copy, 'live')}>Check again</wa-button
            >
          {/if}
          <wa-button variant="brand" href="/instances/{copy.id}">Go to {asName}</wa-button>
        </div>
      {/if}
    {/if}
  {/if}
</div>
