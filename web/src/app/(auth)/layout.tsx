import Link from "next/link";
import { redirect } from "next/navigation";

import { BrandMark } from "@/components/brand";
import { getCurrentUser } from "@/lib/api";

export default async function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  let signedIn = false;
  try {
    signedIn = (await getCurrentUser()) !== null;
  } catch {
    // If the API is unreachable, still render the form; submitting will show
    // a clear error instead of a blank error boundary.
  }
  if (signedIn) {
    redirect("/");
  }

  return (
    <div className="flex min-h-dvh flex-col items-center justify-center px-4 py-12">
      <a
        href="#main"
        className="sr-only z-50 rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
      >
        Skip to content
      </a>
      <main id="main" tabIndex={-1} className="flex w-full flex-col items-center focus:outline-none">
        <Link
          href="/"
          className="mb-8 flex items-center gap-2 rounded-md focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-zinc-900"
        >
          <BrandMark className="size-8" />
          <span className="text-lg font-semibold tracking-tight text-zinc-900">
            PulseWatch
          </span>
        </Link>
        <div className="w-full max-w-sm rounded-2xl bg-white p-8 shadow-sm ring-1 ring-zinc-200/80">
          {children}
        </div>
        <p className="mt-6 text-xs text-zinc-500">
          Uptime monitoring with public status pages.
        </p>
      </main>
    </div>
  );
}
