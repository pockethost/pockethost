---
title: Duplicate an Instance
description: Copy an instance into a new one on the latest PocketBase version, to try an upgrade safely
---

# Duplicate an Instance

Duplicate makes a new instance with a copy of an existing one: its data, files (`pb_hooks`, `pb_migrations`, `pb_public`), secrets and settings. The copy always starts on the latest PocketBase version, so it's the easy way to try an upgrade without touching the instance you have.

The copy counts as one of your instances, like any other.

## Make a copy

1. Open the instance, go to **Duplicate**, choose a name for the copy, and select **Duplicate Instance**. If the instance is running, the button says **Power Off and Duplicate**: Duplicate needs it off so the copy is consistent and your hooks never run in two places. It stays off until you [power it on](/docs/power) again.
2. PocketHost copies the files. The copy can't be powered on until that's done, and its page shows when it's ready. It also checks the copy for code and data that won't work on the new version (see below).
3. Power the copy on. When it starts, PocketBase upgrades the copied data to the new version on its own. Check the copy's logs and its admin panel, and test your app against it.

## Checks on the copy

Before the copy is ready, PocketHost reads its files and database and looks for things that won't work on the newest PocketBase: hooks written for PocketBase 0.22, PocketPages 0.9 and older, JSON values over 1 MB, and calls that PocketHost's regions don't allow. When the copy goes into another region, it also lists the services your app connects to (see [Outgoing calls](#outgoing-calls)). The copy's page and the region move list each finding with the file and line, what to change, and a **How to fix this** link.

- **Must change**: the copy won't start, or that part of your app fails every time, until you change it. When you move an instance into a region, the move waits at this step until nothing must change.
- **Look at this**: it might work differently. Check it when you test the copy.

To fix a finding, change your project's code, deploy it to the copy, and select **Check again**. The copy stops for a few seconds while it's checked. To see every finding on your own computer first, run `pocketone check` in your project folder ([PocketOne](https://pocketone.dev)). The checks look for known patterns only, so test the copy too.

## Instances without a region

Older instances don't have a region yet, so a copy of one goes into a region you choose. Duplicate shows a region picker for these instances: choose the region, then duplicate as above. PocketHost copies the files to the new region, so a large instance takes a few minutes. If a region doesn't have enough disk space for the copy, the page says so; [contact support](/support) in that case.

This is how an instance gets a region: duplicate it into one, test the copy, then rename the two as below.

## Outgoing calls

When your app calls another service, such as a payment provider, a mail server or S3 storage, the call comes from the IP address of the server it runs on. That address is different in each region, so it changes when an instance moves into one. Most services don't mind. Some accept calls only from addresses you've given them.

The region move shows the new addresses when you choose a region: an IPv4 address and, in most regions, an IPv6 address. A call can come from either one. If a service you call only accepts certain IP addresses:

1. Add the new addresses there before you complete the migration. Keep the old one until then.
2. When you test the copy, make a call to that service from it. These are real calls, so use a small payment or a test recipient.
3. Once the migration is complete and the calls work, remove the old address.

While the original and the copy are both on, both make their calls: scheduled jobs, payments, emails and messages run from both.

You can look the addresses up again under **Outgoing calls** on the instance's page. Two things to know about them:

- Other instances in the same region use the same addresses.
- They can change if we replace the server. For a service that needs an address that never changes, use an API key instead, or send the calls through a proxy that has a fixed address.

## Websites that call your instance

If the instance has a [`PH_CORS_ORIGINS`](/docs/cors) secret, the copy has the same list. In its new region the list applies to every visitor, which the old server doesn't do. A website missing from the list can work today and stop working after the move, so add every website that calls your instance to the copy's list before you complete the migration. The region move shows the list when you test the copy.

## If the copy works

To make the copy take over:

1. Keep the original powered off.
2. [Rename](/docs/rename-instance) the original to something else, then rename the copy to the original's name.
3. Delete the original, or leave it powered off as a fallback.

A copy doesn't take over the original's [custom domain](/docs/custom-domain). Move the domain to the copy yourself if you use one.

## Signed-in users after the move

The copy keeps your users signed in. Their auth tokens, including ones from Google and other OAuth2 logins, work on the copy as they did on the original.

A token that had already stopped working on the original is different. That's a token that expired, belongs to a user who changed their password, or belongs to a deleted user. Before PocketBase 0.42, PocketBase ignored such a token and answered the request as if nobody was signed in. From 0.42 on, it answers every request that carries one with a `401` error, even requests for public records. The PocketBase JavaScript SDK keeps sending the token it has stored until your app clears it, so those users see errors everywhere until they sign in again.

If your app only signs users in and never checks their saved session, add this check when it starts:

```js
if (pb.authStore.token) {
  try {
    // use the name of the collection your users sign in to
    await pb.collection('users').authRefresh()
  } catch (err) {
    if (err.status === 401) pb.authStore.clear()
  }
}
```

A refresh that works also extends the session. A `401` means the saved token is no good, so the app clears it and the user signs in again. Add this before you rename the copy to the original's name.

## If the copy doesn't work

Fix what failed in the copy and select **Check again**, or delete the copy, fix your project, and duplicate again. You can repeat this as often as you like. The original is never changed.

If you're stuck, ask on [Discord](https://discord.gg/nVTxCMEcGT).
