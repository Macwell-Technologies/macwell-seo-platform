"use client";

import { useState } from "react";
import { AlertTriangle, CheckCircle2, Plus, RefreshCw, XCircle } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { StatusPill } from "@/components/StatusPill";

function statusTone(status) {
  switch (status) {
    case "completed":
    case "approved":
      return "success";
    case "awaiting_approval":
    case "deferred":
    case "running":
      return "warning";
    case "failed":
    case "rejected":
      return "danger";
    default:
      return "neutral";
  }
}

function riskTone(risk) {
  if (risk === "high") return "danger";
  if (risk === "medium") return "warning";
  return "info";
}

export function AgentTasksClient({ siteID, initialTasks = [], initialError = "", userRole = "viewer" }) {
  const [tasks, setTasks] = useState(initialTasks);
  const [statusFilter, setStatusFilter] = useState("");
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({
    action_category: "meta_title",
    title: "",
    description: "",
    evidence: "",
    affected_url: "",
  });

  const canEdit = userRole === "admin" || userRole === "editor";

  async function loadTasks(nextStatus = statusFilter) {
    if (!siteID) return;
    setBusy(true);
    setError("");
    try {
      const qs = new URLSearchParams({ site_id: String(siteID), limit: "100" });
      if (nextStatus) qs.set("status", nextStatus);
      const res = await apiRequest(`/api/v1/agent/tasks?${qs.toString()}`);
      setTasks(res?.tasks || []);
    } catch (err) {
      setError(err?.message || "Failed to load task queue.");
    } finally {
      setBusy(false);
    }
  }

  async function handleCreateTask(e) {
    e.preventDefault();
    if (!siteID || !canEdit) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/agent/tasks", {
        method: "POST",
        body: {
          site_id: siteID,
          action_category: form.action_category,
          title: form.title,
          description: form.description,
          evidence: form.evidence,
          affected_urls: form.affected_url ? [form.affected_url] : [],
        },
      });
      setForm({ action_category: "meta_title", title: "", description: "", evidence: "", affected_url: "" });
      setNotice("Task enqueued cleanly and passed to risk policy engine.");
      await loadTasks(statusFilter);
    } catch (err) {
      setError(err?.message || "Failed to enqueue task.");
    } finally {
      setBusy(false);
    }
  }

  async function handleCancel(id) {
    setBusy(true);
    setError("");
    try {
      await apiRequest(`/api/v1/agent/tasks/${id}/cancel`, { method: "POST" });
      setNotice(`Task #${id} cancelled.`);
      await loadTasks(statusFilter);
    } catch (err) {
      setError(err?.message || "Failed to cancel task.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Task Center</h1>
          <p className="mt-1 text-sm text-slate-600">
            Idempotent persistent task queue with risk classification, retries, and affected URL tracking.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <select
            aria-label="Filter tasks by status"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value);
              loadTasks(e.target.value);
            }}
            className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700"
          >
            <option value="">All Statuses</option>
            <option value="awaiting_approval">Awaiting Approval</option>
            <option value="queued">Queued</option>
            <option value="running">Running</option>
            <option value="completed">Completed</option>
            <option value="deferred">Deferred</option>
            <option value="failed">Failed</option>
            <option value="rejected">Rejected</option>
            <option value="cancelled">Cancelled</option>
          </select>
          <button
            type="button"
            disabled={busy || !siteID}
            onClick={() => loadTasks(statusFilter)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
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

      {canEdit && siteID ? (
        <form onSubmit={handleCreateTask} className="rounded-xl border border-slate-200 bg-white p-4 shadow-2xs">
          <h2 className="text-sm font-semibold text-slate-900">Enqueue Bounded SEO Task</h2>
          <div className="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
            <select
              value={form.action_category}
              onChange={(e) => setForm((f) => ({ ...f, action_category: e.target.value }))}
              className="rounded-lg border border-slate-200 px-3 py-2 text-xs"
            >
              <option value="meta_title">meta_title (Low Risk)</option>
              <option value="meta_description">meta_description (Low Risk)</option>
              <option value="internal_link">internal_link (Low Risk)</option>
              <option value="image_alt">image_alt (Low Risk)</option>
              <option value="canonical_change">canonical_change (Medium Risk)</option>
              <option value="service_page_rewrite">service_page_rewrite (Medium Risk)</option>
              <option value="delete_page">delete_page (High Risk · Human Approval)</option>
            </select>
            <input
              type="url"
              placeholder="Affected URL (https://macwelltechnologies.com/...)"
              value={form.affected_url}
              onChange={(e) => setForm((f) => ({ ...f, affected_url: e.target.value }))}
              className="rounded-lg border border-slate-200 px-3 py-2 text-xs"
            />
            <input
              type="text"
              required
              minLength={3}
              placeholder="Task title"
              value={form.title}
              onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))}
              className="rounded-lg border border-slate-200 px-3 py-2 text-xs"
            />
            <input
              type="text"
              required
              minLength={3}
              placeholder="Observed evidence summary"
              value={form.evidence}
              onChange={(e) => setForm((f) => ({ ...f, evidence: e.target.value }))}
              className="rounded-lg border border-slate-200 px-3 py-2 text-xs"
            />
          </div>
          <div className="mt-3 flex flex-col gap-3 sm:flex-row">
            <input
              type="text"
              required
              minLength={3}
              placeholder="Proposed SEO change description"
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
              className="flex-1 rounded-lg border border-slate-200 px-3 py-2 text-xs"
            />
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center justify-center gap-1.5 rounded-lg bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Enqueue Task</span>
            </button>
          </div>
        </form>
      ) : null}

      {tasks.length === 0 ? (
        <EmptyState
          title="No autonomous agent tasks queued yet"
          description="Run the planner or let the daily prioritization schedule generate evidence-backed SEO tasks from crawl, audit, and GSC findings."
        />
      ) : (
        <div className="space-y-3">
          {tasks.map((t) => (
            <article key={t.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-2xs">
              <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-xs text-slate-400">#{t.id}</span>
                    <StatusPill tone={statusTone(t.status)}>{t.status}</StatusPill>
                    <StatusPill tone={riskTone(t.risk_level)}>risk: {t.risk_level}</StatusPill>
                    <span className="rounded bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-700">{t.action_category}</span>
                  </div>
                  <h3 className="text-sm font-semibold text-slate-950">{t.title}</h3>
                  <p className="text-xs text-slate-600">{t.description}</p>
                </div>
                {canEdit && (t.status === "queued" || t.status === "pending" || t.status === "awaiting_approval") ? (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => handleCancel(t.id)}
                    className="inline-flex items-center gap-1 self-start rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100"
                  >
                    <XCircle className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>Cancel</span>
                  </button>
                ) : null}
              </div>
              <div className="mt-3 grid grid-cols-1 gap-2 rounded-lg bg-slate-50 p-3 text-xs text-slate-600 sm:grid-cols-2">
                <p><span className="font-medium text-slate-800">Evidence:</span> {t.evidence}</p>
                <p><span className="font-medium text-slate-800">Rollback Plan:</span> {t.rollback_plan}</p>
              </div>
              {t.ai_suggestion ? (
                <p className="mt-2 rounded-lg border border-blue-100 bg-blue-50 px-3 py-2 text-xs text-blue-900">
                  <span className="font-semibold">Advisory AI Note:</span> {t.ai_suggestion}
                </p>
              ) : null}
              {t.last_error ? (
                <p className="mt-2 text-xs text-rose-700">Last note/error: {t.last_error}</p>
              ) : null}
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
