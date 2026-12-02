routerAdd(`GET`, `api/process_single_notification`, (e) => {
  return require(`${__hooks}/mothership`).HandleProcessSingleNotification(e)
})

// Delivering notifications as they're created, and the welcome email when a user becomes verified, are Go:
// cmd/pockethost/mothership_user_hooks.go. This route (a manual resend, with ?test) stays JS.
