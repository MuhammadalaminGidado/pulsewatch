import Link from "next/link";

import type { User } from "@/lib/types";

import { BrandMark } from "./brand";
import { LogoutButton } from "./logout-button";
import { NavLinks } from "./nav-links";

export function AppHeader({ user }: { user: User }) {
  return (
    <header className="sticky top-0 z-30 border-b border-zinc-200/80 bg-white/85 backdrop-blur">
      <div className="mx-auto flex h-14 w-full max-w-6xl items-center gap-3 px-4 sm:gap-6 sm:px-6 lg:px-8">
        <Link
          href="/"
          className="flex shrink-0 items-center gap-2 rounded-md focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
        >
          <BrandMark className="size-6" />
          <span className="text-sm font-semibold tracking-tight text-zinc-900">
            PulseWatch
          </span>
        </Link>
        <NavLinks />
        <div className="ml-auto flex min-w-0 items-center gap-2">
          <span className="hidden max-w-48 truncate text-xs text-zinc-500 sm:block">
            {user.email}
          </span>
          <LogoutButton />
        </div>
      </div>
    </header>
  );
}
