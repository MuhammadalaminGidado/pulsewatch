import type { Metadata } from "next";

import { StatusPagesManager } from "@/components/status-pages-manager";
import { apiFetch, rethrowAuth } from "@/lib/api";
import type { Monitor, StatusPage } from "@/lib/types";

export const metadata: Metadata = { title: "Status pages" };

export default async function StatusPagesPage() {
  let pages: StatusPage[];
  let monitors: Monitor[];
  try {
    [pages, monitors] = await Promise.all([
      apiFetch<StatusPage[]>("/api/status-pages"),
      apiFetch<Monitor[]>("/api/monitors"),
    ]);
  } catch (err) {
    rethrowAuth(err);
  }

  return <StatusPagesManager initialPages={pages ?? []} monitors={monitors ?? []} />;
}
