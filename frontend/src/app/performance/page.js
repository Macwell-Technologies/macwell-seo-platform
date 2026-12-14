import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { PerformanceClient } from "@/components/PerformanceClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function PerformancePage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let targetURL = "https://macwelltechnologies.com/";
  let psiConfigured = false;
  let audits = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    siteID = statusRes.data?.active_site_id || 0;
    psiConfigured = Boolean(statusRes.data?.psi_api_configured);
    const activeSite = (statusRes.data?.sites || []).find((s) => s.id === siteID);
    if (activeSite?.base_url) {
      targetURL = activeSite.base_url.replace(/\/+$/, "") + "/";
    }
    if (statusRes.error) {
      initialError = statusRes.error;
    }

    if (siteID) {
      const psiRes = await fetchServerAuthedJSON(`/api/v1/pagespeed/audits?site_id=${siteID}&limit=30`);
      audits = psiRes.data?.audits || [];
    }
  }

  return (
    <DashboardShell user={user}>
      <PerformanceClient
        siteID={siteID}
        targetURL={targetURL}
        psiConfigured={psiConfigured}
        initialAudits={audits}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
