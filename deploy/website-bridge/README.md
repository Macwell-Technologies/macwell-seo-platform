# Live Website Metadata Bridge (`savangajera7/macwell`)

Macwell SEO Platform writes validated, cross-model peer-reviewed route SEO updates to `src/data/seo-overrides.json` inside your Next.js website repository (`WEBSITE_REPO_OWNER/WEBSITE_REPO_NAME`).

To have `https://macwelltechnologies.com` automatically reflect merged PRs to `src/data/seo-overrides.json` without risky edits to TSX components:

## 1. Add the initial override data file in `savangajera7/macwell`

Copy [`seo-overrides.json`](./seo-overrides.json) to `src/data/seo-overrides.json` in `savangajera7/macwell`.

## 2. Connect `src/lib/metadata.ts` to `src/data/seo-overrides.json`

Import `seoOverrides` at the top of `src/lib/metadata.ts` in `savangajera7/macwell` and resolve route overrides inside `createPageMetadata(options: PageSeoOptions)`:

```ts
import seoOverrides from "@/data/seo-overrides.json";

interface RouteSeoOverride {
  title?: string;
  description?: string;
  keywords?: string;
}

function getRouteOverride(canonical: string): RouteSeoOverride | undefined {
  const routes = (seoOverrides as { routes?: Record<string, RouteSeoOverride> }).routes;
  if (!routes) return undefined;
  const normalized = canonical.startsWith("/") ? canonical : `/${canonical}`;
  const key = normalized === "/" ? "/" : normalized.replace(/\/+$/, "");
  return routes[key];
}
```

Then inside `export function createPageMetadata(options: PageSeoOptions): Metadata`:

```ts
  const override = getRouteOverride(options.canonical);
  const resolvedTitle = override?.title?.trim() || options.title;
  const resolvedDescription = override?.description?.trim() || options.description;
```

And pass `resolvedTitle` and `resolvedDescription` to `openGraphBase`, `twitter`, and the returned `title` / `description` fields.

## 3. Keep GitHub CI green

Ensure your `savangajera7/macwell` workflow runs:

- `pnpm lint` (or `pnpm check`)
- `pnpm build`

Macwell SEO Platform will never auto-merge a PR unless:
1. Both deterministic validation and independent peer-reviewer AI approve the diff (`reviewer_verdict=approved`), AND
2. Required GitHub CI checks pass (`status=success`), AND
3. `AUTO_PUBLISH_ENABLED=true`, `auto_execute_low_risk=true`, and `auto_merge_low_risk_pr=true`.
