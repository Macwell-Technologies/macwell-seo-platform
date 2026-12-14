import { redirect } from "next/navigation";
import { AgentOverviewClient } from "@/components/AgentOverviewClient";
import { DashboardShell } from "@/components/DashboardShell";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function AgentPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let status = null;
  let github = null;
  let websiteRepo = null;
  let llm = null;
  let initialError = backendError || "";

  if (user) {
    const intRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (intRes.status === 401) redirect("/login");
    siteID = intRes.data?.active_site_id || 0;
    if (intRes.error) initialError = intRes.error;

    const [stRes, ghRes, webRes, llmRes] = await Promise.all([
      fetchServerAuthedJSON(`/api/v1/agent/status${siteID ? `?site_id=${siteID}` : ""}`),
      fetchServerAuthedJSON("/api/v1/agent/github/status"),
      fetchServerAuthedJSON("/api/v1/agent/website-repo/status"),
      fetchServerAuthedJSON("/api/v1/agent/llm/status"),
    ]);
    status = stRes.data || null;
    github = ghRes.data?.github || null;
    websiteRepo = webRes.data?.website_repo || null;
    llm = llmRes.data?.litellm || null;
    if (stRes.error && !initialError) initialError = stRes.error;
  }

  return (
    <DashboardShell user={user}>
      <AgentOverviewClient
        siteID={siteID}
        initialStatus={status}
        initialGitHub={github}
        initialWebsiteRepo={websiteRepo}
        initialLLM={llm}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
