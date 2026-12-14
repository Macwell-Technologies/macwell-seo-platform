import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { TechnicalAuditClient } from "@/components/TechnicalAuditClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function TechnicalAuditPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  let siteID = 0;
  let crawls = [];
  let audit = null;
  let findings = [];
  let findingsTotal = 0;
  let pages = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) {
      redirect("/login");
    }
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) {
      initialError = statusRes.error;
    }

    if (siteID) {
      const [crRes, auRes, fiRes] = await Promise.all([
        fetchServerAuthedJSON(`/api/v1/crawls?site_id=${siteID}&limit=15`),
        fetchServerAuthedJSON(`/api/v1/seo/audits/latest?site_id=${siteID}`),
        fetchServerAuthedJSON(`/api/v1/seo/findings?site_id=${siteID}&status=open&limit=50`),
      ]);
      crawls = crRes.data?.crawls || [];
      audit = auRes.data?.audit || null;
      findings = fiRes.data?.findings || [];
      findingsTotal = fiRes.data?.total || 0;
      if (crawls[0]?.id) {
        const pgRes = await fetchServerAuthedJSON(`/api/v1/crawls/${crawls[0].id}/pages?limit=50`);
        pages = pgRes.data?.pages || [];
      }
    }
  }

  return (
    <DashboardShell user={user}>
      <TechnicalAuditClient
        siteID={siteID}
        initialCrawls={crawls}
        initialAudit={audit}
        initialFindings={findings}
        initialFindingsTotal={findingsTotal}
        initialPages={pages}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
