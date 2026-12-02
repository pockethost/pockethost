---
name: dashboard-browser-qa
description: >-
  QA the PocketHost dashboard in a browser driven by your browser automation tool.
  Use when verifying UI changes, testing login flows, checking styling, or when the
  user asks to open or test the dashboard in the browser.
---

# Dashboard browser QA

Use whatever browser automation your agent has (a built-in browser, a browser MCP, Playwright). Do not skip browser verification because you assume automation is unavailable.

## Prerequisites

| Requirement | Notes |
|-------------|-------|
| `pnpm dev:dashboard` | Vite on `:5174` (usually already running) |
| Go `pockethost mothership serve` + `pockethost edge serve` | Mothership + edge firewall on 80/443 (`packages/pockethost-go/README.md`). Required for login and app routes |
| HTTPS base URL | `https://pockethost.lvh.me` — **not** `http://localhost:5174` (insecure context, wrong routing) |

## Credentials

Read `.secret/pockethost-io-login` at repo root:

- Line 1: email
- Line 2: password

Do not paste credentials into chat, commits, or rules. Reference the file path only.

## Login flow

1. Navigate to `https://pockethost.lvh.me/login`
2. Fill `#email` and `#password`. Svelte `bind:value` only sees the change if each field gets an `input` event: type into the fields, or set `.value` and dispatch `input` from page script
3. Click submit, then read the page to confirm the redirect (e.g. `/instances`)

## Verification workflow

1. Read the page structure (accessibility tree or DOM snapshot) before clicking
2. Take a screenshot after meaningful UI changes
3. Navigate the **task flow** the user cares about (not just the edited component in isolation)
4. Check mobile-ish width if layout is responsive

## When to use

- After dashboard UI/UX changes
- When the user reports "hard to use" or confusing flows
- Before shipping customer-visible `(app)/` route changes
- Pair with [`packages/dashboard/AGENTS.md`](../../../packages/dashboard/AGENTS.md) for styling expectations
