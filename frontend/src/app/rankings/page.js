import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { RankingsClient } from "@/components/RankingsClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function RankingsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let report = null;
  if (user) {
    const res = await fetchServerAuthedJSON("/api/v1/gsc/analytics?days=28&limit=100");
    if (res.status === 401) {
      redirect("/login");
    }
    report = res.data?.report || null;
  }

  return (
    <DashboardShell user={user}>
      <RankingsClient report={report} days={28} />
    </DashboardShell>
  );
}
