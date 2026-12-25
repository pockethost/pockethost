Please choose a region for your instances before February 6, 2027. Go to your [dashboard](/dashboard) and click **Choose Region**.

### Background

On February 6, 2027, PocketHost is sunsetting its original data center with DigitalOcean in San Francisco. We have deployed a new global network of 30 PocketHost regions, and everyone must do a one-time migration to a region of their choosing. On February 6, any instances that have not yet been migrated will be auto-migrated and temporarily powered down, because the migration needs your manual approval.

We built a migration tool to streamline this. For most of you, it will be a simple matter of clicking a few buttons. However, if you are on a legacy version of PocketBase, particularly 0.22 or lower, and you're using PocketBase hooks, it's likely that you will need to do some manual upgrades as part of the migration. We can help with that if you're on a paid account.

Along with moving to a global network, your PocketBase instance will now run on [PocketOne](/blog/pocketone), the community-driven fork of PocketBase. Your hook files run unchanged, with [a few exceptions](https://pocketone.dev/docs/quickjs/goja). It adds a lot of new features, including more efficient PocketBase isolates, which let your instance run faster than ever.

This means that selecting your version of PocketBase, and older versions of PocketBase that are incompatible with the new global architecture, are no longer something you need to worry about. Your instance will stay upgraded with the latest bug fixes from both PocketOne and the upstream PocketBase project, without you needing to do anything.

The net difference in experience for most users is that your instance will run faster and closer to home. But if you have any trouble, feel free to reach out on [Discord](https://discord.gg/nVTxCMEcGT), and use the time between now and February 6 to thoroughly test the migration if you have a special case.
