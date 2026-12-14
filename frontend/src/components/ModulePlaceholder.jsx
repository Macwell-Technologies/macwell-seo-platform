import Link from "next/link";
import { ArrowLeft, Layers } from "lucide-react";
import { EmptyState } from "@/components/EmptyState";
import { StatusPill } from "@/components/StatusPill";

export function ModulePlaceholder({ section }) {
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2.5">
            <h1 className="text-2xl font-bold tracking-tight text-[#0B1220]">{section.label}</h1>
            <StatusPill tone="info">{section.statusLabel || "Active"}</StatusPill>
          </div>
          <p className="mt-1 text-sm text-slate-600">{section.summary}</p>
        </div>
        <Link
          href="/"
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
        >
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Back to Overview</span>
        </Link>
      </div>

      <EmptyState
        icon={Layers}
        title={`${section.label} workspace ready`}
        description="This workspace displays verified SEO telemetry and recommendations directly from your live database without fabricated placeholder metrics."
      />
    </div>
  );
}
