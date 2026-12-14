import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { KeywordsClient } from "@/components/KeywordsClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function KeywordsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let gscConnected = false;
  let summary = null;
  let opportunities = [];
  let associations = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    siteID = statusRes.data?.active_site_id || 0;
    gscConnected = statusRes.data?.connections?.google_search_console?.status === "connected";
    if (statusRes.error) {
      initialError = statusRes.error;
    }

    if (siteID) {
      const [sumRes, oppRes, assocRes] = await Promise.all([
        fetchServerAuthedJSON(`/api/v1/keywords/summary?site_id=${siteID}`),
        fetchServerAuthedJSON(`/api/v1/keywords/opportunities?site_id=${siteID}&limit=60`),
        fetchServerAuthedJSON(`/api/v1/keywords/associations?site_id=${siteID}&limit=40`),
      ]);
      summary = sumRes.data || null;
      opportunities = oppRes.data?.opportunities || [];
      associations = assocRes.data?.associations || [];
    }
  }

  return (
    <DashboardShell user={user}>
      <KeywordsClient
        siteID={siteID}
        gscConnected={gscConnected}
        initialSummary={summary}
        initialOpportunities={opportunities}
        initialAssociations={associations}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
