/// Makes PocketBase 0.23+ see each visitor's IP address instead of the address of PocketHost's proxy, in the logs, the
/// rate limits and `e.realIP()`: it adds `X-Forwarded-For` to the trusted proxy headers. The edge replaces that header
/// on every request, so a visitor can't choose what it says.
/// Leaves an instance alone when its owner already chose the headers, or limits superusers to some addresses: that list
/// may hold the proxy's address, and changing what PocketBase sees would lock the owner out.
/// Does nothing before 0.23, which has no such setting.
migrate(
  (appOrDb) => {
    try {
      if (typeof appOrDb.settings !== 'function') return // 0.17–0.22

      const settings = appOrDb.settings()
      if ((settings.trustedProxy.headers || []).length > 0) return
      if ((settings.superuserIPs || []).length > 0) return // 0.38+; undefined before

      settings.trustedProxy.headers = ['X-Forwarded-For']
      settings.trustedProxy.useLeftmostIP = false
      appOrDb.save(settings)
      console.log(`***visitor IPs are read from X-Forwarded-For`)
    } catch (e) {
      console.error(`***error setting the trusted proxy header: ${e}`)
    }
  },
  () => {
    // no down migration
  }
)
