import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { ReportsClient } from "@/components/ReportsClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function ReportsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let reports = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) redirect("/login");
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) initialError = statusRes.error;

    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/reports?site_id=${siteID}`);
      reports = res.data?.reports || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <ReportsClient
        siteID={siteID}
        initialReports={reports}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
