"use client";

import { AlertCircle, ShieldCheck } from "lucide-react";
import { EmptyState } from "@/components/EmptyState";
import { MotionSection } from "@/components/MotionSection";
import { StatusPill } from "@/components/StatusPill";

export function ActivityLogsClient({ initialLogs = [], initialError = "" }) {
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-950">Activity Logs</h1>
        <p className="mt-1 text-sm text-slate-600">
          Security, authentication, and configuration events recorded in MySQL.
        </p>
      </div>

      {initialError ? (
        <div role="alert" className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{initialError}</span>
        </div>
      ) : null}

      <MotionSection className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
        {initialLogs.length === 0 ? (
          <EmptyState
            icon={ShieldCheck}
            title="No activity events recorded yet"
            description="Logins, site registrations, and future optimization approvals or rollbacks appear here automatically."
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-200 text-left text-sm">
              <thead>
                <tr className="text-xs font-semibold text-slate-500 uppercase">
                  <th className="py-2.5 pr-4">Action</th>
                  <th className="py-2.5 pr-4">Target</th>
                  <th className="py-2.5 pr-4">IP</th>
                  <th className="py-2.5">Timestamp (UTC)</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {initialLogs.map((log) => (
                  <tr key={log.id}>
                    <td className="py-3 pr-4">
                      <StatusPill tone="info">{log.action}</StatusPill>
                    </td>
                    <td className="py-3 pr-4 text-slate-700">
                      {log.entity_type ? `${log.entity_type}: ${log.entity_id}` : "—"}
                    </td>
                    <td className="py-3 pr-4 font-mono text-xs text-slate-500">{log.ip_address || "—"}</td>
                    <td className="py-3 text-xs text-slate-500">{new Date(log.created_at).toISOString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </MotionSection>
    </div>
  );
}
