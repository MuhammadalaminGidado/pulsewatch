import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { ArrowLeftIcon } from "@/components/icons";
import { MonitorForm } from "@/components/monitor-form";
import { ApiError, apiFetch, rethrowAuth } from "@/lib/api";
import type { Monitor } from "@/lib/types";

export const metadata: Metadata = { title: "Edit monitor" };

export default async function EditMonitorPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;

  let monitor: Monitor;
  try {
    monitor = await apiFetch<Monitor>(`/api/monitors/${id}`);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      notFound();
    }
    rethrowAuth(err);
  }

  return (
    <div className="mx-auto max-w-2xl">
      <Link
        href={`/monitors/${monitor.id}`}
        className="inline-flex items-center gap-1 rounded-sm text-xs font-medium text-zinc-500 transition hover:text-zinc-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
      >
        <ArrowLeftIcon className="size-3.5" />
        {monitor.name}
      </Link>
      <h1 className="mt-3 text-2xl font-semibold tracking-tight text-zinc-950">
        Edit monitor
      </h1>
      <p className="mt-1 text-sm text-zinc-500">
        Changes apply to subsequent checks. Existing history is kept.
      </p>
      <div className="mt-6">
        <MonitorForm monitor={monitor} />
      </div>
    </div>
  );
}
