import { redirect } from "next/navigation";
import { ContentOptimizerClient } from "@/components/ContentOptimizerClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function ContentOptimizerPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let briefs = [];
  let pillars = [];
  let pages = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) redirect("/login");
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) initialError = statusRes.error;

    if (siteID) {
      const res = await fetchServerAuthedJSON(`/api/v1/content/briefs?site_id=${siteID}`);
      briefs = res.data?.briefs || [];
      pillars = res.data?.service_pillars || [];
      pages = res.data?.crawled_pages || [];
      if (res.error && !initialError) initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <ContentOptimizerClient
        siteID={siteID}
        initialBriefs={briefs}
        initialPillars={pillars}
        initialPages={pages}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
