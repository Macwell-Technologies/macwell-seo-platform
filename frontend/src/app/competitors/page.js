import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { CompetitorsClient } from "@/components/CompetitorsClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function CompetitorsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let competitors = [];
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
      const compRes = await fetchServerAuthedJSON(`/api/v1/competitors?site_id=${siteID}`);
      competitors = compRes.data?.competitors || [];
    }
  }

  return (
    <DashboardShell user={user}>
      <CompetitorsClient
        siteID={siteID}
        initialCompetitors={competitors}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
