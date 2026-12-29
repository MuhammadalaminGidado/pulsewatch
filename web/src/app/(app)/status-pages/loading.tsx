export default function StatusPagesLoading() {
  return (
    <div aria-busy="true" aria-label="Loading status pages">
      <p className="sr-only">Loading status pages…</p>
      <div className="motion-safe:animate-pulse">
        <div className="h-7 w-40 rounded-lg bg-zinc-200" />
        <div className="mt-2 h-4 w-full max-w-xl rounded bg-zinc-200/70" />
      </div>
      <div className="mt-8 h-64 rounded-2xl bg-white p-6 ring-1 ring-zinc-200/80 motion-safe:animate-pulse">
        <div className="h-4 w-36 rounded bg-zinc-200" />
        <div className="mt-2 h-3 w-52 rounded bg-zinc-100" />
        <div className="mt-5 h-9 w-full rounded-lg bg-zinc-100" />
        <div className="mt-4 grid gap-2 sm:grid-cols-2">
          <div className="h-14 rounded-xl bg-zinc-100" />
          <div className="h-14 rounded-xl bg-zinc-100" />
        </div>
      </div>
      <div className="mt-8 h-44 rounded-2xl bg-white ring-1 ring-zinc-200/80 motion-safe:animate-pulse" />
    </div>
  );
}
