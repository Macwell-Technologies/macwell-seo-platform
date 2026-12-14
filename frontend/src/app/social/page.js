import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { SocialHubClient } from "@/components/SocialHubClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function SocialPublishingPage() {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) redirect("/login");

  let siteID = 0;
  let channels = [];
  let posts = [];
  let initialError = backendError || "";

  if (user) {
    const statusRes = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (statusRes.status === 401) redirect("/login");
    siteID = statusRes.data?.active_site_id || 0;
    if (statusRes.error) initialError = statusRes.error;

    if (siteID) {
      const [chRes, pRes] = await Promise.all([
        fetchServerAuthedJSON(`/api/v1/social/channels?site_id=${siteID}`),
        fetchServerAuthedJSON(`/api/v1/social/posts?site_id=${siteID}`),
      ]);
      channels = chRes.data?.channels || [];
      posts = pRes.data?.posts || [];
      if (chRes.error && !initialError) initialError = chRes.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <SocialHubClient
        siteID={siteID}
        initialChannels={channels}
        initialPosts={posts}
        initialError={initialError}
        userRole={user?.role || "viewer"}
      />
    </DashboardShell>
  );
}
