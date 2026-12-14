export function StatCard({ label, value, helper, badge }) {
  return (
    <div className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
      <div className="flex items-start justify-between gap-2">
        <p className="text-xs font-medium tracking-wide text-slate-500 uppercase">{label}</p>
        {badge}
      </div>
      <p className="mt-3 text-2xl font-semibold tracking-tight text-slate-900">{value}</p>
      {helper ? <p className="mt-1.5 text-xs text-slate-500">{helper}</p> : null}
    </div>
  );
}
