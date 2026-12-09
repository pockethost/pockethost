/**
 * Data Processing Agreement version customers accept in the dashboard. Keep it equal to `dpaVersion` in
 * packages/pockethost-go/cmd/pockethost/mothership_dpa.go and the version printed on /dpa; raise all three together
 * when the DPA's text changes.
 */
export const DPA_VERSION = '1'
export const DPA_COLLECTION = 'dpa_acceptances'

export type DpaRole = 'controller' | 'processor'

export type DpaAcceptance = {
  id: string
  version: string
  name: string
  title: string
  legal_name: string
  address: string
  country: string
  role: DpaRole
  email: string
  created: string
}
