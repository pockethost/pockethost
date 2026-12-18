import { type InstanceFields, parseBoolean } from '@pockethost/server/common'

/**
 * These environment variables default to pointing to the production build so frontend development is easy. If they are
 * specified in .env, those values will prevail.
 */

// The apex domain of this whole operation.
export const PUBLIC_APEX_DOMAIN = import.meta.env.PUBLIC_APEX_DOMAIN || `pockethost.io`

export const PUBLIC_APP_URL = import.meta.env.PUBLIC_APP_URL || `https://${PUBLIC_APEX_DOMAIN}`

// The protocol to use, almost always will be https
export const PUBLIC_HTTP_PROTOCOL = import.meta.env.PUBLIC_HTTP_PROTOCOL || `https:`

// The complete URL to the mothership
export const PUBLIC_MOTHERSHIP_URL = import.meta.env.PUBLIC_MOTHERSHIP_URL || `https://mothership.${PUBLIC_APEX_DOMAIN}`

// Whether we are in debugging mode - default TRUE
export const PUBLIC_DEBUG = parseBoolean(import.meta.env.PUBLIC_DEBUG || 'true')

const mkPath = (...paths: string[]) => {
  return paths.filter((v) => !!v).join('/')
}

export const APP_URL = (...paths: string[]) => {
  return `${PUBLIC_APP_URL}/${mkPath(...paths)}`
}

export const INSTANCE_BARE_HOST = (instance: InstanceFields) => {
  return `${instance.subdomain}.${PUBLIC_APEX_DOMAIN}`
}

export const INSTANCE_HOST = (instance: InstanceFields) => {
  return instance.cname || INSTANCE_BARE_HOST(instance)
}

/**
 * The protocol for instance URLs: the configured one (https: unless PUBLIC_HTTP_PROTOCOL says otherwise), and https: on
 * an https: page, which can't call plain http:. A dashboard served over plain http (the Vite dev server against the
 * live backend) still uses https: for instances: http://<instance>.pockethost.io answers a 301, and browsers refuse a
 * redirect on a CORS preflight, so the log stream (POST /logs) never opened.
 */
export const instanceProtocol = (pageProtocol: string | undefined, configured: string) => {
  return pageProtocol === 'https:' ? 'https:' : configured
}

const instanceHttpProtocol = () => {
  return instanceProtocol(typeof window !== 'undefined' ? window.location.protocol : undefined, PUBLIC_HTTP_PROTOCOL)
}

/**
 * Helpful alias for generating the URL for a specific instance
 *
 * @example
 *   INSTANCE_URL('my-cool-instance') // https://my-cool-instance.pockethost.io/
 *   INSTANCE_URL('my-cool-instance', 'dashboard') // https://my-cool-instance.pockethost.io/dashboard
 *
 * @param {string} instance This is the unique instance name
 * @param {string[]} paths This is an optional list of additional paths to append to the instance URL.
 */
export const INSTANCE_URL = (instance: InstanceFields, ...paths: string[]) => {
  return `${instanceHttpProtocol()}//${INSTANCE_HOST(instance)}/${mkPath(...paths)}`
}

/**
 * Helpful alias for generating the URL for a specific instance's admin panel
 *
 * @example
 *   INSTANCE_ADMIN_URL('my-cool-instance') // https://my-cool-instance.pockethost.io/_/
 *
 * @param {string} name This is the unique instance name
 */
export const INSTANCE_ADMIN_URL = (instance: InstanceFields) => {
  return INSTANCE_URL(instance, `_/`)
}

export const FTP_HOST = `ftp.${PUBLIC_APEX_DOMAIN}`

export const SFTP_PORT = 2222

/** Example sftp connect. Replace path with your private key file. */
export const SFTP_COMMAND = (email: string) => {
  return `sftp -i ~/.ssh/pockethost_ed25519 -P ${SFTP_PORT} ${email}@${FTP_HOST}`
}

/** @deprecated FTPS — use SFTP_COMMAND */
export const LFTP_COMMAND = (email: string) => {
  return `lftp -c 'set ftp:ssl-force true; set ftp:ssl-protect-data true; set ssl:verify-certificate no; open -u "${email}","YOUR_PASSWORD" ftp://${FTP_HOST}:21; ls; quit'`
}

export const DISCORD_URL = `https://discord.gg/nVTxCMEcGT`
