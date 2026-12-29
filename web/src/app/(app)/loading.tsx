export default function AppLoading() {
  return (
    <div aria-busy="true" aria-label="Loading dashboard">
      <p className="sr-only">Loading…</p>
      <div className="flex items-end justify-between gap-4 motion-safe:animate-pulse">
        <div className="space-y-2">
          <div className="h-7 w-36 rounded-lg bg-zinc-200" />
          <div className="h-4 w-64 max-w-[60vw] rounded-md bg-zinc-200/70" />
        </div>
        <div className="h-9 w-32 rounded-lg bg-zinc-200" />
      </div>
      <div className="mt-8 grid gap-4 sm:grid-cols-2 motion-safe:animate-pulse">
        {Array.from({ length: 4 }).map((_, index) => (
          <div
            key={index}
            className="rounded-2xl bg-white p-5 ring-1 ring-zinc-200/80"
          >
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <div className="size-2 rounded-full bg-zinc-200" />
                <div className="h-4 w-28 rounded bg-zinc-200" />
              </div>
              <div className="h-5 w-16 rounded-full bg-zinc-100" />
            </div>
            <div className="mt-2 h-3 w-40 rounded bg-zinc-100" />
            <div className="mt-5 grid grid-cols-3 gap-3 border-t border-zinc-100 pt-4">
              <div className="h-8 rounded bg-zinc-100" />
              <div className="h-8 rounded bg-zinc-100" />
              <div className="h-8 rounded bg-zinc-100" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
