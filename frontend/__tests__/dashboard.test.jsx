import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AgentActivityClient } from "@/components/AgentActivityClient";
import { AgentApprovalsClient } from "@/components/AgentApprovalsClient";
import { AgentChangesClient } from "@/components/AgentChangesClient";
import { AgentOverviewClient } from "@/components/AgentOverviewClient";
import { AgentSchedulerClient } from "@/components/AgentSchedulerClient";
import { AgentTasksClient } from "@/components/AgentTasksClient";
import { AnalyticsClient } from "@/components/AnalyticsClient";
import { BacklinksClient } from "@/components/BacklinksClient";
import { CompetitorsClient } from "@/components/CompetitorsClient";
import { ContentCalendarClient } from "@/components/ContentCalendarClient";
import { ContentOptimizerClient } from "@/components/ContentOptimizerClient";
import { DashboardShell } from "@/components/DashboardShell";
import { EmptyState } from "@/components/EmptyState";
import { IntegrationsClient } from "@/components/IntegrationsClient";
import { InternalLinkingClient } from "@/components/InternalLinkingClient";
import { KeywordsClient } from "@/components/KeywordsClient";
import { LoginForm } from "@/components/LoginForm";
import { OpportunitiesClient } from "@/components/OpportunitiesClient";
import { OverviewClient } from "@/components/OverviewClient";
import { PageSkeleton } from "@/components/PageSkeleton";
import { PerformanceClient } from "@/components/PerformanceClient";
import { RankingsClient } from "@/components/RankingsClient";
import { ReportsClient } from "@/components/ReportsClient";
import { SearchConsoleClient } from "@/components/SearchConsoleClient";
import { SocialHubClient } from "@/components/SocialHubClient";
import { TechnicalAuditClient } from "@/components/TechnicalAuditClient";
import { WebsiteHealthClient } from "@/components/WebsiteHealthClient";
import { ALL_NAV_ITEMS } from "@/lib/navigation";

const mockPush = vi.fn();
const mockRefresh = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush, refresh: mockRefresh }),
  usePathname: () => "/",
}));

describe("Dashboard components", () => {
  it("renders all 25 live dashboard navigation entries including Autonomous Agent, Growth & Publishing Hub", () => {
    expect(ALL_NAV_ITEMS).toHaveLength(25);
    expect(ALL_NAV_ITEMS.every((item) => item.active === true)).toBe(true);
  });

  it("renders LoginForm and validates email/password client-side", async () => {
    render(<LoginForm />);
    expect(screen.getByRole("heading", { name: "Macwell SEO Platform" })).toBeInTheDocument();
    expect(screen.getByAltText("Macwell Technologies")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /sign in/i }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Please enter a valid email address.");

    fireEvent.change(screen.getByLabelText(/email address/i), {
      target: { value: "admin@macwelltechnologies.com" },
    });
    fireEvent.change(screen.getByLabelText(/password/i), {
      target: { value: "short" },
    });
    fireEvent.click(screen.getByRole("button", { name: /sign in/i }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Password must be at least 10 characters.");
  });

  it("renders OverviewClient with genuine empty states and zero fabricated telemetry", () => {
    render(
      <OverviewClient
        initialData={{
          target_site_domain: "macwelltechnologies.com",
          overview: {
            sites_count: 0,
            connected_integrations: 0,
            crawl_runs_count: 0,
            open_issues_count: 0,
            keywords_count: 0,
            pending_proposals_count: 0,
            auto_publish_enabled: false,
          },
          integrations_status: {
            google_search_console: "not_connected",
          },
        }}
      />
    );

    expect(screen.getByText("Platform Overview")).toBeInTheDocument();
    expect(screen.getByText("Manual Approval Mode")).toBeInTheDocument();
    expect(screen.getByText("No search telemetry or crawl data collected yet")).toBeInTheDocument();
    expect(screen.getAllByText("0").length).toBeGreaterThanOrEqual(6);
  });

  it("renders DashboardShell with authenticated user and target domain", () => {
    render(
      <DashboardShell user={{ name: "Platform Admin", email: "admin@macwelltechnologies.com", role: "admin" }}>
        <div>Child Content</div>
      </DashboardShell>
    );

    expect(screen.getAllByText("macwelltechnologies.com").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("Platform Admin")).toBeInTheDocument();
    expect(screen.getByText("Child Content")).toBeInTheDocument();
  });

  it("renders EmptyState component cleanly", () => {
    render(<EmptyState title="Empty Title" description="Empty description text" />);
    expect(screen.getByText("Empty Title")).toBeInTheDocument();
    expect(screen.getByText("Empty description text")).toBeInTheDocument();
  });

  it("renders IntegrationsClient setup requirement when OAuth env is missing", () => {
    render(
      <IntegrationsClient
        userRole="admin"
        initialData={{
          google_oauth_configured: false,
          active_site_id: 1,
          connections: {},
          sync_cursors: {},
          quota_usage: {},
        }}
      />
    );
    expect(screen.getByText("One-Time Google OAuth Setup Required")).toBeInTheDocument();
    expect(screen.getByText("Google Search Console")).toBeInTheDocument();
  });

  it("renders SearchConsoleClient, RankingsClient, and AnalyticsClient empty states truthfully", () => {
    render(<SearchConsoleClient connected={false} />);
    expect(screen.getByText("Google Search Console is not connected")).toBeInTheDocument();

    render(<RankingsClient report={null} />);
    expect(screen.getByText("No ranking query data synced yet")).toBeInTheDocument();

    render(<AnalyticsClient connected={false} pages={[]} />);
    expect(screen.getByText("Optional GA4 integration is not connected")).toBeInTheDocument();
  });

  it("renders Phase 4 WebsiteHealth, TechnicalAudit, Keywords, Opportunities, and Competitors empty states truthfully", () => {
    render(<WebsiteHealthClient siteID={1} initialHealth={null} />);
    expect(screen.getByText("No technical health baseline recorded yet")).toBeInTheDocument();

    render(<TechnicalAuditClient siteID={1} initialCrawls={[]} initialFindings={[]} />);
    expect(screen.getByText("No crawls executed yet")).toBeInTheDocument();

    render(<KeywordsClient siteID={1} gscConnected={false} initialOpportunities={[]} />);
    expect(screen.getByText("Connect Google Search Console to analyze real search demand")).toBeInTheDocument();

    render(<OpportunitiesClient siteID={1} initialOpportunities={[]} />);
    expect(screen.getByText("No prioritized SEO opportunities computed yet")).toBeInTheDocument();

    render(<CompetitorsClient siteID={1} initialCompetitors={[]} />);
    expect(screen.getByText("No competitor pages analyzed yet")).toBeInTheDocument();
  });

  it("renders PerformanceClient missing-key notice and strictly separates Lighthouse lab vs unavailable CrUX field data", () => {
    render(<PerformanceClient siteID={1} psiConfigured={false} initialAudits={[]} />);
    expect(screen.getByText("PageSpeed Insights API Key Setup Required")).toBeInTheDocument();

    render(
      <PerformanceClient
        siteID={1}
        psiConfigured={true}
        initialAudits={[
          {
            id: 1,
            page_url: "https://macwelltechnologies.com/",
            strategy: "mobile",
            status: "completed",
            performance_score: 86,
            accessibility_score: 94,
            best_practices_score: 92,
            seo_score: 98,
            lab_lcp_ms: 2100,
            lab_cls: 0.02,
            field_available: false,
            audited_at: "2026-12-14T10:00:00Z",
          },
        ]}
      />
    );
    expect(screen.getByText("Lighthouse Lab Measurements (Diagnostic)")).toBeInTheDocument();
    expect(screen.getByText(/Unavailable: Chrome User Experience Report field telemetry/)).toBeInTheDocument();
  });

  it("renders Phase 5 Autonomous Agent pages with honest setup-required and empty states", () => {
    render(
      <AgentOverviewClient
        siteID={1}
        initialStatus={{
          agent_enabled_env: true,
          auto_publish_global: false,
          timezone: "Asia/Kolkata",
          scheduled_jobs: 12,
          pending_approvals: 0,
          queue_counts: {},
          system_metrics: { heap_alloc_mb: 14.2, sys_mem_mb: 32, cpu_load_1m: 0.4, goroutines: 18 },
        }}
        initialGitHub={{ configured: false }}
        initialWebsiteRepo={{ configured: false, setup_state: "setup_required" }}
        initialLLM={{ configured: false }}
      />
    );
    expect(screen.getByText("Autonomous SEO Agent")).toBeInTheDocument();
    expect(screen.getByText("Setup Required (GITHUB_TOKEN unset)")).toBeInTheDocument();
    expect(screen.getByText("Setup Required (WEBSITE_REPO_* unset)")).toBeInTheDocument();

    render(<AgentTasksClient siteID={1} initialTasks={[]} />);
    expect(screen.getByText("No autonomous agent tasks queued yet")).toBeInTheDocument();

    render(<AgentApprovalsClient siteID={1} initialApprovals={[]} />);
    expect(screen.getByText("No approval requests waiting")).toBeInTheDocument();

    render(<AgentSchedulerClient siteID={1} timezone="Asia/Kolkata" initialSchedules={[]} />);
    expect(screen.getByText("No scheduled agent jobs seeded yet")).toBeInTheDocument();

    render(
      <AgentChangesClient
        siteID={1}
        initialChanges={[
          {
            id: 1,
            branch_name: "seo/task-1-meta-title",
            deployment_status: "verified",
            ci_status: "success",
            reviewer_verdict: "approved",
            reviewer_model: "gemini-2.5-flash",
            reviewer_notes: "Matches Macwell service truth and metadata length limits.",
            merged_commit_sha: "abc123def456",
          },
        ]}
        initialImpacts={[]}
      />
    );
    expect(screen.getByText(/review: approved \(gemini-2\.5-flash\)/)).toBeInTheDocument();

    render(<CompetitorsClient siteID={1} initialCompetitors={[]} userRole="admin" />);
    expect(screen.getByText("Auto-Discover Competitors & Plan Updates")).toBeInTheDocument();

    render(<AgentActivityClient siteID={1} initialDecisions={[]} initialExecutions={[]} />);
    expect(screen.getByText("No autonomous agent decisions recorded yet")).toBeInTheDocument();
  });

  it("renders Operations modules (Content Optimizer, Calendar, Internal Linking, Backlinks, Reports) and PageSkeleton cleanly", () => {
    render(<PageSkeleton />);
    expect(screen.getByLabelText("Loading page")).toBeInTheDocument();

    render(<ContentOptimizerClient siteID={1} initialBriefs={[]} initialPillars={[]} userRole="admin" />);
    expect(screen.getByText("No content briefs created yet")).toBeInTheDocument();

    render(<ContentCalendarClient siteID={1} initialItems={[]} userRole="admin" />);
    expect(screen.getByText("No scheduled content items yet")).toBeInTheDocument();

    render(<InternalLinkingClient siteID={1} initialSuggestions={[]} userRole="admin" />);
    expect(screen.getByText("No internal link suggestions generated yet")).toBeInTheDocument();

    render(<BacklinksClient siteID={1} initialOpportunities={[]} userRole="admin" />);
    expect(screen.getByText("No backlink outreach opportunities saved yet")).toBeInTheDocument();

    render(<ReportsClient siteID={1} initialReports={[]} userRole="admin" />);
    expect(screen.getByText("No SEO performance reports generated yet")).toBeInTheDocument();

    render(
      <SocialHubClient
        siteID={1}
        initialChannels={[
          { platform: "google_business_profile", display_name: "Google Business Profile", publish_mode: "manual_copy", is_enabled: true },
          { platform: "linkedin", display_name: "LinkedIn", publish_mode: "official_api", has_api_token: true, is_enabled: true },
        ]}
        initialPosts={[]}
        userRole="admin"
      />
    );
    expect(screen.getByText("Multi-Platform Publishing Hub")).toBeInTheDocument();
    expect(screen.getByText("No multi-platform posts created yet")).toBeInTheDocument();
  });
});
