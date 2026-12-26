// The three tabs are one page: live.js switches between them without loading it again, which would lose the graphs.
export default {
  menu: [
    {
      heading: 'Live',
      icon: 'activity',
      tabs: [{ label: 'Map' }, { label: 'Platform', path: 'platform' }, { label: 'Stats', path: 'stats' }],
    },
  ],
} satisfies superdash.Options
