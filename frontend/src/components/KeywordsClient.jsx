"use client";

import { useState } from "react";
import Link from "next/link";
import { AlertCircle, CheckCircle2, RefreshCw, Search } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";
import { StatusPill } from "@/components/StatusPill";

export function KeywordsClient({
  siteID = 0,
  gscConnected = false,
  initialSummary = null,
  initialOpportunities = [],
  initialAssociations = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [summary, setSummary] = useState(initialSummary);
  const [opportunities, setOpportunities] = useState(initialOpportunities);
  const [associations, setAssociations] = useState(initialAssociations);
  const [pillarFilter, setPillarFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");

  const canEdit = userRole === "admin" || userRole === "editor";
  const pillars = summary?.pillars || [];
  const byType = summary?.by_type || {};

  async function reload(nextPillar = pillarFilter, nextType = typeFilter) {
    if (!siteID) return;
    const params = new URLSearchParams({ site_id: String(siteID), limit: "60" });
    if (nextPillar) params.set("pillar_id", nextPillar);
    if (nextType) params.set("type", nextType);
    const [sumRes, oppRes, assocRes] = await Promise.all([
      apiRequest(`/api/v1/keywords/summary?site_id=${siteID}`),
      apiRequest(`/api/v1/keywords/opportunities?${params.toString()}`),
      apiRequest(`/api/v1/keywords/associations?site_id=${siteID}&limit=40`),
    ]);
    setSummary(sumRes || null);
    setOpportunities(oppRes?.opportunities || []);
    setAssociations(assocRes?.associations || []);
  }

  async function handleAnalyze() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/keywords/analyze", { method: "POST", body: { site_id: siteID } });
      await reload();
      const s = res?.summary;
      setNotice(
        `Analyzed ${s?.queries_analyzed ?? 0} GSC queries and saved ${s?.opportunities_saved ?? 0} transparent keyword opportunities (${s?.pillars_covered ?? 0}/${s?.pillars_total ?? 9} core pillars covered).`
      );
    } catch (err) {
      setError(err?.message || "Keyword intelligence analysis failed.");
    } finally {
      setBusy(false);
    }
  }

  async function handleFilter(nextPillar, nextType) {
    setPillarFilter(nextPillar);
    setTypeFilter(nextType);
    setError("");
    try {
      await reload(nextPillar, nextType);
    } catch (err) {
      setError(err?.message || "Failed to filter keyword opportunities.");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Keyword Intelligence</h1>
          <p className="mt-1 text-sm text-slate-600">
            Real Search Console query analytics, cannibalization checks, and Macwell service-pillar gap scoring without fabricated search volumes.
          </p>
        </div>

        <button
          type="button"
          disabled={!canEdit || !siteID || busy}
          onClick={handleAnalyze}
          className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} aria-hidden="true" />
          <span>{busy ? "Analyzing..." : "Analyze Keywords & Gaps"}</span>
        </button>
      </div>

      {error ? (
        <div role="alert" className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      {notice ? (
        <div className="flex items-start gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
          <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{notice}</span>
        </div>
      ) : null}

      {!gscConnected && opportunities.length === 0 ? (
        <EmptyState
          icon={Search}
          title="Connect Google Search Console to analyze real search demand"
          description="Keyword Intelligence uses your real synced Search Console queries and crawled pages. You can still run service-pillar gap analysis once a crawl completes, or connect Search Console first."
          action={
            <div className="flex flex-wrap justify-center gap-3">
              <Link
                href="/integrations"
                className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
              >
                <span>Open Google Integrations</span>
              </Link>
              <Link
                href="/technical-audit"
                className="inline-flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                <span>Run Site Crawl</span>
              </Link>
            </div>
          }
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <StatCard label="Total Opportunities" value={summary?.total ?? opportunities.length} helper="Scored from real telemetry + pillar gaps" />
            <StatCard label="Low-CTR Queries" value={byType.low_ctr || 0} helper="High impressions, below-band CTR" />
            <StatCard label="Trending / Declining" value={(byType.growing_impressions || 0) + (byType.declining_clicks || 0)} helper={`${byType.growing_impressions || 0} growing, ${byType.declining_clicks || 0} declining`} />
            <StatCard label="Cannibalization / Gaps" value={(byType.cannibalization || 0) + (byType.service_content_gap || 0)} helper={`${byType.cannibalization || 0} splits, ${byType.service_content_gap || 0} pillar gaps`} />
          </MotionSection>

          <MotionSection delay={0.05} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <h2 className="text-base font-semibold text-slate-950">Keyword &amp; Topic Opportunities</h2>
              <div className="flex flex-wrap gap-2">
                <select
                  aria-label="Filter service category"
                  value={pillarFilter}
                  onChange={(e) => handleFilter(e.target.value, typeFilter)}
                  className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs text-slate-700"
                >
                  <option value="">All service categories</option>
                  {pillars.map((p) => (
                    <option key={p.id} value={String(p.id)}>
                      {p.name}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="Filter opportunity type"
                  value={typeFilter}
                  onChange={(e) => handleFilter(pillarFilter, e.target.value)}
                  className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs text-slate-700"
                >
                  <option value="">All opportunity types</option>
                  <option value="low_ctr">Low CTR</option>
                  <option value="striking_distance">Striking Distance (Pos 4–20)</option>
                  <option value="growing_impressions">Growing Impressions</option>
                  <option value="declining_clicks">Declining Clicks</option>
                  <option value="cannibalization">Cannibalization</option>
                  <option value="unexpected_page_match">Unexpected Landing Page</option>
                  <option value="missing_dedicated_page">Missing Dedicated Page</option>
                  <option value="missing_internal_link">Missing Internal Link</option>
                  <option value="long_tail">Long-Tail / Question</option>
                  <option value="service_content_gap">Service Content Gap</option>
                </select>
              </div>
            </div>

            {opportunities.length === 0 ? (
              <p className="mt-4 text-sm text-slate-500">No keyword opportunities match these filters yet.</p>
            ) : (
              <ul className="mt-4 divide-y divide-slate-100">
                {opportunities.map((o) => (
                  <li key={o.id} className="space-y-1 py-3.5 text-sm">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusPill tone="info">{o.opportunity_type}</StatusPill>
                        <StatusPill tone={o.is_estimate ? "warning" : "success"}>
                          {o.is_estimate ? "Heuristic Estimate" : "GSC Observed"}
                        </StatusPill>
                        {o.service_pillar_name ? <span className="text-xs font-medium text-slate-600">{o.service_pillar_name}</span> : null}
                        <span className="text-xs text-slate-500">Intent: {o.search_intent}</span>
                      </div>
                      <span className="text-sm font-semibold text-slate-900 tabular-nums">
                        Score {Number(o.opportunity_score).toFixed(1)} ({Math.round(o.confidence * 100)}% conf.)
                      </span>
                    </div>
                    <p className="font-medium text-slate-900">{o.query_text}</p>
                    {o.associated_page_url ? <p className="truncate font-mono text-xs text-blue-700">{o.associated_page_url}</p> : null}
                    <p className="text-xs text-slate-600">
                      Clicks: <strong className="tabular-nums">{o.clicks}</strong> · Impressions:{" "}
                      <strong className="tabular-nums">{o.impressions}</strong> · CTR:{" "}
                      <strong className="tabular-nums">{(o.ctr * 100).toFixed(2)}%</strong> · Pos:{" "}
                      <strong className="tabular-nums">{o.avg_position.toFixed(1)}</strong>
                    </p>
                    <p className="text-xs text-slate-600">{o.evidence}</p>
                    <p className="text-xs text-slate-800">
                      <span className="font-medium">Action:</span> {o.recommended_action}
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </MotionSection>

          {associations.length > 0 ? (
            <MotionSection delay={0.1} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
              <h2 className="text-base font-semibold text-slate-950">Landing-Page Query Associations</h2>
              <div className="mt-3 overflow-x-auto">
                <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
                  <thead>
                    <tr className="font-semibold text-slate-500 uppercase">
                      <th className="py-2 pr-3">Query</th>
                      <th className="py-2 pr-3">Landing URL</th>
                      <th className="py-2 pr-3 text-right">Share</th>
                      <th className="py-2 pr-3 text-right">Impressions</th>
                      <th className="py-2 pr-3 text-right">Pos</th>
                      <th className="py-2">On-Page Match</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {associations.map((a) => (
                      <tr key={a.id}>
                        <td className="py-2 pr-3 font-medium text-slate-900">{a.query_text}</td>
                        <td className="max-w-[240px] truncate py-2 pr-3 font-mono text-slate-600">{a.page_url}</td>
                        <td className="py-2 pr-3 text-right tabular-nums">{Math.round(a.impression_share * 100)}%</td>
                        <td className="py-2 pr-3 text-right tabular-nums">{a.impressions}</td>
                        <td className="py-2 pr-3 text-right tabular-nums">{a.avg_position.toFixed(1)}</td>
                        <td className="py-2 text-slate-600">
                          {a.in_title ? "Title ✓" : "Title —"} / {a.in_h1 ? "H1 ✓" : "H1 —"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </MotionSection>
          ) : null}
        </>
      )}
    </div>
  );
}
