---
title: Power
description: Learn how to power on and off your PocketBase instance using the PocketHost management console
---
# Power

## Power On

![](power-on.png)

To power on the instance, follow these steps:

1. Open the instance management console.
2. Locate the power button and click on it.
3. The instance is now active.

Once powered on, your PocketBase instance will be able to receive requests and respond accordingly.

## Power Off

![](power-off.png)

To power off the instance, follow these steps:

1. Open the instance management console.
2. Locate the power button and click on it.
3. Wait for the instance to shut down.

When the instance is powered off, no requests will be answered.

## From the command line

With the [PocketHost CLI](/docs/cli#manage-an-instance), run `pockethost power on` or `pockethost power off`.

## Power and billing

Pay Per PocketBase billing is **per instance**, whether the instance is powered on or off. Powering an instance off stops it from answering requests, but it doesn't free up room for another instance. To make room, delete an instance or [add another](/pricing).

If you have more instances than your plan includes, for example after your plan goes down, only as many as your plan includes can be powered on. To power one on, power another off first, or [add instances](/pricing). See [When your plan goes down](/docs/limits#when-your-plan-goes-down).
