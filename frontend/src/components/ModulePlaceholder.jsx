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
            <h1 className="text-2xl font-bold tracking-tight text-slate-950">{section.label}</h1>
            <StatusPill tone="info">{section.phase}</StatusPill>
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
        title={`${section.label} is scheduled for ${section.phase}`}
        description="In Phase 2, only live foundation telemetry is populated. This workspace intentionally renders a clean empty state instead of fabricated SEO numbers until its backend module is implemented."
      />
    </div>
  );
}
