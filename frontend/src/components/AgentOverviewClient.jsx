"use client";

import { useState } from "react";
import Link from "next/link";
import { Activity, AlertTriangle, Bot, CheckCircle2, Cpu, Play, RefreshCw, ShieldAlert } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";
import { StatusPill } from "@/components/StatusPill";

function fmtIST(iso) {
  if (!iso) return "Never";
  try {
    return new Date(iso).toLocaleString("en-IN", { timeZone: "Asia/Kolkata", hour12: false }) + " IST";
  } catch {
    return iso;
  }
}

export function AgentOverviewClient({
  siteID,
  initialStatus,
  initialGitHub,
  initialWebsiteRepo = null,
  initialLLM,
  initialError = "",
  userRole = "viewer",
}) {
  const [status, setStatus] = useState(initialStatus);
  const [github, setGithub] = useState(initialGitHub);
  const [websiteRepo, setWebsiteRepo] = useState(initialWebsiteRepo);
  const [llm, setLLM] = useState(initialLLM);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const isAdmin = userRole === "admin";
  const canEdit = userRole === "admin" || userRole === "editor";
  const hb = status?.worker_heartbeat;
  const sys = status?.system_metrics || {};
  const cfg = status?.agent_config;
  const qCounts = status?.queue_counts || {};
  const activeQueue = (qCounts.pending || 0) + (qCounts.queued || 0) + (qCounts.running || 0) + (qCounts.approved || 0);

  async function refreshAll() {
    setBusy(true);
    setError("");
    try {
      const [sRes, gRes, wRes, lRes] = await Promise.all([
        apiRequest(`/api/v1/agent/status${siteID ? `?site_id=${siteID}` : ""}`),
        apiRequest("/api/v1/agent/github/status"),
        apiRequest("/api/v1/agent/website-repo/status"),
        apiRequest("/api/v1/agent/llm/status"),
      ]);
      setStatus(sRes);
      setGithub(gRes?.github || null);
      setWebsiteRepo(wRes?.website_repo || null);
      setLLM(lRes?.litellm || null);
    } catch (err) {
      setError(err?.message || "Failed to refresh autonomous agent telemetry.");
    } finally {
      setBusy(false);
    }
  }

  async function handleGeneratePlan() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/agent/plans/generate", { method: "POST", body: { site_id: siteID } });
      const sum = res?.summary || {};
      setNotice(`Planner completed: ${sum.tasks_created || 0} task(s) created, ${sum.tasks_skipped_duplicate_or_cooldown || 0} skipped.`);
      await refreshAll();
    } catch (err) {
      setError(err?.message || "Failed to generate autonomous SEO plan.");
    } finally {
      setBusy(false);
    }
  }

  async function handleToggleConfig(field) {
    if (!cfg) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest(`/api/v1/agent/config${siteID ? `?site_id=${siteID}` : ""}`, {
        method: "PATCH",
        body: { [field]: !cfg[field] },
      });
      setStatus((prev) => ({ ...(prev || {}), agent_config: res?.config || prev?.agent_config }));
      setNotice(`Updated agent policy (${field}).`);
    } catch (err) {
      setError(err?.message || "Failed to update agent configuration.");
    } finally {
      setBusy(false);
    }
  }

  const workerAlive = Boolean(hb && hb.status !== "stopped");

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Autonomous SEO Agent</h1>
          <p className="mt-1 text-sm text-slate-600">
            Persistent Go background scheduler, queue, risk policy engine, and deployment verifier ({status?.timezone || "Asia/Kolkata"}).
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <StatusPill tone={workerAlive ? (hb?.memory_pressure ? "warning" : "success") : "neutral"}>
            <Bot className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{hb ? `Worker: ${hb.status}` : "Worker heartbeat unavailable"}</span>
          </StatusPill>
          <button
            type="button"
            disabled={busy || !canEdit || !siteID}
            onClick={handleGeneratePlan}
            className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
          >
            <Play className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Run Planner Now</span>
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={refreshAll}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} aria-hidden="true" />
            <span>Refresh</span>
          </button>
        </div>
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

      {!siteID ? (
        <EmptyState
          title="Autonomous agent awaiting monitored site"
          description="Register macwelltechnologies.com in Settings so the persistent scheduler seeds Asia/Kolkata jobs and starts monitoring."
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard
              label="Worker State"
              value={hb?.status || "unknown"}
              helper={hb ? `${hb.current_activity} · Heartbeat ${fmtIST(hb.last_heartbeat_at)}` : "Start backend with AGENT_ENABLED=true"}
              badge={<StatusPill tone={workerAlive ? "success" : "neutral"}>{status?.agent_enabled_env ? "Enabled" : "Disabled"}</StatusPill>}
            />
            <StatCard
              label="Queued / Active Tasks"
              value={activeQueue}
              helper={`Completed: ${qCounts.completed || 0} · Failed: ${qCounts.failed || 0} · Deferred: ${qCounts.deferred || 0}`}
              badge={<StatusPill tone={(qCounts.failed || 0) > 0 ? "danger" : "neutral"}>{qCounts.failed || 0} failed</StatusPill>}
            />
            <StatCard
              label="Pending Approvals"
              value={status?.pending_approvals || 0}
              helper="Risky or manual changes awaiting your approval"
              badge={
                <Link href="/agent/approvals" className="text-xs font-medium text-[#2F5BFF] hover:underline">
                  Review Queue
                </Link>
              }
            />
            <StatCard
              label="Server Memory & Load"
              value={`${sys.heap_alloc_mb ?? 0} MB`}
              helper={`Memory: ${sys.sys_mem_mb ?? 0} MB · CPU Load: ${sys.cpu_load_1m ?? 0} · Workers: ${sys.goroutines ?? 0}`}
              badge={<StatusPill tone={sys.any_pressure ? "warning" : "success"}>{sys.any_pressure ? "Busy" : "Healthy"}</StatusPill>}
            />
          </MotionSection>

          <MotionSection className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
              <div className="flex items-center justify-between gap-2">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900">
                  <Activity className="h-4 w-4 text-blue-600" aria-hidden="true" />
                  <span>Execution Schedule Telemetry</span>
                </h2>
                <Link href="/agent/scheduler" className="text-xs font-medium text-blue-600 hover:underline">
                  All {status?.scheduled_jobs || 0} Jobs →
                </Link>
              </div>
              <dl className="mt-4 space-y-3 text-sm">
                <div className="flex flex-col gap-0.5 sm:flex-row sm:justify-between">
                  <dt className="text-slate-500">Next Scheduled Task</dt>
                  <dd className="font-medium text-slate-900">
                    {status?.next_scheduled_job
                      ? `${status.next_scheduled_job.display_name} (${fmtIST(status.next_scheduled_job.next_run_at)})`
                      : "None enabled"}
                  </dd>
                </div>
                <div className="flex flex-col gap-0.5 sm:flex-row sm:justify-between">
                  <dt className="text-slate-500">Last Successful Run</dt>
                  <dd className="font-medium text-slate-900">
                    {status?.last_execution
                      ? `${status.last_execution.job_key} · ${status.last_execution.status} (${fmtIST(status.last_execution.finished_at || status.last_execution.started_at)})`
                      : "No executions recorded yet"}
                  </dd>
                </div>
                <div className="flex flex-col gap-0.5 sm:flex-row sm:justify-between">
                  <dt className="text-slate-600">Live Website Auto-Publish Switch</dt>
                  <dd>
                    <StatusPill tone={status?.auto_publish_global ? "success" : "warning"}>
                      {status?.auto_publish_global ? "Live Automation Active" : "Paused (Requires Manual Approval)"}
                    </StatusPill>
                  </dd>
                </div>
              </dl>
            </section>

            <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
              <div className="flex items-center justify-between gap-2">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900">
                  <ShieldAlert className="h-4 w-4 text-blue-600" aria-hidden="true" />
                  <span>Risk Permissions & Connected Integrations</span>
                </h2>
                <span className="text-xs text-slate-500">Server-enforced RBAC</span>
              </div>
              <div className="mt-4 space-y-3 text-xs">
                <div className="flex items-center justify-between rounded-lg border border-slate-100 bg-slate-50 px-3 py-2">
                  <div>
                    <p className="font-medium text-slate-900">Auto-execute low-risk metadata/link PRs</p>
                    <p className="text-slate-500">High-risk always blocked; requires global AUTO_PUBLISH_ENABLED=true</p>
                  </div>
                  <button
                    type="button"
                    disabled={!isAdmin || busy || !cfg}
                    onClick={() => handleToggleConfig("auto_execute_low_risk")}
                    className={`rounded-md px-2.5 py-1 font-medium ${
                      cfg?.auto_execute_low_risk ? "bg-amber-600 text-white" : "bg-slate-200 text-slate-700"
                    } disabled:opacity-50`}
                  >
                    {cfg?.auto_execute_low_risk ? "Permitted" : "Manual"}
                  </button>
                </div>
                <div className="flex items-center justify-between rounded-lg border border-slate-100 bg-slate-50 px-3 py-2">
                  <div>
                    <p className="font-medium text-slate-900">Require cross-model peer review before PRs</p>
                    <p className="text-slate-500">Independent AI reviewer + deterministic validator verify every change</p>
                  </div>
                  <button
                    type="button"
                    disabled={!isAdmin || busy || !cfg}
                    onClick={() => handleToggleConfig("require_peer_review")}
                    className={`rounded-md px-2.5 py-1 font-medium ${
                      cfg?.require_peer_review ? "bg-emerald-600 text-white" : "bg-slate-200 text-slate-700"
                    } disabled:opacity-50`}
                  >
                    {cfg?.require_peer_review ? "Required" : "Deterministic Only"}
                  </button>
                </div>
                <div className="flex items-center justify-between rounded-lg border border-slate-100 bg-slate-50 px-3 py-2">
                  <div>
                    <p className="font-medium text-slate-900">Auto-merge verified low-risk PRs</p>
                    <p className="text-slate-500">Squash-merges and deploys only after peer review &amp; green CI checks pass</p>
                  </div>
                  <button
                    type="button"
                    disabled={!isAdmin || busy || !cfg}
                    onClick={() => handleToggleConfig("auto_merge_low_risk_pr")}
                    className={`rounded-md px-2.5 py-1 font-medium ${
                      cfg?.auto_merge_low_risk_pr ? "bg-emerald-600 text-white" : "bg-slate-200 text-slate-700"
                    } disabled:opacity-50`}
                  >
                    {cfg?.auto_merge_low_risk_pr ? "Auto-Merge" : "Review PR"}
                  </button>
                </div>
                <div className="flex items-center justify-between rounded-lg border border-slate-100 bg-slate-50 px-3 py-2">
                  <div>
                    <p className="font-medium text-slate-900">Auto-discover &amp; analyze competitors</p>
                    <p className="text-slate-500">Fetches live competitor pages safely, finds service gaps, and queues tasks</p>
                  </div>
                  <button
                    type="button"
                    disabled={!isAdmin || busy || !cfg}
                    onClick={() => handleToggleConfig("auto_discover_competitors")}
                    className={`rounded-md px-2.5 py-1 font-medium ${
                      cfg?.auto_discover_competitors ? "bg-emerald-600 text-white" : "bg-slate-200 text-slate-700"
                    } disabled:opacity-50`}
                  >
                    {cfg?.auto_discover_competitors ? "Autonomous" : "Paused"}
                  </button>
                </div>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                  <div className="rounded-lg border border-slate-100 p-3">
                    <p className="font-medium text-slate-900">Platform GitHub Repo</p>
                    <p className="mt-1 text-slate-600">
                      {github?.configured
                        ? github?.connected
                          ? `Connected (${github.authorized_owner}/${github.authorized_repo})`
                          : `Configured (${github?.error || "pending verify"})`
                        : "Setup Required (GITHUB_TOKEN unset)"}
                    </p>
                  </div>
                  <div className="rounded-lg border border-slate-100 p-3">
                    <p className="font-medium text-slate-900">Website Source Adapter</p>
                    <p className="mt-1 text-slate-600">
                      {websiteRepo?.configured
                        ? websiteRepo?.connected
                          ? `Connected (${websiteRepo.repo_owner}/${websiteRepo.repo_name} · ${websiteRepo.pr_only ? "PR-only" : "Branch"})`
                          : `Configured (${websiteRepo?.error || "pending verify"})`
                        : "Setup Required (WEBSITE_REPO_* unset)"}
                    </p>
                  </div>
                  <div className="rounded-lg border border-slate-100 p-3">
                    <p className="font-medium text-slate-900">AI Provider Pool &amp; Reviewer</p>
                    <p className="mt-1 text-slate-600">
                      {llm?.configured
                        ? `Author: ${llm.model} · Reviewer: ${llm.peer_reviewer_configured ? llm.peer_reviewer_model : "Deterministic Gate"} · Pool: ${Array.isArray(llm.providers) ? llm.providers.length : 1} · Tokens today: ${llm?.usage_today?.total_tokens || 0}`
                        : "Unavailable / Deterministic mode active"}
                    </p>
                  </div>
                </div>
              </div>
            </section>
          </MotionSection>
        </>
      )}
    </div>
  );
}
