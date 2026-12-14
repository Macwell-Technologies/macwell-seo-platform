"use client";

import Link from "next/link";
import { BarChart3 } from "lucide-react";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";

export function AnalyticsClient({ connected = false, pages = [], days = 28 }) {
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-950">Analytics (GA4 Optional)</h1>
        <p className="mt-1 text-sm text-slate-600">
          Organic Search landing page sessions, engagement rate, and conversions ({days}d). GA4 is optional and never required for core SEO monitoring.
        </p>
      </div>

      {!connected || pages.length === 0 ? (
        <EmptyState
          icon={BarChart3}
          title={connected ? "No GA4 organic landing page rows synced yet" : "Optional GA4 integration is not connected"}
          description={
            connected
              ? "Select your GA4 property and trigger a sync under Integrations to display Organic Search landing page metrics."
              : "Connect Google Analytics 4 under Integrations if you want session and conversion attribution alongside Search Console."
          }
          action={
            <Link
              href="/integrations"
              className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              <span>Manage Integrations</span>
            </Link>
          }
        />
      ) : (
        <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-200 text-left text-sm">
              <thead>
                <tr className="text-xs font-semibold text-slate-500 uppercase">
                  <th className="py-2 pr-4">Landing Page</th>
                  <th className="py-2 pr-4 text-right">Sessions</th>
                  <th className="py-2 pr-4 text-right">Engaged</th>
                  <th className="py-2 pr-4 text-right">Engagement Rate</th>
                  <th className="py-2 text-right">Conversions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {pages.map((p) => (
                  <tr key={`${p.landing_page}:${p.channel_group}`}>
                    <td className="py-2.5 pr-4 font-mono text-xs text-slate-800">{p.landing_page}</td>
                    <td className="py-2.5 pr-4 text-right tabular-nums">{p.sessions}</td>
                    <td className="py-2.5 pr-4 text-right tabular-nums">{p.engaged_sessions}</td>
                    <td className="py-2.5 pr-4 text-right tabular-nums">{(p.engagement_rate * 100).toFixed(1)}%</td>
                    <td className="py-2.5 text-right tabular-nums">{p.conversions}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </MotionSection>
      )}
    </div>
  );
}
