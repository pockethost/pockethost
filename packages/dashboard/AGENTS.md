# Dashboard (`packages/dashboard`)

SvelteKit site: marketing, docs, blog and the customer dashboard. Read the root `AGENTS.md` first; this file adds UX,
prerender and styling rules for this package.

## UX

The dashboard leans text-heavy. Default to simple, intuitive flows over inline documentation.

1. **Task-first.** Lead with the action (form, picker, button). Help text is secondary.
2. **Progressive disclosure.** Presets and defaults first. Reference tables, cron syntax and long explanations go
   behind expand/collapse, a link to docs, or a separate docs page.
3. **One primary path.** Don't present equal-weight options that force reading. Guide the happy path; advanced or custom
   modes are an explicit opt-in.
4. **Less visible chrome.** Fewer headings, callouts and paragraphs on screen at once. If a section needs a paragraph of
   context, check whether the control label plus placeholder is enough.
5. **Verify in a browser** with the `dashboard-browser-qa` skill.

When improving a flow, ask: what can the user do in under 10 seconds without reading a wall of text?

| `(static)/docs`, blog, prose | `(app)/` authenticated UI |
|---|---|
| Longer explanations OK | Minimal copy, maximum clarity |
| Tables and examples welcome | Pickers, presets, validation messages |

## Prerender (static routes)

Root `src/routes/+layout.ts` sets `prerender = true`. `(static)/` pages (login, marketing, docs, blog) are prerendered at
build time; `(app)/` opts out in its `+layout.ts`.

Don't read request URL state during SSR or prerender on `(static)/` pages: `$page.url.searchParams`,
`page.url.searchParams`, `$page.url.hash`, or query-driven UI in reactive statements. `check:types` doesn't catch this.
The dashboard build (`pnpm check:ci`, and CI) prerender-walks routes and fails with
`Cannot access url.searchParams on a page with prerendering enabled`.

Fixes, pick one:

1. Client-only read (query banners, flash messages): guard with `browser` from `$app/environment`.
2. Read `window.location.search` in `onMount`.
3. Opt out: `export const prerender = false` in the page or layout (token routes under `login/*/[token]/` do this).

Run `pnpm check:ci` before merging `(static)/` edits.

## Styling

- Web Awesome (`wa-*`) plus overrides in `src/lib/webawesome-overrides.css`. Don't put Tailwind border, background or
  padding classes on `wa-*` hosts.
- Reuse existing patterns: `TabbedFeatureLayout`, `FeatureTab`, `QuickReference`, `AlertBar`, `wa-callout-*`,
  `wa-card-*`, grid form layouts.
- Prefer compact rows and aligned controls over stacked prose. Error hints are one short line near the field.
- UI copy: no em dashes (`—`) or semicolon-spliced clauses.
- Required fields: use an external `<label class="auth-label">` (or `.field-label`) plus `required` on the control, or
  `wa-input label="…" required` when the built-in label is enough. Never `required` on `wa-input`/`wa-select`/
  `wa-textarea` without its `label` attribute next to an external label: Web Awesome renders a stray asterisk on its own
  line. External-label forms rely on `src/lib/authForm.css` / `webawesome-overrides.css` to hide the internal label row
  and show `*` inline via `:has()`.

## Anti-patterns

- Full reference tables inline in forms (for example a cron field legend beside the picker).
- Duplicating docs content that already lives under `(static)/docs/`.
- Several `wa-callout` blocks before the user can do anything.
- `PowerOffRequired` or API errors in `cta` instead of `FeatureTab` alerts / `powerOffAction`.
- An explanatory `<h3>` plus paragraph when the page title or breadcrumb already sets context.
