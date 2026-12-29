import Link from "next/link";

import { primaryButtonClass } from "@/lib/ui";

export default function NotFound() {
  return (
    <div className="flex min-h-dvh items-center justify-center px-4">
      <div className="w-full max-w-md rounded-2xl bg-white p-8 text-center shadow-sm ring-1 ring-zinc-200/80">
        <p className="text-xs font-medium uppercase tracking-wider text-zinc-500">
          404
        </p>
        <h1 className="mt-2 text-lg font-semibold tracking-tight text-zinc-950">
          Page not found
        </h1>
        <p className="mt-1.5 text-sm text-zinc-500">
          The page you are looking for does not exist or is no longer available.
        </p>
        <Link href="/" className={`mt-6 ${primaryButtonClass}`}>
          Back to overview
        </Link>
      </div>
    </div>
  );
}
