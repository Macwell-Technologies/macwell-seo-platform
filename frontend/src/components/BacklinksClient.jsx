"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, ExternalLink, Link2, Sparkles } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { InlineCardSkeleton } from "@/components/PageSkeleton";
import { StatusPill } from "@/components/StatusPill";

function outreachTone(st) {
  if (st === "live" || st === "approved") return "success";
  if (st === "contacted" || st === "drafted") return "info";
  if (st === "declined") return "danger";
  return "neutral";
}

export function BacklinksClient({ siteID = 0, initialOpportunities = [], initialRecords = [], initialError = "", userRole = "viewer" }) {
  const [opportunities, setOpportunities] = useState(initialOpportunities);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const canEdit = userRole === "admin" || userRole === "editor";

  async function handleDiscover() {
    if (!siteID || !canEdit) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/backlinks/discover", {
        method: "POST",
        body: { site_id: siteID },
      });
      setOpportunities(res?.opportunities || []);
      setNotice("Populated verified ethical directories, developer publications, and company profile channels.");
    } catch (err) {
      setError(err?.message || "Failed to load backlink opportunities.");
    } finally {
      setBusy(false);
    }
  }

  async function handleStatus(opp, nextStatus) {
    if (!canEdit) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(`/api/v1/backlinks/${opp.id}`, {
        method: "PATCH",
        body: {
          outreach_status: nextStatus,
          draft_subject: opp.draft_subject,
          draft_body: opp.draft_body,
          notes: opp.notes,
        },
      });
      const res = await apiRequest(`/api/v1/backlinks?site_id=${siteID}`);
      setOpportunities(res?.opportunities || []);
    } catch (err) {
      setError(err?.message || "Failed to update outreach status.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">Backlink Opportunities</h1>
          <p className="mt-1 text-sm text-slate-600">
            Manage ethical business directories, technical publications, and partner outreach. Never uses spam links or paid schemes.
          </p>
        </div>
        <button
          type="button"
          disabled={!canEdit || !siteID || busy}
          onClick={handleDiscover}
          className="inline-flex items-center gap-1.5 self-start rounded-lg bg-[#2F5BFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#2448D8] disabled:opacity-50"
        >
          <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{busy ? "Finding Channels..." : "Discover Verified Opportunities"}</span>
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

      {busy && opportunities.length === 0 ? (
        <InlineCardSkeleton rows={3} />
      ) : opportunities.length === 0 ? (
        <EmptyState
          icon={Link2}
          title="No backlink outreach opportunities saved yet"
          description="Click Discover Verified Opportunities above to seed trusted software directories and engineering publications cleanly."
        />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {opportunities.map((opp) => (
            <section key={opp.id} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-3 text-xs">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <h2 className="text-sm font-semibold text-[#0B1220]">{opp.domain}</h2>
                  {opp.opportunity_url ? (
                    <a
                      href={opp.opportunity_url}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 font-mono text-[#2F5BFF] hover:underline"
                    >
                      <span className="truncate max-w-xs">{opp.opportunity_url}</span>
                      <ExternalLink className="h-3 w-3 shrink-0" aria-hidden="true" />
                    </a>
                  ) : null}
                </div>
                <div className="flex items-center gap-1.5">
                  <StatusPill tone="neutral">{opp.category}</StatusPill>
                  <StatusPill tone={outreachTone(opp.outreach_status)}>{opp.outreach_status}</StatusPill>
                </div>
              </div>
              {opp.draft_subject ? <p className="font-medium text-slate-900">{opp.draft_subject}</p> : null}
              {opp.draft_body ? <p className="leading-relaxed text-slate-600">{opp.draft_body}</p> : null}
              {canEdit ? (
                <div className="flex items-center justify-between border-t border-slate-100 pt-2">
                  <span className="text-slate-500">{opp.notes}</span>
                  <select
                    aria-label={`Outreach status for ${opp.domain}`}
                    value={opp.outreach_status}
                    onChange={(e) => handleStatus(opp, e.target.value)}
                    className="rounded-md border border-slate-300 bg-white px-2 py-1 text-xs text-slate-800"
                  >
                    <option value="identified">Identified</option>
                    <option value="drafted">Drafted</option>
                    <option value="contacted">Contacted</option>
                    <option value="approved">Approved</option>
                    <option value="live">Live</option>
                    <option value="declined">Declined</option>
                  </select>
                </div>
              ) : null}
            </section>
          ))}
        </div>
      )}

      {initialRecords.length > 0 ? (
        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <h2 className="text-sm font-semibold text-[#0B1220]">Verified External Backlinks ({initialRecords.length})</h2>
          <ul className="mt-3 divide-y divide-slate-100 text-xs">
            {initialRecords.map((r) => (
              <li key={r.id} className="flex items-center justify-between py-2">
                <span className="truncate font-mono text-slate-700">{r.source_url}</span>
                <StatusPill tone="info">{r.data_source}</StatusPill>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}
