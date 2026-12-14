import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { OverviewClient } from "@/components/OverviewClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function OverviewPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let initialData = null;
  let initialError = backendError || "";

  if (user) {
    const res = await fetchServerAuthedJSON("/api/v1/overview");
    if (res.status === 401) {
      redirect("/login");
    }
    initialData = res.data;
    if (res.error) {
      initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user} targetDomain={initialData?.target_site_domain || "macwelltechnologies.com"}>
      <OverviewClient initialData={initialData} initialError={initialError} />
    </DashboardShell>
  );
}
