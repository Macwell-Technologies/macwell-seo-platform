import { redirect } from "next/navigation";
import { ActivityLogsClient } from "@/components/ActivityLogsClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function ActivityLogsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let initialLogs = [];
  let initialError = backendError || "";

  if (user) {
    const res = await fetchServerAuthedJSON("/api/v1/activity-logs?limit=50");
    if (res.status === 401) {
      redirect("/login");
    }
    initialLogs = res.data?.logs || [];
    if (res.error) {
      initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <ActivityLogsClient initialLogs={initialLogs} initialError={initialError} />
    </DashboardShell>
  );
}
