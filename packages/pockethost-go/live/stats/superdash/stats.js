// Keeps the Stats page up to date.
{
  let viewedAt = 0
  const tick = () => { if (viewedAt) live.say('viewed', `The mothership counts these every minute, last ${liveAgo(viewedAt)}.`) }

  live.follow({
    'mothership/live/view-stats': ({ updatedAt, ...numbers }) => {
      for (const [key, n] of Object.entries(numbers)) live.put(key, n)
      viewedAt = live.time(updatedAt)
      tick()
    },
  })
  setInterval(tick, 1000)
}
