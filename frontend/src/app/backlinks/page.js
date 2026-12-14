import { redirect } from "next/navigation";
import { BacklinksClient } from "@/components/BacklinksClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function BacklinksPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let opportunities = [];
  let records = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) redirect("/login");
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) initialError = statusRes.error;

    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/backlinks?site_id=${siteID}`);
      opportunities = res.data?.opportunities || [];
      records = res.data?.records || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <BacklinksClient
        siteID={siteID}
        initialOpportunities={opportunities}
        initialRecords={records}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
