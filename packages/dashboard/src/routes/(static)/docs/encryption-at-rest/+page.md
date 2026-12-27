---
title: Encryption at Rest
description: How PocketHost encrypts your instance's data on disk, where the key is kept, and what it does and doesn't protect against
---

# Encryption at Rest

Your instance's data is encrypted on disk in every [region](/docs/regions). It's on for every plan at no extra cost, and there's nothing to configure.

## What's encrypted

Everything your instance keeps on its region's server:

- Databases
- Uploaded files
- Logs
- Hooks, migrations, `pb_public` and your app's other files
- PocketBase backups kept on PocketHost's disk

The hosting provider's daily backups of the server hold this data only in its encrypted form.

## How it works

Each server keeps its instances' data on an encrypted drive, using LUKS2 with AES-256 in XTS mode. PocketBase reads and writes files as usual.

Each server has its own key, which isn't written to the server's disk. When the server boots, it fetches the key from a separate service at a different company than the one that hosts the servers. The service gives a key only to the right server, which it checks by the server's address and a secret token.

## What it protects against

A disk that is stolen, discarded or copied can't be read without its key.

The drive is unlocked while the server runs, so encryption at rest doesn't protect against someone who gets into a running server or your instance's login. PocketHost can read the data in order to run your instance. If you need data that PocketHost can't read, encrypt it in your app before you send it to your instance.

## What's stored elsewhere

- **Dashboard settings and [Secrets](/docs/secrets)** are kept on PocketHost's control server, which isn't on one of these encrypted drives.
- **Files and backups in your own [S3 bucket](/docs/s3)** are encrypted according to your storage provider's settings.

To encrypt the settings PocketBase stores in its database, such as SMTP and S3 credentials, with a key of your own, see [Settings Encryption](/docs/encryption).

## Instances in San Francisco

An instance is in San Francisco if your dashboard shows **Choose Region** for it. Its data is on a DigitalOcean volume, which [DigitalOcean encrypts](https://docs.digitalocean.com/products/volumes/details/features/), so the key setup above doesn't apply to it. When you move it to another region, the copy goes onto a drive that PocketHost encrypts. See [Instances without a region](/docs/duplicate-instance#instances-without-a-region).
