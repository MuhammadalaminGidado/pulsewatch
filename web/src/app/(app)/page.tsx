import type { Metadata } from "next";
import Link from "next/link";

import { AutoRefresh } from "@/components/auto-refresh";
import { CheckNowButton } from "@/components/check-now-button";
import { ActivityIcon, PlusIcon } from "@/components/icons";
import { StatusBadge, StatusDot } from "@/components/status-badge";
import { apiFetch, rethrowAuth } from "@/lib/api";
import {
  formatInterval,
  formatMs,
  formatRelative,
  formatUptime,
} from "@/lib/format";
import { monitorStatus, type StatusKey } from "@/lib/status";
import type { OverviewItem } from "@/lib/types";
import { primaryButtonClass } from "@/lib/ui";

export const metadata: Metadata = { title: "Overview" };

const attentionRank: Record<StatusKey, number> = {
  down: 0,
  degraded: 1,
  pending: 2,
  paused: 3,
  up: 4,
};

async function loadOverview(): Promise<OverviewItem[]> {
  try {
    return await apiFetch<OverviewItem[]>("/api/monitors/overview");
  } catch (err) {
    rethrowAuth(err);
  }
}

export default async function OverviewPage() {
  const items = await loadOverview();
  const cards = items
    .map((item, index) => ({
      item,
      index,
      status: monitorStatus(
        item.monitor,
        item.latest_check,
        item.open_incident !== null,
      ),
    }))
    .sort((a, b) => {
      const rank = attentionRank[a.status] - attentionRank[b.status];
      return rank !== 0 ? rank : a.index - b.index;
    });

  const needsAttention = cards.filter(
    ({ status }) => status === "down" || status === "degraded",
  ).length;

  return (
    <div>
      <AutoRefresh />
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
            <ActivityIcon className="size-5 text-emerald-600" />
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
          {cards.map(({ item, status }) => {
            const { monitor, summary_24h: stats, latest_check: latest } = item;
            const hasChecks = stats && stats.checks > 0;
            return (
              <div
                key={monitor.id}
                className="group relative flex flex-col rounded-2xl bg-white p-5 shadow-xs ring-1 ring-zinc-200/80 transition duration-150 hover:shadow-md hover:ring-zinc-300 motion-safe:hover:-translate-y-0.5 motion-reduce:transition-none"
              >
                <Link
                  href={`/monitors/${monitor.id}`}
                  aria-label={`Open ${monitor.name}`}
                  className="absolute inset-0 rounded-2xl focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
                />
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
                    <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
                      Uptime 24h
                    </dt>
                    <dd className="mt-1 text-sm font-semibold tabular-nums text-zinc-900">
                      {hasChecks ? formatUptime(stats.uptime_pct) : "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
                      Avg response
                    </dt>
                    <dd className="mt-1 text-sm font-semibold tabular-nums text-zinc-900">
                      {hasChecks ? formatMs(stats.avg_response_ms) : "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
                      Last check
                    </dt>
                    <dd className="mt-1 text-sm font-semibold text-zinc-900">
                      {latest ? formatRelative(latest.checked_at) : "Never"}
                    </dd>
                  </div>
                </dl>

                <div className="mt-4 flex items-center justify-between gap-3 border-t border-zinc-100 pt-3">
                  <span className="text-xs text-zinc-500">
                    Checked every {formatInterval(monitor.interval_seconds)}
                  </span>
                  <CheckNowButton
                    monitorId={monitor.id}
                    lastCheckedAt={monitor.last_checked_at}
                    disabled={!monitor.is_active}
                    compact
                  />
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
