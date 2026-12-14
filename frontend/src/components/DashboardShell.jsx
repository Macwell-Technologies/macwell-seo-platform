"use client";

import { useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Activity,
  BarChart3,
  Bot,
  CalendarDays,
  CheckCircle2,
  CheckSquare,
  Clock,
  ExternalLink,
  FileText,
  Gauge,
  GitBranch,
  Globe,
  History,
  Link2,
  ListTodo,
  LogOut,
  Menu,
  Network,
  Plug,
  Search,
  Settings,
  ShieldCheck,
  Sparkles,
  TrendingUp,
  Wrench,
  X,
} from "lucide-react";
import { DASHBOARD_NAV_GROUPS } from "@/lib/navigation";
import { apiRequest } from "@/lib/api";

const ICON_MAP = {
  "": CheckCircle2,
  health: Activity,
  "technical-audit": Wrench,
  keywords: Search,
  rankings: TrendingUp,
  "search-console": Globe,
  analytics: BarChart3,
  "content-optimizer": Sparkles,
  "content-calendar": CalendarDays,
  "internal-linking": Network,
  backlinks: Link2,
  competitors: Globe,
  performance: Gauge,
  agent: Bot,
  "agent-tasks": ListTodo,
  "agent-approvals": CheckSquare,
  "agent-scheduler": Clock,
  "agent-changes": GitBranch,
  "agent-activity": History,
  reports: FileText,
  integrations: Plug,
  settings: Settings,
  "activity-logs": ShieldCheck,
};

function SidebarLinks({ pathname, onNavigate }) {
  return (
    <nav aria-label="Dashboard navigation" className="flex-1 space-y-6 overflow-y-auto px-3 py-4">
      {DASHBOARD_NAV_GROUPS.map((group) => (
        <div key={group.group}>
          <p className="px-3 text-[11px] font-semibold tracking-wider text-slate-400 uppercase">
            {group.group}
          </p>
          <ul className="mt-2 space-y-1">
            {group.items.map((item) => {
              const Icon = ICON_MAP[item.slug] || Activity;
              const isCurrent = pathname === item.href;
              return (
                <li key={item.href}>
                  <Link
                    href={item.href}
                    onClick={onNavigate}
                    className={`flex items-center justify-between rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
                      isCurrent
                        ? "bg-[#2F5BFF] text-white shadow-xs"
                        : "text-slate-200 hover:bg-white/10 hover:text-white"
                    }`}
                  >
                    <span className="flex items-center gap-2.5 truncate">
                      <Icon className="h-4 w-4 shrink-0" aria-hidden="true" />
                      <span className="truncate">{item.label}</span>
                    </span>
                    {!item.active ? (
                      <span
                        className={`ml-2 shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium ${
                          isCurrent ? "bg-blue-500 text-white" : "bg-white/10 text-slate-300"
                        }`}
                      >
                        {item.statusLabel || "Soon"}
                      </span>
                    ) : null}
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}

export function DashboardShell({ user, targetDomain = "macwelltechnologies.com", children }) {
  const pathname = usePathname();
  const router = useRouter();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);

  async function handleLogout() {
    setLoggingOut(true);
    try {
      await apiRequest("/api/v1/auth/logout", { method: "POST" });
    } catch {
      // Redirect to login even if cookie already expired.
    } finally {
      router.push("/login");
      router.refresh();
    }
  }

  return (
    <div className="flex min-h-screen bg-[#f7f8fc] text-[#0b1220]">
      {/* Desktop Sidebar */}
      <aside className="hidden w-72 shrink-0 flex-col border-r border-slate-900 bg-[#0B1220] text-white lg:flex">
        <div className="flex h-16 items-center justify-between border-b border-white/10 px-5">
          <Link href="/" className="flex items-center gap-2.5 focus:outline-none">
            <Image
              src="/brand/macwell-logo-color-on-dark.svg"
              alt="Macwell Technologies"
              width={140}
              height={50}
              priority
              className="h-7 w-auto"
            />
          </Link>
          <span className="rounded-md bg-[#2F5BFF]/20 px-2 py-0.5 text-[10px] font-semibold tracking-wide text-[#93ADFF] uppercase">
            SEO AI
          </span>
        </div>
        <SidebarLinks pathname={pathname} />
        <div className="border-t border-white/10 p-4 text-xs text-slate-400">
          <p className="font-semibold text-white">Autonomous SEO Engine</p>
          <p className="mt-0.5 text-slate-400">24/7 Server Worker · {targetDomain}</p>
        </div>
      </aside>

      {/* Mobile Drawer */}
      {mobileOpen ? (
        <div className="fixed inset-0 z-50 flex lg:hidden" role="dialog" aria-modal="true" aria-label="Mobile navigation">
          <div
            className="fixed inset-0 bg-slate-950/60"
            onClick={() => setMobileOpen(false)}
          />
          <aside className="relative z-10 flex w-72 max-w-[85vw] flex-col bg-[#0B1220] text-white shadow-xl">
            <div className="flex h-16 items-center justify-between border-b border-white/10 px-5">
              <Image
                src="/brand/macwell-logo-color-on-dark.svg"
                alt="Macwell Technologies"
                width={130}
                height={46}
                className="h-6 w-auto"
              />
              <button
                type="button"
                onClick={() => setMobileOpen(false)}
                className="rounded-lg p-1.5 text-slate-300 hover:bg-white/10 hover:text-white"
                aria-label="Close navigation menu"
              >
                <X className="h-5 w-5" />
              </button>
            </div>
            <SidebarLinks pathname={pathname} onNavigate={() => setMobileOpen(false)} />
          </aside>
        </div>
      ) : null}

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b border-slate-200 bg-white/95 px-4 backdrop-blur-xs sm:px-6">
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              className="rounded-lg border border-slate-200 p-2 text-slate-700 hover:bg-slate-100 lg:hidden"
              aria-label="Open navigation menu"
            >
              <Menu className="h-5 w-5" />
            </button>
            <a
              href={`https://${targetDomain}`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 rounded-full border border-slate-200 bg-slate-50 px-3 py-1 text-xs font-medium text-slate-700 hover:border-blue-300 hover:text-blue-700"
            >
              <Globe className="h-3.5 w-3.5 text-blue-600" aria-hidden="true" />
              <span>{targetDomain}</span>
              <ExternalLink className="h-3 w-3 text-slate-400" aria-hidden="true" />
            </a>
          </div>

          <div className="flex items-center gap-3">
            {user ? (
              <div className="hidden text-right sm:block">
                <p className="text-xs font-semibold text-slate-900">{user.name}</p>
                <p className="text-[11px] text-slate-500 capitalize">
                  {user.email} · {user.role}
                </p>
              </div>
            ) : null}
            <button
              type="button"
              onClick={handleLogout}
              disabled={loggingOut}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
            >
              <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{loggingOut ? "Signing out..." : "Sign out"}</span>
            </button>
          </div>
        </header>

        <main className="flex-1 p-4 sm:p-6 lg:p-8">{children}</main>
      </div>
    </div>
  );
}
