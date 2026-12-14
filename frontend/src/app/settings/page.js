import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { SettingsClient } from "@/components/SettingsClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function SettingsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let initialSites = [];
  let initialError = backendError || "";

  if (user) {
    const res = await fetchServerAuthedJSON("/api/v1/sites");
    if (res.status === 401) {
      redirect("/login");
    }
    initialSites = res.data?.sites || [];
    if (res.error) {
      initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <SettingsClient initialSites={initialSites} initialError={initialError} userRole={user?.role || "viewer"} />
    </DashboardShell>
  );
}
