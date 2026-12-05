---
title: Claude and AI Agents (MCP)
description: Connect Claude or any MCP client to PocketHost and manage your instances by asking
---

# Claude and AI Agents (MCP)

PocketHost has an MCP server, so Claude and other AI assistants that speak MCP can manage your instances for you. Ask "which of my instances are off?" or "make a copy of my blog instance on the latest PocketBase" and the assistant does it with your account.

The address is:

```
https://pockethost-central.pockethost.io/mcp
```

## Connect

1. Add the address as a custom connector in your assistant. In Claude, that's **Settings → Connectors → Add custom connector**. In Claude Code, run `claude mcp add --transport http pockethost https://pockethost-central.pockethost.io/mcp`.
2. Your assistant opens a PocketHost sign-in page. Sign in with your PocketHost account.
3. Choose what the assistant may do, then approve.

| Access | What the assistant can do |
| --- | --- |
| Full access | Everything below |
| `instances` | See and change your instances |
| `instances:read` | See your instances only |
| `account` | See your account, remove SSH keys and API tokens, change your trusted IPs |

The assistant only sees the tools its access allows.

## What it can do

- **Instances:** list them, look one up, create, rename, power on and off, change the PocketBase version, set a [custom domain](/docs/custom-domain), [secrets](/docs/secrets), [webhooks](/docs/webhooks) and [dev mode](/docs/dev-mode), [duplicate](/docs/duplicate-instance) and [delete](/docs/delete).
- **Account:** your plan, instance count and disk use, SSH keys, API tokens and [trusted IPs](/docs/trusted-ips).

The assistant never sees your secrets' values, only their names. Deleting an instance needs the instance's subdomain as confirmation, so the assistant has to name the instance it means. Always check before you let it delete anything: a deleted instance's data is gone.

Deploying code and reading logs stay in the [PocketHost CLI](/docs/cli). An assistant that can run commands on your computer, like Claude Code, can use `pockethost deploy` and `pockethost logs` in your app's folder.

## Disconnect

Each connected assistant shows up under [Account → API Tokens](/account/tokens). Revoke it there and it loses access right away.
