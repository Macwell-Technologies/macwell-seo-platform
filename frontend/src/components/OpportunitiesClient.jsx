"use client";

import { useState } from "react";
import Link from "next/link";
import { AlertCircle, CheckCircle2, RefreshCw, Sparkles } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatusPill } from "@/components/StatusPill";

function priorityTone(level) {
  if (level === "critical" || level === "high") return "danger";
  if (level === "medium") return "warning";
  if (level === "low") return "info";
  return "neutral";
}

function parseJSONList(raw) {
  if (!raw) return [];
  try {
    const v = JSON.parse(raw);
    return Array.isArray(v) ? v : [];
  } catch {
    return [];
  }
}

export function OpportunitiesClient({
  siteID = 0,
  initialOpportunities = [],
  initialTotal = 0,
  initialError = "",
  userRole = "viewer",
}) {
  const [opportunities, setOpportunities] = useState(initialOpportunities);
  const [total, setTotal] = useState(initialTotal);
  const [priorityFilter, setPriorityFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("open");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");

  const canEdit = userRole === "admin" || userRole === "editor";

  async function reload(nextPriority = priorityFilter, nextStatus = statusFilter) {
    if (!siteID) return;
    const params = new URLSearchParams({ site_id: String(siteID), limit: "60" });
    if (nextPriority) params.set("priority", nextPriority);
    if (nextStatus) params.set("status", nextStatus);
    const res = await apiRequest(`/api/v1/intelligence/opportunities?${params.toString()}`);
    setOpportunities(res?.opportunities || []);
    setTotal(res?.total || 0);
  }

  async function handleRefresh() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/intelligence/refresh", { method: "POST", body: { site_id: siteID } });
      await reload();
      setNotice(`Prioritized ${res?.summary?.opportunities_saved ?? 0} unified SEO opportunities across crawl, Search Console, and PageSpeed signals.`);
    } catch (err) {
      setError(err?.message || "Failed to refresh SEO opportunities.");
    } finally {
      setBusy(false);
    }
  }

  async function handleStatusUpdate(id, nextStatus) {
    setError("");
    try {
      await apiRequest(`/api/v1/intelligence/opportunities/${id}`, { method: "PATCH", body: { status: nextStatus } });
      await reload();
    } catch (err) {
      setError(err?.message || "Failed to update opportunity status.");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">SEO Opportunities</h1>
          <p className="mt-1 text-sm text-slate-600">
            Unified deterministic prioritization combining crawler issues, Search Console keyword demand, and PageSpeed Insights diagnostics ({total}).
          </p>
        </div>

        <button
          type="button"
          disabled={!canEdit || !siteID || busy}
          onClick={handleRefresh}
          className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} aria-hidden="true" />
          <span>{busy ? "Recomputing..." : "Recompute Priorities"}</span>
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

      <div className="flex flex-wrap gap-2">
        <select
          aria-label="Filter priority"
          value={priorityFilter}
          onChange={async (e) => {
            const v = e.target.value;
            setPriorityFilter(v);
            await reload(v, statusFilter);
          }}
          className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs text-slate-700"
        >
          <option value="">All priorities</option>
          <option value="critical">Critical</option>
          <option value="high">High</option>
          <option value="medium">Medium</option>
          <option value="low">Low</option>
        </select>
        <select
          aria-label="Filter workflow status"
          value={statusFilter}
          onChange={async (e) => {
            const v = e.target.value;
            setStatusFilter(v);
            await reload(priorityFilter, v);
          }}
          className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs text-slate-700"
        >
          <option value="open">Open</option>
          <option value="planned">Planned</option>
          <option value="in_progress">In Progress</option>
          <option value="completed">Completed</option>
          <option value="dismissed">Dismissed</option>
          <option value="">All statuses</option>
        </select>
      </div>

      {opportunities.length === 0 ? (
        <EmptyState
          icon={Sparkles}
          title="No prioritized SEO opportunities computed yet"
          description="Run a safe website crawl, keyword analysis, or PageSpeed Insights audit, then recompute priorities here without needing an AI provider."
          action={
            <Link
              href="/technical-audit"
              className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              <span>Run Technical SEO Crawl</span>
            </Link>
          }
        />
      ) : (
        <MotionSection className="space-y-4">
          {opportunities.map((o) => {
            const pages = parseJSONList(o.affected_pages_json);
            return (
              <article key={o.id} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <StatusPill tone={priorityTone(o.priority_level)}>{o.priority_level}</StatusPill>
                      <StatusPill tone="neutral">{o.category}</StatusPill>
                      <StatusPill tone={o.measurement_kind === "observed" ? "success" : "info"}>
                        {o.measurement_kind}
                      </StatusPill>
                      <span className="text-xs text-slate-500">Effort: {o.estimated_effort}</span>
                    </div>
                    <h2 className="text-base font-semibold text-slate-950">{o.title}</h2>
                  </div>

                  <div className="text-right">
                    <p className="text-lg font-bold text-slate-900 tabular-nums">{Number(o.priority_score).toFixed(1)}</p>
                    <p className="text-[11px] text-slate-500">Confidence {Math.round(o.confidence * 100)}%</p>
                  </div>
                </div>

                <p className="mt-2 text-xs text-slate-600">
                  <span className="font-semibold text-slate-700">Expected Impact:</span> {o.expected_benefit}
                </p>
                <p className="mt-1 text-xs text-slate-600">
                  <span className="font-semibold text-slate-700">Evidence:</span> {o.evidence}
                </p>
                {pages.length > 0 ? (
                  <p className="mt-1 truncate font-mono text-xs text-blue-700">
                    URLs: {pages.slice(0, 3).join(", ")}
                    {pages.length > 3 ? ` (+${pages.length - 3} more)` : ""}
                  </p>
                ) : null}
                <p className="mt-2 rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-800">
                  <span className="font-semibold">Recommended Next Step:</span> {o.recommended_action}
                </p>

                {canEdit ? (
                  <div className="mt-3 flex flex-wrap gap-2">
                    {["planned", "in_progress", "completed", "dismissed"].map((st) => (
                      <button
                        key={st}
                        type="button"
                        disabled={o.status === st}
                        onClick={() => handleStatusUpdate(o.id, st)}
                        className="rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-40"
                      >
                        Mark {st.replace("_", " ")}
                      </button>
                    ))}
                  </div>
                ) : null}
              </article>
            );
          })}
        </MotionSection>
      )}
    </div>
  );
}
