"use client";

import { useState } from "react";
import { AlertTriangle, CheckCircle2, ExternalLink, GitBranch, RefreshCw } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { StatusPill } from "@/components/StatusPill";

function deployTone(st) {
  if (st === "verified") return "success";
  if (st === "pending" || st === "attention_required" || st === "setup_required") return "warning";
  if (st === "failed" || st === "rolled_back") return "danger";
  return "neutral";
}

export function AgentChangesClient({ siteID, initialChanges = [], initialImpacts = [], initialError = "", userRole = "viewer" }) {
  const [changes, setChanges] = useState(initialChanges);
  const [impacts, setImpacts] = useState(initialImpacts);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const canEdit = userRole === "admin" || userRole === "editor";

  async function verifyNow() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const v = await apiRequest("/api/v1/agent/changes/verify", { method: "POST", body: { site_id: siteID } });
      const res = await apiRequest(`/api/v1/agent/changes?site_id=${siteID}`);
      setChanges(res?.changes || []);
      setImpacts(res?.impacts || []);
      setNotice(`Checked ${v?.changes_checked || 0} change(s) and evaluated ${v?.impacts_evaluated || 0} impact record(s).`);
    } catch (err) {
      setError(err?.message || "Failed to verify pending changes.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">Live Website Updates &amp; Pull Requests</h1>
          <p className="mt-1 text-sm text-slate-600">
            Track every website SEO change: AI peer review verdict, automated CI build checks, merged commit, and rollback status.
          </p>
        </div>
        <button
          type="button"
          disabled={busy || !siteID || !canEdit}
          onClick={verifyNow}
          className="inline-flex items-center gap-1.5 self-start rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} aria-hidden="true" />
          <span>Verify Deployments</span>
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

      {changes.length === 0 ? (
        <EmptyState
          title="No GitHub change executions recorded yet"
          description="Approved or authorized SEO changes executed against Macwell-Technologies/macwell-seo-platform appear here with branch, commit SHA, CI status, and rollback tracking."
        />
      ) : (
        <div className="space-y-3">
          {changes.map((c) => (
            <section key={c.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-2xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <GitBranch className="h-4 w-4 text-slate-500" aria-hidden="true" />
                  <span className="font-mono text-xs font-semibold text-slate-900">{c.branch_name || `${c.repo_owner}/${c.repo_name}`}</span>
                  <StatusPill tone={deployTone(c.deployment_status)}>deploy: {c.deployment_status}</StatusPill>
                  <StatusPill tone={c.ci_status === "success" ? "success" : c.ci_status === "failure" ? "danger" : "neutral"}>
                    CI: {c.ci_status}
                  </StatusPill>
                  {c.reviewer_verdict ? (
                    <StatusPill tone={c.reviewer_verdict === "approved" ? "success" : c.reviewer_verdict === "rejected" ? "danger" : "neutral"}>
                      review: {c.reviewer_verdict}{c.reviewer_model ? ` (${c.reviewer_model})` : ""}
                    </StatusPill>
                  ) : null}
                </div>
                {c.pr_url ? (
                  <a href={c.pr_url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-xs font-medium text-blue-600 hover:underline">
                    <span>PR #{c.pr_number}</span>
                    <ExternalLink className="h-3 w-3" aria-hidden="true" />
                  </a>
                ) : null}
              </div>
              <p className="mt-2 text-xs text-slate-600">{c.verification_notes || c.validation_output}</p>
              {c.reviewer_notes ? <p className="mt-1 text-xs text-slate-500">Peer Review: {c.reviewer_notes}</p> : null}
              {c.commit_sha || c.merged_commit_sha ? (
                <p className="mt-1 font-mono text-[11px] text-slate-400">
                  {c.commit_sha ? `Commit: ${c.commit_sha}` : ""}
                  {c.merged_commit_sha ? `${c.commit_sha ? " · " : ""}Merged: ${c.merged_commit_sha}` : ""}
                </p>
              ) : null}
            </section>
          ))}
        </div>
      )}

      {impacts.length > 0 ? (
        <section className="space-y-3">
          <h2 className="text-sm font-semibold text-slate-900">Before / After Impact Evaluations</h2>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {impacts.map((imp) => (
              <div key={imp.id} className="rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-2xs">
                <div className="flex items-center justify-between">
                  <span className="truncate font-mono text-slate-700">{imp.target_url}</span>
                  <StatusPill tone={imp.regression_detected ? "danger" : imp.outcome === "improved_correlated" ? "success" : "neutral"}>
                    {imp.outcome}
                  </StatusPill>
                </div>
                <p className="mt-2 text-slate-600">{imp.notes}</p>
              </div>
            ))}
          </div>
        </section>
      ) : null}
    </div>
  );
}
