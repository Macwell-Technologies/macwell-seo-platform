import { redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { IntegrationsClient } from "@/components/IntegrationsClient";
import { fetchServerAuthedJSON, getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function IntegrationsPage({ searchParams }) {
  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  const sp = await searchParams;
  let initialData = null;
  let initialError = backendError || "";

  if (user) {
    const res = await fetchServerAuthedJSON("/api/v1/integrations/status");
    if (res.status === 401) {
      redirect("/login");
    }
    initialData = res.data;
    if (res.error) {
      initialError = res.error;
    }
  }

  return (
    <DashboardShell user={user}>
      <IntegrationsClient
        initialData={initialData}
        initialError={initialError}
        userRole={user?.role || "viewer"}
        queryNotice={{
          connected: typeof sp?.connected === "string" ? sp.connected : "",
          oauthError: typeof sp?.oauth_error === "string" ? sp.oauth_error : "",
        }}
      />
    </DashboardShell>
  );
}
