PocketHost now encrypts your instance's data itself, in every region. Until now we relied on the hosting provider for that. It's on for every plan at no extra cost, and there's nothing to set up.

### Why we took it over

PocketHost started out on DigitalOcean. Instance data there lives on a DigitalOcean volume, which is a network drive attached to the server, and [DigitalOcean encrypts all of its volumes](https://docs.digitalocean.com/products/volumes/details/features/). So encryption at rest came with the hosting and we didn't have to think about it.

Our newer regions run on Vultr. Vultr has volumes too, and [it encrypts them](https://docs.vultr.com/products/cloud-storage/block-storage/faq), so we tried running Paris and Frankfurt that way. They were too slow to use. SQLite waits for the disk when it saves, and a small write that took a fraction of a millisecond on the server's own disk typically took 68 to 188 milliseconds on the volume. After a restart, some instances took more than a minute and a half to start.

So we went back to the disks built into the servers. Those are fast, but we couldn't confirm that Vultr encrypts them. A customer with strict security requirements was asking us exactly that, and we didn't have a good answer.

We could have kept chasing it, but the same question would come up again with the next hosting provider. So we decided to do the encryption ourselves, and now it works the same way whichever company's servers we're on.

### How it works

Each server keeps its instances' data on an encrypted drive. The drive is really one big file on the server's built-in disk that grows as it fills up. It uses LUKS2, the standard disk encryption on Linux, with AES-256. PocketBase reads and writes its files as usual, and Linux encrypts them on the way to the disk.

### Where the keys live

An encrypted drive doesn't help much if the key is sitting next to it, so the keys aren't stored on the servers or anywhere else at Vultr. We wrote a small key manager that runs on Cloudflare Workers, and each server has its own key there.

When a server boots, it asks the key manager for its key. The key manager checks that the request comes from that server's address and carries that server's secret token. Then the server unlocks the drive and starts running instances.

If somebody walks off with a disk, the key doesn't come with it. Starting a copy of the server somewhere else doesn't work either, because it would be asking from the wrong address. We tried sending one server's token from a different server, and the key manager refused it.

Vultr also makes daily backups of these servers. Backups made since the switch hold your instance's data only in its encrypted form.

### Speed

In our tests, a typical one-row SQLite write took the same time as before. In a stress test that wrote as fast as it could, total write throughput was about 25% lower.

### What it doesn't cover

This protects the data if someone gets hold of the disk. The drive is unlocked while the server is running, so it doesn't protect against someone who breaks into a running server or gets your instance's login. PocketHost can still read the data too, because we need to in order to run your instance.

Your instance's settings in the PocketHost dashboard, including [Secrets](/docs/secrets), are kept on our control server, which isn't on one of these encrypted drives.

If your dashboard shows **Choose Region** for an instance, it's still on DigitalOcean, on a volume that DigitalOcean encrypts. When you move it, the copy goes onto one of our encrypted drives.

The [Encryption at Rest](/docs/encryption-at-rest) docs have the details.
