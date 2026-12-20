import type { BaseFields, InstanceId, RecordId, Subdomain, UserId } from '.'

export type VersionId = string

export const INSTANCE_COLLECTION = 'instances'

export enum InstanceStatus {
  Unknown = '',
  Idle = 'idle',
  Port = 'porting',
  Starting = 'starting',
  Running = 'running',
  Vacuuming = 'vacuuming',
  Failed = 'failed',
}

export type InstanceSecretKey = string
export type InstanceSecretValue = string
export type InstanceSecretCollection = {
  [name: InstanceSecretKey]: InstanceSecretValue
}

export type InstanceWebhookEndpoint = string
export type InstanceWebhookValue = string
export type InstanceWebhookCollection = InstanceWebhookItem[]
export type InstanceWebhookItem = {
  endpoint: InstanceWebhookEndpoint
  value: InstanceWebhookValue
  lastFired?: {
    timestamp: number
    response: {
      status: number
      body: string
    }
  }
}

/** Operator-only firewall overrides. Present keys replace the untrusted defaults. */
export type InstanceFirewall = {
  ip_hourly?: number
  instance_hourly?: number
  ip_concurrent?: number
  instance_concurrent?: number
}

export type InstanceFields<TExtra = {}> = BaseFields & {
  subdomain: Subdomain
  status: InstanceStatus
  version: VersionId
  secrets: InstanceSecretCollection | null
  webhooks: InstanceWebhookCollection | null
  power: boolean
  suspension: string
  /** Defaults to true when unset */
  autoVacuum?: boolean
  cname: string
  dev: boolean
  /** @deprecated Will be removed - frontend now handles health checking directly */
  cname_active: boolean
  idleTtl: number
  /** Operator-only. `{ ip_hourly?, instance_hourly?, ip_concurrent?, instance_concurrent? }` via mothership admin. */
  firewall?: InstanceFirewall | null
  /**
   * The one edge that runs this instance (edges record id), chosen by the mothership. Its region is in the
   * `edge_regions` view (signed-in users; `edges` itself is superuser-only).
   */
  edge?: string
  /** Set on a copy made with Duplicate: the id of the instance it was copied from. */
  duplicateOf?: string
  /** '' (not a copy), 'copying' (files not copied yet), 'ready' or 'failed' (see duplicateError). */
  duplicateStatus?: '' | 'copying' | 'ready' | 'failed'
  duplicateError?: string
  /**
   * The move checks (pocketone check) the copy's edge ran on a copy before reporting it ready, and again on request.
   * Missing on copies made before the checks shipped.
   */
  duplicateFindings?: DuplicateFindings | null
  /** 'requested' while the owner waits for the move checks to run again on the copy. */
  duplicateCheck?: '' | 'requested'
} & TExtra

/** One thing to change (or look at) before the copy works on the newest PocketBase (pocketone check). */
export type DuplicateFinding = {
  id: string
  /** 'blocks': the copy won't start, or something fails every time; 'check': might break. */
  severity: 'blocks' | 'check'
  file?: string
  line?: number
  what: string
  fix: string
  /** The guide section that says how to fix it. */
  doc: string
  startErrors?: string[]
}

/** The report pocketone check makes (`--json`), as stored on a copy. */
export type DuplicateFindings = {
  checker: string
  /** The original's PocketBase version the checks were gated on ('' unknown). */
  from: string
  at: string
  /** Set when the check (or part of it) couldn't run. */
  error?: string
  findings: DuplicateFinding[]
  /** Per check id, findings left out of the list. */
  more?: Record<string, number>
}

/** Who owns an instance (the mothership's `instance_owners`; one row per owned instance). */
export type InstanceOwnerFields = BaseFields & {
  instance: InstanceId
  user: UserId
  /** The owner's login is synced into the instance as a superuser ("admin sync"). */
  sync_login: boolean
}

export type InstanceRecordsById = { [_: RecordId]: InstanceFields }
