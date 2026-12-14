"use client";

import { useState } from "react";
import Link from "next/link";
import { AlertCircle, CheckCircle2, Globe, RefreshCw, Search, Send } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";
import { StatusPill } from "@/components/StatusPill";

export function SearchConsoleClient({
  siteID = 0,
  connected = false,
  initialReport = null,
  initialSitemaps = [],
  initialInspections = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [report, setReport] = useState(initialReport);
  const [sitemaps, setSitemaps] = useState(initialSitemaps);
  const [inspections, setInspections] = useState(initialInspections);
  const [days, setDays] = useState(28);
  const [tab, setTab] = useState("queries");
  const [sitemapURL, setSitemapURL] = useState("https://macwelltechnologies.com/sitemap.xml");
  const [inspectURL, setInspectURL] = useState("https://macwelltechnologies.com/");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");

  const canEdit = userRole === "admin" || userRole === "editor";
  const totals = report?.totals || { clicks: 0, impressions: 0, ctr: 0, avg_position: 0 };
  const rowsByTab = report ? report[tab] || [] : [];
  const hasData = totals.impressions > 0 || totals.clicks > 0 || (report?.queries?.length || 0) > 0;

  async function reloadData(nextDays = days) {
    if (!siteID) return;
    const [an, sm, ins] = await Promise.all([
      apiRequest(`/api/v1/gsc/analytics?site_id=${siteID}&days=${nextDays}`),
      apiRequest(`/api/v1/gsc/sitemaps?site_id=${siteID}`),
      apiRequest(`/api/v1/gsc/inspections?site_id=${siteID}`),
    ]);
    setReport(an?.report || null);
    setSitemaps(sm?.sitemaps || []);
    setInspections(ins?.inspections || []);
  }

  async function handleSync() {
    setError("");
    setNotice("");
    setBusy("sync");
    try {
      const res = await apiRequest("/api/v1/gsc/sync", { method: "POST", body: { site_id: siteID } });
      await reloadData(days);
      setNotice(`Synced ${res?.sync?.rows_synced ?? 0} rows (${res?.sync?.start_date} to ${res?.sync?.end_date}).`);
    } catch (err) {
      setError(err?.message || "Search Console sync failed.");
    } finally {
      setBusy("");
    }
  }

  async function handleDaysChange(nextDays) {
    setDays(nextDays);
    setError("");
    try {
      const an = await apiRequest(`/api/v1/gsc/analytics?site_id=${siteID}&days=${nextDays}`);
      setReport(an?.report || null);
    } catch (err) {
      setError(err?.message || "Failed to load Search Analytics window.");
    }
  }

  async function handleSubmitSitemap(e) {
    e.preventDefault();
    setError("");
    setNotice("");
    setBusy("sitemap");
    try {
      await apiRequest("/api/v1/gsc/sitemaps/submit", {
        method: "POST",
        body: { site_id: siteID, feed_path: sitemapURL.trim() },
      });
      await reloadData(days);
      setNotice(`Submitted sitemap ${sitemapURL.trim()} to Google Search Console.`);
    } catch (err) {
      setError(err?.message || "Sitemap submission failed.");
    } finally {
      setBusy("");
    }
  }

  async function handleInspect(e) {
    e.preventDefault();
    setError("");
    setNotice("");
    setBusy("inspect");
    try {
      const res = await apiRequest("/api/v1/gsc/inspect", {
        method: "POST",
        body: { site_id: siteID, url: inspectURL.trim() },
      });
      await reloadData(days);
      setNotice(`Inspected ${res?.inspection?.inspected_url} — Verdict: ${res?.inspection?.verdict || "UNKNOWN"}`);
    } catch (err) {
      setError(err?.message || "URL Inspection failed.");
    } finally {
      setBusy("");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Google Search Console</h1>
          <p className="mt-1 text-sm text-slate-600">
            Incremental Search Analytics, sitemap monitoring, and URL Inspection verdicts.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {[7, 28, 90].map((d) => (
            <button
              key={d}
              type="button"
              onClick={() => handleDaysChange(d)}
              className={`rounded-lg border px-3 py-1.5 text-xs font-medium ${
                days === d ? "border-blue-600 bg-blue-600 text-white" : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
              }`}
            >
              {d}d
            </button>
          ))}
          <button
            type="button"
            disabled={!canEdit || !connected || !siteID || busy !== ""}
            onClick={handleSync}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy === "sync" ? "animate-spin" : ""}`} aria-hidden="true" />
            <span>{busy === "sync" ? "Syncing..." : "Sync GSC"}</span>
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
        <div role="status" className="flex items-start gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
          <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{notice}</span>
        </div>
      ) : null}

      {!connected ? (
        <EmptyState
          icon={Globe}
          title="Google Search Console is not connected"
          description="Authorize Google Search Console under Integrations and select your verified macwelltechnologies.com property to sync real query, page, sitemap, and URL Inspection data."
          action={
            <Link
              href="/integrations"
              className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              <span>Go to Integrations</span>
            </Link>
          }
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label={`Clicks (${days}d)`} value={totals.clicks.toLocaleString()} />
            <StatCard label={`Impressions (${days}d)`} value={totals.impressions.toLocaleString()} />
            <StatCard label="Average CTR" value={`${(totals.ctr * 100).toFixed(2)}%`} />
            <StatCard label="Average Position" value={totals.avg_position ? totals.avg_position.toFixed(1) : "—"} />
          </MotionSection>

          <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
            <div className="flex flex-wrap items-center gap-2 border-b border-slate-100 pb-3">
              {[
                ["queries", "Queries"],
                ["pages", "Pages"],
                ["countries", "Countries"],
                ["devices", "Devices"],
              ].map(([key, label]) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => setTab(key)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-medium ${
                    tab === key ? "bg-blue-50 text-blue-700" : "text-slate-600 hover:bg-slate-50"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>

            {!hasData ? (
              <div className="py-8">
                <EmptyState
                  icon={Search}
                  title="No Search Analytics synced yet"
                  description="Run Sync GSC above to download incremental performance rows from Google Search Console."
                />
              </div>
            ) : (
              <div className="mt-4 overflow-x-auto">
                <table className="min-w-full divide-y divide-slate-200 text-left text-sm">
                  <thead>
                    <tr className="text-xs font-semibold text-slate-500 uppercase">
                      <th className="py-2 pr-4 capitalize">{tab}</th>
                      <th className="py-2 pr-4 text-right">Clicks</th>
                      <th className="py-2 pr-4 text-right">Impressions</th>
                      <th className="py-2 pr-4 text-right">CTR</th>
                      <th className="py-2 text-right">Position</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {rowsByTab.map((row) => (
                      <tr key={row.key}>
                        <td className="max-w-md truncate py-2.5 pr-4 font-medium text-slate-800">{row.key}</td>
                        <td className="py-2.5 pr-4 text-right tabular-nums">{row.clicks}</td>
                        <td className="py-2.5 pr-4 text-right tabular-nums">{row.impressions}</td>
                        <td className="py-2.5 pr-4 text-right tabular-nums">{(row.ctr * 100).toFixed(2)}%</td>
                        <td className="py-2.5 text-right tabular-nums">{row.avg_position.toFixed(1)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </MotionSection>

          <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
              <h2 className="text-base font-semibold text-slate-950">Sitemaps</h2>
              <form onSubmit={handleSubmitSitemap} className="mt-3 flex gap-2">
                <input
                  type="url"
                  required
                  disabled={!canEdit || busy !== ""}
                  value={sitemapURL}
                  onChange={(e) => setSitemapURL(e.target.value)}
                  className="min-w-0 flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
                />
                <button
                  type="submit"
                  disabled={!canEdit || busy !== ""}
                  className="inline-flex items-center gap-1 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
                >
                  <Send className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>Submit</span>
                </button>
              </form>
              <ul className="mt-4 divide-y divide-slate-100 text-xs">
                {sitemaps.length === 0 ? (
                  <li className="py-3 text-slate-500">No sitemaps synced yet.</li>
                ) : (
                  sitemaps.map((sm) => (
                    <li key={sm.id} className="flex items-center justify-between gap-2 py-2.5">
                      <span className="truncate font-mono text-slate-800">{sm.feed_path}</span>
                      <div className="flex items-center gap-1.5">
                        <StatusPill tone={sm.errors_count > 0 ? "danger" : "success"}>
                          {sm.errors_count} err / {sm.warnings_count} warn
                        </StatusPill>
                      </div>
                    </li>
                  ))
                )}
              </ul>
            </section>

            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
              <h2 className="text-base font-semibold text-slate-950">URL Inspection (Indexed Status)</h2>
              <form onSubmit={handleInspect} className="mt-3 flex gap-2">
                <input
                  type="url"
                  required
                  disabled={!canEdit || busy !== ""}
                  value={inspectURL}
                  onChange={(e) => setInspectURL(e.target.value)}
                  className="min-w-0 flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
                />
                <button
                  type="submit"
                  disabled={!canEdit || busy !== ""}
                  className="inline-flex items-center gap-1 rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                >
                  <Search className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{busy === "inspect" ? "Checking..." : "Inspect"}</span>
                </button>
              </form>
              <ul className="mt-4 divide-y divide-slate-100 text-xs">
                {inspections.length === 0 ? (
                  <li className="py-3 text-slate-500">No URL inspections recorded yet.</li>
                ) : (
                  inspections.map((ins) => (
                    <li key={ins.id} className="space-y-1 py-2.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate font-medium text-slate-800">{ins.inspected_url}</span>
                        <StatusPill tone={ins.verdict === "PASS" ? "success" : "warning"}>{ins.verdict || "UNKNOWN"}</StatusPill>
                      </div>
                      <p className="text-[11px] text-slate-500">
                        {ins.coverage_state || "—"} · Robots: {ins.robots_txt_state || "—"}
                      </p>
                    </li>
                  ))
                )}
              </ul>
            </section>
          </div>
        </>
      )}
    </div>
  );
}
