import { redirect } from "next/navigation";
import { AgentChangesClient } from "@/components/AgentChangesClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AgentChangesPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let changes = [];
  let impacts = [];
  let initialError = backendError || "";

  if (user) {
    const intRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (intRes.status === 401) redirect("/login");
    siteID = intRes.data?.active_site_id || 0;
    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/agent/changes?site_id=${siteID}`);
      changes = res.data?.changes || [];
      impacts = res.data?.impacts || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <AgentChangesClient siteID={siteID} initialChanges={changes} initialImpacts={impacts} initialError={initialError} userRole={user?.role || "viewer"} />
    </DashboardShell>
  );
}
