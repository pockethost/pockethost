PocketHost has an MCP server now, so the AI assistant or agent you already use can manage your instances for you. You can ask it "which of my instances are off?" or "make a copy of my blog instance on the latest PocketBase" and it does that with your account.

The address is:

```
https://mcp.pockethost.io/mcp
```

### Connecting

Add that address to your MCP client as a remote MCP server. Some clients call it a custom connector. Your client opens a PocketHost sign-in page, you sign in with your PocketHost account, and then you choose what the agent is allowed to do.

You can give it full access, or limit it to `instances` (see and change your instances), `instances:read` (look but don't touch) or `account` (your plan, SSH keys, API tokens and trusted IPs). The agent only sees the tools its access allows, so a read-only connection doesn't even know the delete tool exists.

### What it can do

On the instance side, it can list your instances, look one up, create, rename, power on and off, change the PocketBase version, set a custom domain, secrets, webhooks and dev mode, duplicate and delete. On the account side, it can show your plan, instance count and disk use, list and remove your SSH keys and API tokens, and change your trusted IPs.

The agent never sees the values of your secrets, only their names. And deleting an instance needs the instance's subdomain as confirmation, so the agent has to name the instance it means. Still, check before you let it delete anything, because a deleted instance's data is gone.

I didn't put deploys or logs in the MCP server. Those stay in the [PocketHost CLI](/docs/cli), and an agent that can run commands on your computer can already use `pockethost deploy` and `pockethost logs` in your app's folder.

### Disconnecting

Each connected agent shows up under [Account → API Tokens](/account/tokens). Revoke it there and it loses access right away.

The full details are in the [MCP docs](/docs/mcp). If you hook it up to something interesting, come tell us about it on [Discord](https://discord.gg/nVTxCMEcGT).
