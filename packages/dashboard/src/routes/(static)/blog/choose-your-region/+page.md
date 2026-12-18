Action required: **choose a region for each of your instances before February 6, 2027.**

PocketHost now runs in 30 regions around the world. Until now your instances didn't have a region. They all ran on one server in San Francisco. Now every instance gets its own region, and you choose which one.

### What a region gives you

Choosing a region is the upgrade. An instance in a region:

- runs the latest PocketBase, and stays up to date from then on
- runs on [PocketOne](/blog/pocketone), our community fork of PocketBase, which is backward compatible with the PocketBase you're running today and adds a lot of new features
- boots fast, on a new network where the edges talk to each other over a private WireGuard network
- answers your users from wherever they are, while it runs in the region you chose

We decided to keep every customer on the latest version of PocketBase, and regions are how we do that. The old server can't, so it's retiring.

### How to choose

On your [dashboard](/dashboard), every instance that needs a region shows a yellow **Choose Region** button where its region would be. Click it and the dashboard takes you through it:

1. Choose a region.
2. We copy your instance into that region, on the latest PocketBase. Your instance is powered off while it copies, then back on.
3. Test the copy the way you use your app: sign in to its Admin, check your data and files, point your app at it.
4. Complete the move. The copy takes over your instance's name and custom domain. Your old one is renamed `<name>-legacy` and kept, powered off, until you delete it.

Until you complete the move you can start over as often as you like, in the same region or another one. Your current instance keeps its name, domain and data until then.

If an instance runs PocketBase 0.22 or older, choosing a region also moves it to the latest version, so custom `pb_hooks` and migrations written for 0.22 need updating. The [0.22 post](/blog/pocketbase-022-sunset) has the details, and I'm happy to help.

### February 6

February 6 is the Pockening. On that day:

- Every instance has a region. Any instance you haven't chosen one for gets a region chosen for you, and is then powered off. It stays off until you power it back on and check that everything works.
- The old server retires.
- SFTP retires ([details](/blog/sftp-sunset)).
- PocketBase 0.22 and older retire ([details](/blog/pocketbase-022-sunset)).

### I'll help

I know this asks something of everybody, and I appreciate it. This sets up PocketBase, PocketOne and PocketHost for years to come. If you get stuck, reach out on [Discord](https://discord.gg/nVTxCMEcGT) and I'll help you choose and move.

And don't forget [PocketCon](https://pocketcon.dev) on February 6, the same day. It's free and online, and I'm looking forward to seeing everybody there.
