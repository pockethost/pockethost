import type { JSONSchemaType } from 'ajv'
import type { InstanceFields, Subdomain } from '..'

export type CreateInstancePayload = {
  subdomain: Subdomain
  /** Region slug (a `regions` record id). The mothership defaults to `sfo` when it's left out. */
  region?: string
}

export type CreateInstanceResult = {
  instance: InstanceFields
}

export const CreateInstancePayloadSchema: JSONSchemaType<CreateInstancePayload> = {
  type: 'object',
  properties: {
    subdomain: { type: 'string' },
    region: { type: 'string', nullable: true },
  },
  required: ['subdomain'],
  additionalProperties: false,
}
