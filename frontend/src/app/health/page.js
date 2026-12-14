import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { WebsiteHealthClient } from "@/components/WebsiteHealthClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function HealthPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let health = null;
  let psiConfigured = false;
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    siteID = statusRes.data?.active_site_id || 0;
    psiConfigured = Boolean(statusRes.data?.psi_api_configured);
    if (statusRes.error) {
      initialError = statusRes.error;
    }

    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/health/summary?site_id=${siteID}`);
      health = res.data?.health || null;
      if (res.error && !initialError) {
        initialError = res.error;
      }
    }
  }

  return (
    <DashboardShell user={user}>
      <WebsiteHealthClient
        siteID={siteID}
        initialHealth={health}
        psiConfigured={psiConfigured}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
