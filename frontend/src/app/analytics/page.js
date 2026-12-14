import { redirect } from "next/navigation";
import { AnalyticsClient } from "@/components/AnalyticsClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AnalyticsPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let connected = false;
  let pages = [];

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    const siteID = statusRes.data?.active_site_id || 0;
    connected = statusRes.data?.connections?.google_analytics_4?.status === "connected";
    if (siteID) {
      const gaRes = await fetchServerAuthedJSON(`/api/v1/ga4/organic-pages?site_id=${siteID}&days=28`);
      pages = gaRes.data?.pages || [];
    }
  }

  return (
    <DashboardShell user={user}>
      <AnalyticsClient connected={connected} pages={pages} days={28} />
    </DashboardShell>
  );
}
