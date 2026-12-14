import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { SearchConsoleClient } from "@/components/SearchConsoleClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function SearchConsolePage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let connected = false;
  let report = null;
  let sitemaps = [];
  let inspections = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    siteID = statusRes.data?.active_site_id || 0;
    const gscConn = statusRes.data?.connections?.google_search_console;
    connected = gscConn?.status === "connected";
    if (statusRes.error) {
      initialError = statusRes.error;
    }

    if (siteID) {
      const [anRes, smRes, insRes] = await Promise.all([
        fetchServerAuthedJSON(`/api/v1/gsc/analytics?site_id=${siteID}&days=28`),
        fetchServerAuthedJSON(`/api/v1/gsc/sitemaps?site_id=${siteID}`),
        fetchServerAuthedJSON(`/api/v1/gsc/inspections?site_id=${siteID}`),
      ]);
      report = anRes.data?.report || null;
      sitemaps = smRes.data?.sitemaps || [];
      inspections = insRes.data?.inspections || [];
    }
  }

  return (
    <DashboardShell user={user}>
      <SearchConsoleClient
        siteID={siteID}
        connected={connected}
        initialReport={report}
        initialSitemaps={sitemaps}
        initialInspections={inspections}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
