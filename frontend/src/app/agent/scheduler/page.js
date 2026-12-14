import { redirect } from "next/navigation";
import { AgentSchedulerClient } from "@/components/AgentSchedulerClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AgentSchedulerPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let timezone = "Asia/Kolkata";
  let schedules = [];
  let initialError = backendError || "";

  if (user) {
    const intRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (intRes.status === 401) redirect("/login");
    siteID = intRes.data?.active_site_id || 0;
    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/agent/schedules?site_id=${siteID}`);
      schedules = res.data?.schedules || [];
      timezone = res.data?.timezone || "Asia/Kolkata";
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <AgentSchedulerClient siteID={siteID} timezone={timezone} initialSchedules={schedules} initialError={initialError} userRole={user?.role || "viewer"} />
    </DashboardShell>
  );
}
