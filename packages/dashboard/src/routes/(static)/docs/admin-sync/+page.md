---
title: Admin Sync
description: Learn how Admin Sync works to keep your PocketBase admin account in sync with your pockethost.io credentials
---

# Admin Sync

Admin Sync ensures that your instance always has an admin account that matches the login credentials of your pockethost.io account.

## Enabling Admin Sync

![](admin-sync.png)

When Admin Sync is enabled, your pockethost.io account credentials are automatically copied as an admin login to your instance before it launches.

If you update your pockethost.io credentials while an instance is running, the new credentials will not be synced until the instance is restarted. To apply the changes immediately, [power down the instance](/docs/power) and relaunch it.

You can turn Admin Sync on or off while the instance is running. The change restarts it.

By default, Admin Sync is enabled, ensuring that when an instance is created, it has an admin account matching your pockethost.io login. This security feature prevents unauthorized users from creating the initial admin account.

## Control plane unavailable

For performance, the edge launches your instance even when the PocketHost control plane (mothership) is briefly unavailable. Admin Sync may be skipped on that boot. Your instance keeps the admin credentials from its last successful sync.

If admin login fails after such a launch, or you changed your pockethost.io password while the instance was off, [power down the instance](/docs/power) and launch it again once the control plane is healthy.

## Disabling Admin Sync

![](admin-sync-off.png)

When Admin Sync is disabled, your pockethost.io credentials will no longer be copied to your instance in future launches.

Admin Sync runs from a small hook PocketHost adds to every instance. See [What PocketHost Adds](/docs/whats-added).
