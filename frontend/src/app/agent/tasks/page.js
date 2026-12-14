import { redirect } from "next/navigation";
import { AgentTasksClient } from "@/components/AgentTasksClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AgentTasksPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let tasks = [];
  let initialError = backendError || "";

  if (user) {
    const intRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (intRes.status === 401) redirect("/login");
    siteID = intRes.data?.active_site_id || 0;
    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/agent/tasks?site_id=${siteID}&limit=100`);
      tasks = res.data?.tasks || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <AgentTasksClient siteID={siteID} initialTasks={tasks} initialError={initialError} userRole={user?.role || "viewer"} />
    </DashboardShell>
  );
}
