import type { Metadata } from "next";
import Link from "next/link";

import { StatusBadge, StatusDot } from "@/components/status-badge";
import { apiFetch, rethrowAuth } from "@/lib/api";
import { formatMs, formatRelative, formatUptime } from "@/lib/format";
import { hasOpenIncident, monitorStatus } from "@/lib/status";
import type { Check, Incident, Monitor, Summary } from "@/lib/types";
import { primaryButtonClass } from "@/lib/ui";

export const metadata: Metadata = { title: "Overview" };

type MonitorCard = {
  monitor: Monitor;
  summary: Summary;
  latest: Check | null;
  incidents: Incident[];
};

function PlusIcon() {
  return (
    <svg viewBox="0 0 16 16" fill="none" aria-hidden="true" className="size-4">
      <path
        d="M8 3.25v9.5M3.25 8h9.5"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </svg>
  );
}

async function loadMonitorCards(): Promise<MonitorCard[]> {
  let monitors: Monitor[];
  try {
    monitors = await apiFetch<Monitor[]>("/api/monitors");
  } catch (err) {
    rethrowAuth(err);
  }

  return Promise.all(
    monitors.map(async (monitor) => {
      try {
        const [summary, checks, incidents] = await Promise.all([
          apiFetch<Summary>(`/api/monitors/${monitor.id}/summary`),
          apiFetch<Check[]>(`/api/monitors/${monitor.id}/checks?limit=1`),
          apiFetch<Incident[]>(`/api/monitors/${monitor.id}/incidents?limit=10`),
        ]);
        return {
          monitor,
          summary,
          latest: checks.length > 0 ? checks[0] : null,
          incidents,
        };
      } catch (err) {
        rethrowAuth(err);
      }
    }),
  );
}

export default async function OverviewPage() {
  const cards = await loadMonitorCards();
  const needsAttention = cards.filter((card) => {
    const status = monitorStatus(
      card.monitor,
      card.latest,
      hasOpenIncident(card.incidents),
    );
    return status === "down" || status === "degraded";
  }).length;

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-zinc-950">
            Monitors
          </h1>
          <p className="mt-1 text-sm text-zinc-500">
            {cards.length === 0
              ? "Live health across every endpoint you watch."
              : needsAttention > 0
                ? `${cards.length} ${cards.length === 1 ? "monitor" : "monitors"} · ${needsAttention} needing attention`
                : `${cards.length} ${cards.length === 1 ? "monitor" : "monitors"} · all clear`}
          </p>
        </div>
        <Link href="/monitors/new" className={primaryButtonClass}>
          <PlusIcon />
          New monitor
        </Link>
      </div>

      {cards.length === 0 ? (
        <div className="mt-8 rounded-2xl border border-dashed border-zinc-300 bg-white/60 px-6 py-16 text-center">
          <div className="mx-auto flex size-11 items-center justify-center rounded-full bg-emerald-50 ring-1 ring-emerald-100">
            <svg viewBox="0 0 24 24" fill="none" aria-hidden="true" className="size-5 text-emerald-600">
              <path
                d="M3 12h4l2-5 4 10 2-5h6"
                stroke="currentColor"
                strokeWidth="1.8"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </div>
          <h2 className="mt-4 text-base font-semibold text-zinc-900">
            No monitors yet
          </h2>
          <p className="mx-auto mt-1.5 max-w-sm text-sm text-zinc-500">
            Add the first endpoint you want to watch. PulseWatch will check it
            on a schedule and record latency, uptime, and incidents.
          </p>
          <Link href="/monitors/new" className={`mt-6 ${primaryButtonClass}`}>
            <PlusIcon />
            Create your first monitor
          </Link>
        </div>
      ) : (
        <div className="mt-8 grid gap-4 sm:grid-cols-2">
          {cards.map(({ monitor, summary, latest, incidents }) => {
            const status = monitorStatus(monitor, latest, hasOpenIncident(incidents));
            const stats = summary.windows["24h"];
            const hasChecks = stats && stats.checks > 0;
            return (
              <Link
                key={monitor.id}
                href={`/monitors/${monitor.id}`}
                className="group flex flex-col rounded-2xl bg-white p-5 shadow-xs ring-1 ring-zinc-200/80 transition duration-150 hover:-translate-y-0.5 hover:shadow-md hover:ring-zinc-300 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
              >
                <div className="flex items-start justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <StatusDot status={status} pulse={status === "up"} />
                    <h2 className="truncate text-sm font-semibold text-zinc-900">
                      {monitor.name}
                    </h2>
                  </div>
                  <StatusBadge status={status} />
                </div>
                <p className="mt-1.5 truncate text-xs text-zinc-500">{monitor.url}</p>

                <dl className="mt-5 grid grid-cols-3 gap-3 border-t border-zinc-100 pt-4">
                  <div>
                    <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-400">
                      Uptime 24h
                    </dt>
                    <dd className="mt-1 text-sm font-semibold tabular-nums text-zinc-900">
                      {hasChecks ? formatUptime(stats.uptime_pct) : "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-400">
                      Avg response
                    </dt>
                    <dd className="mt-1 text-sm font-semibold tabular-nums text-zinc-900">
                      {hasChecks ? formatMs(stats.avg_response_ms) : "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-400">
                      Last check
                    </dt>
                    <dd className="mt-1 text-sm font-semibold text-zinc-900">
                      {latest ? formatRelative(latest.checked_at) : "Never"}
                    </dd>
                  </div>
                </dl>
              </Link>
            );
          })}
        </div>
      )}
    </div>
  );
}
