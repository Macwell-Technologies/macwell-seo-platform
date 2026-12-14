"use client";

import { useState } from "react";
import { AlertCircle, CalendarDays, CheckCircle2, Plus } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { InlineCardSkeleton } from "@/components/PageSkeleton";
import { StatusPill } from "@/components/StatusPill";

function toneForStatus(status) {
  if (status === "published") return "success";
  if (status === "review" || status === "in_progress") return "warning";
  return "neutral";
}

export function ContentCalendarClient({ siteID = 0, initialItems = [], initialError = "", userRole = "viewer" }) {
  const [items, setItems] = useState(initialItems);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({ title: "", target_url: "", scheduled_date: "" });

  const canEdit = userRole === "admin" || userRole === "editor";

  async function refresh() {
    if (!siteID) return;
    const res = await apiRequest(`/api/v1/content/calendar?site_id=${siteID}`);
    setItems(res?.items || []);
  }

  async function handleAdd(e) {
    e.preventDefault();
    if (!siteID || !canEdit || !form.title.trim()) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/content/calendar", {
        method: "POST",
        body: {
          site_id: siteID,
          title: form.title.trim(),
          target_url: form.target_url.trim(),
          scheduled_date: form.scheduled_date,
        },
      });
      setForm({ title: "", target_url: "", scheduled_date: "" });
      setNotice("Scheduled content item cleanly.");
      await refresh();
    } catch (err) {
      setError(err?.message || "Failed to add calendar item.");
    } finally {
      setBusy(false);
    }
  }

  async function handleStatus(id, status) {
    if (!canEdit) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(`/api/v1/content/calendar/${id}`, { method: "PATCH", body: { status } });
      await refresh();
    } catch (err) {
      setError(err?.message || "Failed to update status.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">Content Calendar</h1>
        <p className="mt-1 text-sm text-slate-600">
          Plan and track articles, service page upgrades, and publishing dates across Macwell Technologies.
        </p>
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

      {canEdit && siteID ? (
        <form onSubmit={handleAdd} className="grid grid-cols-1 gap-3 rounded-xl border border-slate-200 bg-white p-5 shadow-xs md:grid-cols-4">
          <input
            type="text"
            required
            minLength={4}
            placeholder="Content title or article headline"
            value={form.title}
            onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))}
            className="rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 md:col-span-2"
          />
          <input
            type="text"
            placeholder="Target path (e.g., /blog/crm-automation)"
            value={form.target_url}
            onChange={(e) => setForm((f) => ({ ...f, target_url: e.target.value }))}
            className="rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900"
          />
          <div className="flex gap-2">
            <input
              type="date"
              aria-label="Scheduled date"
              value={form.scheduled_date}
              onChange={(e) => setForm((f) => ({ ...f, scheduled_date: e.target.value }))}
              className="flex-1 rounded-lg border border-slate-300 px-2.5 py-2 text-xs text-slate-900"
            />
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1 rounded-lg bg-[#2F5BFF] px-3 py-2 text-xs font-semibold text-white hover:bg-[#2448D8] disabled:opacity-50"
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Add</span>
            </button>
          </div>
        </form>
      ) : null}

      {busy && items.length === 0 ? (
        <InlineCardSkeleton rows={3} />
      ) : items.length === 0 ? (
        <EmptyState
          icon={CalendarDays}
          title="No scheduled content items yet"
          description="Add upcoming service updates or technical articles above to coordinate publishing cleanly."
        />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white shadow-xs">
          <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
            <thead className="bg-slate-50 text-slate-600 uppercase">
              <tr>
                <th className="px-4 py-3 font-semibold">Content Piece</th>
                <th className="px-4 py-3 font-semibold">Target Route</th>
                <th className="px-4 py-3 font-semibold">Target Date</th>
                <th className="px-4 py-3 font-semibold">Status</th>
                <th className="px-4 py-3 text-right font-semibold">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {items.map((item) => (
                <tr key={item.id} className="hover:bg-slate-50">
                  <td className="px-4 py-3 font-medium text-[#0B1220]">{item.title}</td>
                  <td className="px-4 py-3 font-mono text-slate-600">{item.target_url || "—"}</td>
                  <td className="px-4 py-3 text-slate-600">
                    {item.scheduled_date ? String(item.scheduled_date).slice(0, 10) : "Unscheduled"}
                  </td>
                  <td className="px-4 py-3">
                    <StatusPill tone={toneForStatus(item.status)}>{item.status.replaceAll("_", " ")}</StatusPill>
                  </td>
                  <td className="px-4 py-3 text-right">
                    {canEdit && item.status !== "published" ? (
                      <select
                        aria-label={`Change status for ${item.title}`}
                        value={item.status}
                        onChange={(e) => handleStatus(item.id, e.target.value)}
                        className="rounded-md border border-slate-300 bg-white px-2 py-1 text-xs text-slate-800"
                      >
                        <option value="planned">Planned</option>
                        <option value="in_progress">In Progress</option>
                        <option value="review">In Review</option>
                        <option value="published">Published</option>
                        <option value="paused">Paused</option>
                      </select>
                    ) : null}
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
