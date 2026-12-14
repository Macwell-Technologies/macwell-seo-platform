"use client";

import { useState } from "react";
import Link from "next/link";
import { AlertTriangle, CheckCircle2, Database, Globe, Plug, RefreshCw, ShieldAlert } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";
import { StatusPill } from "@/components/StatusPill";

const INTEGRATION_LABELS = [
  { key: "google_search_console", label: "Google Search Console", role: "Queries, Rankings & Sitemaps" },
  { key: "google_analytics_4", label: "Google Analytics 4", role: "Organic Traffic & Engagement" },
  { key: "google_business", label: "Google Business Profile", role: "Local Listing (Optional)" },
  { key: "pagespeed_insights", label: "PageSpeed Insights", role: "Mobile & Desktop Speed Checks" },
  { key: "github", label: "GitHub Automation", role: "Branch & Pull Request Safety" },
  { key: "litellm", label: "AI Writer & Peer Reviewer", role: "Multi-Provider AI Pool" },
];

function integrationBadgeTone(status) {
  if (status === "connected" || status === "configured" || status === "approved") return "success";
  if (status === "pending_approval" || status === "expired") return "warning";
  return "neutral";
}

export function OverviewClient({ initialData, initialError = "" }) {
  const [data, setData] = useState(initialData);
  const [error, setError] = useState(initialError);
  const [refreshing, setRefreshing] = useState(false);

  async function handleRefresh() {
    setRefreshing(true);
    setError("");
    try {
      const fresh = await apiRequest("/api/v1/overview");
      setData(fresh);
    } catch (err) {
      setError(err?.message || "Failed to refresh overview metrics.");
    } finally {
      setRefreshing(false);
    }
  }

  const ov = data?.overview || {
    sites_count: 0,
    connected_integrations: 0,
    crawl_runs_count: 0,
    open_issues_count: 0,
    keywords_count: 0,
    pending_proposals_count: 0,
    auto_publish_enabled: false,
  };
  const integrations = data?.integrations_status || {};
  const hasRealTelemetry = ov.crawl_runs_count > 0 || ov.connected_integrations > 0;

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Platform Overview</h1>
          <p className="mt-1 text-sm text-slate-600">
            Live database status for <span className="font-medium text-slate-900">{data?.target_site_domain || "macwelltechnologies.com"}</span>. Only verified collected metrics are displayed.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <StatusPill tone={ov.auto_publish_enabled ? "warning" : "success"}>
            <ShieldAlert className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{ov.auto_publish_enabled ? "Auto-Publish Enabled" : "Manual Approval Mode"}</span>
          </StatusPill>
          <button
            type="button"
            onClick={handleRefresh}
            disabled={refreshing}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? "animate-spin" : ""}`} aria-hidden="true" />
            <span>{refreshing ? "Refreshing..." : "Refresh"}</span>
          </button>
        </div>
      </div>

      {error ? (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800"
        >
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      <MotionSection className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
        <StatCard
          label="Monitored Websites"
          value={ov.sites_count}
          helper={ov.sites_count === 0 ? "Add macwelltechnologies.com in Settings" : "Active properties under monitoring"}
          badge={<StatusPill tone={ov.sites_count > 0 ? "success" : "neutral"}>{ov.sites_count > 0 ? "Active" : "Empty"}</StatusPill>}
        />
        <StatCard
          label="Connected Services"
          value={ov.connected_integrations}
          helper="Google APIs, GitHub automation & AI providers"
          badge={<StatusPill tone="info">Integrations</StatusPill>}
        />
        <StatCard
          label="Website Crawls Run"
          value={ov.crawl_runs_count}
          helper="Technical audits completed across your pages"
          badge={<StatusPill tone="neutral">Site Crawler</StatusPill>}
        />
        <StatCard
          label="Open Technical Issues"
          value={ov.open_issues_count}
          helper="Verified crawl findings waiting for fix"
          badge={<StatusPill tone={ov.open_issues_count > 0 ? "warning" : "success"}>Verified Only</StatusPill>}
        />
        <StatCard
          label="Tracked Keywords"
          value={ov.keywords_count}
          helper="Real search queries and content opportunities"
          badge={<StatusPill tone="neutral">Search Data</StatusPill>}
        />
        <StatCard
          label="Queued SEO Updates"
          value={ov.pending_proposals_count}
          helper="Tasks waiting for review or automatic execution"
          badge={<StatusPill tone="info">Protected</StatusPill>}
        />
      </MotionSection>

      {!hasRealTelemetry ? (
        <MotionSection delay={0.05}>
          <EmptyState
            icon={Database}
            title="No search telemetry or crawl data collected yet"
            description="Your database is connected and ready. Search Console rankings, crawl findings, and keyword opportunities stay truthfully empty until you connect Google Services or run your first Technical SEO crawl."
            action={
              <div className="flex flex-wrap items-center justify-center gap-3">
                <Link
                  href="/settings"
                  className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
                >
                  <Globe className="h-4 w-4" aria-hidden="true" />
                  <span>Manage Site Registry</span>
                </Link>
                <Link
                  href="/technical-audit"
                  className="inline-flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
                >
                  <span>Technical SEO Audit</span>
                </Link>
                <Link
                  href="/activity-logs"
                  className="inline-flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
                >
                  <span>View Activity Logs</span>
                </Link>
              </div>
            }
          />
        </MotionSection>
      ) : null}

      <MotionSection delay={0.1} className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <h2 className="text-base font-semibold text-slate-950">Integration Readiness</h2>
            <Plug className="h-4 w-4 text-slate-400" aria-hidden="true" />
          </div>
          <p className="mt-1 text-xs text-slate-500">
            Official API connection state reported by the backend API.
          </p>
          <ul className="mt-4 divide-y divide-slate-100">
            {INTEGRATION_LABELS.map((item) => {
              const status = integrations[item.key] || "not_connected";
              return (
                <li key={item.key} className="flex items-center justify-between py-2.5 text-sm">
                  <div>
                    <p className="font-medium text-slate-900">{item.label}</p>
                    <p className="text-xs text-slate-500">{item.role}</p>
                  </div>
                  <StatusPill tone={integrationBadgeTone(status)}>{status.replaceAll("_", " ")}</StatusPill>
                </li>
              );
            })}
          </ul>
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <h2 className="text-base font-semibold text-slate-950">Safety &amp; Autonomous Pipeline</h2>
            <CheckCircle2 className="h-4 w-4 text-emerald-600" aria-hidden="true" />
          </div>
          <ul className="mt-4 space-y-2.5 text-sm text-slate-700">
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Official Google Search Console, GA4 &amp; PageSpeed APIs encrypted at rest</span>
            </li>
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Polite, SSRF-protected website crawler respecting robots.txt</span>
            </li>
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Cross-model AI peer review + green GitHub CI required before live merge</span>
            </li>
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Full pull-request history and instant Git rollback on every website edit</span>
            </li>
          </ul>
        </section>
      </MotionSection>
    </div>
  );
}
