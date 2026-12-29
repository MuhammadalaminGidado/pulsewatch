export default function MonitorLoading() {
  return (
    <div aria-busy="true" aria-label="Loading monitor">
      <p className="sr-only">Loading monitor…</p>
      <div className="motion-safe:animate-pulse">
        <div className="h-3 w-24 rounded bg-zinc-200" />
        <div className="mt-4 flex items-start justify-between gap-4">
          <div className="space-y-2">
            <div className="h-8 w-52 max-w-[60vw] rounded-lg bg-zinc-200" />
            <div className="h-4 w-72 max-w-[70vw] rounded bg-zinc-200/70" />
            <div className="h-3 w-80 max-w-[70vw] rounded bg-zinc-200/70" />
          </div>
          <div className="flex gap-2">
            <div className="h-9 w-20 rounded-lg bg-zinc-200" />
            <div className="h-9 w-20 rounded-lg bg-zinc-200" />
            <div className="h-9 w-20 rounded-lg bg-zinc-200" />
          </div>
        </div>
      </div>
      <div className="mt-6 rounded-2xl bg-white p-5 ring-1 ring-zinc-200/80">
        <div className="flex items-center justify-between gap-3 motion-safe:animate-pulse">
          <div className="space-y-2">
            <div className="h-4 w-28 rounded bg-zinc-200" />
            <div className="h-3 w-48 rounded bg-zinc-100" />
          </div>
          <div className="h-7 w-44 rounded-lg bg-zinc-100" />
        </div>
        <div className="mt-5 grid grid-cols-2 gap-3 sm:grid-cols-4 motion-safe:animate-pulse">
          {Array.from({ length: 4 }).map((_, index) => (
            <div key={index} className="h-20 rounded-xl bg-zinc-50 ring-1 ring-zinc-100" />
          ))}
        </div>
        <div className="mt-5 h-72 rounded-xl bg-zinc-50 ring-1 ring-zinc-100 motion-safe:animate-pulse" />
      </div>
      <div className="mt-6 grid gap-6 lg:grid-cols-5">
        <div className="h-72 rounded-2xl bg-white ring-1 ring-zinc-200/80 motion-safe:animate-pulse lg:col-span-3" />
        <div className="h-72 rounded-2xl bg-white ring-1 ring-zinc-200/80 motion-safe:animate-pulse lg:col-span-2" />
      </div>
    </div>
  );
}
