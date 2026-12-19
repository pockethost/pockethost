import { redirect } from '@sveltejs/kit'

/** This setting is a section of the instance's Settings page. */
export const load = ({ params }) => {
  redirect(307, `/instances/${params.instanceId}#webhooks`)
}
