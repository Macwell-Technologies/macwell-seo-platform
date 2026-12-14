"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2, Globe, Link2, Plug, RefreshCw, ShieldAlert, Unplug } from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatusPill } from "@/components/StatusPill";

const PROVIDERS = [
  {
    id: "google_search_console",
    name: "Google Search Console",
    requiredLabel: "Core Integration",
    description:
      "Authorizes official Search Analytics queries, sitemap submission, and paced URL Inspection checks (2,000 QPD).",
  },
  {
    id: "google_analytics_4",
    name: "Google Analytics 4",
    requiredLabel: "Optional",
    description:
      "Adds organic landing page sessions, engagement rates, and configured conversions via GA4 Data API v1beta.",
  },
  {
    id: "google_business_profile",
    name: "Google Business Profile",
    requiredLabel: "Optional · Gated",
    description:
      "Probes verified Business Profile access. Starts at 0 QPM until Google approves Basic API access (60+ day verified profile).",
  },
];

function statusTone(status) {
  switch (status) {
    case "connected":
    case "approved":
      return "success";
    case "pending_approval":
    case "expired":
      return "warning";
    case "revoked":
    case "error":
      return "danger";
    default:
      return "neutral";
  }
}

export function IntegrationsClient({ initialData, initialError = "", userRole = "viewer", queryNotice = {} }) {
  const [data, setData] = useState(initialData);
  const [error, setError] = useState(queryNotice.oauthError || initialError);
  const [success, setSuccess] = useState(
    queryNotice.connected ? `Connected ${queryNotice.connected.replaceAll("_", " ")} successfully.` : ""
  );
  const [busyKey, setBusyKey] = useState("");
  const [gscReadOnly, setGscReadOnly] = useState(false);
  const [gscProps, setGscProps] = useState([]);
  const [ga4Props, setGa4Props] = useState([]);
  const [manualProperty, setManualProperty] = useState({});

  const isAdmin = userRole === "admin";
  const canEdit = userRole === "admin" || userRole === "editor";
  const siteID = data?.active_site_id || 0;
  const oauthConfigured = Boolean(data?.google_oauth_configured);
  const connections = data?.connections || {};
  const cursors = data?.sync_cursors || {};
  const quotas = data?.quota_usage || {};

  async function refreshStatus() {
    const fresh = await apiRequest(`/api/v1/integrations/status${siteID ? `?site_id=${siteID}` : ""}`);
    setData(fresh);
  }

  async function handleConnect(provider) {
    setError("");
    setSuccess("");
    setBusyKey(`connect:${provider}`);
    try {
      const res = await apiRequest("/api/v1/integrations/google/connect", {
        method: "POST",
        body: {
          site_id: siteID,
          provider,
          read_only: provider === "google_search_console" ? gscReadOnly : false,
        },
      });
      if (res?.auth_url) {
        window.location.assign(res.auth_url);
      }
    } catch (err) {
      setError(err?.message || "Unable to initiate Google OAuth flow.");
    } finally {
      setBusyKey("");
    }
  }

  async function handleDisconnect(provider) {
    setError("");
    setSuccess("");
    setBusyKey(`disconnect:${provider}`);
    try {
      await apiRequest("/api/v1/integrations/google/disconnect", {
        method: "POST",
        body: { site_id: siteID, provider },
      });
      await refreshStatus();
      setSuccess(`Disconnected ${provider.replaceAll("_", " ")}.`);
    } catch (err) {
      setError(err?.message || "Failed to disconnect integration.");
    } finally {
      setBusyKey("");
    }
  }

  async function handleDiscoverProperties(provider) {
    setError("");
    setBusyKey(`discover:${provider}`);
    try {
      if (provider === "google_search_console") {
        const res = await apiRequest(`/api/v1/gsc/properties?site_id=${siteID}`);
        setGscProps(res?.properties || []);
      } else if (provider === "google_analytics_4") {
        const res = await apiRequest(`/api/v1/ga4/properties?site_id=${siteID}`);
        setGa4Props(res?.properties || []);
      }
    } catch (err) {
      setError(err?.message || "Failed to discover Google properties.");
    } finally {
      setBusyKey("");
    }
  }

  async function handleSelectProperty(provider, propertyURI) {
    if (!propertyURI) return;
    setError("");
    setSuccess("");
    setBusyKey(`select:${provider}`);
    try {
      const endpoint =
        provider === "google_search_console" ? "/api/v1/gsc/properties/select" : "/api/v1/ga4/properties/select";
      await apiRequest(endpoint, {
        method: "POST",
        body: { site_id: siteID, property_uri: propertyURI },
      });
      await refreshStatus();
      setSuccess(`Saved selected property (${propertyURI}).`);
    } catch (err) {
      setError(err?.message || "Failed to save selected property.");
    } finally {
      setBusyKey("");
    }
  }

  async function handleSyncNow(provider) {
    setError("");
    setSuccess("");
    setBusyKey(`sync:${provider}`);
    try {
      if (provider === "google_search_console") {
        const res = await apiRequest("/api/v1/gsc/sync", { method: "POST", body: { site_id: siteID } });
        setSuccess(
          `Synced ${res?.sync?.rows_synced ?? 0} Search Analytics rows and ${res?.sync?.sitemaps_synced ?? 0} sitemaps.`
        );
      } else if (provider === "google_analytics_4") {
        const res = await apiRequest("/api/v1/ga4/sync", { method: "POST", body: { site_id: siteID } });
        setSuccess(`Synced ${res?.rows_synced ?? 0} GA4 organic landing page rows.`);
      } else if (provider === "google_business_profile") {
        const res = await apiRequest("/api/v1/gbp/sync", { method: "POST", body: { site_id: siteID } });
        setSuccess(res?.gbp?.message || "Checked Google Business Profile status.");
      }
      await refreshStatus();
    } catch (err) {
      setError(err?.message || "Synchronization failed.");
    } finally {
      setBusyKey("");
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-950">Google Integrations</h1>
        <p className="mt-1 text-sm text-slate-600">
          Connect official Google APIs using encrypted OAuth 2.0 tokens. Access and refresh tokens remain strictly on the Go backend.
        </p>
      </div>

      {!oauthConfigured ? (
        <div className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
          <div className="flex items-start gap-2.5">
            <ShieldAlert className="mt-0.5 h-5 w-5 shrink-0 text-amber-700" aria-hidden="true" />
            <div>
              <p className="font-semibold">One-Time Google OAuth Setup Required</p>
              <p className="mt-1 text-xs text-amber-800">
                Set <code>GOOGLE_OAUTH_CLIENT_ID</code>, <code>GOOGLE_OAUTH_CLIENT_SECRET</code>, and{" "}
                <code>GOOGLE_OAUTH_REDIRECT_URL</code> in the server <code>.env</code> before connecting Google Search
                Console, GA4, or Business Profile.
              </p>
            </div>
          </div>
        </div>
      ) : null}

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

      {!siteID ? (
        <EmptyState
          icon={Globe}
          title="Register a website property first"
          description="Add https://macwelltechnologies.com under Settings before connecting Google Search Console or Analytics."
        />
      ) : (
        <MotionSection className="grid grid-cols-1 gap-6 lg:grid-cols-3">
          {PROVIDERS.map((prov) => {
            const conn = connections[prov.id];
            const status = conn?.status || "not_connected";
            const isConnected = status === "connected" || status === "pending_approval";
            const cursor = cursors[prov.id];
            const quota = quotas[prov.id];
            const discoveredList = prov.id === "google_search_console" ? gscProps : prov.id === "google_analytics_4" ? ga4Props : [];

            return (
              <section key={prov.id} className="flex flex-col justify-between rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-xs font-medium text-slate-500">{prov.requiredLabel}</p>
                      <h2 className="mt-0.5 text-base font-semibold text-slate-950">{prov.name}</h2>
                    </div>
                    <StatusPill tone={statusTone(status)}>{status}</StatusPill>
                  </div>
                  <p className="mt-2.5 text-xs leading-relaxed text-slate-600">{prov.description}</p>

                  {conn ? (
                    <dl className="mt-4 space-y-1.5 rounded-lg bg-slate-50 p-3 text-xs">
                      <div className="flex justify-between gap-2">
                        <dt className="text-slate-500">Account</dt>
                        <dd className="truncate font-medium text-slate-800">{conn.account_email || "Authorized"}</dd>
                      </div>
                      <div className="flex justify-between gap-2">
                        <dt className="text-slate-500">Property</dt>
                        <dd className="truncate font-mono text-[11px] text-slate-800">{conn.property_uri || "Not selected"}</dd>
                      </div>
                      {cursor?.last_synced_date ? (
                        <div className="flex justify-between gap-2">
                          <dt className="text-slate-500">Last Synced</dt>
                          <dd className="font-medium text-slate-800">
                            {new Date(cursor.last_synced_date).toISOString().slice(0, 10)}
                          </dd>
                        </div>
                      ) : null}
                      {quota ? (
                        <div className="flex justify-between gap-2">
                          <dt className="text-slate-500">Today API Calls</dt>
                          <dd className="font-medium text-slate-800">{quota.requests_count}</dd>
                        </div>
                      ) : null}
                      {conn.last_error ? (
                        <p className="pt-1 text-[11px] text-amber-700">{conn.last_error}</p>
                      ) : null}
                    </dl>
                  ) : null}

                  {prov.id === "google_search_console" && !isConnected ? (
                    <label className="mt-4 flex items-center gap-2 text-xs text-slate-600">
                      <input
                        type="checkbox"
                        checked={gscReadOnly}
                        onChange={(e) => setGscReadOnly(e.target.checked)}
                        className="rounded border-slate-300 text-blue-600"
                      />
                      <span>Read-only scope (disables sitemap submission)</span>
                    </label>
                  ) : null}

                  {isConnected && (prov.id === "google_search_console" || prov.id === "google_analytics_4") ? (
                    <div className="mt-4 space-y-2 border-t border-slate-100 pt-3">
                      <button
                        type="button"
                        disabled={!canEdit || busyKey !== ""}
                        onClick={() => handleDiscoverProperties(prov.id)}
                        className="text-xs font-medium text-blue-600 hover:text-blue-800 disabled:opacity-50"
                      >
                        {busyKey === `discover:${prov.id}` ? "Loading properties..." : "Discover accessible properties"}
                      </button>

                      {discoveredList.length > 0 ? (
                        <div className="space-y-1.5">
                          {discoveredList.map((item) => {
                            const val = item.site_url || item.property;
                            return (
                              <button
                                key={val}
                                type="button"
                                onClick={() => handleSelectProperty(prov.id, val)}
                                className="flex w-full items-center justify-between rounded-lg border border-slate-200 px-2.5 py-1.5 text-left text-xs hover:border-blue-400 hover:bg-blue-50"
                              >
                                <span className="truncate font-mono">{val}</span>
                                <span className="ml-2 shrink-0 text-[10px] text-slate-500">
                                  {item.permission_level || item.display_name}
                                </span>
                              </button>
                            );
                          })}
                        </div>
                      ) : (
                        <div className="flex gap-1.5">
                          <input
                            type="text"
                            placeholder={
                              prov.id === "google_search_console" ? "sc-domain:macwelltechnologies.com" : "properties/123456789"
                            }
                            value={manualProperty[prov.id] || ""}
                            onChange={(e) => setManualProperty((p) => ({ ...p, [prov.id]: e.target.value }))}
                            className="min-w-0 flex-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs"
                          />
                          <button
                            type="button"
                            disabled={!canEdit || busyKey !== ""}
                            onClick={() => handleSelectProperty(prov.id, manualProperty[prov.id])}
                            className="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                          >
                            Save
                          </button>
                        </div>
                      )}
                    </div>
                  ) : null}
                </div>

                <div className="mt-5 flex flex-wrap gap-2 border-t border-slate-100 pt-4">
                  {!isConnected ? (
                    <button
                      type="button"
                      disabled={!isAdmin || !oauthConfigured || busyKey !== ""}
                      onClick={() => handleConnect(prov.id)}
                      className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg bg-blue-600 px-3 py-2 text-xs font-medium text-white hover:bg-blue-700 disabled:cursor-not-allowed disabled:opacity-50"
                    >
                      <Plug className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{busyKey === `connect:${prov.id}` ? "Redirecting..." : "Connect Google"}</span>
                    </button>
                  ) : (
                    <>
                      <button
                        type="button"
                        disabled={!canEdit || busyKey !== ""}
                        onClick={() => handleSyncNow(prov.id)}
                        className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg bg-slate-900 px-3 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                      >
                        <RefreshCw
                          className={`h-3.5 w-3.5 ${busyKey === `sync:${prov.id}` ? "animate-spin" : ""}`}
                          aria-hidden="true"
                        />
                        <span>{busyKey === `sync:${prov.id}` ? "Syncing..." : "Sync Now"}</span>
                      </button>
                      <button
                        type="button"
                        disabled={!isAdmin || busyKey !== ""}
                        onClick={() => handleConnect(prov.id)}
                        className="inline-flex items-center justify-center gap-1 rounded-lg border border-slate-200 px-2.5 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                        title="Reconnect OAuth"
                      >
                        <Link2 className="h-3.5 w-3.5" aria-hidden="true" />
                      </button>
                      <button
                        type="button"
                        disabled={!isAdmin || busyKey !== ""}
                        onClick={() => handleDisconnect(prov.id)}
                        className="inline-flex items-center justify-center gap-1 rounded-lg border border-rose-200 px-2.5 py-2 text-xs font-medium text-rose-700 hover:bg-rose-50 disabled:opacity-50"
                        title="Disconnect & Revoke"
                      >
                        <Unplug className="h-3.5 w-3.5" aria-hidden="true" />
                      </button>
                    </>
                  )}
                </div>
              </section>
            );
          })}
        </MotionSection>
      )}

      <MotionSection className="grid grid-cols-1 gap-4 lg:grid-cols-2 xl:grid-cols-4">
        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-900">GitHub Repository Automation</h2>
              <p className="mt-1 text-xs text-slate-500">Platform repo {data?.github_repo || "Macwell-Technologies/macwell-seo-platform"}</p>
            </div>
            <StatusPill tone={data?.github_configured ? "success" : "neutral"}>
              {data?.github_configured ? "Configured" : "Setup Required"}
            </StatusPill>
          </div>
          <p className="mt-3 text-xs text-slate-600">
            {data?.github_configured
              ? `Token configured on server (${data?.github_pr_only !== false ? "PR-only protected workflow" : "branch workflow"}). Tokens remain redacted from browser responses.`
              : "Set GITHUB_TOKEN, GITHUB_OWNER, and GITHUB_REPO in server environment to enable isolated branch and pull-request execution."}
          </p>
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-900">Separate Website Repository</h2>
              <p className="mt-1 text-xs text-slate-500">
                {data?.website_repo || "Not connected"} ({data?.website_repo_framework || "nextjs-ts-pnpm"})
              </p>
            </div>
            <StatusPill tone={data?.website_repo_configured ? "success" : "neutral"}>
              {data?.website_repo_configured ? "Configured" : "Setup Required"}
            </StatusPill>
          </div>
          <p className="mt-3 text-xs text-slate-600">
            {data?.website_repo_configured
              ? `Isolated ${data?.website_pr_only !== false ? "PR-only" : "branch"} adapter enabled for website SEO proposals; requires pnpm lint & pnpm build CI before deploy.`
              : "Set WEBSITE_REPO_OWNER, WEBSITE_REPO_NAME, and WEBSITE_REPO_TOKEN on server to route website SEO PRs cleanly."}
          </p>
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-900">AI Provider Pool &amp; Peer Reviewer</h2>
              <p className="mt-1 text-xs text-slate-500">{data?.litellm_model ? `Author: ${data.litellm_model}` : "Advisory reasoning, drafting & cross-model verification"}</p>
            </div>
            <StatusPill tone={data?.litellm_configured ? "success" : "neutral"}>
              {data?.litellm_configured ? (data?.ai_reviewer_configured ? "Multi-Provider + Peer Review" : "Configured") : "Optional · Deterministic Mode"}
            </StatusPill>
          </div>
          <p className="mt-3 text-xs text-slate-600">
            {data?.litellm_configured
              ? "OpenAI-compatible providers run with daily token/USD budgets, failover, and strict deterministic safety bounds."
              : "Optional: configure LITELLM_* (Author), AI_REVIEWER_* (Cross-model verifier), and AI_SECONDARY_*. Core audits run deterministically without AI."}
          </p>
          {Array.isArray(data?.ai_providers) && data.ai_providers.length > 0 ? (
            <ul className="mt-3 space-y-1 border-t border-slate-100 pt-2 text-[11px] text-slate-500">
              {data.ai_providers.map((p) => (
                <li key={`${p.name}-${p.role}`} className="flex items-center justify-between gap-2">
                  <span className="font-medium text-slate-700">{p.role}</span>
                  <span className="truncate font-mono">{p.model}</span>
                </li>
              ))}
            </ul>
          ) : null}
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-2xs">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-900">PageSpeed Insights v5 API</h2>
              <p className="mt-1 text-xs text-slate-500">Lab Lighthouse + CrUX field telemetry</p>
            </div>
            <StatusPill tone={data?.psi_api_configured ? "success" : "neutral"}>
              {data?.psi_api_configured ? "Configured" : "Setup Required"}
            </StatusPill>
          </div>
          <p className="mt-3 text-xs text-slate-600">
            {data?.psi_api_configured
              ? "GOOGLE_PSI_API_KEY configured on backend with 6-hour caching and daily soft quota cap."
              : "Set GOOGLE_PSI_API_KEY on the backend to enable quota-guarded mobile and desktop Core Web Vitals checks."}
          </p>
        </section>
      </MotionSection>
    </div>
  );
}
