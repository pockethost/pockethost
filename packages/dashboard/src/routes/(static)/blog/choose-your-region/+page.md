Action required: **every instance still on our sfo-2 server needs to move to a region before February 6, 2027.** The dashboard walks you through it, one instance at a time.

PocketHost now runs in 30 regions around the world. For a long time every instance ran on one Docker server in San Francisco, sfo-2, and that's the server we're retiring. Everything is moving onto the new regional network.

### Why

We decided to keep every customer on the latest version of PocketBase. The regions run it on [PocketOne](/blog/pocketone), our community fork of PocketBase. It's backward compatible with the PocketBase you're running today, and it adds a lot of new features on top. Once your instance is in a region, it stays up to date.

The regions are a whole new network. Instances boot fast, the edges talk to each other over a private WireGuard network, and your instance answers from wherever your users are, while it runs in the region you chose.

The old Docker server can't do any of that, so it's retiring.

### What happens on February 6

February 6 is the Pockening. On that day:

- The sfo-2 Docker server retires.
- SFTP retires ([details](/blog/sftp-sunset)).
- PocketBase 0.22 and older retire ([details](/blog/pocketbase-022-sunset)).

Any instance still on sfo-2 that day gets migrated to a region for you, and then powered off. It stays off until you power it back on and check that everything works.

### How to choose a region

On your [dashboard](/dashboard), every instance still on sfo-2 shows a yellow **Choose Region** button where its region would be. Click it and the dashboard takes you through these steps:

1. Choose a region and a name for the copy.
2. Power off the original.
3. Copy it into the new region. The copy runs the latest PocketBase.
4. Power both on, and check that both are running.
5. Test the copy the way you use your app: sign in to its Admin, check your data and files, point your app at it.
6. Complete the migration. The copy takes over the original's name and custom domain, and the original is renamed `<name>-legacy` and kept, powered off, until you delete it.

Until you complete the migration you can start over as often as you like, in the same region or another one. Your original isn't changed.

If an instance runs PocketBase 0.22 or older, its copy runs the latest version, so custom `pb_hooks` and migrations written for 0.22 need updating first. The [0.22 post](/blog/pocketbase-022-sunset) has the details.

### I'll help

I know this asks something of everybody, and I appreciate it. This sets up PocketBase, PocketOne and PocketHost for years to come. If you get stuck, reach out on [Discord](https://discord.gg/nVTxCMEcGT) and I'll help you move.

And don't forget [PocketCon](https://pocketcon.dev) on February 6, the same day. It's free and online, and I'm looking forward to seeing everybody there.
