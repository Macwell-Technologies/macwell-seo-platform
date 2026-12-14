"use client";

import { useState } from "react";
import { AlertTriangle, CheckCircle2, Play, RefreshCw } from "lucide-react";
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

function jobTone(st) {
  if (st === "succeeded") return "success";
  if (st === "noop" || st === "running" || st === "skipped_pressure") return "warning";
  if (st === "failed") return "danger";
  return "neutral";
}

export function AgentSchedulerClient({ siteID, timezone = "Asia/Kolkata", initialSchedules = [], initialError = "", userRole = "viewer" }) {
  const [schedules, setSchedules] = useState(initialSchedules);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busyKey, setBusyKey] = useState("");

  const isAdmin = userRole === "admin";

  async function reload() {
    if (!siteID) return;
    try {
      const res = await apiRequest(`/api/v1/agent/schedules?site_id=${siteID}`);
      setSchedules(res?.schedules || []);
    } catch (err) {
      setError(err?.message || "Failed to refresh schedules.");
    }
  }

  async function toggleJob(job) {
    if (!isAdmin) return;
    setBusyKey(`toggle:${job.id}`);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/api/v1/agent/schedules/${job.id}`, {
        method: "PATCH",
        body: { is_enabled: !job.is_enabled },
      });
      await reload();
    } catch (err) {
      setError(err?.message || "Failed to update job schedule.");
    } finally {
      setBusyKey("");
    }
  }

  async function runNow(job) {
    if (!isAdmin) return;
    setBusyKey(`run:${job.id}`);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest(`/api/v1/agent/schedules/${job.id}/run`, { method: "POST" });
      setNotice(`Job ${job.job_key} finished with status: ${res?.execution?.status || "done"}.`);
      await reload();
    } catch (err) {
      setError(err?.message || "Failed to execute scheduled job.");
    } finally {
      setBusyKey("");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Autonomous Scheduler</h1>
          <p className="mt-1 text-sm text-slate-600">
            Persistent schedules pinned to <span className="font-medium text-slate-900">{timezone}</span> with DB lease locks preventing duplicate overlap.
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

      {schedules.length === 0 ? (
        <EmptyState
          title="No scheduled agent jobs seeded yet"
          description="Register a monitored site in Settings so the persistent scheduler creates the 12 default Asia/Kolkata monitoring and SEO jobs."
        />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white shadow-2xs">
          <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
            <thead className="bg-slate-50 text-slate-500 uppercase">
              <tr>
                <th className="px-4 py-3 font-semibold">Job</th>
                <th className="px-4 py-3 font-semibold">Cadence</th>
                <th className="px-4 py-3 font-semibold">Status</th>
                <th className="px-4 py-3 font-semibold">Last Run ({timezone})</th>
                <th className="px-4 py-3 font-semibold">Next Run ({timezone})</th>
                <th className="px-4 py-3 font-semibold text-right">Controls</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {schedules.map((j) => (
                <tr key={j.id} className="hover:bg-slate-50/70">
                  <td className="px-4 py-3">
                    <p className="font-semibold text-slate-900">{j.display_name}</p>
                    <p className="font-mono text-[11px] text-slate-400">{j.job_key}</p>
                    {j.last_summary ? <p className="mt-1 text-slate-600">{j.last_summary}</p> : null}
                  </td>
                  <td className="px-4 py-3 text-slate-700">
                    <span className="font-medium">{j.cadence}</span>
                    <div className="text-[11px] text-slate-400">{j.schedule_spec}</div>
                  </td>
                  <td className="px-4 py-3">
                    <StatusPill tone={jobTone(j.last_status)}>{j.last_status}</StatusPill>
                  </td>
                  <td className="px-4 py-3 text-slate-600">{fmtIST(j.last_run_at)}</td>
                  <td className="px-4 py-3 text-slate-600">{fmtIST(j.next_run_at)}</td>
                  <td className="px-4 py-3 text-right">
                    <div className="flex justify-end gap-2">
                      <button
                        type="button"
                        disabled={!isAdmin || busyKey !== ""}
                        onClick={() => toggleJob(j)}
                        className={`rounded-md px-2.5 py-1 font-medium ${
                          j.is_enabled ? "bg-emerald-50 text-emerald-700 border border-emerald-200" : "bg-slate-100 text-slate-500 border border-slate-200"
                        } disabled:opacity-50`}
                      >
                        {j.is_enabled ? "Enabled" : "Paused"}
                      </button>
                      <button
                        type="button"
                        disabled={!isAdmin || busyKey !== ""}
                        onClick={() => runNow(j)}
                        className="inline-flex items-center gap-1 rounded-md bg-slate-900 px-2.5 py-1 font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                      >
                        <Play className="h-3 w-3" aria-hidden="true" />
                        <span>{busyKey === `run:${j.id}` ? "Running..." : "Run Now"}</span>
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
