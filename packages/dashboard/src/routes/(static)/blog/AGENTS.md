# Blog posts

Each post lives in its own route folder so the markdown and its images stay together. Customer-copy rules (audience,
wording) are in the root `AGENTS.md`.

## Layout

```
packages/dashboard/src/routes/(static)/blog/{slug}/
  +page.md          # article body
  hero.png          # optional images (any name)
  diagram.webp
```

- One folder per post, slug in lowercase kebab-case (`graceful-edge-restarts`). Never a flat `blog/+page.md` or several
  posts in one folder.
- Register every new post at the top of `blog/toc.ts` (`description`, `date`, `author`).
- End users only: no self-host runbooks or "if you self-host" asides.

## Images

- Put a post's images in its own folder next to `+page.md`, not under `static/` or a shared `blog/assets/` tree unless
  many posts reuse the asset.
- Reference them by relative path (a bare filename is fine): `![Edge restart flow](edge-restart-flow.png)`.
- Build and dev run `packages/dashboard/scripts/sync-route-images.js`, which mirrors route images to
  `static/generated/`; `remarkRouteImages` rewrites the paths for deploy.
- Supported: `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.svg`. Prefer descriptive filenames
  (`firewall-grace-period.png`) over timestamps.
- When working on a post, list its folder for images besides `+page.md`. Work any unreferenced ones into the article
  with alt text (hero near the top, diagrams beside their section). Never invent image paths or leave placeholder
  comments.

## New post checklist

1. Create `blog/{slug}/+page.md`.
2. Add images to `blog/{slug}/` as needed and reference them with relative `![alt](file.ext)`.
3. Add the `toc.ts` entry at the top.
