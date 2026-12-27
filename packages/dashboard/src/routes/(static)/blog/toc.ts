export type BlogTocEntry = {
  title: string
  path: string
  description: string
  date?: string
  author?: string
}

export const toc: BlogTocEntry[] = [
  {
    title: 'Instance Data Is Now Encrypted at Rest',
    path: '/blog/encryption-at-rest',
    description:
      "Your instance's databases, files and logs are now encrypted on disk in every region except San Francisco. The key is kept at a different company, so a stolen drive can't be read.",
    date: 'Dec 27, 2026',
    author: 'capn',
  },
  {
    title: 'Lifetime Now Comes With 10 Bonus Instances',
    path: '/blog/lifetime-11-instances',
    description:
      'The $149.99 lifetime plan now includes 10 loyalty bonus instances, 11 in all, and 25 GB of disk storage. Existing lifetime accounts get the new bonus without doing anything.',
    date: 'Dec 20, 2026',
    author: 'capn',
  },
  {
    title: 'The Free Hacker Plan Retires February 6',
    path: '/blog/hacker-plan-retiring',
    description:
      'PocketHost is retiring the free Hacker plan on February 6, 2027. As a thank you, accounts without a paid plan can get Hacker LTD for $99 until March 1: your instance forever, plus 5 bonus instances.',
    date: 'Dec 19, 2026',
    author: 'capn',
  },
  {
    title: 'Action Required: Choose Your Region',
    path: '/blog/choose-your-region',
    description:
      'On February 6, 2027, PocketHost sunsets its original San Francisco data center. Everyone does a one-time migration to one of 30 new regions, where instances run on PocketOne and stay up to date.',
    date: 'Dec 18, 2026',
    author: 'capn',
  },
  {
    title: 'Pick a Region for New Instances',
    path: '/blog/pick-your-region',
    description:
      'You can pick one of 30 regions when you create an instance, and the dashboard suggests the fastest one from where you are.',
    date: 'Dec 10, 2026',
    author: 'capn',
  },
  {
    title: 'Manage Your Instances from Any MCP Client',
    path: '/blog/mcp-server',
    description:
      'PocketHost has an MCP server at mcp.pockethost.io/mcp. Add it to your MCP client, sign in, choose what the agent may do, and manage your instances and account by asking.',
    date: 'Dec 5, 2026',
    author: 'capn',
  },
  {
    title: 'PocketCon 2027: February 6, free and online',
    path: '/blog/pocketcon-2027',
    description:
      'PocketCon is a free online conference for people who build with PocketBase, on Saturday, February 6, 2027. The first community talks are in, and the call for speakers is open until December 31.',
    date: 'Dec 4, 2026',
    author: 'capn',
  },
  {
    title: 'Loyalty Bonus Instances for Paid Accounts',
    path: '/blog/loyalty-bonus-instances',
    description:
      'Paid accounts now get up to 5 bonus instances on top of the ones they pay for. Annual and lifetime plans get all 5 right away, and monthly plans earn them by renewing.',
    date: 'Nov 14, 2026',
    author: 'capn',
  },
  {
    title: 'Announcing PocketOne, a Community Fork of PocketBase',
    path: '/blog/pocketone',
    description:
      'PocketOne is a community fork of PocketBase: the same core with a few small hooks, and every new feature built as a plugin. Point-in-time restore, Pages, MCP and more ship in the standard binary. Not affiliated with or endorsed by PocketBase.',
    date: 'Nov 13, 2026',
    author: 'capn',
  },
  {
    title: 'Service Update: PocketBase 0.22 and Older Retire February 6, 2027',
    path: '/blog/pocketbase-022-sunset',
    description:
      'New instances now need PocketBase 0.23 or later. Instances still on 0.22 or older stop working on February 6, 2027. Upgrade help is on Discord, for everyone.',
    date: 'Nov 8, 2026',
    author: 'capn',
  },
  {
    title: 'Service Update: SFTP Sunset and CLI Upgrade',
    path: '/blog/sftp-sunset',
    description:
      'PocketHost is retiring SFTP file access on February 6, 2027. The pockethost CLI now does everything SFTP did over HTTPS with your API token, ships your node_modules with each deploy, and manages your instances like the dashboard does.',
    date: 'Nov 8, 2026',
    author: 'capn',
  },
  {
    title: 'Older Backups Move to Cold Storage',
    path: '/blog/backup-cold-storage',
    description:
      'PocketHost now keeps your most recent PocketBase backup on disk. Older ones move to cold storage with a download link left in their place for 180 days.',
    date: 'Nov 8, 2026',
    author: 'capn',
  },
  {
    title: 'Deploy From GitHub Actions With API Tokens',
    path: '/blog/deploy-from-ci',
    description:
      'Create a scoped API token, add one workflow step, and every push deploys. Uploads only what changed and swaps it in all at once.',
    date: 'Nov 8, 2026',
    author: 'capn',
  },
  {
    title: 'One Storage Number: Disk Storage',
    path: '/blog/disk-storage',
    description:
      'Storage is now one pooled number: 10 GB per paid instance, or a flat 25 GB on legacy plans. Files in your own S3 bucket do not count.',
    date: 'Nov 7, 2026',
    author: 'capn',
  },
  {
    title: 'phio Is Now pockethost',
    path: '/blog/phio-is-now-pockethost',
    description:
      'The PocketHost CLI is now npm install -g pockethost. Your login, deploy key, and .phioconfig carry over on first run.',
    date: 'Nov 7, 2026',
    author: 'capn',
  },
  {
    title: 'Choose Which Sites Can Call Your Instance',
    path: '/blog/cors-origins',
    description:
      'Add a PH_CORS_ORIGINS secret to replace the default Access-Control-Allow-Origin: * with your own list. Applies in seconds.',
    date: 'Nov 6, 2026',
    author: 'capn',
  },
  {
    title: 'Encrypted PocketBase Settings',
    path: '/blog/settings-encryption',
    description:
      'Add a PB_ENCRYPTION_KEY secret and PocketHost starts PocketBase with --encryptionEnv. Encrypted databases can move in.',
    date: 'Nov 6, 2026',
    author: 'capn',
  },
  {
    title: 'Fixing Instances That Never Went to Sleep',
    path: '/blog/hibernation-leak',
    description:
      'A disconnect during wake-up could keep an instance awake for days. Fixed. One node went from 518 awake containers to about 95.',
    date: 'Nov 6, 2026',
    author: 'capn',
  },
  {
    title: 'FTPS Officially Sunset',
    path: '/blog/ftps-officially-sunset',
    description: 'FTPS on port 21 is off. SFTP is how you reach instance files. Setup is in the SFTP docs.',
    date: 'Oct 12, 2026',
    author: 'capn',
  },
  {
    title: 'Account Trusted IPs for Rate Limits',
    path: '/blog/account-trusted-ips',
    description:
      'Self-serve trusted egress IPs for higher firewall limits. Optional X-PocketHost-Client-IP header for SSR proxies.',
    date: 'Jun 24, 2026',
    author: 'capn',
  },
  {
    title: 'PocketHost 3.0 Preview: Flounder Ends July 1',
    path: '/blog/pockethost-30-preview',
    description:
      'Heads-up before July 1: Flounder lifetime sales end, Pay Per PocketBase limits enforced, existing accounts grandfathered.',
    date: 'Jun 20, 2026',
    author: 'capn',
  },
  {
    title: 'Mothership Live Dashboard (Admin UI Extensions)',
    path: '/blog/mothership-live-admin-plugin',
    description:
      'First mothership admin plugin: fleet Live page. Empty /_/extensions.js was Cloudflare caching a pre-plugin response — bypass rule + init/realtime lessons from the 429 storm.',
    date: 'Jun 17, 2026',
    author: 'capn',
  },
  {
    title: 'Graceful Edge Restarts (Fewer 500s During Maintenance)',
    path: '/blog/graceful-edge-restarts',
    description:
      'Firewall daemon grace holds instance traffic up to 60s while the edge restarts. Instance containers stay running and reattach on boot instead of cold-starting.',
    date: 'Jun 17, 2026',
    author: 'capn',
  },
  {
    title: 'Mothership Is on PocketBase 0.39',
    path: '/blog/mothership-pocketbase-v039',
    description:
      'The control plane finally crossed the v0.22 → v0.23 JSVM cutover. One-way door, smaller SQLite files, and a babysit-and-fix rollout as long as instances keep running.',
    date: 'Jun 14, 2026',
    author: 'capn',
  },
  {
    title: 'Pre-v0.39 Platform Refresh: Tests, CI, and Dependency Upgrades',
    path: '/blog/pre-39-platform-deps-refresh',
    description:
      'Before Mothership v0.39 cutover: Vitest suite, CI gates, phased deps refresh, PocketBase SDK 0.27, dual admin auth for 0.22 Mothership.',
    date: 'Jun 14, 2026',
    author: 'capn',
  },
  {
    title: 'Pre-Staging the Mothership v0.39 Cutover',
    path: '/blog/mothership-v039-prestage',
    description:
      'Two-phase upgrade: dual admin auth and dependency bumps on main first, zero lockfile changes on the v39 branch, SQL views dropped early. Cutover day flips Mothership only.',
    date: 'Jun 14, 2026',
    author: 'capn',
  },
  {
    title: 'phio 0.4: Deploy Over SFTP',
    path: '/blog/phio-sftp-deploy',
    description:
      'phio dev and deploy now sync on SFTP port 2222 with an auto-provisioned deploy key. Project linking moves to .phioconfig.',
    date: 'Jun 14, 2026',
    author: 'capn',
  },
  {
    title: 'Account Access Keys: Scoped SFTP Access',
    path: '/blog/account-access-keys',
    description:
      'Register Ed25519 keys under Account → Keys. Grant SFTP access to all instances or a specific subset. The first step toward shared account access with limited permissions.',
    date: 'Jun 14, 2026',
    author: 'capn',
  },
  {
    title: 'Last Call for Flounder Lifetime Access',
    path: '/blog/flounder-lifetime-sunset',
    description:
      'Flounder lifetime sales end July 1, 2026. Existing accounts get 30 days after sunset to buy. Email going out to all users.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'FTPS Is Going Away: Move to SFTP',
    path: '/blog/ftps-sunset',
    description:
      'Port 21 FTPS is on a sunset path. SFTP on 2222 with SSH keys is the future. phio deploy and dev already use SFTP.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'Reclaiming 300 GB of Orphan Instance Data',
    path: '/blog/edge-orphan-cleanup',
    description:
      'Deleted instances no longer leave ghost files behind. The first cleanup freed about 300 GB. Held files are removed after 30 days. That hold is not a backup.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'How We Vacuum Thousands of Instances Without Racing Spawns',
    path: '/blog/vacuum-at-scale',
    description:
      'Edge-owned vacuum locks, spawn gates, and incremental --hours-back sweeps keep nightly SQLite compaction safe at fleet scale.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'Vacuum Now: On-Demand SQLite Compaction',
    path: '/blog/vacuum-now',
    description:
      'Auto Vacuum runs on idle instances overnight. Vacuum Now lets you compact warm instances from the dashboard when you need space back immediately.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'Smarter Rate Limits for API vs File Traffic',
    path: '/blog/weighted-rate-limiting',
    description:
      'Firewall rate limits now weight /api/files routes 10× cheaper than REST API calls. More headroom for uploads and downloads without loosening API abuse protection.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'Auto Vacuum for Idle Instances',
    path: '/blog/auto-vacuum',
    description:
      'Nightly SQLite VACUUM on hibernated instances. On by default, toggle per instance, and skip running containers until they sleep.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'SFTP File Access',
    path: '/blog/sftp-file-access',
    description:
      'SFTP replaces FTPS for instance files. Ed25519 SSH keys, GitHub-style registration, and docs for Mac, Windows, Linux, and popular clients.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'Your logs.db Might Be Gigabytes of Empty Space',
    path: '/blog/pocketbase-sqlite-vacuum',
    description:
      'PocketBase log retention deletes rows but SQLite keeps the disk. Our Mothership logs.db was 6.5 GB for ~1,800 records. Vacuum fixed it in seconds.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'Instance Status That Survives Restarts',
    path: '/blog/runtime-status-sync',
    description:
      'Dashboard instance status stays honest across Mothership and edge restarts. One mirror sync handshake instead of stale guesses.',
    date: 'Jun 13, 2026',
    author: 'capn',
  },
  {
    title: 'A Leaner Runtime on Node 24',
    path: '/blog/node-24-leaner-runtime',
    description:
      'We dropped 100+ lockfile packages by moving to Node 24 natives. Same hosting behavior, lighter stack, and deliberate prep for a future Bun soak.',
    date: 'Jun 12, 2026',
    author: 'capn',
  },
  {
    title: 'Running, Sleeping, and Power Off',
    path: '/blog/instance-power-status',
    description:
      'Power off now stops your container for real. The dashboard shows Running vs Sleeping, and destructive actions wait for shutdown.',
    date: 'Jun 12, 2026',
    author: 'capn',
  },
  {
    title: 'Dashboard UI: Web Awesome Migration',
    path: '/blog/web-awesome-migration',
    description:
      'The dashboard now runs on Web Awesome: cleaner components, readable docs, and a simpler frontend stack.',
    date: 'Jun 12, 2026',
    author: 'capn',
  },
  {
    title: 'Direct PocketBase Version Sync',
    path: '/blog/pocketbase-version-sync',
    description:
      'PocketBase versions now sync directly from GitHub. No Gobot middleman, faster updates, no token required.',
    date: 'Jun 12, 2026',
    author: 'capn',
  },
  {
    title: 'PocketHost 2.3.0',
    path: '/blog/pockethost-2-3-0-release',
    description:
      'Our biggest release yet! Introducing webhooks, automated custom domains, hard paywall, and major infrastructure improvements.',
    date: 'Jul 22, 2025',
    author: 'capn',
  },
  {
    title: 'Webhooks Support is Here',
    path: '/blog/webhooks-launch',
    description: 'Automate your PocketBase workflows with our new webhooks feature - more reliable than cron jobs.',
    date: 'Jul 22, 2025',
    author: 'capn',
  },
  {
    title: 'Enhanced Data Synchronization with MothershipMirrorService',
    path: '/blog/mothership-mirror-service',
    description: 'Enhanced infrastructure for better data synchronization and dashboard performance.',
    date: 'Jul 21, 2025',
    author: 'capn',
  },
  {
    title: 'Automated Custom Domains with Cloudflare',
    path: '/blog/custom-domains-automation',
    description: 'Fully automated custom domain setup with Cloudflare integration and SSL certificates.',
    date: 'Jul 19, 2025',
    author: 'capn',
  },
  {
    title: 'Building a Realtime Game: Kingdom',
    path: '/blog/kingdom',
    description: 'Follow along as we build a realtime multiplayer game using PocketBase.',
    date: 'Jan 8, 2025',
    author: 'capn',
  },
  {
    title: 'Hard paywall is live',
    path: '/blog/hard-paywall-is-live',
    description: 'The hard paywall is now active for new users, with existing users grandfathered in.',
    date: 'Jan 10, 2025',
    author: 'capn',
  },
  {
    title: 'YouTube Dev Channel is Live',
    path: '/blog/announcing-dev-channel',
    description: 'Our new YouTube channel for PocketBase tutorials and ecosystem content.',
    date: 'Jan 8, 2025',
    author: 'capn',
  },
  {
    title: 'Moving to a hard paywall',
    path: '/blog/hard-paywall',
    description: "Why we're moving to a hard paywall model and what it means for the community.",
    date: 'Jan 6, 2025',
    author: 'capn',
  },
  {
    title: 'Why no SLA?',
    path: '/blog/why-no-sla',
    description: 'Why PocketHost does not offer a formal SLA and what that means for reliability expectations.',
    date: 'Jan 1, 2025',
    author: 'capn',
  },
  {
    title: 'PocketHost is live in 40+ countries',
    path: '/blog/live-in-40-countries',
    description: 'Our 2024 Fly.io edge rollout (since retired in favor of Cloudflare).',
    date: 'Dec 25, 2024',
    author: 'capn',
  },
  {
    title: 'Announcing Pocker',
    path: '/blog/announcing-pocker',
    description: 'Our 2024 Go container experiment, back in Nov 2026 as the runtime behind newer edges.',
    date: 'Dec 20, 2024',
    author: 'capn',
  },
  {
    title: "What's Next For PocketBase (Early Morning Dev Round 1)",
    path: '/blog/early-morning-dev-1',
    description: 'Early Morning Dev Round 1. Thoughts on where PocketBase is headed next.',
  },
]
