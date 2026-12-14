"use client";

export default function Error({ error, reset }) {
  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50 p-6">
      <div className="w-full max-w-md rounded-xl border border-rose-200 bg-white p-6 text-center shadow-xs">
        <h2 className="text-lg font-semibold text-slate-950">Something went wrong</h2>
        <p className="mt-2 text-sm text-slate-600">{error?.message || "An unexpected error occurred loading the dashboard."}</p>
        <button
          type="button"
          onClick={() => reset()}
          className="mt-4 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
        >
          Try again
        </button>
      </div>
    </div>
  );
}
