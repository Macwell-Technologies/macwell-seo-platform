import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { InternalLinkingClient } from "@/components/InternalLinkingClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function InternalLinkingPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let suggestions = [];
  let broken = [];
  let orphans = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) redirect("/login");
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) initialError = statusRes.error;

    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/internal-links?site_id=${siteID}`);
      suggestions = res.data?.suggestions || [];
      broken = res.data?.broken_links || [];
      orphans = res.data?.orphan_pages || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <InternalLinkingClient
        siteID={siteID}
        initialSuggestions={suggestions}
        initialBroken={broken}
        initialOrphans={orphans}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
