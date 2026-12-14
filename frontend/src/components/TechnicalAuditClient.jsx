"use client";

import { useState } from "react";
import Link from "next/link";
import { AlertCircle, CheckCircle2, Play, RefreshCw, Square, Wrench } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";
import { StatusPill } from "@/components/StatusPill";

function sevTone(sev) {
  if (sev === "critical" || sev === "high") return "danger";
  if (sev === "medium") return "warning";
  if (sev === "low") return "info";
  return "neutral";
}

function lifeTone(life) {
  if (life === "resolved") return "success";
  if (life === "regressed" || life === "new") return "warning";
  return "neutral";
}

export function TechnicalAuditClient({
  siteID = 0,
  initialCrawls = [],
  initialAudit = null,
  initialFindings = [],
  initialFindingsTotal = 0,
  initialPages = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [crawls, setCrawls] = useState(initialCrawls);
  const [audit, setAudit] = useState(initialAudit);
  const [findings, setFindings] = useState(initialFindings);
  const [findingsTotal, setFindingsTotal] = useState(initialFindingsTotal);
  const [pages, setPages] = useState(initialPages);
  const [maxPages, setMaxPages] = useState(250);
  const [maxDepth, setMaxDepth] = useState(4);
  const [delayMS, setDelayMS] = useState(500);
  const [severityFilter, setSeverityFilter] = useState("");
  const [categoryFilter, setCategoryFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("open");
  const [urlSearch, setUrlSearch] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");

  const canEdit = userRole === "admin" || userRole === "editor";
  const latestCrawl = crawls[0] || null;
  const activeCrawl = crawls.find((c) => c.status === "queued" || c.status === "running");

  async function reloadAll(sev = severityFilter, cat = categoryFilter, st = statusFilter, search = urlSearch) {
    if (!siteID) return;
    const params = new URLSearchParams({ site_id: String(siteID), limit: "50" });
    if (sev) params.set("severity", sev);
    if (cat) params.set("category", cat);
    if (st) params.set("status", st);
    if (search.trim()) params.set("url", search.trim());

    const [cr, au, fi] = await Promise.all([
      apiRequest(`/api/v1/crawls?site_id=${siteID}&limit=15`),
      apiRequest(`/api/v1/seo/audits/latest?site_id=${siteID}`),
      apiRequest(`/api/v1/seo/findings?${params.toString()}`),
    ]);
    const nextCrawls = cr?.crawls || [];
    setCrawls(nextCrawls);
    setAudit(au?.audit || null);
    setFindings(fi?.findings || []);
    setFindingsTotal(fi?.total || 0);
    if (nextCrawls[0]?.id) {
      const pg = await apiRequest(`/api/v1/crawls/${nextCrawls[0].id}/pages?limit=50`);
      setPages(pg?.pages || []);
    }
  }

  async function handleStartCrawl(e) {
    e.preventDefault();
    if (!siteID) return;
    setBusy("crawl");
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/crawls", {
        method: "POST",
        body: {
          site_id: siteID,
          max_pages: Number(maxPages),
          max_depth: Number(maxDepth),
          delay_ms: Number(delayMS),
          concurrency: 2,
          respect_robots_txt: true,
        },
      });
      await reloadAll();
      setNotice(`Started safe crawl #${res?.crawl?.id}. Refresh in a few seconds as pages complete.`);
    } catch (err) {
      setError(err?.message || "Failed to start website crawl.");
    } finally {
      setBusy("");
    }
  }

  async function handleCancelCrawl(id) {
    setBusy("cancel");
    setError("");
    try {
      await apiRequest(`/api/v1/crawls/${id}/cancel`, { method: "POST" });
      await reloadAll();
      setNotice(`Cancellation requested for crawl #${id}.`);
    } catch (err) {
      setError(err?.message || "Failed to cancel crawl.");
    } finally {
      setBusy("");
    }
  }

  async function handleRunAudit() {
    if (!siteID) return;
    setBusy("audit");
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/seo/audit", { method: "POST", body: { site_id: siteID } });
      await reloadAll();
      setNotice(`Deterministic audit completed: score ${res?.audit?.health_score ?? 0}/100.`);
    } catch (err) {
      setError(err?.message || "Failed to run technical audit.");
    } finally {
      setBusy("");
    }
  }

  async function handleFindingStatus(id, nextStatus) {
    setError("");
    try {
      await apiRequest(`/api/v1/seo/findings/${id}`, { method: "PATCH", body: { status: nextStatus } });
      await reloadAll();
    } catch (err) {
      setError(err?.message || "Failed to update finding status.");
    }
  }

  async function handleFilterChange(nextSev, nextCat, nextStatus, nextSearch = urlSearch) {
    setSeverityFilter(nextSev);
    setCategoryFilter(nextCat);
    setStatusFilter(nextStatus);
    setError("");
    try {
      await reloadAll(nextSev, nextCat, nextStatus, nextSearch);
    } catch (err) {
      setError(err?.message || "Failed to filter findings.");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Technical SEO Audit</h1>
          <p className="mt-1 text-sm text-slate-600">
            Polite SSRF-protected crawl execution, deterministic SEO rule diagnostics, and finding lifecycle tracking.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => reloadAll()}
            disabled={busy !== ""}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          >
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Refresh</span>
          </button>
          {activeCrawl && canEdit ? (
            <button
              type="button"
              onClick={() => handleCancelCrawl(activeCrawl.id)}
              disabled={busy !== ""}
              className="inline-flex items-center gap-1.5 rounded-lg bg-rose-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-rose-700"
            >
              <Square className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Cancel Crawl #{activeCrawl.id}</span>
            </button>
          ) : null}
          <button
            type="button"
            disabled={!canEdit || !siteID || busy !== ""}
            onClick={handleRunAudit}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
          >
            <Wrench className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{busy === "audit" ? "Auditing..." : "Re-Run Audit"}</span>
          </button>
        </div>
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

      {/* Crawl Launch Form */}
      <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
        <h2 className="text-sm font-semibold text-slate-900">Start Polite Website Crawl</h2>
        <form onSubmit={handleStartCrawl} className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-4">
          <label className="text-xs font-medium text-slate-600">
            Max Pages (1–1000)
            <input
              type="number"
              min={1}
              max={1000}
              value={maxPages}
              onChange={(e) => setMaxPages(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-900"
            />
          </label>
          <label className="text-xs font-medium text-slate-600">
            Max Depth (1–8)
            <input
              type="number"
              min={1}
              max={8}
              value={maxDepth}
              onChange={(e) => setMaxDepth(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-900"
            />
          </label>
          <label className="text-xs font-medium text-slate-600">
            Request Delay (ms)
            <input
              type="number"
              min={100}
              max={10000}
              value={delayMS}
              onChange={(e) => setDelayMS(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-900"
            />
          </label>
          <div className="flex items-end">
            <button
              type="submit"
              disabled={!canEdit || !siteID || busy !== "" || Boolean(activeCrawl)}
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
            >
              <Play className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{busy === "crawl" ? "Starting..." : "Start Crawl"}</span>
            </button>
          </div>
        </form>
      </MotionSection>

      {crawls.length === 0 && !audit ? (
        <EmptyState
          icon={Wrench}
          title="No crawls executed yet"
          description="Register or verify macwelltechnologies.com in Settings, then launch a polite robots.txt-aware crawl above to inspect real HTTP status codes, canonicals, headings, image alt text, and JSON-LD."
          action={
            <Link
              href="/settings"
              className="inline-flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              <span>Check Site Settings</span>
            </Link>
          }
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-2 gap-4 lg:grid-cols-5">
            <StatCard
              label="Latest Crawl"
              value={latestCrawl ? latestCrawl.pages_crawled : 0}
              helper={latestCrawl ? `Status: ${latestCrawl.status}` : "None"}
              badge={<StatusPill tone={latestCrawl?.status === "completed" ? "success" : "info"}>{latestCrawl?.status || "idle"}</StatusPill>}
            />
            <StatCard label="Pages With Errors" value={latestCrawl ? latestCrawl.pages_failed : 0} helper="Network or non-200 issues" />
            <StatCard label="Critical Findings" value={audit ? audit.critical_count : 0} helper="Immediate indexing/5xx issues" />
            <StatCard label="High / Medium" value={audit ? Number(audit.high_count) + Number(audit.medium_count) : 0} helper={audit ? `${audit.high_count} high, ${audit.medium_count} medium` : "No audit"} />
            <StatCard label="Resolved Findings" value={audit ? audit.findings_resolved : 0} helper={audit ? `New: ${audit.findings_new}, Recurring: ${audit.findings_recurring}` : "Lifecycle history"} />
          </MotionSection>

          {/* Findings Explorer */}
          <MotionSection delay={0.05} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <h2 className="text-base font-semibold text-slate-950">Technical SEO Findings ({findingsTotal})</h2>
              <div className="flex flex-wrap items-center gap-2">
                <select
                  aria-label="Filter severity"
                  value={severityFilter}
                  onChange={(e) => handleFilterChange(e.target.value, categoryFilter, statusFilter)}
                  className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs text-slate-700"
                >
                  <option value="">All severities</option>
                  <option value="critical">Critical</option>
                  <option value="high">High</option>
                  <option value="medium">Medium</option>
                  <option value="low">Low</option>
                  <option value="info">Info</option>
                </select>
                <select
                  aria-label="Filter category"
                  value={categoryFilter}
                  onChange={(e) => handleFilterChange(severityFilter, e.target.value, statusFilter)}
                  className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs text-slate-700"
                >
                  <option value="">All categories</option>
                  <option value="indexing">Indexing</option>
                  <option value="metadata">Metadata</option>
                  <option value="content">Content</option>
                  <option value="images">Images</option>
                  <option value="structured_data">Structured Data</option>
                  <option value="performance">Performance</option>
                  <option value="mobile">Mobile</option>
                </select>
                <select
                  aria-label="Filter status"
                  value={statusFilter}
                  onChange={(e) => handleFilterChange(severityFilter, categoryFilter, e.target.value)}
                  className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs text-slate-700"
                >
                  <option value="open">Open</option>
                  <option value="resolved">Resolved</option>
                  <option value="ignored">Ignored</option>
                  <option value="">All statuses</option>
                </select>
                <input
                  type="search"
                  placeholder="Filter URL..."
                  value={urlSearch}
                  onChange={(e) => setUrlSearch(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") handleFilterChange(severityFilter, categoryFilter, statusFilter, urlSearch);
                  }}
                  className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs text-slate-700"
                />
              </div>
            </div>

            {findings.length === 0 ? (
              <p className="mt-4 text-sm text-slate-500">No findings match the active filters.</p>
            ) : (
              <ul className="mt-4 divide-y divide-slate-100">
                {findings.map((f) => (
                  <li key={f.id} className="space-y-1.5 py-3.5 text-sm">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusPill tone={sevTone(f.severity)}>{f.severity}</StatusPill>
                        <StatusPill tone={lifeTone(f.lifecycle_state)}>{f.lifecycle_state}</StatusPill>
                        <span className="font-mono text-xs text-slate-500">{f.rule_code}</span>
                        <span className="text-xs text-slate-500">{f.measurement_kind}</span>
                      </div>
                      {canEdit && f.status === "open" ? (
                        <div className="flex gap-2">
                          <button
                            type="button"
                            onClick={() => handleFindingStatus(f.id, "ignored")}
                            className="rounded border border-slate-200 px-2 py-0.5 text-xs text-slate-600 hover:bg-slate-50"
                          >
                            Ignore
                          </button>
                          <button
                            type="button"
                            onClick={() => handleFindingStatus(f.id, "resolved")}
                            className="rounded border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-xs text-emerald-700 hover:bg-emerald-100"
                          >
                            Mark Resolved
                          </button>
                        </div>
                      ) : null}
                    </div>
                    <p className="font-medium text-slate-900">{f.title}</p>
                    <p className="truncate font-mono text-xs text-blue-700">{f.affected_url}</p>
                    <p className="text-xs text-slate-600">
                      <span className="font-medium text-slate-700">Evidence:</span> {f.evidence}
                    </p>
                    {f.explanation ? (
                      <p className="text-xs text-slate-600">
                        <span className="font-medium text-slate-700">Why it matters:</span> {f.explanation}
                      </p>
                    ) : null}
                    <p className="text-xs text-slate-700">
                      <span className="font-medium text-slate-900">Fix:</span> {f.recommendation}
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </MotionSection>

          {/* Crawl History & Crawled Pages */}
          <MotionSection delay={0.1} className="grid grid-cols-1 gap-6 lg:grid-cols-2">
            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
              <h2 className="text-base font-semibold text-slate-950">Crawl History</h2>
              <div className="mt-3 overflow-x-auto">
                <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
                  <thead>
                    <tr className="font-semibold text-slate-500 uppercase">
                      <th className="py-2 pr-3">ID</th>
                      <th className="py-2 pr-3">Status</th>
                      <th className="py-2 pr-3 text-right">Crawled</th>
                      <th className="py-2 pr-3 text-right">Issues</th>
                      <th className="py-2">Started</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {crawls.map((c) => (
                      <tr key={c.id}>
                        <td className="py-2 pr-3 font-mono">#{c.id}</td>
                        <td className="py-2 pr-3">{c.status}</td>
                        <td className="py-2 pr-3 text-right tabular-nums">{c.pages_crawled}</td>
                        <td className="py-2 pr-3 text-right tabular-nums">{c.issues_found}</td>
                        <td className="py-2 text-slate-500">{new Date(c.created_at).toLocaleString()}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>

            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
              <h2 className="text-base font-semibold text-slate-950">Latest Crawled URLs ({pages.length})</h2>
              <div className="mt-3 overflow-x-auto">
                <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
                  <thead>
                    <tr className="font-semibold text-slate-500 uppercase">
                      <th className="py-2 pr-3">URL</th>
                      <th className="py-2 pr-3 text-right">HTTP</th>
                      <th className="py-2 pr-3 text-right">TTFB</th>
                      <th className="py-2 text-right">Words</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {pages.map((p) => (
                      <tr key={p.id}>
                        <td className="max-w-[240px] truncate py-2 pr-3 font-mono text-slate-800" title={p.url}>
                          {p.url}
                        </td>
                        <td className="py-2 pr-3 text-right tabular-nums">{p.status_code}</td>
                        <td className="py-2 pr-3 text-right tabular-nums">{p.ttfb_ms} ms</td>
                        <td className="py-2 text-right tabular-nums">{p.word_count}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          </MotionSection>
        </>
      )}
    </div>
  );
}
