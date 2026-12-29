import { BrandMark } from "@/components/brand";

export default function PublicLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-zinc-200/80 bg-white/80">
        <div className="mx-auto flex h-14 w-full max-w-4xl items-center justify-between px-4 sm:px-6">
          <div className="flex items-center gap-2">
            <BrandMark className="size-6" />
            <span className="text-sm font-semibold tracking-tight text-zinc-900">
              PulseWatch
            </span>
          </div>
          <span className="rounded-full bg-zinc-100 px-2.5 py-0.5 text-[11px] font-medium text-zinc-500">
            Public status
          </span>
        </div>
      </header>
      <main className="mx-auto w-full max-w-4xl flex-1 px-4 py-10 sm:px-6">
        {children}
      </main>
      <footer className="border-t border-zinc-200/80 py-6">
        <p className="text-center text-xs text-zinc-400">
          Powered by PulseWatch · Uptime monitoring with public status pages
        </p>
      </footer>
    </div>
  );
}
