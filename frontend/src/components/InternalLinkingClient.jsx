"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, Network, Play } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { InlineCardSkeleton } from "@/components/PageSkeleton";
import { StatusPill } from "@/components/StatusPill";

export function InternalLinkingClient({
  siteID = 0,
  initialSuggestions = [],
  initialBroken = [],
  initialOrphans = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [suggestions, setSuggestions] = useState(initialSuggestions);
  const [brokenLinks, setBrokenLinks] = useState(initialBroken);
  const [orphanPages, setOrphanPages] = useState(initialOrphans);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const canEdit = userRole === "admin" || userRole === "editor";

  async function reload() {
    if (!siteID) return;
    const res = await apiRequest(`/api/v1/internal-links?site_id=${siteID}`);
    setSuggestions(res?.suggestions || []);
    setBrokenLinks(res?.broken_links || []);
    setOrphanPages(res?.orphan_pages || []);
  }

  async function handleAnalyze() {
    if (!siteID || !canEdit) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/internal-links/analyze", {
        method: "POST",
        body: { site_id: siteID },
      });
      await reload();
      setNotice(`Scanned ${res?.pages_scanned || 0} crawled pages and generated ${res?.suggestions_created || 0} new internal link suggestion(s).`);
    } catch (err) {
      setError(err?.message || "Failed to analyze internal links.");
    } finally {
      setBusy(false);
    }
  }

  async function handleDecision(id, status, queueTask = false) {
    if (!canEdit) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(`/api/v1/internal-links/${id}`, {
        method: "PATCH",
        body: { status, queue_task: queueTask },
      });
      await reload();
      if (queueTask) {
        setNotice("Accepted suggestion and queued an autonomous agent internal-link task.");
      }
    } catch (err) {
      setError(err?.message || "Failed to update link suggestion.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">Internal Linking</h1>
          <p className="mt-1 text-sm text-slate-600">
            Detect broken internal links, orphan pages with zero inbound links, and contextual anchor opportunities across your website.
          </p>
        </div>
        <button
          type="button"
          disabled={!canEdit || !siteID || busy}
          onClick={handleAnalyze}
          className="inline-flex items-center gap-1.5 self-start rounded-lg bg-[#2F5BFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#2448D8] disabled:opacity-50"
        >
          <Play className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{busy ? "Analyzing Crawl..." : "Analyze Internal Links"}</span>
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

      {brokenLinks.length > 0 ? (
        <section className="rounded-xl border border-rose-200 bg-rose-50/60 p-5 space-y-2">
          <h2 className="text-sm font-semibold text-rose-900">Broken Internal Links Detected ({brokenLinks.length})</h2>
          <ul className="space-y-1 text-xs text-rose-800">
            {brokenLinks.slice(0, 10).map((b, i) => (
              <li key={i} className="font-mono">
                {b.target_url} (HTTP {b.target_status_code})
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {orphanPages.length > 0 ? (
        <section className="rounded-xl border border-amber-200 bg-amber-50/70 p-5 space-y-2">
          <h2 className="text-sm font-semibold text-amber-900">Pages With Zero Inbound Internal Links ({orphanPages.length})</h2>
          <div className="flex flex-wrap gap-2">
            {orphanPages.slice(0, 12).map((p) => (
              <span key={p.id} className="rounded-md border border-amber-200 bg-white px-2.5 py-1 font-mono text-xs text-amber-900">
                {p.url}
              </span>
            ))}
          </div>
        </section>
      ) : null}

      {busy && suggestions.length === 0 ? (
        <InlineCardSkeleton rows={3} />
      ) : suggestions.length === 0 ? (
        <EmptyState
          icon={Network}
          title="No internal link suggestions generated yet"
          description="Click Analyze Internal Links above after running a website crawl to discover orphan pages and contextual anchor recommendations."
        />
      ) : (
        <div className="space-y-3">
          {suggestions.map((s) => (
            <section key={s.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs text-xs">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="space-y-1">
                  <p className="font-semibold text-[#0B1220]">Anchor: &ldquo;{s.suggested_anchor}&rdquo;</p>
                  <p className="font-mono text-slate-600">
                    From <span className="text-slate-900">{s.source_url}</span> → <span className="text-[#2F5BFF]">{s.target_url}</span>
                  </p>
                  <p className="text-slate-600">{s.rationale}</p>
                </div>
                <StatusPill tone={s.status === "accepted" || s.status === "applied" ? "success" : s.status === "dismissed" ? "neutral" : "info"}>
                  {s.status}
                </StatusPill>
              </div>
              {canEdit && s.status === "suggested" ? (
                <div className="mt-3 flex flex-wrap gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => handleDecision(s.id, "accepted", true)}
                    className="rounded-md bg-[#2F5BFF] px-3 py-1 font-medium text-white hover:bg-[#2448D8] disabled:opacity-50"
                  >
                    Accept &amp; Queue Task
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => handleDecision(s.id, "dismissed", false)}
                    className="rounded-md border border-slate-200 bg-white px-3 py-1 font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
                  >
                    Dismiss
                  </button>
                </div>
              ) : null}
            </section>
          ))}
        </div>
      )}
    </div>
  );
}
