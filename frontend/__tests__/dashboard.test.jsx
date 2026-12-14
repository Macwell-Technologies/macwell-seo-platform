import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AnalyticsClient } from "@/components/AnalyticsClient";
import { DashboardShell } from "@/components/DashboardShell";
import { EmptyState } from "@/components/EmptyState";
import { IntegrationsClient } from "@/components/IntegrationsClient";
import { LoginForm } from "@/components/LoginForm";
import { OverviewClient } from "@/components/OverviewClient";
import { RankingsClient } from "@/components/RankingsClient";
import { SearchConsoleClient } from "@/components/SearchConsoleClient";
import { ALL_NAV_ITEMS } from "@/lib/navigation";

const mockPush = vi.fn();
const mockRefresh = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush, refresh: mockRefresh }),
  usePathname: () => "/",
}));

describe("Dashboard components", () => {
  it("renders all 17 planned dashboard navigation entries", () => {
    expect(ALL_NAV_ITEMS).toHaveLength(17);
  });

  it("renders LoginForm and validates email/password client-side", async () => {
    render(<LoginForm />);
    expect(screen.getByRole("heading", { name: "Macwell SEO Platform" })).toBeInTheDocument();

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

    expect(screen.getByText("macwelltechnologies.com")).toBeInTheDocument();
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
});
