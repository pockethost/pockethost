---
title: Regions
description: Choose where your PocketBase instance runs, from 30 regions around the world
---

# Regions

Every instance runs in one region. You pick it when you [create the instance](/docs/create), and PocketHost has 30 to choose from:

| Area          | Regions                                                                                                                 |
| ------------- | ----------------------------------------------------------------------------------------------------------------------- |
| North America | Atlanta, Chicago, Dallas, Honolulu, Los Angeles, Mexico City, Miami, New Jersey, San Francisco, Seattle, Silicon Valley |
| South America | Santiago, São Paulo                                                                                                     |
| Europe        | Amsterdam, Frankfurt, London, Madrid, Manchester, Paris, Stockholm                                                      |
| Africa        | Johannesburg                                                                                                            |
| Asia          | Bangalore, Delhi NCR, Mumbai, Osaka, Seoul, Singapore, Tokyo                                                            |
| Oceania       | Melbourne, Sydney                                                                                                       |

## Picking a region

On [Create New Instance](/instances/new), the Region picker pings every region from your browser and keeps averaging the last 10 pings for each one. When the first few rounds are in, it selects the fastest region for you and marks it **Fastest for you**. The map below the picker shows every region colored by its latency: green under 80 ms, yellow under 200 ms, red above that. Click a marker or choose from the list to pick a different one.

The picker measures from where you are. If the people using your app are somewhere else, pick the region closest to them instead. A shop for customers in Germany belongs in Frankfurt even if you build it from California.

If the picker can't reach any region, it falls back to San Francisco.

## After you create it

Your instance's region shows next to it in the dashboard. Its address doesn't change with the region: it's still `https://<name>.pockethost.io`, and a [custom domain](/docs/custom-domain) works the same in every region.

Moving an existing instance to another region isn't in the dashboard yet.

## Agents and the API

The [MCP server](/docs/mcp) takes a region when it creates an instance, using the short region code, for example `fra` for Frankfurt or `nrt` for Tokyo. Leave it out and the instance goes to San Francisco (`sfo`).
