import { redirect } from "next/navigation";
import { AgentApprovalsClient } from "@/components/AgentApprovalsClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AgentApprovalsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let approvals = [];
  let initialError = backendError || "";

  if (user) {
    const intRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (intRes.status === 401) redirect("/login");
    siteID = intRes.data?.active_site_id || 0;
    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/agent/approvals?site_id=${siteID}`);
      approvals = res.data?.approvals || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <AgentApprovalsClient siteID={siteID} initialApprovals={approvals} initialError={initialError} userRole={user?.role || "viewer"} />
    </DashboardShell>
  );
}
