"use client";

import { useState } from "react";
import { AlertTriangle, Check, CheckCircle2, RefreshCw, X } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { StatusPill } from "@/components/StatusPill";

function approvalTone(st) {
  switch (st) {
    case "approved":
    case "consumed":
      return "success";
    case "rejected":
    case "expired":
      return "danger";
    default:
      return "warning";
  }
}

export function AgentApprovalsClient({ siteID, initialApprovals = [], initialError = "", userRole = "viewer" }) {
  const [approvals, setApprovals] = useState(initialApprovals);
  const [notes, setNotes] = useState({});
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busyID, setBusyID] = useState(0);

  const isAdmin = userRole === "admin";

  async function reload() {
    if (!siteID) return;
    try {
      const res = await apiRequest(`/api/v1/agent/approvals?site_id=${siteID}`);
      setApprovals(res?.approvals || []);
    } catch (err) {
      setError(err?.message || "Failed to refresh approvals.");
    }
  }

  async function decide(id, approved) {
    if (!isAdmin) return;
    setBusyID(id);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/api/v1/agent/approvals/${id}/decide`, {
        method: "POST",
        body: { approved, note: notes[id] || (approved ? "Approved by admin" : "Rejected by admin") },
      });
      setNotice(`Approval #${id} ${approved ? "approved" : "rejected"} cleanly.`);
      await reload();
    } catch (err) {
      setError(err?.message || "Failed to submit approval decision.");
    } finally {
      setBusyID(0);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Approval Center</h1>
          <p className="mt-1 text-sm text-slate-600">
            Explicit human-in-the-loop gate with evidence, proposed diff, rollback strategy, and single-use replay protection.
          </p>
        </div>
        <button
          type="button"
          onClick={reload}
          className="inline-flex items-center gap-1.5 self-start rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
        >
          <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Refresh</span>
        </button>
      </div>

      {error ? (
        <div role="alert" className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      {notice ? (
        <div className="flex items-start gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
          <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{notice}</span>
        </div>
      ) : null}

      {approvals.length === 0 ? (
        <EmptyState
          title="No approval requests waiting"
          description="Proposed changes blocked by risk policy or AUTO_PUBLISH_ENABLED=false appear here with diff previews and rollback plans."
        />
      ) : (
        <div className="space-y-4">
          {approvals.map((app) => (
            <section key={app.id} className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs text-slate-400">#{app.id} · Task #{app.task_id}</span>
                  <StatusPill tone={approvalTone(app.status)}>{app.status}</StatusPill>
                  <StatusPill tone={app.risk_level === "high" ? "danger" : "warning"}>risk: {app.risk_level}</StatusPill>
                  <span className="rounded bg-slate-100 px-2 py-0.5 text-[11px] text-slate-700">{app.action_category}</span>
                </div>
              </div>
              <h2 className="mt-2 text-base font-semibold text-slate-950">{app.title}</h2>
              <div className="mt-3 grid grid-cols-1 gap-3 text-xs text-slate-700 md:grid-cols-3">
                <div><span className="font-semibold text-slate-900">Evidence:</span> {app.evidence}</div>
                <div><span className="font-semibold text-slate-900">Expected Impact:</span> {app.expected_impact || "Verified SEO correction"}</div>
                <div><span className="font-semibold text-slate-900">Rollback Plan:</span> {app.rollback_plan}</div>
              </div>
              {app.proposed_diff ? (
                <pre className="mt-3 max-h-56 overflow-auto rounded-lg bg-slate-950 p-3 text-[11px] text-slate-100">
                  {app.proposed_diff}
                </pre>
              ) : null}

              {app.status === "pending" ? (
                <div className="mt-4 flex flex-col gap-2 sm:flex-row sm:items-center">
                  <input
                    type="text"
                    placeholder="Decision rationale note (optional)"
                    value={notes[app.id] || ""}
                    onChange={(e) => setNotes((n) => ({ ...n, [app.id]: e.target.value }))}
                    className="flex-1 rounded-lg border border-slate-200 px-3 py-1.5 text-xs"
                  />
                  <div className="flex gap-2">
                    <button
                      type="button"
                      disabled={!isAdmin || busyID === app.id}
                      onClick={() => decide(app.id, true)}
                      className="inline-flex items-center gap-1 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50"
                    >
                      <Check className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>Approve</span>
                    </button>
                    <button
                      type="button"
                      disabled={!isAdmin || busyID === app.id}
                      onClick={() => decide(app.id, false)}
                      className="inline-flex items-center gap-1 rounded-lg bg-rose-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-rose-700 disabled:opacity-50"
                    >
                      <X className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>Reject</span>
                    </button>
                  </div>
                </div>
              ) : app.decision_note ? (
                <p className="mt-3 text-xs text-slate-500">Decision note: {app.decision_note}</p>
              ) : null}
            </section>
          ))}
        </div>
      )}
    </div>
  );
}
