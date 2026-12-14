"use client";

import Link from "next/link";
import { TrendingUp } from "lucide-react";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatCard } from "@/components/StatCard";

export function RankingsClient({ report = null, days = 28 }) {
  const queries = report?.queries || [];
  const top3 = queries.filter((q) => q.avg_position > 0 && q.avg_position <= 3).length;
  const top10 = queries.filter((q) => q.avg_position > 3 && q.avg_position <= 10).length;
  const striking = queries.filter((q) => q.avg_position > 10 && q.avg_position <= 20).length;
  const beyond20 = queries.filter((q) => q.avg_position > 20).length;

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-950">Ranking &amp; Search Performance</h1>
        <p className="mt-1 text-sm text-slate-600">
          Position distribution and query performance derived strictly from synced Google Search Console telemetry ({days}d).
        </p>
      </div>

      {queries.length === 0 ? (
        <EmptyState
          icon={TrendingUp}
          title="No ranking query data synced yet"
          description="Connect and sync Google Search Console to view genuine keyword positions, impressions, clicks, and CTR."
          action={
            <Link
              href="/search-console"
              className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              <span>Open Search Console</span>
            </Link>
          }
        />
      ) : (
        <>
          <MotionSection className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <StatCard label="Positions 1–3" value={top3} />
            <StatCard label="Positions 4–10" value={top10} />
            <StatCard label="Positions 11–20" value={striking} />
            <StatCard label="Positions 21+" value={beyond20} />
          </MotionSection>

          <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
            <h2 className="text-base font-semibold text-slate-950">Top Tracked Search Queries</h2>
            <div className="mt-4 overflow-x-auto">
              <table className="min-w-full divide-y divide-slate-200 text-left text-sm">
                <thead>
                  <tr className="text-xs font-semibold text-slate-500 uppercase">
                    <th className="py-2 pr-4">Query</th>
                    <th className="py-2 pr-4 text-right">Avg Position</th>
                    <th className="py-2 pr-4 text-right">Impressions</th>
                    <th className="py-2 pr-4 text-right">Clicks</th>
                    <th className="py-2 text-right">CTR</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {queries.map((q) => (
                    <tr key={q.key}>
                      <td className="py-2.5 pr-4 font-medium text-slate-800">{q.key}</td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">{q.avg_position.toFixed(1)}</td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">{q.impressions}</td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">{q.clicks}</td>
                      <td className="py-2.5 text-right tabular-nums">{(q.ctr * 100).toFixed(2)}%</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </MotionSection>
        </>
      )}
    </div>
  );
}
