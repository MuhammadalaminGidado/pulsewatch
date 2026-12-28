import type { Metadata } from "next";
import Link from "next/link";

import { MonitorForm } from "@/components/monitor-form";

export const metadata: Metadata = { title: "New monitor" };

export default function NewMonitorPage() {
  return (
    <div className="mx-auto max-w-2xl">
      <Link
        href="/"
        className="inline-flex items-center gap-1 text-xs font-medium text-zinc-500 transition hover:text-zinc-900"
      >
        <span aria-hidden="true">←</span> All monitors
      </Link>
      <h1 className="mt-3 text-2xl font-semibold tracking-tight text-zinc-950">
        New monitor
      </h1>
      <p className="mt-1 text-sm text-zinc-500">
        PulseWatch starts probing the endpoint on the next scheduler tick.
      </p>
      <div className="mt-6">
        <MonitorForm />
      </div>
    </div>
  );
}
