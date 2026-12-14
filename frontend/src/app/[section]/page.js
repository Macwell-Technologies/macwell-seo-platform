import { notFound, redirect } from "next/navigation";
import { DashboardShell } from "@/components/DashboardShell";
import { ModulePlaceholder } from "@/components/ModulePlaceholder";
import { findNavSectionBySlug } from "@/lib/navigation";
import { getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function SectionPlaceholderPage({ params }) {
  const { section: slug } = await params;
  const section = findNavSectionBySlug(slug);
  if (!section || section.active) {
    notFound();
  }

  const { user, backendError } = await getServerSession();
  if (!user && !backendError) {
    redirect("/login");
  }

  return (
    <DashboardShell user={user}>
      <ModulePlaceholder section={section} />
    </DashboardShell>
  );
}
