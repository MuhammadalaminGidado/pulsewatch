"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { ActivityIcon, FileTextIcon } from "./icons";

const links = [
  {
    href: "/",
    label: "Overview",
    icon: ActivityIcon,
    isActive: (pathname: string) =>
      pathname === "/" || pathname.startsWith("/monitors"),
  },
  {
    href: "/status-pages",
    label: "Status pages",
    icon: FileTextIcon,
    isActive: (pathname: string) => pathname.startsWith("/status-pages"),
  },
];

export function NavLinks() {
  const pathname = usePathname();
  return (
    <nav aria-label="Primary" className="flex items-center gap-1">
      {links.map((link) => {
        const active = link.isActive(pathname);
        const Icon = link.icon;
        return (
          <Link
            key={link.href}
            href={link.href}
            aria-current={active ? "page" : undefined}
            className={`inline-flex items-center gap-1.5 rounded-md px-2.5 py-1.5 text-sm font-medium transition focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900 ${
              active
                ? "bg-zinc-100 text-zinc-900"
                : "text-zinc-600 hover:bg-zinc-50 hover:text-zinc-900"
            }`}
          >
            <Icon className="size-3.5" />
            {link.label}
          </Link>
        );
      })}
    </nav>
  );
}
