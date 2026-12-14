"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, FileText, Plus } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { InlineCardSkeleton } from "@/components/PageSkeleton";
import { StatusPill } from "@/components/StatusPill";

function parseReportPayload(raw) {
  try {
    return JSON.parse(raw || "{}");
  } catch {
    return {};
  }
}

export function ReportsClient({ siteID = 0, initialReports = [], initialError = "", userRole = "viewer" }) {
  const [reports, setReports] = useState(initialReports);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const canEdit = userRole === "admin" || userRole === "editor";

  async function generateReport(periodType) {
    if (!siteID || !canEdit) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/reports/generate", {
        method: "POST",
        body: { site_id: siteID, period_type: periodType },
      });
      const res = await apiRequest(`/api/v1/reports?site_id=${siteID}`);
      setReports(res?.reports || []);
      setNotice(`Generated verified ${periodType} SEO performance snapshot cleanly.`);
    } catch (err) {
      setError(err?.message || "Failed to generate SEO report.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">Monthly &amp; Weekly SEO Reports</h1>
          <p className="mt-1 text-sm text-slate-600">
            Generate verifiable SEO snapshots combining real Search Console traffic, crawl health, keyword gaps, and deployed updates.
          </p>
        </div>
        {canEdit && siteID ? (
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => generateReport("weekly")}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-800 hover:bg-slate-50 disabled:opacity-50"
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Generate Weekly</span>
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => generateReport("monthly")}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[#2F5BFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#2448D8] disabled:opacity-50"
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Generate Monthly</span>
            </button>
          </div>
        ) : null}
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

      {busy && reports.length === 0 ? (
        <InlineCardSkeleton rows={3} />
      ) : reports.length === 0 ? (
        <EmptyState
          icon={FileText}
          title="No SEO performance reports generated yet"
          description="Click Generate Weekly or Generate Monthly above to compile a factual report from live database telemetry."
        />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {reports.map((rep) => {
            const data = parseReportPayload(rep.report_json);
            return (
              <section key={rep.id} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-4">
                <div className="flex items-center justify-between">
                  <div>
                    <h2 className="text-sm font-semibold text-[#0B1220] capitalize">{rep.period_type} SEO Report</h2>
                    <p className="text-xs text-slate-500">
                      {String(rep.period_start).slice(0, 10)} → {String(rep.period_end).slice(0, 10)}
                    </p>
                  </div>
                  <StatusPill tone="info">Verified Snapshot</StatusPill>
                </div>
                <dl className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-3">
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <dt className="text-slate-500">GSC Clicks</dt>
                    <dd className="mt-1 text-base font-bold text-[#0B1220] tabular-nums">{data.gsc_clicks ?? 0}</dd>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <dt className="text-slate-500">Impressions</dt>
                    <dd className="mt-1 text-base font-bold text-[#0B1220] tabular-nums">{data.gsc_impressions ?? 0}</dd>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <dt className="text-slate-500">Open Issues</dt>
                    <dd className="mt-1 text-base font-bold text-[#0B1220] tabular-nums">{data.open_technical_issues ?? 0}</dd>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <dt className="text-slate-500">Keywords Tracked</dt>
                    <dd className="mt-1 text-base font-bold text-[#0B1220] tabular-nums">{data.keyword_opportunities ?? 0}</dd>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <dt className="text-slate-500">Competitors</dt>
                    <dd className="mt-1 text-base font-bold text-[#0B1220] tabular-nums">{data.competitors_tracked ?? 0}</dd>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <dt className="text-slate-500">Site PR Changes</dt>
                    <dd className="mt-1 text-base font-bold text-[#0B1220] tabular-nums">{data.github_changes_total ?? 0}</dd>
                  </div>
                </dl>
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}
