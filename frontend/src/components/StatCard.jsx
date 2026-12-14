export function StatCard({ label, value, helper, badge }) {
  return (
    <div className="rounded-xl border border-slate-200/90 bg-white p-5 shadow-xs transition-colors hover:border-[#2F5BFF]/35">
      <div className="flex items-start justify-between gap-2">
        <p className="text-xs font-semibold tracking-wide text-slate-600 uppercase">{label}</p>
        {badge}
      </div>
      <p className="mt-3 text-3xl font-bold tracking-tight text-[#0B1220] tabular-nums">{value}</p>
      {helper ? <p className="mt-1.5 text-xs leading-relaxed text-slate-600">{helper}</p> : null}
    </div>
  );
}
