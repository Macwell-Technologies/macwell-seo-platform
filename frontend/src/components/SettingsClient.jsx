"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, Globe, Plus } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatusPill } from "@/components/StatusPill";

export function SettingsClient({ initialSites = [], initialError = "", userRole = "viewer" }) {
  const [sites, setSites] = useState(initialSites);
  const [domain, setDomain] = useState("macwelltechnologies.com");
  const [baseURL, setBaseURL] = useState("https://macwelltechnologies.com");
  const [displayName, setDisplayName] = useState("Macwell Technologies");
  const [isPrimary, setIsPrimary] = useState(true);
  const [error, setError] = useState(initialError);
  const [success, setSuccess] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const canWrite = userRole === "admin" || userRole === "editor";

  async function handleCreateSite(e) {
    e.preventDefault();
    setError("");
    setSuccess("");
    setSubmitting(true);
    try {
      const res = await apiRequest("/api/v1/sites", {
        method: "POST",
        body: {
          domain: domain.trim(),
          base_url: baseURL.trim(),
          display_name: displayName.trim(),
          is_primary: isPrimary,
        },
      });
      if (res?.site) {
        setSites((prev) => [...prev, res.site]);
        setSuccess(`Added ${res.site.domain} to monitored sites.`);
      }
    } catch (err) {
      setError(err?.message || "Failed to register website.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-950">Platform Settings</h1>
        <p className="mt-1 text-sm text-slate-600">
          Manage monitored properties, crawl safety defaults, and publishing mode controls.
        </p>
      </div>

      {error ? (
        <div role="alert" className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </div>
      ) : null}

      {success ? (
        <div role="status" className="flex items-start gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
          <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{success}</span>
        </div>
      ) : null}

      <MotionSection className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
            <h2 className="text-base font-semibold text-slate-950">Monitored Websites</h2>
            <p className="mt-1 text-xs text-slate-500">
              Verified properties configured in the `macwell_seo` database.
            </p>
            <div className="mt-4">
              {sites.length === 0 ? (
                <EmptyState
                  icon={Globe}
                  title="No websites registered yet"
                  description="Add https://macwelltechnologies.com using the form to prepare Phase 3 Search Console sync and Phase 4 technical crawls."
                />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {sites.map((site) => (
                    <li key={site.id} className="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:justify-between">
                      <div>
                        <p className="font-medium text-slate-900">{site.display_name}</p>
                        <p className="text-xs text-slate-500">{site.base_url}</p>
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        {site.is_primary ? <StatusPill tone="info">Primary</StatusPill> : null}
                        <StatusPill tone="neutral">{site.crawl_delay_ms}ms delay</StatusPill>
                        <StatusPill tone="success">robots.txt enforced</StatusPill>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </section>
        </div>

        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <h2 className="text-base font-semibold text-slate-950">Register Property</h2>
          <p className="mt-1 text-xs text-slate-500">
            Requires admin or editor permissions.
          </p>
          <form onSubmit={handleCreateSite} className="mt-4 space-y-3.5">
            <div>
              <label htmlFor="site-domain" className="block text-xs font-medium text-slate-700">
                Domain
              </label>
              <input
                id="site-domain"
                type="text"
                required
                disabled={!canWrite || submitting}
                value={domain}
                onChange={(e) => setDomain(e.target.value)}
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 disabled:bg-slate-50"
              />
            </div>
            <div>
              <label htmlFor="site-url" className="block text-xs font-medium text-slate-700">
                Base URL
              </label>
              <input
                id="site-url"
                type="url"
                required
                disabled={!canWrite || submitting}
                value={baseURL}
                onChange={(e) => setBaseURL(e.target.value)}
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 disabled:bg-slate-50"
              />
            </div>
            <div>
              <label htmlFor="site-name" className="block text-xs font-medium text-slate-700">
                Display Name
              </label>
              <input
                id="site-name"
                type="text"
                required
                disabled={!canWrite || submitting}
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900 disabled:bg-slate-50"
              />
            </div>
            <label className="flex items-center gap-2 text-xs text-slate-700">
              <input
                type="checkbox"
                disabled={!canWrite || submitting}
                checked={isPrimary}
                onChange={(e) => setIsPrimary(e.target.checked)}
                className="rounded border-slate-300 text-blue-600"
              />
              <span>Primary target property</span>
            </label>
            <button
              type="submit"
              disabled={!canWrite || submitting}
              className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{submitting ? "Saving..." : "Add Site"}</span>
            </button>
          </form>
        </section>
      </MotionSection>
    </div>
  );
}
