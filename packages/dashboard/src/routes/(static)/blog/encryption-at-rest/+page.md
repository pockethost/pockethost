Your instance's data is now encrypted on disk in every PocketHost region except our original San Francisco data center. That covers databases, uploaded files, logs, hooks and the rest of your app's files. If somebody steals a drive, or the whole server, they can't read what's on it.

It's on for every plan at no extra cost, and there's nothing to set up.

### Why we built it

A customer with strict security requirements asked us about encryption at rest, and we didn't have it. You could encrypt fields inside your own app, and PocketBase can [encrypt its settings](/docs/encryption), but your database and uploads sat on our servers as ordinary files. So we built it, and turned it on for everyone in those regions.

### How it works

Each region's server keeps its instances' data on an encrypted drive. It uses LUKS2, the standard disk encryption on Linux, with AES-256 in XTS mode. PocketBase reads and writes its files as usual, and Linux encrypts them on the way to the disk.

The key isn't written to the server's disk. Each server has its own key, and it fetches that key when it boots from a separate service, at a different company than the one that hosts our servers. The service checks that the request comes from the right server's address and carries that server's secret token. Then the server unlocks the drive and starts running instances.

So if a drive is stolen, thrown out or copied, the key doesn't come with it. Starting the stolen server somewhere else doesn't work either, because it would be asking from the wrong address. We tested that by sending one server's token from a different server, and the service refused it.

Our hosting provider also makes daily backups of these servers. Backups made since the switch hold your instance's data only in its encrypted form.

### Speed

In our tests, a typical one-row SQLite write took the same time as before. In a stress test that wrote as fast as it could, total write throughput was about 25% lower.

### What it doesn't cover

This protects the data if someone gets hold of the disk. The drive is unlocked while the server is running, so it doesn't protect against someone who breaks into a running server or gets your instance's login. PocketHost can still read the data too, because we need to in order to run your instance.

Your instance's settings in the PocketHost dashboard, including [Secrets](/docs/secrets), are kept on our control server, which isn't on one of these encrypted drives.

### If your instance is in San Francisco

If your dashboard shows **Choose Region** for an instance, it's still in the San Francisco data center and its data isn't encrypted this way. When you move it, the copy goes onto an encrypted drive in the region you pick. The original stays in San Francisco until you delete it. [Choose Your Region](/blog/choose-your-region) has the background on the move.

The [Encryption at Rest](/docs/encryption-at-rest) docs list what's covered and what isn't.
