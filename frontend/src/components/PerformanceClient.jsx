"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, Gauge, Play, Settings2 } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatusPill } from "@/components/StatusPill";

function parseAuditItems(rawJSON) {
  if (!rawJSON) return [];
  try {
    const parsed = JSON.parse(rawJSON);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function StrategyPanel({ title, audit }) {
  if (!audit) {
    return (
      <div className="rounded-xl border border-dashed border-slate-300 bg-white p-5 text-sm text-slate-500">
        No {title} PageSpeed Insights v5 audit saved yet.
      </div>
    );
  }
  const opportunities = parseAuditItems(audit.opportunities_json);

  return (
    <div className="space-y-4 rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-base font-semibold text-slate-950">{title} Audit</h3>
          <p className="truncate font-mono text-xs text-slate-500">{audit.page_url}</p>
        </div>
        <StatusPill tone="info">Lighthouse Lab Snapshot</StatusPill>
      </div>

      {/* Category Scores */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {[
          { label: "Performance", val: audit.performance_score },
          { label: "Accessibility", val: audit.accessibility_score },
          { label: "Best Practices", val: audit.best_practices_score },
          { label: "SEO", val: audit.seo_score },
        ].map((cat) => (
          <div key={cat.label} className="rounded-lg border border-slate-100 bg-slate-50 p-3 text-center">
            <p className="text-[11px] font-medium text-slate-500 uppercase">{cat.label}</p>
            <p className="mt-1 text-xl font-bold text-slate-900 tabular-nums">{cat.val != null ? cat.val : "—"}</p>
          </div>
        ))}
      </div>

      {/* Lab vs Field Explicit Separation */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="rounded-lg border border-blue-100 bg-blue-50/40 p-3.5 text-xs">
          <p className="font-semibold text-slate-900">Lighthouse Lab Measurements (Diagnostic)</p>
          <dl className="mt-2 space-y-1 text-slate-700">
            <div className="flex justify-between">
              <dt>Lab LCP:</dt>
              <dd className="font-mono">{audit.lab_lcp_ms != null ? `${audit.lab_lcp_ms} ms` : "—"}</dd>
            </div>
            <div className="flex justify-between">
              <dt>Lab CLS:</dt>
              <dd className="font-mono">{audit.lab_cls != null ? audit.lab_cls.toFixed(3) : "—"}</dd>
            </div>
            <div className="flex justify-between">
              <dt>Lab FCP:</dt>
              <dd className="font-mono">{audit.lab_fcp_ms != null ? `${audit.lab_fcp_ms} ms` : "—"}</dd>
            </div>
            <div className="flex justify-between">
              <dt>Speed Index:</dt>
              <dd className="font-mono">{audit.lab_speed_index_ms != null ? `${audit.lab_speed_index_ms} ms` : "—"}</dd>
            </div>
            <div className="flex justify-between">
              <dt>Total Blocking Time:</dt>
              <dd className="font-mono">{audit.lab_tbt_ms != null ? `${audit.lab_tbt_ms} ms` : "—"}</dd>
            </div>
            <div className="flex justify-between">
              <dt>Server TTFB (Lab):</dt>
              <dd className="font-mono">{audit.lab_ttfb_ms != null ? `${audit.lab_ttfb_ms} ms` : "—"}</dd>
            </div>
          </dl>
        </div>

        <div className="rounded-lg border border-slate-200 bg-slate-50 p-3.5 text-xs">
          <p className="font-semibold text-slate-900">CrUX Real-User Field Data</p>
          {!audit.field_available ? (
            <p className="mt-2 text-slate-600">
              Unavailable: Chrome User Experience Report field telemetry was not returned for this URL (insufficient public CrUX traffic sample). Real-user Core Web Vitals are not estimated from lab numbers.
            </p>
          ) : (
            <dl className="mt-2 space-y-1 text-slate-700">
              <div className="flex justify-between">
                <dt>CrUX Rating:</dt>
                <dd className="font-semibold">{audit.field_category || "Available"}</dd>
              </div>
              <div className="flex justify-between">
                <dt>Field LCP (p75):</dt>
                <dd className="font-mono">{audit.field_lcp_ms != null ? `${audit.field_lcp_ms} ms` : "Unavailable"}</dd>
              </div>
              <div className="flex justify-between">
                <dt>Field INP (p75):</dt>
                <dd className="font-mono">{audit.field_inp_ms != null ? `${audit.field_inp_ms} ms` : "Unavailable"}</dd>
              </div>
              <div className="flex justify-between">
                <dt>Field CLS (p75):</dt>
                <dd className="font-mono">{audit.field_cls != null ? audit.field_cls.toFixed(2) : "Unavailable"}</dd>
              </div>
              <div className="flex justify-between">
                <dt>Field TTFB (p75):</dt>
                <dd className="font-mono">{audit.field_ttfb_ms != null ? `${audit.field_ttfb_ms} ms` : "Unavailable"}</dd>
              </div>
            </dl>
          )}
        </div>
      </div>

      {opportunities.length > 0 ? (
        <div>
          <p className="text-xs font-semibold text-slate-700 uppercase">Top Lighthouse Opportunities</p>
          <ul className="mt-2 space-y-1.5 text-xs">
            {opportunities.slice(0, 5).map((opp) => (
              <li key={opp.id} className="flex items-center justify-between rounded border border-slate-100 px-3 py-1.5">
                <span className="text-slate-800">{opp.title}</span>
                <span className="font-mono text-slate-500">{opp.display_value || `${opp.savings_ms || 0} ms`}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <p className="text-[11px] text-slate-500">
        Measured {new Date(audit.audited_at).toLocaleString()}. Note: Lighthouse performance scores are diagnostic lab measurements, not a direct Google Search ranking signal.
      </p>
    </div>
  );
}

export function PerformanceClient({
  siteID = 0,
  targetURL = "https://macwelltechnologies.com/",
  psiConfigured = false,
  initialAudits = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [audits, setAudits] = useState(initialAudits);
  const [auditURL, setAuditURL] = useState(targetURL);
  const [strategy, setStrategy] = useState("both");
  const [forceRefresh, setForceRefresh] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");

  const canEdit = userRole === "admin" || userRole === "editor";
  const latestMobile = audits.find((a) => a.strategy === "mobile" && a.status === "completed") || null;
  const latestDesktop = audits.find((a) => a.strategy === "desktop" && a.status === "completed") || null;

  async function handleRunPSI(e) {
    e.preventDefault();
    if (!siteID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/pagespeed/audit", {
        method: "POST",
        timeoutMs: 65000,
        body: { site_id: siteID, url: auditURL.trim(), strategy, force: forceRefresh },
      });
      const listRes = await apiRequest(`/api/v1/pagespeed/audits?site_id=${siteID}&limit=30`);
      setAudits(listRes?.audits || []);
      const count = res?.results?.length || 0;
      const cached = res?.results?.some((r) => r.from_cache);
      setNotice(`Completed ${count} PageSpeed Insights v5 audit(s)${cached ? " (served cached snapshot within TTL)" : ""}.`);
    } catch (err) {
      setError(err?.message || "PageSpeed Insights v5 audit failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-950">Page Performance (PageSpeed Insights v5)</h1>
        <p className="mt-1 text-sm text-slate-600">
          Mobile &amp; Desktop Core Web Vitals telemetry with strict separation between CrUX real-user field data and Lighthouse lab measurements.
        </p>
      </div>

      {!psiConfigured ? (
        <MotionSection className="rounded-xl border border-amber-200 bg-amber-50 p-5 text-sm text-amber-900">
          <div className="flex items-start gap-3">
            <Settings2 className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
            <div>
              <h2 className="font-semibold">PageSpeed Insights API Key Setup Required</h2>
              <p className="mt-1 text-xs leading-relaxed text-amber-800">
                <code>GOOGLE_PSI_API_KEY</code> is not configured in the backend environment yet. Add a server-side Google PageSpeed Insights v5 API key in <code>.env</code> (kept strictly private on the backend) to enable on-demand mobile and desktop audits.
              </p>
            </div>
          </div>
        </MotionSection>
      ) : null}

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

      <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
        <form onSubmit={handleRunPSI} className="grid grid-cols-1 gap-3 sm:grid-cols-5">
          <label className="text-xs font-medium text-slate-600 sm:col-span-2">
            Site Page URL
            <input
              type="url"
              required
              value={auditURL}
              onChange={(e) => setAuditURL(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-900"
            />
          </label>
          <label className="text-xs font-medium text-slate-600">
            Strategy
            <select
              value={strategy}
              onChange={(e) => setStrategy(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-900"
            >
              <option value="both">Mobile + Desktop</option>
              <option value="mobile">Mobile only</option>
              <option value="desktop">Desktop only</option>
            </select>
          </label>
          <label className="flex items-center gap-2 pt-5 text-xs font-medium text-slate-700">
            <input
              type="checkbox"
              checked={forceRefresh}
              onChange={(e) => setForceRefresh(e.target.checked)}
              className="rounded border-slate-300"
            />
            <span>Bypass 6h cache</span>
          </label>
          <div className="flex items-end">
            <button
              type="submit"
              disabled={!canEdit || !psiConfigured || !siteID || busy}
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
            >
              <Play className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{busy ? "Auditing..." : "Run PSI Audit"}</span>
            </button>
          </div>
        </form>
      </MotionSection>

      {audits.length === 0 ? (
        <EmptyState
          icon={Gauge}
          title="No PageSpeed Insights audits recorded yet"
          description="Configure GOOGLE_PSI_API_KEY and run a mobile/desktop audit above to record verified Core Web Vitals field data (when CrUX is available) and Lighthouse lab diagnostics."
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-1 gap-6 lg:grid-cols-2">
            <StrategyPanel title="Mobile" audit={latestMobile} />
            <StrategyPanel title="Desktop" audit={latestDesktop} />
          </MotionSection>

          <MotionSection delay={0.1} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
            <h2 className="text-base font-semibold text-slate-950">Historical PSI v5 Audits ({audits.length})</h2>
            <div className="mt-3 overflow-x-auto">
              <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
                <thead>
                  <tr className="font-semibold text-slate-500 uppercase">
                    <th className="py-2 pr-3">Date</th>
                    <th className="py-2 pr-3">URL</th>
                    <th className="py-2 pr-3">Strategy</th>
                    <th className="py-2 pr-3 text-right">Perf (Lab)</th>
                    <th className="py-2 pr-3 text-right">LCP (Lab)</th>
                    <th className="py-2 pr-3 text-right">CLS (Lab)</th>
                    <th className="py-2">CrUX Field</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {audits.map((a) => (
                    <tr key={a.id}>
                      <td className="py-2 pr-3 text-slate-500">{new Date(a.audited_at).toLocaleString()}</td>
                      <td className="max-w-[200px] truncate py-2 pr-3 font-mono text-slate-800">{a.page_url}</td>
                      <td className="py-2 pr-3 uppercase">{a.strategy}</td>
                      <td className="py-2 pr-3 text-right tabular-nums">{a.performance_score != null ? a.performance_score : "—"}</td>
                      <td className="py-2 pr-3 text-right tabular-nums">{a.lab_lcp_ms != null ? `${a.lab_lcp_ms} ms` : "—"}</td>
                      <td className="py-2 pr-3 text-right tabular-nums">{a.lab_cls != null ? a.lab_cls.toFixed(3) : "—"}</td>
                      <td className="py-2">{a.field_available ? a.field_category || "Available" : "Unavailable"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </MotionSection>
        </>
      )}
    </div>
  );
}
