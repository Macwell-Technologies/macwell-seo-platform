import Image from "next/image";

export function PageSkeleton() {
  return (
    <div className="flex min-h-screen bg-[#f7f8fc]" aria-busy="true" aria-live="polite" aria-label="Loading page">
      {/* Crisp Light Sidebar Skeleton */}
      <aside className="hidden w-72 shrink-0 flex-col border-r border-slate-200 bg-white lg:flex">
        <div className="flex h-16 items-center border-b border-slate-200 px-5">
          <Image
            src="/brand/macwell-logo-color-on-light.svg"
            alt="Macwell Technologies"
            width={168}
            height={59}
            priority
            className="h-8 w-auto opacity-90"
          />
        </div>
        <div className="space-y-6 p-4">
          {[4, 4, 5, 5].map((rows, groupIdx) => (
            <div key={groupIdx} className="space-y-2">
              <div className="h-3 w-24 animate-pulse rounded bg-slate-200" />
              <div className="space-y-1.5">
                {Array.from({ length: rows }).map((_, rowIdx) => (
                  <div key={rowIdx} className="h-8 w-full animate-pulse rounded-lg bg-slate-100" />
                ))}
              </div>
            </div>
          ))}
        </div>
      </aside>

      {/* Main Content Shimmer */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-16 items-center justify-between border-b border-slate-200 bg-white px-6">
          <div className="h-6 w-48 animate-pulse rounded-full bg-slate-200" />
          <div className="flex items-center gap-3">
            <div className="hidden h-7 w-36 animate-pulse rounded bg-slate-200 sm:block" />
            <div className="h-8 w-20 animate-pulse rounded-lg bg-slate-200" />
          </div>
        </header>

        <main className="space-y-6 p-4 sm:p-6 lg:p-8">
          <div className="space-y-2">
            <div className="h-7 w-64 animate-pulse rounded-lg bg-slate-200" />
            <div className="h-4 w-96 max-w-full animate-pulse rounded bg-slate-200/80" />
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {Array.from({ length: 6 }).map((_, idx) => (
              <div key={idx} className="space-y-3 rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
                <div className="flex items-center justify-between">
                  <div className="h-3 w-28 animate-pulse rounded bg-slate-200" />
                  <div className="h-5 w-16 animate-pulse rounded-full bg-slate-100" />
                </div>
                <div className="h-8 w-16 animate-pulse rounded bg-slate-200" />
                <div className="h-3 w-40 animate-pulse rounded bg-slate-100" />
              </div>
            ))}
          </div>

          <div className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
            <div className="space-y-3">
              <div className="h-5 w-44 animate-pulse rounded bg-slate-200" />
              <div className="h-12 w-full animate-pulse rounded-lg bg-slate-100" />
              <div className="h-12 w-full animate-pulse rounded-lg bg-slate-100" />
              <div className="h-12 w-3/4 animate-pulse rounded-lg bg-slate-100" />
            </div>
          </div>
        </main>
      </div>
    </div>
  );
}

export function InlineCardSkeleton({ rows = 3 }) {
  return (
    <div className="space-y-3 rounded-xl border border-slate-200 bg-white p-5 shadow-xs" aria-busy="true">
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="h-10 w-full animate-pulse rounded-lg bg-slate-100" />
      ))}
    </div>
  );
}
