On February 6, 2027, PocketHost is sunsetting its original data center with DigitalOcean in San Francisco. We have deployed a new global network of 30 PocketHost regions, and everyone must do a one-time migration to a region of their choosing.

We built a migration tool to streamline this. For most of you, it will be a simple matter of clicking a few buttons. However, if you are on a legacy version of PocketBase, particularly 0.22 or lower, and you're using PocketBase hooks, it's likely that you will need to do some manual upgrades as part of the migration. We can help with that if you're on a paid account.

Along with moving to a global network, your PocketBase instance will now run on [PocketOne](/blog/pocketone), the 100% backward compatible, community-driven fork of PocketBase. It adds a lot of new features, including more efficient PocketBase isolates, which let your instance run faster than ever.

This means that selecting your version of PocketBase, and older versions of PocketBase that are incompatible with the new global architecture, are no longer something you need to worry about. Your instance will stay upgraded with the latest bug fixes from both PocketOne and the upstream PocketBase project, without you needing to do anything.

The net difference in experience for most users is that your instance will run faster and closer to home. But if you have any trouble, feel free to reach out on [Discord](https://discord.gg/nVTxCMEcGT), and use the time between now and February 6 to thoroughly test the migration if you have a special case.

### How to choose your region

On your [dashboard](/dashboard), every instance that needs a region shows a yellow **Choose Region** button. Click it and the migration tool takes you through it:

1. Choose a region.
2. We copy your instance into that region. Your instance is powered off while it copies, then back on.
3. Test the copy the way you use your app: sign in to its Admin, check your data and files, point your app at it.
4. Complete the migration. The copy takes over your instance's name and custom domain. Your old one is renamed `<name>-legacy` and kept, powered off, until you delete it.

Until you complete the migration you can start over as often as you like, in the same region or another one.

### February 6

February 6 is the Pockening. Any instance that still doesn't have a region that day will be migrated for you and then powered off until you power it back on and check that everything works. SFTP ([details](/blog/sftp-sunset)) and PocketBase 0.22 and older ([details](/blog/pocketbase-022-sunset)) retire the same day.

And don't forget [PocketCon](https://pocketcon.dev) on February 6. It's free and online, and I'm looking forward to seeing everybody there.
