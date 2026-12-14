"use client";

import { useState } from "react";
import Link from "next/link";
import { Activity, AlertTriangle, ArrowRight, CheckCircle2, Gauge, RefreshCw, Search, Wrench } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";
import { StatusPill } from "@/components/StatusPill";

function priorityTone(level) {
  if (level === "critical" || level === "high") return "danger";
  if (level === "medium") return "warning";
  if (level === "low") return "info";
  return "neutral";
}

export function WebsiteHealthClient({ siteID = 0, initialHealth = null, psiConfigured = false, initialError = "", userRole = "viewer" }) {
  const [health, setHealth] = useState(initialHealth);
  const [error, setError] = useState(initialError);
  const [busy, setBusy] = useState(false);

  const canEdit = userRole === "admin" || userRole === "editor";
  const audit = health?.latest_audit || null;
  const crawl = health?.latest_crawl || null;
  const mobilePSI = health?.latest_mobile_psi || null;
  const desktopPSI = health?.latest_desktop_psi || null;
  const opportunities = health?.top_opportunities || [];

  async function handleRefreshIntelligence() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest("/api/v1/intelligence/refresh", { method: "POST", body: { site_id: siteID } });
      const fresh = await apiRequest(`/api/v1/health/summary?site_id=${siteID}`);
      setHealth(fresh?.health || null);
    } catch (err) {
      setError(err?.message || "Failed to recompute website health and opportunities.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Website Health</h1>
          <p className="mt-1 text-sm text-slate-600">
            Composite SEO telemetry from completed crawls, technical audits, and PageSpeed Insights v5.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <Link
            href="/opportunities"
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3.5 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
          >
            <span>All SEO Opportunities</span>
            <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
          </Link>
          <button
            type="button"
            disabled={!canEdit || !siteID || busy}
            onClick={handleRefreshIntelligence}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} aria-hidden="true" />
            <span>{busy ? "Updating..." : "Refresh Intelligence"}</span>
          </button>
        </div>
      </div>

      {error ? (
        <div role="alert" className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      {!audit && !crawl ? (
        <EmptyState
          icon={Activity}
          title="No technical health baseline recorded yet"
          description="Run your first safe website crawl on Technical SEO Audit to measure HTTP status codes, indexability, metadata, structured data, and prioritized SEO opportunities."
          action={
            <Link
              href="/technical-audit"
              className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              <Wrench className="h-4 w-4" aria-hidden="true" />
              <span>Open Technical SEO Audit</span>
            </Link>
          }
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard
              label="Technical Health Score"
              value={audit ? `${audit.health_score}/100` : "Not Audited"}
              helper={audit ? `${audit.pages_evaluated} page(s) evaluated deterministically` : "Audit pending"}
              badge={<StatusPill tone={audit && audit.health_score >= 80 ? "success" : "warning"}>{audit ? "Calculated" : "Pending"}</StatusPill>}
            />
            <StatCard
              label="Critical & High Findings"
              value={audit ? Number(audit.critical_count) + Number(audit.high_count) : 0}
              helper={audit ? `${audit.critical_count} critical, ${audit.high_count} high, ${audit.medium_count} medium` : "No findings yet"}
              badge={<StatusPill tone={audit && audit.critical_count + audit.high_count === 0 ? "success" : "danger"}>Open</StatusPill>}
            />
            <StatCard
              label="Latest Crawl Coverage"
              value={crawl ? crawl.pages_crawled : 0}
              helper={crawl ? `${crawl.sitemap_urls_found} sitemap URLs, ${crawl.pages_failed} fetch failures` : "No completed crawl"}
              badge={<StatusPill tone={crawl?.status === "completed" ? "success" : "neutral"}>{crawl?.status || "idle"}</StatusPill>}
            />
            <StatCard
              label="Mobile PSI Performance"
              value={mobilePSI?.performance_score != null ? `${mobilePSI.performance_score}/100` : psiConfigured ? "Pending Run" : "Setup Needed"}
              helper={mobilePSI ? (mobilePSI.field_available ? "CrUX field data available" : "Lighthouse lab only (no CrUX field data)") : "Configure GOOGLE_PSI_API_KEY in .env"}
              badge={<StatusPill tone={mobilePSI ? "info" : "neutral"}>Lab Score</StatusPill>}
            />
          </MotionSection>

          <MotionSection delay={0.05} className="grid grid-cols-1 gap-6 lg:grid-cols-3">
            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs lg:col-span-2">
              <div className="flex items-center justify-between">
                <h2 className="text-base font-semibold text-slate-950">Top Prioritized SEO Opportunities</h2>
                <Link href="/opportunities" className="text-xs font-medium text-blue-600 hover:underline">
                  View all opportunities
                </Link>
              </div>
              {opportunities.length === 0 ? (
                <p className="mt-4 text-sm text-slate-600">
                  No open prioritized opportunities queued right now. Re-run Refresh Intelligence after syncing Search Console or completing a crawl.
                </p>
              ) : (
                <ul className="mt-4 divide-y divide-slate-100">
                  {opportunities.map((opp) => (
                    <li key={opp.id} className="flex flex-col gap-2 py-3 sm:flex-row sm:items-start sm:justify-between">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <StatusPill tone={priorityTone(opp.priority_level)}>{opp.priority_level}</StatusPill>
                          <span className="text-xs text-slate-500">{opp.measurement_kind}</span>
                          <span className="text-xs text-slate-500">Effort: {opp.estimated_effort}</span>
                        </div>
                        <p className="mt-1 text-sm font-medium text-slate-900">{opp.title}</p>
                        <p className="mt-0.5 text-xs text-slate-600">{opp.recommended_action}</p>
                      </div>
                      <div className="shrink-0 text-right">
                        <p className="text-sm font-semibold text-slate-900 tabular-nums">{Number(opp.priority_score).toFixed(1)}</p>
                        <p className="text-[11px] text-slate-500">Score ({Math.round(opp.confidence * 100)}% conf.)</p>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className="space-y-4 rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
              <h2 className="text-base font-semibold text-slate-950">Intelligence Modules</h2>
              <div className="space-y-3 text-sm">
                <Link href="/technical-audit" className="flex items-center justify-between rounded-lg border border-slate-200 p-3 hover:bg-slate-50">
                  <span className="flex items-center gap-2 font-medium text-slate-800">
                    <Wrench className="h-4 w-4 text-blue-600" aria-hidden="true" />
                    Technical SEO Audit
                  </span>
                  <CheckCircle2 className="h-4 w-4 text-emerald-600" aria-hidden="true" />
                </Link>
                <Link href="/keywords" className="flex items-center justify-between rounded-lg border border-slate-200 p-3 hover:bg-slate-50">
                  <span className="flex items-center gap-2 font-medium text-slate-800">
                    <Search className="h-4 w-4 text-blue-600" aria-hidden="true" />
                    Keyword Intelligence
                  </span>
                  <ArrowRight className="h-4 w-4 text-slate-400" aria-hidden="true" />
                </Link>
                <Link href="/performance" className="flex items-center justify-between rounded-lg border border-slate-200 p-3 hover:bg-slate-50">
                  <span className="flex items-center gap-2 font-medium text-slate-800">
                    <Gauge className="h-4 w-4 text-blue-600" aria-hidden="true" />
                    Page Performance (PSI v5)
                  </span>
                  <StatusPill tone={desktopPSI || mobilePSI ? "success" : "neutral"}>
                    {desktopPSI || mobilePSI ? "Data" : "Idle"}
                  </StatusPill>
                </Link>
              </div>
            </section>
          </MotionSection>
        </>
      )}
    </div>
  );
}
