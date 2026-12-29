import Link from "next/link";

import { AlertTriangleIcon, CodeIcon } from "@/components/icons";
import { IncidentList, type IncidentEntry } from "@/components/incident-list";
import { StatusBadge, StatusDot } from "@/components/status-badge";
import { UptimeStrip } from "@/components/uptime-strip";
import {
  formatDateTime,
  formatMs,
  formatRelative,
  formatUptime,
  hostname,
} from "@/lib/format";
import { asStatusKey, overallStatusCopy } from "@/lib/status";
import type {
  PublicMonitorSnapshot,
  PublicStatusPageSnapshot,
} from "@/lib/types";
import { cardClass } from "@/lib/ui";

const OVERALL_ACCENT: Record<string, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-rose-500",
  paused: "bg-zinc-400",
  pending: "bg-sky-500",
};

function MonitorRow({ monitor }: { monitor: PublicMonitorSnapshot }) {
  const status = asStatusKey(monitor.status);
  const stats = monitor.summary.windows["24h"];
  const hasChecks = Boolean(stats && stats.checks > 0);
  const openIncident = (monitor.incidents ?? []).find(
    (incident) => incident.resolved_at === null,
  );

  return (
    <article className={`${cardClass} px-5 py-4 sm:px-6`}>
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 items-center gap-2.5">
          <StatusDot status={status} pulse={status === "up"} />
          <h3 className="truncate text-sm font-semibold text-zinc-900">
            <Link
              href={`/m/${monitor.slug}`}
              className="rounded-sm underline-offset-4 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
            >
              {monitor.name}
            </Link>
          </h3>
        </div>
        <StatusBadge status={status} />
      </div>
      <p className="mt-1 truncate text-xs text-zinc-500">
        {hostname(monitor.url)}
      </p>

      <div className="mt-4">
        <UptimeStrip checks={monitor.checks ?? []} />
      </div>

      <dl className="mt-3 flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-zinc-500">
        <div className="flex items-center gap-1.5">
          <dt>24h uptime</dt>
          <dd className="font-semibold tabular-nums text-zinc-900">
            {hasChecks ? formatUptime(stats.uptime_pct) : "—"}
          </dd>
        </div>
        <div className="flex items-center gap-1.5">
          <dt>Avg response</dt>
          <dd className="font-semibold tabular-nums text-zinc-900">
            {hasChecks ? formatMs(stats.avg_response_ms) : "—"}
          </dd>
        </div>
        <div className="flex items-center gap-1.5">
          <dt>Last check</dt>
          <dd className="font-medium text-zinc-700">
            {monitor.last_check
              ? formatRelative(monitor.last_check.checked_at)
              : "Never"}
          </dd>
        </div>
      </dl>

      {openIncident ? (
        <p className="mt-3 flex items-start gap-2 rounded-lg bg-rose-50 px-3 py-2 text-xs text-rose-800 ring-1 ring-rose-100">
          <AlertTriangleIcon className="mt-0.5 size-3.5 shrink-0 text-rose-600" />
          <span>
            <span className="font-semibold">Ongoing incident:</span>{" "}
            {openIncident.summary}
          </span>
        </p>
      ) : null}
    </article>
  );
}

export function PublicStatusPageView({
  snapshot,
}: {
  snapshot: PublicStatusPageSnapshot;
}) {
  const overall = asStatusKey(snapshot.overall_status);
  const copy = overallStatusCopy(overall);
  const monitors = snapshot.monitors ?? [];
  const entries: IncidentEntry[] = monitors
    .flatMap((monitor) =>
      (monitor.incidents ?? []).map((incident) => ({
        incident,
        monitorName: monitor.name,
      })),
    )
    .sort((a, b) => {
      const aOpen = a.incident.resolved_at === null ? 0 : 1;
      const bOpen = b.incident.resolved_at === null ? 0 : 1;
      if (aOpen !== bOpen) return aOpen - bOpen;
      return (
        new Date(b.incident.started_at).getTime() -
        new Date(a.incident.started_at).getTime()
      );
    })
    .slice(0, 12);

  return (
    <div className="space-y-8">
      <section className={`${cardClass} overflow-hidden`}>
        <div className={`h-1.5 ${OVERALL_ACCENT[overall]}`} />
        <div className="px-6 py-7 sm:px-8">
          <p className="text-xs font-medium uppercase tracking-wider text-zinc-500">
            Status page
          </p>
          <div className="mt-1 flex flex-wrap items-start justify-between gap-3">
            <h1 className="break-words text-2xl font-semibold tracking-tight text-zinc-950">
              {snapshot.name}
            </h1>
            <StatusBadge status={overall} />
          </div>

          <div className="mt-6 flex items-start gap-3">
            <span className="mt-1.5">
              <StatusDot status={overall} pulse={overall === "up"} />
            </span>
            <div>
              <p className="text-base font-semibold text-zinc-900">
                {copy.headline}
              </p>
              <p className="mt-0.5 text-sm text-zinc-500">{copy.description}</p>
            </div>
          </div>

          <div className="mt-6 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-zinc-100 pt-4 text-xs text-zinc-500">
            <span>
              {monitors.length}{" "}
              {monitors.length === 1 ? "service" : "services"} monitored
            </span>
            <span aria-hidden="true">·</span>
            <span>Updated {formatDateTime(snapshot.refreshed_at)}</span>
            <span aria-hidden="true">·</span>
            <span>Refreshes automatically</span>
            <span aria-hidden="true">·</span>
            <a
              href={`/api/public/status/${snapshot.slug}`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded-sm font-medium text-zinc-600 underline-offset-4 transition hover:text-zinc-900 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
            >
              <CodeIcon className="size-3.5" />
              JSON snapshot
            </a>
          </div>
        </div>
      </section>

      <section aria-labelledby="services-heading">
        <h2
          id="services-heading"
          className="text-sm font-semibold text-zinc-900"
        >
          Services
        </h2>
        {monitors.length === 0 ? (
          <div className="mt-3 rounded-2xl border border-dashed border-zinc-300 bg-white/60 px-6 py-12 text-center">
            <p className="text-sm font-medium text-zinc-700">
              No services on this page yet
            </p>
            <p className="mt-1 text-xs text-zinc-500">
              The owner has not attached any monitors to this status page.
            </p>
          </div>
        ) : (
          <div className="mt-3 space-y-3">
            {monitors.map((monitor) => (
              <MonitorRow key={monitor.monitor_id} monitor={monitor} />
            ))}
          </div>
        )}
      </section>

      {entries.length > 0 ? (
        <section aria-labelledby="incident-heading">
          <h2
            id="incident-heading"
            className="text-sm font-semibold text-zinc-900"
          >
            Incident history
          </h2>
          <div className="mt-3">
            <IncidentList entries={entries} />
          </div>
        </section>
      ) : null}
    </div>
  );
}
