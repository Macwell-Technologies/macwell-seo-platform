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
  { key: "google_search_console", label: "Google Search Console", phase: "Phase 3" },
  { key: "google_analytics_4", label: "Google Analytics 4 (Optional)", phase: "Phase 3" },
  { key: "google_business", label: "Google Business Profile (Gated)", phase: "Phase 3" },
  { key: "pagespeed_insights", label: "PageSpeed Insights v5", phase: "Phase 4" },
  { key: "github", label: "GitHub Repository Automation", phase: "Phase 5" },
  { key: "litellm", label: "LiteLLM Optimizer (Optional)", phase: "Phase 5" },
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
          label="Monitored Sites"
          value={ov.sites_count}
          helper={ov.sites_count === 0 ? "Register macwelltechnologies.com in Settings" : "Active target properties"}
          badge={<StatusPill tone={ov.sites_count > 0 ? "success" : "neutral"}>{ov.sites_count > 0 ? "Configured" : "Empty"}</StatusPill>}
        />
        <StatCard
          label="Connected Integrations"
          value={ov.connected_integrations}
          helper="Official Google APIs & external connectors"
          badge={<StatusPill tone="neutral">Phase 3</StatusPill>}
        />
        <StatCard
          label="Completed / Queued Crawls"
          value={ov.crawl_runs_count}
          helper="Technical SEO crawls executed by Go engine"
          badge={<StatusPill tone="neutral">Phase 4</StatusPill>}
        />
        <StatCard
          label="Open Technical Issues"
          value={ov.open_issues_count}
          helper="Detected crawl findings awaiting action"
          badge={<StatusPill tone="neutral">Verified Only</StatusPill>}
        />
        <StatCard
          label="Tracked Keywords"
          value={ov.keywords_count}
          helper="GSC queries, on-page terms & approved estimates"
          badge={<StatusPill tone="neutral">Phase 4</StatusPill>}
        />
        <StatCard
          label="Pending Optimizations"
          value={ov.pending_proposals_count}
          helper="Proposals queued for review and approval"
          badge={<StatusPill tone="info">Protected</StatusPill>}
        />
      </MotionSection>

      {!hasRealTelemetry ? (
        <MotionSection delay={0.05}>
          <EmptyState
            icon={Database}
            title="No search telemetry or crawl data collected yet"
            description="Phase 2 foundation is active and connected to MySQL. Search Console metrics, crawl issues, and keyword trends remain empty rather than displaying placeholder numbers until Phase 3 integrations and Phase 4 crawls run."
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
                    <p className="font-medium text-slate-800">{item.label}</p>
                    <p className="text-xs text-slate-500">Module: {item.phase}</p>
                  </div>
                  <StatusPill tone={integrationBadgeTone(status)}>{status}</StatusPill>
                </li>
              );
            })}
          </ul>
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <div className="flex items-center justify-between">
            <h2 className="text-base font-semibold text-slate-950">Phase 2 Foundation Checklist</h2>
            <CheckCircle2 className="h-4 w-4 text-emerald-600" aria-hidden="true" />
          </div>
          <ul className="mt-4 space-y-2.5 text-sm text-slate-700">
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Go modular monolith REST API &amp; OpenAPI 3.1 active</span>
            </li>
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Argon2id authentication, HttpOnly sessions &amp; RBAC enabled</span>
            </li>
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>MySQL 8.0 compatible schema migrations prepared</span>
            </li>
            <li className="flex items-center gap-2">
              <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" aria-hidden="true" />
              <span>Global automatic publishing disabled by default</span>
            </li>
          </ul>
        </section>
      </MotionSection>
    </div>
  );
}
