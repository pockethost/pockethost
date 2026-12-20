import { browser } from '$app/environment'
import { INSTANCE_URL } from '$lib/appEnv'
import { fetchEventSource } from '$lib/fetchEventSource'
import { createGenericSyncEvent } from '$util/events'
import {
  type AuthModel,
  BaseAuthStore,
  ClientResponseError,
  type CreateInstancePayload,
  CreateInstancePayloadSchema,
  type CreateInstanceResult,
  type DeleteInstancePayload,
  DeleteInstancePayloadSchema,
  type DeleteInstanceResult,
  type InstanceFields,
  type InstanceId,
  PocketBase,
  RestCommands,
  RestMethods,
  type UntrustedInstanceLogFields,
  type UpdateInstancePayload,
  UpdateInstancePayloadSchema,
  type UpdateInstanceResult,
  assertExists,
  createRestHelper,
} from '@pockethost/server/common'

export type AuthToken = string
export type AuthStoreProps = {
  token: AuthToken
  model: AuthModel | null
  isValid: boolean
}

export type PocketbaseClientConfig = {
  url: string
}
export type PocketbaseClient = ReturnType<typeof createPocketbaseClient>

export const createPocketbaseClient = (config: PocketbaseClientConfig) => {
  const { url } = config

  const client = new PocketBase(url)

  const { authStore } = client

  const user = () => authStore.model as AuthStoreProps['model']

  const isLoggedIn = () => authStore.isValid

  const logOut = () => authStore.clear()

  /**
   * This will register a new user into Pocketbase, and email them a verification link
   *
   * @param email {string} The email of the user
   * @param password {string} The password of the user
   */
  const createUser = async (email: string, password: string) => {
    // Build the new user object and any additional properties needed
    const data = {
      email,
      password,
      passwordConfirm: password,
    }

    // Create the user
    const record = await client.collection('users').create(data)

    // Send the verification email
    await resendVerificationEmail()

    return record
  }

  /**
   * This will let a user confirm their new account via a token in their email
   *
   * @param token {string} The token from the verification email
   */
  const confirmVerification = async (token: string) => {
    return await client.collection('users').confirmVerification(token)
  }

  /**
   * This will reset an unauthenticated user's password by sending a verification link to their email, and includes an
   * optional error handler
   *
   * @param email {string} The email of the user
   */
  const requestPasswordReset = async (email: string) => {
    return await client.collection('users').requestPasswordReset(email)
  }

  /**
   * This will let an unauthenticated user save a new password after verifying their email
   *
   * @param token {string} The token from the verification email
   * @param password {string} The new password of the user
   */
  const requestPasswordResetConfirm = async (token: string, password: string) => {
    return await client.collection('users').confirmPasswordReset(token, password, password)
  }

  /** Sends an email change confirmation link to the new email address. Requires the user to be authenticated. */
  const requestEmailChange = async (newEmail: string) => {
    await client.collection('users').requestEmailChange(newEmail)
  }

  /** Confirms an email change with the token from the confirmation email and the current password. */
  const confirmEmailChange = async (token: string, password: string) => {
    await client.collection('users').confirmEmailChange(token, password)
    client.authStore.clear()
  }

  /**
   * This will log a user into Pocketbase, and includes an optional error handler
   *
   * @param {string} email The email of the user
   * @param {string} password The password of the user
   */
  const authViaEmail = async (email: string, password: string) => {
    return await client.collection('users').authWithPassword(email, password)
  }

  const refreshAuthToken = () => client.collection('users').authRefresh()

  const restMixin = createRestHelper({ client })
  const { mkRest } = restMixin

  const createInstance = mkRest<CreateInstancePayload, CreateInstanceResult>(
    RestCommands.Instance,
    RestMethods.Post,
    CreateInstancePayloadSchema
  )

  const updateInstance = mkRest<UpdateInstancePayload, UpdateInstanceResult>(
    RestCommands.Instance,
    RestMethods.Put,
    UpdateInstancePayloadSchema
  )

  /**
   * Copies a powered-off instance into a new one on the latest PocketBase version (POST /api/instance/{id}/duplicate),
   * in the source's region or, when region names another, in that one.
   */
  const duplicateInstance = (id: InstanceId, subdomain: string, region?: string): Promise<CreateInstanceResult> =>
    client.send(`/api/instance/${encodeURIComponent(id)}/duplicate`, {
      method: 'POST',
      body: region ? { subdomain, region } : { subdomain },
    })

  /** The source's region and, per region, whether it has room for a copy (GET /api/instance/{id}/duplicate). */
  const getDuplicateOptions = (id: InstanceId): Promise<{ region: string; regions: Record<string, boolean> }> =>
    client.send(`/api/instance/${encodeURIComponent(id)}/duplicate`, { method: 'GET' })

  /**
   * Asks the copy's edge to run the move checks on a copy again (POST /api/instance/{id}/duplicate/check). The copy's
   * duplicateCheck is 'requested' until the new findings are stored.
   */
  const requestDuplicateCheck = (id: InstanceId): Promise<CreateInstanceResult> =>
    client.send(`/api/instance/${encodeURIComponent(id)}/duplicate/check`, { method: 'POST' })

  const deleteInstance = mkRest<DeleteInstancePayload, DeleteInstanceResult>(
    RestCommands.Instance,
    RestMethods.Delete,
    DeleteInstancePayloadSchema
  )

  const getTrustedIps = async () => {
    return client.send<{ trusted_ips: string[] }>(`/api/user/trusted-ips`, { method: 'GET' })
  }

  const updateTrustedIps = async (trusted_ips: string[]) => {
    return client.send<{ trusted_ips: string[] }>(`/api/user/trusted-ips`, {
      method: 'PATCH',
      body: { trusted_ips },
    })
  }

  const getInstanceById = (id: InstanceId): Promise<InstanceFields | undefined> =>
    client.collection('instances').getOne<InstanceFields>(id)

  const getInstanceBySubdomain = (subdomain: InstanceFields['subdomain']): Promise<InstanceFields | undefined> =>
    client.collection('instances').getFirstListItem<InstanceFields>(`subdomain='${subdomain}'`)

  /** Whether the owner's login is synced into the instance (Admin Sync): the instance's `instance_owners` row. */
  const getSyncLogin = async (instanceId: InstanceId): Promise<boolean> => {
    try {
      const row = await client
        .collection('instance_owners')
        .getFirstListItem<{ sync_login: boolean }>(`instance=${JSON.stringify(instanceId)}`)
      return !!row.sync_login
    } catch {
      return false
    }
  }

  /** What the edge measured about the instance (disk used, last request served); undefined until it has reported. */
  const getInstanceStats = async (
    instanceId: InstanceId
  ): Promise<{ disk_bytes: number; disk_measured: string; last_active: string } | undefined> => {
    try {
      return await client.collection('instance_stats').getFirstListItem(`instance=${JSON.stringify(instanceId)}`)
    } catch {
      return undefined
    }
  }

  const getAllInstancesById = async () =>
    (await client.collection('instances').getFullList()).reduce(
      (c, v) => {
        c[v.id] = v as unknown as InstanceFields
        return c
      },
      {} as { [_: InstanceId]: InstanceFields }
    )

  /**
   * Never throws and never returns an empty list. Network-level failures (offline, CORS, a blocked or cancelled
   * request) come back as status 0 with `data: {}`: reading `e.data.data` there used to throw inside callers' catch
   * blocks, so the failure was swallowed and the UI showed nothing.
   */
  const parseError = (e: Error): string[] => {
    if (!(e instanceof ClientResponseError)) return [`${e}`]
    if (e.status === 0) {
      return [
        e.isAbort
          ? 'The request was cancelled. Please try again.'
          : 'Could not reach PocketHost. Check your connection. A VPN, proxy or browser extension may be blocking the request.',
      ]
    }
    const data = (e.data ?? {}) as { message?: string; data?: Record<string, { message?: string } | undefined> }
    const fieldMessages = Object.values(data.data ?? {})
      .map((v) => v?.message)
      .filter((v): v is string => !!v)
    if (fieldMessages.length > 0) return fieldMessages
    return [data.message || e.message || `Request failed (HTTP ${e.status}).`]
  }

  const resendVerificationEmail = async () => {
    const user = client.authStore.model
    assertExists(user, `Login required`)
    await client.collection('users').requestVerification(user.email)
  }

  const getAuthStoreProps = (): AuthStoreProps => {
    const { isSuperuser, model, token, isValid } = client.authStore

    if (isSuperuser) throw new Error(`Superuser models not supported`)
    if (model && !model.email) throw new Error(`Expected model to be a user here`)
    return {
      token,
      model,
      isValid,
    }
  }

  /**
   * Use synthetic event for authStore changers, so we can broadcast just the props we want and not the actual authStore
   * object.
   */
  const [onAuthChange, fireAuthChange] = createGenericSyncEvent<BaseAuthStore>()

  /** This section is for initialization */
  {
    /** Listen for native authStore changes and convert to synthetic event */
    client.authStore.onChange(() => {
      fireAuthChange(client.authStore)
    })

    /**
     * Refresh the auth token immediately upon creating the client. The auth token may be out of date, or fields in the
     * user record may have changed in the backend.
     */
    if (browser) {
      refreshAuthToken()
        .catch((error) => {
          client.authStore.clear()
        })
        .finally(() => {
          fireAuthChange(client.authStore)
        })
    }

    // No polling for `verified`: util/stores.ts subscribes to the user record over realtime and refreshes auth when it
    // changes (including when the account gets verified). The old 1 s poll (2022, pre PocketBase 0.8) refreshed auth
    // every second for as long as an account stayed unverified.
  }

  const watchInstanceLog = (
    instance: InstanceFields,
    update: (log: UntrustedInstanceLogFields) => void,
    nInitial = 100
  ): (() => void) => {
    const auth = client.authStore.exportToCookie()

    const controller = new AbortController()
    const signal = controller.signal
    const continuallyFetchFromEventSource = () => {
      const url = INSTANCE_URL(instance, `logs`)

      fetchEventSource(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: client.authStore.token,
        },
        openWhenHidden: true,
        body: JSON.stringify({
          instanceId: instance.id,
          n: nInitial,
          auth,
        }),
        onmessage: (event) => {
          const {} = event
          const log = JSON.parse(event.data) as UntrustedInstanceLogFields

          update(log)
        },
        onopen: async (response) => {
          if (!response.ok) {
            throw new Error(`Log stream failed: ${response.status} ${response.statusText}`)
          }
        },
        onerror: (e) => {
          console.error(`Log stream error (${url}):`, e)
        },
        onclose: () => {
          setTimeout(continuallyFetchFromEventSource, 100)
        },
        signal,
      })
    }
    continuallyFetchFromEventSource()

    return () => {
      controller.abort()
    }
  }

  return {
    client,
    watchInstanceLog,
    getAuthStoreProps,
    parseError,
    getInstanceById,
    getInstanceBySubdomain,
    getSyncLogin,
    getInstanceStats,
    createInstance,
    authViaEmail,
    createUser,
    requestPasswordReset,
    requestPasswordResetConfirm,
    requestEmailChange,
    confirmEmailChange,
    confirmVerification,
    logOut,
    onAuthChange,
    isLoggedIn,
    user,
    getAllInstancesById,
    resendVerificationEmail,
    updateInstance,
    duplicateInstance,
    getDuplicateOptions,
    requestDuplicateCheck,
    deleteInstance,
    getTrustedIps,
    updateTrustedIps,
  }
}
