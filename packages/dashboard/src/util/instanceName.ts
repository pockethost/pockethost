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

/** The first free name of <subdomain>-<suffix>, <subdomain>-<suffix>-2, -3... ('' if none of 20 is free). */
export const freeSuffixedName = async (subdomain: string, suffix: string): Promise<string> => {
  for (let n = 1; n <= 20; n++) {
    const name = n === 1 ? `${subdomain}-${suffix}` : `${subdomain}-${suffix}-${n}`
    if ((await nameProblem(name)) === '') return name
  }
  return ''
}

/** The first free name of <subdomain>-copy, <subdomain>-copy-2, <subdomain>-copy-3... */
export const freeCopyName = (subdomain: string) => freeSuffixedName(subdomain, 'copy')
