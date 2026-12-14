"use client";

import { useState } from "react";
import { AlertTriangle, RefreshCw } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { StatusPill } from "@/components/StatusPill";

function fmtIST(iso) {
  if (!iso) return "—";
  try {
    return new Date(iso).toLocaleString("en-IN", { timeZone: "Asia/Kolkata", hour12: false }) + " IST";
  } catch {
    return iso;
  }
}

export function AgentActivityClient({ siteID, initialDecisions = [], initialExecutions = [], initialError = "" }) {
  const [decisions, setDecisions] = useState(initialDecisions);
  const [executions, setExecutions] = useState(initialExecutions);
  const [error, setError] = useState(initialError);
  const [busy, setBusy] = useState(false);

  async function refresh() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    try {
      const [dRes, eRes] = await Promise.all([
        apiRequest(`/api/v1/agent/decisions?site_id=${siteID}`),
        apiRequest(`/api/v1/agent/schedules/executions?site_id=${siteID}`),
      ]);
      setDecisions(dRes?.decisions || []);
      setExecutions(eRes?.executions || []);
    } catch (err) {
      setError(err?.message || "Failed to refresh agent activity.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Agent Activity & Audit History</h1>
          <p className="mt-1 text-sm text-slate-600">
            Chronological log of agent decisions, policy checks, and scheduled execution outcomes.
          </p>
        </div>
        <button
          type="button"
          disabled={busy || !siteID}
          onClick={refresh}
          className="inline-flex items-center gap-1.5 self-start rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} aria-hidden="true" />
          <span>Refresh</span>
        </button>
      </div>

      {error ? (
        <div role="alert" className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      {decisions.length === 0 && executions.length === 0 ? (
        <EmptyState
          title="No autonomous agent decisions recorded yet"
          description="Once scheduled monitoring, planning, or approval checks run, full decision rationales and job outcomes appear here."
        />
      ) : (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <section className="space-y-3">
            <h2 className="text-sm font-semibold text-slate-900">Decision Audit Trail</h2>
            {decisions.length === 0 ? (
              <p className="text-xs text-slate-500">No policy or execution decisions logged yet.</p>
            ) : (
              decisions.map((d) => (
                <div key={d.id} className="rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-2xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <StatusPill tone={d.outcome === "completed" || d.outcome === "approved" ? "success" : d.outcome === "failed" || d.outcome === "rejected" ? "danger" : "neutral"}>
                        {d.decision_type}: {d.outcome}
                      </StatusPill>
                      <span className="text-[11px] text-slate-400">{d.actor_type}</span>
                    </div>
                    <span className="text-[11px] text-slate-400">{fmtIST(d.created_at)}</span>
                  </div>
                  <p className="mt-2 text-slate-700">{d.rationale}</p>
                  <p className="mt-1 font-mono text-[11px] text-slate-400">Policy rule: {d.policy_rule}</p>
                </div>
              ))
            )}
          </section>

          <section className="space-y-3">
            <h2 className="text-sm font-semibold text-slate-900">Scheduled Job Executions</h2>
            {executions.length === 0 ? (
              <p className="text-xs text-slate-500">No scheduled executions recorded yet.</p>
            ) : (
              executions.map((ex) => (
                <div key={ex.id} className="rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-2xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="font-mono font-medium text-slate-900">{ex.job_key}</span>
                      <StatusPill tone={ex.status === "succeeded" ? "success" : ex.status === "failed" ? "danger" : "warning"}>
                        {ex.status}
                      </StatusPill>
                      <span className="text-[11px] text-slate-400">{ex.trigger_type}</span>
                    </div>
                    <span className="text-[11px] text-slate-400">{fmtIST(ex.started_at)}</span>
                  </div>
                  <p className="mt-2 text-slate-600">{ex.notes || ex.error_message || "Completed"}</p>
                </div>
              ))
            )}
          </section>
        </div>
      )}
    </div>
  );
}
