import { redirect } from "next/navigation";
import { AgentActivityClient } from "@/components/AgentActivityClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AgentActivityPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let decisions = [];
  let executions = [];
  let initialError = backendError || "";

  if (user) {
    const intRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (intRes.status === 401) redirect("/login");
    siteID = intRes.data?.active_site_id || 0;
    if (siteID) {
      const [dRes, eRes] = await Promise.all([
        fetchServerAuthedJSON(`/api/v1/agent/decisions?site_id=${siteID}`),
        fetchServerAuthedJSON(`/api/v1/agent/schedules/executions?site_id=${siteID}`),
      ]);
      decisions = dRes.data?.decisions || [];
      executions = eRes.data?.executions || [];
      if (dRes.error && !initialError) initialError = dRes.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <AgentActivityClient siteID={siteID} initialDecisions={decisions} initialExecutions={executions} initialError={initialError} />
    </DashboardShell>
  );
}
