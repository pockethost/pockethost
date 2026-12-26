// A token for live.js to call PocketBase's API with as the signed-in superuser. It lasts a minute, and the script asks
// for another when it needs one. The answer is never cached, and other sites can't ask for it (Superdash checks both).
const minute = 60e9 // nanoseconds

export default {
  post(ctx) {
    return ctx.res.json({ token: ctx.auth!.newStaticAuthToken(minute) })
  },
} satisfies pages.Handlers
