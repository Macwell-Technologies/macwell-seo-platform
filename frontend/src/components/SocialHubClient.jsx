"use client";

import { useState } from "react";
import {
  AlertCircle,
  CheckCircle2,
  Clipboard,
  ClipboardCheck,
  ExternalLink,
  Plus,
  Send,
  Settings2,
  Share2,
  Sparkles,
} from "lucide-react";
import { apiRequest } from "@/lib/api";
import { EmptyState } from "@/components/EmptyState";
import { StatusPill } from "@/components/StatusPill";

function parseJSON(raw, fallback) {
  if (!raw) return fallback;
  if (typeof raw === "object") return raw;
  try {
    return JSON.parse(raw);
  } catch {
    return fallback;
  }
}

const TARGET_HINT = {
  google_business_profile: "GBP Location Resource ID (e.g. accounts/1/locations/2 or leave blank to auto-detect)",
  instagram: "Instagram Business User ID (numeric IG Graph ID)",
  facebook: "Facebook Page ID (numeric Meta Page ID)",
  linkedin: "LinkedIn Author URN (e.g. urn:li:organization:123456)",
  x: "Optional X User ID / handle",
  github: "Optional GitHub handle or owner/repo",
  clutch: "Clutch does not offer a public posting API (uses 1-click Copy & Track)",
};

export function SocialHubClient({
  siteID = 0,
  initialChannels = [],
  initialPosts = [],
  initialError = "",
  userRole = "viewer",
}) {
  const [channels, setChannels] = useState(initialChannels);
  const [posts, setPosts] = useState(initialPosts);
  const [error, setError] = useState(initialError);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const [editingPlatform, setEditingPlatform] = useState("");
  const [channelForm, setChannelForm] = useState({
    display_name: "",
    profile_url: "",
    handle: "",
    publish_mode: "manual_copy",
    target_identifier: "",
    api_token: "",
    clear_token: false,
    is_enabled: true,
  });

  const [showAddChannel, setShowAddChannel] = useState(false);
  const [newChannelForm, setNewChannelForm] = useState({
    platform: "",
    display_name: "",
    profile_url: "",
    handle: "",
  });

  const enabledDefaultPlatforms = (initialChannels || [])
    .filter((c) => c.is_enabled)
    .map((c) => c.platform);

  const [selectedPlatforms, setSelectedPlatforms] = useState(
    enabledDefaultPlatforms.length > 0
      ? enabledDefaultPlatforms
      : ["google_business_profile", "instagram", "facebook", "linkedin", "x", "github", "clutch"]
  );
  const [composer, setComposer] = useState({
    title: "",
    base_content: "",
    link_url: "https://macwelltechnologies.com",
    image_url: "",
  });
  const [variants, setVariants] = useState({});
  const [activeTab, setActiveTab] = useState("google_business_profile");
  const [copiedKey, setCopiedKey] = useState("");
  const [manualLinks, setManualLinks] = useState({});

  const canEdit = userRole === "admin" || userRole === "editor";

  async function refreshAll() {
    if (!siteID) return;
    const [chRes, pRes] = await Promise.all([
      apiRequest(`/api/v1/social/channels?site_id=${siteID}`),
      apiRequest(`/api/v1/social/posts?site_id=${siteID}`),
    ]);
    setChannels(chRes?.channels || []);
    setPosts(pRes?.posts || []);
  }

  function startEditChannel(ch) {
    setEditingPlatform(ch.platform);
    setChannelForm({
      display_name: ch.display_name || "",
      profile_url: ch.profile_url || "",
      handle: ch.handle || "",
      publish_mode: ch.publish_mode || "manual_copy",
      target_identifier: ch.target_identifier || "",
      api_token: "",
      clear_token: false,
      is_enabled: Boolean(ch.is_enabled),
    });
  }

  async function handleSaveChannel(e) {
    e.preventDefault();
    if (!siteID || !canEdit || !editingPlatform) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/api/v1/social/channels/${encodeURIComponent(editingPlatform)}`, {
        method: "PUT",
        body: {
          site_id: siteID,
          ...channelForm,
        },
      });
      await refreshAll();
      setEditingPlatform("");
      setNotice(`Saved settings for ${editingPlatform}. Tokens remain encrypted server-side.`);
    } catch (err) {
      setError(err?.message || "Failed to update social channel.");
    } finally {
      setBusy(false);
    }
  }

  async function handleAddChannel(e) {
    e.preventDefault();
    if (!siteID || !canEdit || !newChannelForm.platform.trim() || !newChannelForm.display_name.trim()) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/social/channels", {
        method: "POST",
        body: {
          site_id: siteID,
          ...newChannelForm,
          publish_mode: "manual_copy",
          is_enabled: true,
        },
      });
      setNewChannelForm({ platform: "", display_name: "", profile_url: "", handle: "" });
      setShowAddChannel(false);
      await refreshAll();
      setNotice("Added custom publishing channel.");
    } catch (err) {
      setError(err?.message || "Failed to create social channel.");
    } finally {
      setBusy(false);
    }
  }

  function togglePlatform(plat) {
    setSelectedPlatforms((prev) => {
      const exists = prev.includes(plat);
      const next = exists ? prev.filter((p) => p !== plat) : [...prev, plat];
      if (!exists) setActiveTab(plat);
      return next;
    });
  }

  async function handleAdaptVariants() {
    if (!siteID || !canEdit || !composer.title.trim() || !composer.base_content.trim()) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/social/posts/adapt", {
        method: "POST",
        body: {
          site_id: siteID,
          title: composer.title.trim(),
          base_content: composer.base_content.trim(),
          link_url: composer.link_url.trim(),
          platforms: selectedPlatforms,
        },
      });
      setVariants(res?.variants || {});
      if (selectedPlatforms.length > 0 && !selectedPlatforms.includes(activeTab)) {
        setActiveTab(selectedPlatforms[0]);
      }
      setNotice(`Tailored platform copy prepared using ${res?.model_used || "formatter"}. Review each tab below before publishing.`);
    } catch (err) {
      setError(err?.message || "Failed to adapt platform variants.");
    } finally {
      setBusy(false);
    }
  }

  async function handleCreatePost(publishNow) {
    if (!siteID || !canEdit || !composer.title.trim() || !composer.base_content.trim() || selectedPlatforms.length === 0) {
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const res = await apiRequest("/api/v1/social/posts", {
        method: "POST",
        body: {
          site_id: siteID,
          title: composer.title.trim(),
          base_content: composer.base_content.trim(),
          link_url: composer.link_url.trim(),
          image_url: composer.image_url.trim(),
          target_platforms: selectedPlatforms,
          platform_variants: variants,
          publish_now: publishNow,
        },
      });
      await refreshAll();
      setComposer((prev) => ({ ...prev, title: "", base_content: "", image_url: "" }));
      setVariants({});
      setNotice(
        publishNow
          ? `Processed distribution for post #${res?.post?.id || ""}. API-connected channels posted automatically; manual channels are ready to copy below.`
          : "Saved draft post cleanly."
      );
    } catch (err) {
      setError(err?.message || "Failed to save or publish post.");
    } finally {
      setBusy(false);
    }
  }

  async function handleRetryPublish(postID) {
    if (!canEdit) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/api/v1/social/posts/${postID}/publish`, { method: "POST", body: {} });
      await refreshAll();
      setNotice(`Re-ran distribution for post #${postID}.`);
    } catch (err) {
      setError(err?.message || "Failed to distribute post.");
    } finally {
      setBusy(false);
    }
  }

  async function handleMarkPublished(postID, platform) {
    if (!canEdit) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(`/api/v1/social/posts/${postID}/mark-published`, {
        method: "POST",
        body: {
          platform,
          external_post_url: (manualLinks[`${postID}:${platform}`] || "").trim(),
        },
      });
      await refreshAll();
      setNotice(`Marked ${platform} post #${postID} as published.`);
    } catch (err) {
      setError(err?.message || "Failed to record published URL.");
    } finally {
      setBusy(false);
    }
  }

  async function handleCopyText(key, text) {
    try {
      if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text || "");
      }
      setCopiedKey(key);
      setTimeout(() => setCopiedKey(""), 2000);
    } catch {
      setError("Clipboard copy failed in this browser context.");
    }
  }

  const channelMap = Object.fromEntries((channels || []).map((c) => [c.platform, c]));

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-950">
            Multi-Platform Publishing Hub
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Draft once, tailor with AI + peer review, and publish across Google Business Profile, Instagram, Facebook, LinkedIn, X, GitHub, and Clutch from one place.
          </p>
        </div>
        {canEdit ? (
          <button
            type="button"
            onClick={() => setShowAddChannel((v) => !v)}
            className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50"
          >
            <Plus className="size-4" />
            Add Channel
          </button>
        ) : null}
      </div>

      {error ? (
        <div className="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertCircle className="mt-0.5 size-4 shrink-0" />
          <span>{error}</span>
        </div>
      ) : null}
      {notice ? (
        <div className="flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
          <CheckCircle2 className="mt-0.5 size-4 shrink-0" />
          <span>{notice}</span>
        </div>
      ) : null}

      {showAddChannel ? (
        <form onSubmit={handleAddChannel} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-3">
          <h2 className="text-sm font-semibold text-slate-950">Add Custom Platform Channel</h2>
          <div className="grid gap-3 md:grid-cols-4">
            <input
              type="text"
              placeholder="Platform slug (e.g. youtube)"
              value={newChannelForm.platform}
              onChange={(e) => setNewChannelForm((f) => ({ ...f, platform: e.target.value }))}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              required
            />
            <input
              type="text"
              placeholder="Display name (e.g. YouTube)"
              value={newChannelForm.display_name}
              onChange={(e) => setNewChannelForm((f) => ({ ...f, display_name: e.target.value }))}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
              required
            />
            <input
              type="url"
              placeholder="Profile URL (https://...)"
              value={newChannelForm.profile_url}
              onChange={(e) => setNewChannelForm((f) => ({ ...f, profile_url: e.target.value }))}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <div className="flex gap-2">
              <input
                type="text"
                placeholder="Handle"
                value={newChannelForm.handle}
                onChange={(e) => setNewChannelForm((f) => ({ ...f, handle: e.target.value }))}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <button
                type="submit"
                disabled={busy}
                className="shrink-0 rounded-lg bg-[#0B1220] px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
              >
                Save
              </button>
            </div>
          </div>
        </form>
      ) : null}

      {/* Connected Channels Grid */}
      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-slate-950">Connected Profiles &amp; Publishing Channels</h2>
          <span className="text-xs text-slate-500">Tokens encrypted with AES-256-GCM; never exposed in browser</span>
        </div>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {(channels || []).map((ch) => (
            <div key={ch.platform} className="flex flex-col justify-between rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <div className="space-y-1.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-semibold text-slate-950">{ch.display_name}</span>
                  <StatusPill
                    status={ch.publish_mode === "official_api" ? "connected" : "pending"}
                    label={ch.publish_mode === "official_api" ? (ch.has_api_token ? "API Ready" : "API Setup") : "Manual Copy"}
                  />
                </div>
                <p className="truncate text-xs text-slate-500">{ch.handle || ch.platform}</p>
                {ch.profile_url ? (
                  <a
                    href={ch.profile_url}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 truncate text-xs font-medium text-[#2F5BFF] hover:underline"
                  >
                    <ExternalLink className="size-3 shrink-0" />
                    <span className="truncate">{ch.profile_url.replace(/^https?:\/\//, "")}</span>
                  </a>
                ) : (
                  <span className="text-xs text-amber-700">Profile URL not added yet</span>
                )}
              </div>
              {canEdit ? (
                <div className="mt-3 pt-2 border-t border-slate-100 flex items-center justify-between">
                  <span className="text-[11px] text-slate-400">
                    {ch.is_enabled ? "Enabled" : "Paused"}
                  </span>
                  <button
                    type="button"
                    onClick={() => (editingPlatform === ch.platform ? setEditingPlatform("") : startEditChannel(ch))}
                    className="inline-flex items-center gap-1 text-xs font-semibold text-slate-700 hover:text-[#2F5BFF]"
                  >
                    <Settings2 className="size-3.5" />
                    Configure
                  </button>
                </div>
              ) : null}
            </div>
          ))}
        </div>

        {editingPlatform ? (
          <form onSubmit={handleSaveChannel} className="rounded-xl border border-blue-200 bg-blue-50/40 p-5 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold text-slate-950">
                Configure Channel: {channelMap[editingPlatform]?.display_name || editingPlatform}
              </h3>
              <button type="button" onClick={() => setEditingPlatform("")} className="text-xs text-slate-500 hover:text-slate-800">
                Close
              </button>
            </div>
            <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
              <div>
                <label className="block text-xs font-medium text-slate-700">Public Profile URL</label>
                <input
                  type="url"
                  value={channelForm.profile_url}
                  onChange={(e) => setChannelForm((f) => ({ ...f, profile_url: e.target.value }))}
                  placeholder="https://..."
                  className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700">Handle / Page Name</label>
                <input
                  type="text"
                  value={channelForm.handle}
                  onChange={(e) => setChannelForm((f) => ({ ...f, handle: e.target.value }))}
                  className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700">Publishing Mode</label>
                <select
                  value={channelForm.publish_mode}
                  onChange={(e) => setChannelForm((f) => ({ ...f, publish_mode: e.target.value }))}
                  disabled={editingPlatform === "clutch"}
                  className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm disabled:bg-slate-100"
                >
                  <option value="manual_copy">Manual Copy &amp; Track (1-Click Copy)</option>
                  {editingPlatform !== "clutch" ? (
                    <option value="official_api">Official API Direct Publish</option>
                  ) : null}
                </select>
              </div>
              {editingPlatform !== "clutch" ? (
                <>
                  <div className="md:col-span-2">
                    <label className="block text-xs font-medium text-slate-700">Target ID / Resource URN</label>
                    <input
                      type="text"
                      value={channelForm.target_identifier}
                      onChange={(e) => setChannelForm((f) => ({ ...f, target_identifier: e.target.value }))}
                      placeholder={TARGET_HINT[editingPlatform] || "Platform Page ID / Author URN"}
                      className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-700">
                      API Access Token (optional, write-only)
                    </label>
                    <input
                      type="password"
                      value={channelForm.api_token}
                      onChange={(e) => setChannelForm((f) => ({ ...f, api_token: e.target.value }))}
                      placeholder={channelMap[editingPlatform]?.has_api_token ? "•••••••• (leave blank to keep)" : "Paste OAuth access token"}
                      className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
                    />
                  </div>
                </>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-4 text-xs text-slate-700">
                <label className="inline-flex items-center gap-1.5">
                  <input
                    type="checkbox"
                    checked={channelForm.is_enabled}
                    onChange={(e) => setChannelForm((f) => ({ ...f, is_enabled: e.target.checked }))}
                  />
                  Channel enabled in composer
                </label>
                {channelMap[editingPlatform]?.has_api_token ? (
                  <label className="inline-flex items-center gap-1.5 text-rose-700">
                    <input
                      type="checkbox"
                      checked={channelForm.clear_token}
                      onChange={(e) => setChannelForm((f) => ({ ...f, clear_token: e.target.checked }))}
                    />
                    Clear stored token
                  </label>
                ) : null}
              </div>
              <button
                type="submit"
                disabled={busy}
                className="rounded-lg bg-[#2F5BFF] px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-50"
              >
                Save Channel Settings
              </button>
            </div>
          </form>
        ) : null}
      </section>

      {/* Unified Post Composer */}
      <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-4">
        <div className="flex items-center gap-2">
          <Share2 className="size-4 text-[#2F5BFF]" />
          <h2 className="text-sm font-semibold text-slate-950">Create &amp; Distribute Post from One Place</h2>
        </div>

        <div className="grid gap-3 md:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-slate-700">Headline / Topic</label>
            <input
              type="text"
              placeholder="e.g. Custom School ERP & WhatsApp CRM Solutions in Amreli, Gujarat"
              value={composer.title}
              onChange={(e) => setComposer((c) => ({ ...c, title: e.target.value }))}
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="block text-xs font-medium text-slate-700">Destination Link</label>
              <input
                type="url"
                value={composer.link_url}
                onChange={(e) => setComposer((c) => ({ ...c, link_url: e.target.value }))}
                placeholder="https://macwelltechnologies.com/..."
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-700">Public Image URL (for Instagram API)</label>
              <input
                type="url"
                value={composer.image_url}
                onChange={(e) => setComposer((c) => ({ ...c, image_url: e.target.value }))}
                placeholder="https://macwelltechnologies.com/og/..."
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
          </div>
        </div>

        <div>
          <label className="block text-xs font-medium text-slate-700">Core Announcement / Case Study Summary</label>
          <textarea
            rows={4}
            placeholder="Write the real update, service highlight, or blog takeaway once. Use verified business facts only."
            value={composer.base_content}
            onChange={(e) => setComposer((c) => ({ ...c, base_content: e.target.value }))}
            className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
        </div>

        <div className="space-y-2">
          <p className="text-xs font-medium text-slate-700">Target Platforms</p>
          <div className="flex flex-wrap gap-2">
            {(channels || []).map((ch) => {
              const checked = selectedPlatforms.includes(ch.platform);
              return (
                <button
                  key={ch.platform}
                  type="button"
                  onClick={() => togglePlatform(ch.platform)}
                  className={`rounded-full border px-3 py-1 text-xs font-semibold transition-colors ${
                    checked
                      ? "border-[#2F5BFF] bg-[#2F5BFF] text-white"
                      : "border-slate-300 bg-white text-slate-700 hover:bg-slate-50"
                  }`}
                >
                  {ch.display_name}
                </button>
              );
            })}
          </div>
        </div>

        {canEdit ? (
          <div className="flex flex-wrap items-center gap-3 pt-1">
            <button
              type="button"
              disabled={busy || !composer.title.trim() || !composer.base_content.trim()}
              onClick={handleAdaptVariants}
              className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-slate-50 px-3.5 py-2 text-xs font-semibold text-slate-900 hover:bg-slate-100 disabled:opacity-50"
            >
              <Sparkles className="size-4 text-[#2F5BFF]" />
              Adapt Copy for All Platforms (AI)
            </button>
            <button
              type="button"
              disabled={busy || !composer.title.trim() || !composer.base_content.trim() || selectedPlatforms.length === 0}
              onClick={() => handleCreatePost(false)}
              className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-50"
            >
              Save Draft
            </button>
            <button
              type="button"
              disabled={busy || !composer.title.trim() || !composer.base_content.trim() || selectedPlatforms.length === 0}
              onClick={() => handleCreatePost(true)}
              className="inline-flex items-center gap-2 rounded-lg bg-[#0B1220] px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            >
              <Send className="size-3.5" />
              Save &amp; Publish to Selected Platforms
            </button>
          </div>
        ) : null}

        {Object.keys(variants).length > 0 && selectedPlatforms.length > 0 ? (
          <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 space-y-3">
            <div className="flex flex-wrap gap-1.5">
              {selectedPlatforms.map((plat) => (
                <button
                  key={plat}
                  type="button"
                  onClick={() => setActiveTab(plat)}
                  className={`rounded-md px-2.5 py-1 text-xs font-semibold ${
                    activeTab === plat ? "bg-white text-slate-950 shadow-xs" : "text-slate-600 hover:text-slate-900"
                  }`}
                >
                  {channelMap[plat]?.display_name || plat}
                </button>
              ))}
            </div>
            <div>
              <div className="mb-1 flex items-center justify-between text-xs text-slate-500">
                <span>Tailored copy for {channelMap[activeTab]?.display_name || activeTab}</span>
                {activeTab === "x" ? (
                  <span className={(variants.x || "").length > 280 ? "font-semibold text-rose-600" : ""}>
                    {(variants.x || "").length}/280 chars
                  </span>
                ) : null}
              </div>
              <textarea
                rows={4}
                value={variants[activeTab] || ""}
                onChange={(e) => setVariants((v) => ({ ...v, [activeTab]: e.target.value }))}
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
              />
            </div>
          </div>
        ) : null}
      </section>

      {/* Distribution Queue & History */}
      <section className="space-y-3">
        <h2 className="text-sm font-semibold text-slate-950">Published &amp; Copy-Ready Distribution Log</h2>
        {posts.length === 0 ? (
          <EmptyState
            title="No multi-platform posts created yet"
            description="Write an update above, adapt it for Google Business Profile, Instagram, Facebook, LinkedIn, X, GitHub, and Clutch, and track all distributions here."
          />
        ) : (
          <div className="space-y-4">
            {posts.map((post) => {
              const targets = parseJSON(post.target_platforms_json, []);
              const pVariants = parseJSON(post.platform_variants_json, {});
              const results = parseJSON(post.publish_results_json, {});

              return (
                <div key={post.id} className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs space-y-3">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-semibold text-slate-950">#{post.id} — {post.title}</span>
                        <StatusPill status={post.status} />
                        {post.peer_review_status ? (
                          <StatusPill status={post.peer_review_status === "approved" ? "healthy" : "failed"} label={`review: ${post.peer_review_status}`} />
                        ) : null}
                      </div>
                      <p className="mt-1 text-xs text-slate-600">{post.base_content}</p>
                      {post.peer_review_notes ? (
                        <p className="mt-1 text-[11px] text-slate-500">Safety Review: {post.peer_review_notes}</p>
                      ) : null}
                    </div>
                    {canEdit ? (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => handleRetryPublish(post.id)}
                        className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800 hover:bg-slate-50"
                      >
                        Run / Retry Publish
                      </button>
                    ) : null}
                  </div>

                  <div className="grid gap-3 md:grid-cols-2">
                    {targets.map((plat) => {
                      const res = results[plat] || { platform: plat, status: "draft", mode: channelMap[plat]?.publish_mode || "manual_copy" };
                      const copyKey = `${post.id}:${plat}`;
                      const text = pVariants[plat] || post.base_content;
                      const profileURL = res.external_post_url || channelMap[plat]?.profile_url;

                      return (
                        <div key={plat} className="rounded-lg border border-slate-200 bg-slate-50/70 p-3 space-y-2">
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-xs font-semibold text-slate-900">
                              {channelMap[plat]?.display_name || plat}
                            </span>
                            <StatusPill status={res.status} />
                          </div>
                          {res.message ? (
                            <p className="text-[11px] text-slate-600">{res.message}</p>
                          ) : null}
                          <p className="line-clamp-3 rounded bg-white p-2 text-xs text-slate-700 border border-slate-100 whitespace-pre-wrap">
                            {text}
                          </p>
                          <div className="flex flex-wrap items-center gap-2">
                            <button
                              type="button"
                              onClick={() => handleCopyText(copyKey, text)}
                              className="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                            >
                              {copiedKey === copyKey ? <ClipboardCheck className="size-3 text-emerald-600" /> : <Clipboard className="size-3" />}
                              {copiedKey === copyKey ? "Copied" : "Copy Text"}
                            </button>
                            {profileURL ? (
                              <a
                                href={profileURL}
                                target="_blank"
                                rel="noreferrer"
                                className="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-[#2F5BFF] hover:bg-slate-50"
                              >
                                <ExternalLink className="size-3" />
                                {res.status === "published" ? "View Live Post" : "Open Platform"}
                              </a>
                            ) : null}
                          </div>
                          {canEdit && res.status !== "published" ? (
                            <div className="flex gap-1.5 pt-1">
                              <input
                                type="url"
                                placeholder="Paste published post URL (optional)"
                                value={manualLinks[copyKey] || ""}
                                onChange={(e) => setManualLinks((m) => ({ ...m, [copyKey]: e.target.value }))}
                                className="w-full rounded border border-slate-300 bg-white px-2 py-1 text-[11px]"
                              />
                              <button
                                type="button"
                                disabled={busy}
                                onClick={() => handleMarkPublished(post.id, plat)}
                                className="shrink-0 rounded bg-emerald-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-emerald-700"
                              >
                                Mark Published
                              </button>
                            </div>
                          ) : null}
                        </div>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}
