// Markdown files compiled by mdsvex import as Svelte components.
declare module '*.md' {
  import type { Component } from 'svelte'
  const component: Component
  export default component
}
