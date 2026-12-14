"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, Globe, Play, Sparkles } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatusPill } from "@/components/StatusPill";

function parsePillars(raw) {
  if (!raw) return [];
  try {
    const v = JSON.parse(raw);
    return Array.isArray(v) ? v : [];
  } catch {
    return [];
  }
}

export function CompetitorsClient({ siteID = 0, initialCompetitors = [], initialError = "", userRole = "viewer" }) {
  const [competitors, setCompetitors] = useState(initialCompetitors);
  const [urlInput, setUrlInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");

  const canEdit = userRole === "admin" || userRole === "editor";

  async function handleAnalyze(e) {
    e.preventDefault();
    if (!siteID || !urlInput.trim()) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/competitors/analyze", {
        method: "POST",
        body: { site_id: siteID, url: urlInput.trim() },
      });
      const list = await apiRequest(`/api/v1/competitors?site_id=${siteID}`);
      setCompetitors(list?.competitors || []);
      setUrlInput("");
      setNotice("Analyzed public competitor page safely via SSRF-protected HTTP fetcher.");
    } catch (err) {
      setError(err?.message || "Competitor page analysis failed.");
    } finally {
      setBusy(false);
    }
  }

  async function handleDiscover() {
    if (!siteID) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/competitors/discover", {
        method: "POST",
        body: { site_id: siteID },
      });
      const list = await apiRequest(`/api/v1/competitors?site_id=${siteID}`);
      setCompetitors(list?.competitors || []);
      const analyzed = res?.discovery?.competitors_analyzed || 0;
      const tasksCreated = res?.plan_summary?.tasks_created || 0;
      setNotice(`Discovered & verified ${analyzed} competitor page(s) and queued ${tasksCreated} autonomous SEO improvement task(s).`);
    } catch (err) {
      setError(err?.message || "Automatic competitor discovery failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">Competitor Research</h1>
          <p className="mt-1 text-sm text-slate-600">
            SSRF-protected analysis of publicly accessible competitor pages compared against Macwell Technologies&apos; real service pillars. Never scrapes search engine SERPs.
          </p>
        </div>
        <button
          type="button"
          disabled={!canEdit || !siteID || busy}
          onClick={handleDiscover}
          className="inline-flex items-center gap-1.5 self-start rounded-lg bg-slate-900 px-3 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
        >
          <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{busy ? "Discovering..." : "Auto-Discover Competitors & Plan Updates"}</span>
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

      <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
        <form onSubmit={handleAnalyze} className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <label className="flex-1 text-xs font-medium text-slate-600">
            Public Competitor Service Page URL (HTTP/HTTPS public domain only)
            <input
              type="url"
              required
              placeholder="https://example.com/services/custom-software"
              value={urlInput}
              onChange={(e) => setUrlInput(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-900"
            />
          </label>
          <button
            type="submit"
            disabled={!canEdit || !siteID || busy}
            className="inline-flex items-center justify-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
          >
            <Play className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{busy ? "Fetching..." : "Analyze Page Topics"}</span>
          </button>
        </form>
      </MotionSection>

      {competitors.length === 0 ? (
        <EmptyState
          icon={Globe}
          title="No competitor pages analyzed yet"
          description="Submit an explicitly authorized public competitor page above to extract its observed heading structure, word count, and overlapping Macwell service categories."
        />
      ) : (
        <MotionSection className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {competitors.map((c) => {
            const matched = parsePillars(c.matched_pillars_json);
            return (
              <div key={c.id} className="space-y-2 rounded-xl border border-slate-200 bg-white p-5 shadow-xs text-sm">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-slate-950">{c.competitor_domain}</span>
                  <StatusPill tone={c.status_code === 200 ? "success" : "warning"}>HTTP {c.status_code}</StatusPill>
                </div>
                <p className="truncate font-mono text-xs text-blue-700">{c.competitor_url}</p>
                <p className="font-medium text-slate-900">{c.title || "(No title extracted)"}</p>
                {c.h1_text ? <p className="text-xs text-slate-600">H1: {c.h1_text}</p> : null}
                <p className="text-xs text-slate-600">{c.gap_notes}</p>
                {matched.length > 0 ? (
                  <div className="flex flex-wrap gap-1.5 pt-1">
                    {matched.map((p) => (
                      <StatusPill key={p} tone="info">
                        {p}
                      </StatusPill>
                    ))}
                  </div>
                ) : null}
              </div>
            );
          })}
        </MotionSection>
      )}
    </div>
  );
}
