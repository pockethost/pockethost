---
title: Dev Mode
description: Learn how to enable Dev Mode for your PocketBase instance
---

# Dev Mode

![](dev-mode.png)

Begining with PocketBase 0.20.1, you may supply a `--dev` flag to make PocketBase output debugging information to the console.

PocketHost supports this through the Dev Mode switch. When running in Dev Mode, your instance logs will show all debugging output.

You can switch Dev Mode while the instance is running. The change restarts it.

## Hook files that fail to load

In a region, an instance doesn't start when a file in `pb_hooks` fails to load, and its log says which file and why. In Dev Mode the instance skips that file, writes the error to its log, and starts without it. Handlers the file registered before the error stay registered. This is what PocketBase does with its hooks watcher on.

Use it to keep an instance running while you fix the file, then turn Dev Mode off.
