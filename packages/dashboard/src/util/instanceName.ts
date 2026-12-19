import { client } from '$src/pocketbase-client'

/** Why a name can't be used for a new instance ('' when it's free). Same check as the new-instance form. */
export const nameProblem = async (name: string): Promise<string> => {
  try {
    await client().client.send(`/api/signup?name=${encodeURIComponent(name)}`, {})
    return ''
  } catch (error) {
    return (
      client()
        .parseError(error as Error)
        .join(' ') || `${name} can't be used.`
    )
  }
}

/** Longest instance name the mothership accepts (3-40 characters: a-z, 0-9, hyphen; starts with a letter). */
export const MAX_NAME_LENGTH = 40

/** <subdomain>-<tail>, with the subdomain cut short (and trailing hyphens dropped) so the whole name fits. */
export const suffixedName = (subdomain: string, tail: string): string => {
  const base = subdomain.slice(0, Math.max(0, MAX_NAME_LENGTH - tail.length - 1)).replace(/-+$/, '')
  return `${base}-${tail}`
}

/**
 * The first free name of <subdomain>-<suffix>, <subdomain>-<suffix>-2, -3... ('' if none of 20 is free). A long
 * subdomain is shortened so the name stays within 40 characters.
 */
export const freeSuffixedName = async (subdomain: string, suffix: string): Promise<string> => {
  for (let n = 1; n <= 20; n++) {
    const name = suffixedName(subdomain, n === 1 ? suffix : `${suffix}-${n}`)
    if ((await nameProblem(name)) === '') return name
  }
  return ''
}

/** The first free name of <subdomain>-copy, <subdomain>-copy-2, <subdomain>-copy-3... */
export const freeCopyName = (subdomain: string) => freeSuffixedName(subdomain, 'copy')
