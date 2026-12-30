---
title: Secrets 
description: Use PocketHost Secrets to securely store API keys and sensitive data in your PocketBase runtime environment
---
# Secrets

Secrets are environment variables for your instance. Your `pb_hooks` read them with `$os.getenv('NAME')`. Use secrets to securely store API keys and other sensitive information that should not be embedded in your source code.

## In the dashboard

Add, change and remove secrets in the Secrets section of your instance.

![](secrets.png)

## From the command line

With the [PocketHost CLI](/docs/cli#secrets) and a PocketHost API token:

```bash
pockethost secrets list                 # names only
pockethost secrets set STRIPE_KEY       # asks for the value and doesn't show it
pockethost secrets unset STRIPE_KEY
```

In CI, set `POCKETHOST_TOKEN` and send the value on stdin, so it isn't part of the command:

```bash
printf %s "$STRIPE_KEY" | pockethost secrets set STRIPE_KEY
```

The token needs write access, and can be limited to one instance. A read-only token can list the names of your secrets but can't read their values.

## When a change takes effect

A running instance restarts with the change within a few seconds. A powered-off instance gets it when you power it on.

## Reserved names

Some secret names also change how PocketHost runs your instance:

| Secret              | What it does                                                                 |
| ------------------- | ---------------------------------------------------------------------------- |
| `PB_ENCRYPTION_KEY` | Encrypts your PocketBase settings. See [Settings Encryption](/docs/encryption). |
| `PH_CORS_ORIGINS`   | Limits which websites can call your instance from a browser. Applies within seconds, no restart. See [CORS Origins](/docs/cors). |

PocketHost also sets a few environment variables of its own, such as `PH_INSTANCE_URL`. A secret with the same name is replaced. See [What PocketHost Adds](/docs/whats-added#environment-variables).
