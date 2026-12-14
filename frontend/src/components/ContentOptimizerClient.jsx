"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, FileText, Sparkles } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { InlineCardSkeleton } from "@/components/PageSkeleton";
import { StatusPill } from "@/components/StatusPill";

function parseStringList(raw) {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

export function ContentOptimizerClient({
  siteID = 0,
  initialBriefs = [],
  initialPillars = [],
  initialPages = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [briefs, setBriefs] = useState(initialBriefs);
  const [pages] = useState(initialPages);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({
    service_pillar_id: initialPillars?.[0]?.id ? String(initialPillars[0].id) : "",
    title: "",
    target_slug: "",
    primary_keyword: "",
    search_intent: "commercial",
  });

  const canEdit = userRole === "admin" || userRole === "editor";

  async function refresh() {
    if (!siteID) return;
    const res = await apiRequest(`/api/v1/content/briefs?site_id=${siteID}`);
    setBriefs(res?.briefs || []);
  }

  async function handleGenerate(e) {
    e.preventDefault();
    if (!siteID || !canEdit || !form.title.trim()) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/content/briefs/generate", {
        method: "POST",
        body: {
          site_id: siteID,
          service_pillar_id: form.service_pillar_id ? Number(form.service_pillar_id) : null,
          title: form.title.trim(),
          target_slug: form.target_slug.trim(),
          primary_keyword: form.primary_keyword.trim(),
          search_intent: form.search_intent,
        },
      });
      setForm((f) => ({ ...f, title: "", target_slug: "", primary_keyword: "" }));
      setNotice("Generated SEO content brief with verified service outline and customer FAQ prompts.");
      await refresh();
    } catch (err) {
      setError(err?.message || "Failed to generate content brief.");
    } finally {
      setBusy(false);
    }
  }

  async function updateStatus(id, status) {
    if (!canEdit) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(`/api/v1/content/briefs/${id}`, {
        method: "PATCH",
        body: { status },
      });
      await refresh();
    } catch (err) {
      setError(err?.message || "Failed to update brief status.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">Content Optimizer &amp; Briefs</h1>
        <p className="mt-1 text-sm text-slate-600">
          Review live website pages from crawls and generate accurate SEO outlines and FAQs mapped to Macwell Technologies service categories.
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
        <form onSubmit={handleGenerate} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-4">
          <h2 className="text-sm font-semibold text-[#0B1220]">Generate New Content Brief</h2>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-4">
            <select
              aria-label="Service category"
              value={form.service_pillar_id}
              onChange={(e) => setForm((f) => ({ ...f, service_pillar_id: e.target.value }))}
              className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-900"
            >
              <option value="">Select Service Category</option>
              {initialPillars.map((p) => (
                <option key={p.id} value={String(p.id)}>
                  {p.name}
                </option>
              ))}
            </select>
            <input
              type="text"
              required
              minLength={4}
              placeholder="Topic or page title (e.g., Custom SaaS Development India)"
              value={form.title}
              onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))}
              className="rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 lg:col-span-2"
            />
            <select
              aria-label="Search intent"
              value={form.search_intent}
              onChange={(e) => setForm((f) => ({ ...f, search_intent: e.target.value }))}
              className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-900"
            >
              <option value="commercial">Commercial Intent</option>
              <option value="transactional">Transactional Intent</option>
              <option value="informational">Informational Guide</option>
              <option value="local">Local / Regional Intent</option>
            </select>
            <input
              type="text"
              placeholder="Primary keyword (optional)"
              value={form.primary_keyword}
              onChange={(e) => setForm((f) => ({ ...f, primary_keyword: e.target.value }))}
              className="rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 md:col-span-2"
            />
            <input
              type="text"
              placeholder="Target route (e.g., /services/saas-development)"
              value={form.target_slug}
              onChange={(e) => setForm((f) => ({ ...f, target_slug: e.target.value }))}
              className="rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900"
            />
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center justify-center gap-1.5 rounded-lg bg-[#2F5BFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#2448D8] disabled:opacity-50"
            >
              <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{busy ? "Generating..." : "Create Brief"}</span>
            </button>
          </div>
        </form>
      ) : null}

      {busy && briefs.length === 0 ? (
        <InlineCardSkeleton rows={3} />
      ) : briefs.length === 0 ? (
        <EmptyState
          icon={FileText}
          title="No content briefs created yet"
          description="Select a Macwell service category above to generate an accurate outline and customer FAQ brief without fabricated metrics."
        />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {briefs.map((b) => {
            const outline = parseStringList(b.outline_json);
            const faqs = parseStringList(b.faq_suggestions_json);
            return (
              <section key={b.id} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-3">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold text-[#0B1220]">{b.title}</h3>
                    <p className="text-xs text-slate-500">
                      {b.service_pillar_name || "Macwell Service"} · <span className="font-mono">{b.target_slug}</span>
                    </p>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <StatusPill tone="info">{b.search_intent}</StatusPill>
                    <StatusPill tone={b.status === "approved" || b.status === "published" ? "success" : "neutral"}>
                      {b.status}
                    </StatusPill>
                  </div>
                </div>
                {outline.length > 0 ? (
                  <div>
                    <p className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">Recommended Outline</p>
                    <ul className="mt-1 list-disc space-y-0.5 pl-4 text-xs text-slate-700">
                      {outline.slice(0, 5).map((item, i) => (
                        <li key={i}>{item}</li>
                      ))}
                    </ul>
                  </div>
                ) : null}
                {faqs.length > 0 ? (
                  <div>
                    <p className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">Customer FAQ Ideas</p>
                    <ul className="mt-1 list-disc space-y-0.5 pl-4 text-xs text-slate-600">
                      {faqs.slice(0, 3).map((q, i) => (
                        <li key={i}>{q}</li>
                      ))}
                    </ul>
                  </div>
                ) : null}
                {canEdit && b.status === "draft" ? (
                  <div className="pt-1">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => updateStatus(b.id, "approved")}
                      className="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50"
                    >
                      Approve Brief
                    </button>
                  </div>
                ) : null}
              </section>
            );
          })}
        </div>
      )}

      {pages.length > 0 ? (
        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <h2 className="text-sm font-semibold text-[#0B1220]">Latest Crawled Website Pages ({pages.length})</h2>
          <div className="mt-3 overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-200 text-left text-xs">
              <thead className="bg-slate-50 text-slate-600 uppercase">
                <tr>
                  <th className="px-3 py-2">Page URL</th>
                  <th className="px-3 py-2">Title</th>
                  <th className="px-3 py-2 text-right">Words</th>
                  <th className="px-3 py-2 text-right">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {pages.slice(0, 15).map((p) => (
                  <tr key={p.id} className="hover:bg-slate-50">
                    <td className="max-w-xs truncate px-3 py-2 font-mono text-[#2F5BFF]">{p.url}</td>
                    <td className="max-w-sm truncate px-3 py-2 text-slate-800">{p.title || "(Missing title)"}</td>
                    <td className="px-3 py-2 text-right tabular-nums text-slate-700">{p.word_count}</td>
                    <td className="px-3 py-2 text-right">
                      <StatusPill tone={p.status_code === 200 ? "success" : "warning"}>{p.status_code}</StatusPill>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      ) : null}
    </div>
  );
}
