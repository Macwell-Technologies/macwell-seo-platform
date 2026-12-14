import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { OpportunitiesClient } from "@/components/OpportunitiesClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function OpportunitiesPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let opportunities = [];
  let total = 0;
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) {
      initialError = statusRes.error;
    }

    if (siteID) {
      const oppRes = await fetchServerAuthedJSON(`/api/v1/intelligence/opportunities?site_id=${siteID}&status=open&limit=60`);
      opportunities = oppRes.data?.opportunities || [];
      total = oppRes.data?.total || 0;
    }
  }

  return (
    <DashboardShell user={user}>
      <OpportunitiesClient
        siteID={siteID}
        initialOpportunities={opportunities}
        initialTotal={total}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
