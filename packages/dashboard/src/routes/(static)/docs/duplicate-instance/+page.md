---
title: Duplicate an Instance
description: Copy an instance into a new one on the latest PocketBase version, to try an upgrade safely
---

# Duplicate an Instance

Duplicate makes a new instance with a copy of an existing one: its data, files (`pb_hooks`, `pb_migrations`, `pb_public`), secrets and settings. The copy always starts on the latest PocketBase version, so it's the easy way to try an upgrade without touching the instance you have.

The copy counts as one of your instances, like any other.

## Make a copy

1. Open the instance, go to **Duplicate**, choose a name for the copy, and select **Duplicate Instance**. If the instance is running, the button says **Power Off and Duplicate**: Duplicate needs it off so the copy is consistent and your hooks never run in two places. It stays off until you [power it on](/docs/power) again.
2. PocketHost copies the files. The copy can't be powered on until that's done, and its page shows when it's ready.
3. Power the copy on. When it starts, PocketBase upgrades the copied data to the new version on its own. Check the copy's logs and its admin panel, and test your app against it.

## Instances without a region

Older instances don't have a region yet, so a copy of one goes into a region you choose. Duplicate shows a region picker for these instances: choose the region, then duplicate as above. PocketHost copies the files to the new region, so a large instance takes a few minutes. If a region doesn't have enough disk space for the copy, the page says so; [contact support](/support) in that case.

This is how an instance gets a region: duplicate it into one, test the copy, then rename the two as below.

## If the copy works

To make the copy take over:

1. Keep the original powered off.
2. [Rename](/docs/rename-instance) the original to something else, then rename the copy to the original's name.
3. Delete the original, or leave it powered off as a fallback.

A copy doesn't take over the original's [custom domain](/docs/custom-domain). Move the domain to the copy yourself if you use one.

## If the copy doesn't work

Delete the copy, fix what failed (often a hook written for an older PocketBase), and duplicate again. You can repeat this as often as you like. The original is never changed.

If you're stuck, ask on [Discord](https://discord.gg/nVTxCMEcGT).
