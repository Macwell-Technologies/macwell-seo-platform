export const DASHBOARD_NAV_GROUPS = [
  {
    group: "Core",
    items: [
      {
        slug: "",
        href: "/",
        label: "Overview",
        phase: "Phase 2",
        active: true,
        summary: "Platform telemetry, site readiness, and safety controls.",
      },
      {
        slug: "health",
        href: "/health",
        label: "Website Health",
        phase: "Phase 4",
        active: false,
        summary: "Composite availability, crawl coverage, and Core Web Vitals health.",
      },
      {
        slug: "technical-audit",
        href: "/technical-audit",
        label: "Technical SEO Audit",
        phase: "Phase 4",
        active: false,
        summary: "HTTP status codes, canonicals, duplicates, headings, alts, and schema checks.",
      },
    ],
  },
  {
    group: "Search & Analytics",
    items: [
      {
        slug: "keywords",
        href: "/keywords",
        label: "Keyword Research",
        phase: "Phase 4",
        active: false,
        summary: "Search Console queries, service pillars, intent grouping, and transparent provenance.",
      },
      {
        slug: "rankings",
        href: "/rankings",
        label: "Ranking & Search Performance",
        phase: "Phase 3",
        active: false,
        summary: "Query position trends, impressions, clicks, and CTR changes.",
      },
      {
        slug: "search-console",
        href: "/search-console",
        label: "Search Console",
        phase: "Phase 3",
        active: false,
        summary: "GSC properties, sitemaps, URL Inspection verdicts, and country/device splits.",
      },
      {
        slug: "analytics",
        href: "/analytics",
        label: "Analytics",
        phase: "Phase 3",
        active: false,
        summary: "Optional GA4 organic landing pages, sessions, and key conversion events.",
      },
    ],
  },
  {
    group: "Optimization",
    items: [
      {
        slug: "content-optimizer",
        href: "/content-optimizer",
        label: "Content Optimizer",
        phase: "Phase 5",
        active: false,
        summary: "Rule-based & optional LiteLLM optimization proposals with diff preview and rollback.",
      },
      {
        slug: "content-calendar",
        href: "/content-calendar",
        label: "Content Calendar",
        phase: "Phase 5",
        active: false,
        summary: "Content planning mapped across Macwell Technologies' 9+ core service pillars.",
      },
      {
        slug: "internal-linking",
        href: "/internal-linking",
        label: "Internal Linking",
        phase: "Phase 5",
        active: false,
        summary: "Broken link detection, orphan pages, and contextual internal anchor recommendations.",
      },
      {
        slug: "backlinks",
        href: "/backlinks",
        label: "Backlink Opportunities",
        phase: "Phase 5",
        active: false,
        summary: "Ethical directories, industry publications, client attribution, and outreach tracking.",
      },
      {
        slug: "competitors",
        href: "/competitors",
        label: "Competitor Research",
        phase: "Phase 4",
        active: false,
        summary: "Publicly accessible competitor topic and service structure comparison.",
      },
      {
        slug: "performance",
        href: "/performance",
        label: "Page Performance",
        phase: "Phase 4",
        active: false,
        summary: "PageSpeed Insights v5 Core Web Vitals and optional serialized Lighthouse audits.",
      },
    ],
  },
  {
    group: "Operations",
    items: [
      {
        slug: "reports",
        href: "/reports",
        label: "Reports",
        phase: "Phase 6",
        active: false,
        summary: "Scheduled weekly and monthly SEO health and performance summaries.",
      },
      {
        slug: "integrations",
        href: "/integrations",
        label: "Integrations",
        phase: "Phase 3",
        active: false,
        summary: "Google Search Console, GA4, Business Profile, PageSpeed API, and LiteLLM status.",
      },
      {
        slug: "settings",
        href: "/settings",
        label: "Settings",
        phase: "Phase 2",
        active: true,
        summary: "Monitored site registry, crawl throttling limits, and global auto-publish kill-switch.",
      },
      {
        slug: "activity-logs",
        href: "/activity-logs",
        label: "Activity Logs",
        phase: "Phase 2",
        active: true,
        summary: "Immutable audit trail of logins, configuration updates, and platform operations.",
      },
    ],
  },
];

export const ALL_NAV_ITEMS = DASHBOARD_NAV_GROUPS.flatMap((g) => g.items);

export function findNavSectionBySlug(slug) {
  return ALL_NAV_ITEMS.find((item) => item.slug === slug) || null;
}
