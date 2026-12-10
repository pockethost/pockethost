import type { LayoutLoad } from './$types'

const pages: Record<string, { title: string; description: string }> = {
  '3.0': {
    title: 'PocketHost 3.0',
    description:
      'Every customer-facing change in PocketHost 3.0: SFTP, access keys, trusted IPs, phio deploy, auto vacuum, billing in the dashboard, Flounder sunset, and more.',
  },
  about: {
    title: 'About PocketHost',
    description: 'Our journey, open source commitment, and community.',
  },
  privacy: {
    title: 'Privacy Policy',
    description: 'PocketHost privacy policy.',
  },
  'dpa/v1': {
    title: 'Data Processing Agreement, version 1',
    description:
      'Version 1 of the PocketHost Data Processing Agreement (GDPR), with the EU Standard Contractual Clauses.',
  },
  dpa: {
    title: 'Data Processing Agreement',
    description: 'The PocketHost Data Processing Agreement (GDPR), with the EU Standard Contractual Clauses.',
  },
  'sub-processors': {
    title: 'Sub-processors',
    description: 'The companies PocketHost uses to run your instances, and where.',
  },
  terms: {
    title: 'Terms of Service',
    description: 'PocketHost terms of service.',
  },
}

export const load: LayoutLoad = async ({ url }) => {
  const parts = url.pathname.split('/').filter(Boolean)
  const meta = pages[parts.join('/')] ?? pages[parts.at(-1) ?? '']

  return {
    url: url.href,
    meta: {
      title: meta?.title ?? 'PocketHost',
      pageTitle: meta ? `${meta.title} - PocketHost` : 'PocketHost',
      description: meta?.description ?? '',
    },
  }
}
