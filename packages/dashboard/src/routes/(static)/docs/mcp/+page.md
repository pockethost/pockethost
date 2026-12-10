---
title: AI Agents (MCP)
description: Connect any MCP client to PocketHost and manage your instances by asking
---

# AI Agents (MCP)

PocketHost has an MCP server, so AI assistants and agents that speak MCP can manage your instances for you. Ask "which of my instances are off?" or "make a copy of my blog instance on the latest PocketBase" and the agent does it with your account.

The address is:

```
https://mcp.pockethost.io/mcp
```

## Connect

1. Add the address to your MCP client as a remote MCP server (some clients call it a custom connector). It uses the Streamable HTTP transport.
2. Your client opens a PocketHost sign-in page. Sign in with your PocketHost account.
3. Choose what the agent may do, then approve.

| Access | What the agent can do |
| --- | --- |
| Full access | Everything below |
| `instances` | See and change your instances |
| `instances:read` | See your instances only |
| `account` | See your account, remove SSH keys and API tokens, change your trusted IPs |

The agent only sees the tools its access allows.

## What it can do

- **Instances:** list them, look one up, create, rename, power on and off, change the PocketBase version, set a [custom domain](/docs/custom-domain), [secrets](/docs/secrets), [webhooks](/docs/webhooks) and [dev mode](/docs/dev-mode), [duplicate](/docs/duplicate-instance) and [delete](/docs/delete).
- **Account:** your plan, instance count and disk use, SSH keys, API tokens and [trusted IPs](/docs/trusted-ips).
- **Records:** tools named `pb_*` reach your PocketHost account data through PocketBase's own records API. They have exactly the permissions your account has in the dashboard, nothing more.

The agent lists every tool your access might allow. If a call isn't allowed for your account, PocketHost refuses it and the agent tells you.

The agent never sees your secrets' values, only their names. Deleting an instance needs the instance's subdomain as confirmation, so the agent has to name the instance it means. Always check before you let it delete anything: a deleted instance's data is gone.

Deploying code and reading logs stay in the [PocketHost CLI](/docs/cli). An agent that can run commands on your computer can use `pockethost deploy` and `pockethost logs` in your app's folder.

## Disconnect

Each connected agent shows up under [Account → API Tokens](/account/tokens). Revoke it there and it loses access right away.
