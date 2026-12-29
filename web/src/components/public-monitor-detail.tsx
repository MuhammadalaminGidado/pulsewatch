import { CodeIcon } from "@/components/icons";
import { IncidentList, type IncidentEntry } from "@/components/incident-list";
import { StatusBadge, StatusDot } from "@/components/status-badge";
import { UptimeStrip } from "@/components/uptime-strip";
import {
  formatDateTime,
  formatInterval,
  formatMs,
  formatRelative,
  formatUptime,
} from "@/lib/format";
import { asStatusKey, monitorStatusCopy } from "@/lib/status";
import type { PublicMonitorSnapshot } from "@/lib/types";
import { cardClass } from "@/lib/ui";

function StatTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl bg-zinc-50 px-4 py-3 ring-1 ring-zinc-100">
      <dt className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
        {label}
      </dt>
      <dd className="mt-1 text-base font-semibold tabular-nums text-zinc-900">
        {value}
      </dd>
    </div>
  );
}

export function PublicMonitorDetail({
  snapshot,
}: {
  snapshot: PublicMonitorSnapshot;
}) {
  const status = asStatusKey(snapshot.status);
  const copy = monitorStatusCopy(status);
  const stats = snapshot.summary.windows["24h"];
  const hasChecks = Boolean(stats && stats.checks > 0);
  const lastCheck = snapshot.last_check;
  const entries: IncidentEntry[] = (snapshot.incidents ?? []).map((incident) => ({
    incident,
  }));

  return (
    <div className="space-y-8">
      <section className={`${cardClass} px-6 py-7 sm:px-8`}>
        <p className="text-xs font-medium uppercase tracking-wider text-zinc-500">
          Monitor
        </p>
        <div className="mt-1 flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h1 className="break-words text-2xl font-semibold tracking-tight text-zinc-950">
              {snapshot.name}
            </h1>
            <a
              href={snapshot.url}
              target="_blank"
              rel="noreferrer"
              className="mt-1 inline-block max-w-full truncate rounded-sm text-sm text-zinc-500 underline-offset-4 transition hover:text-zinc-800 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
            >
              {snapshot.url}
            </a>
          </div>
          <StatusBadge status={status} />
        </div>

        <div className="mt-6 flex items-start gap-3">
          <span className="mt-1.5">
            <StatusDot status={status} pulse={status === "up"} />
          </span>
          <div>
            <p className="text-base font-semibold text-zinc-900">{copy.headline}</p>
            <p className="mt-0.5 text-sm text-zinc-500">{copy.description}</p>
          </div>
        </div>

        <dl className="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
          <StatTile
            label="Uptime 24h"
            value={hasChecks ? formatUptime(stats.uptime_pct) : "—"}
          />
          <StatTile
            label="Avg response"
            value={hasChecks ? formatMs(stats.avg_response_ms) : "—"}
          />
          <StatTile
            label="P95 response"
            value={hasChecks ? formatMs(stats.p95_response_ms) : "—"}
          />
          <StatTile label="Checks 24h" value={String(stats?.checks ?? 0)} />
        </dl>

        <div className="mt-6">
          <h2 className="mb-2 text-[11px] font-medium uppercase tracking-wider text-zinc-500">
            Recent checks
          </h2>
          <UptimeStrip checks={snapshot.checks ?? []} />
          {lastCheck ? (
            <p className="mt-2 text-xs text-zinc-500">
              Most recent:{" "}
              <span
                className={`font-medium ${
                  lastCheck.is_up ? "text-emerald-700" : "text-rose-700"
                }`}
              >
                {lastCheck.is_up ? "Up" : "Failed"}
              </span>
              {lastCheck.status_code ? ` · HTTP ${lastCheck.status_code}` : ""}
              {` · ${formatMs(lastCheck.response_time_ms)}`}
              {lastCheck.error ? ` · ${lastCheck.error}` : ""}
            </p>
          ) : null}
        </div>

        <div className="mt-6 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-zinc-100 pt-4 text-xs text-zinc-500">
          <span>Checked every {formatInterval(snapshot.interval_seconds)}</span>
          <span aria-hidden="true">·</span>
          <span>
            {lastCheck
              ? `Last check ${formatRelative(lastCheck.checked_at)}`
              : "No checks yet"}
          </span>
          <span aria-hidden="true">·</span>
          <span>Updated {formatDateTime(snapshot.refreshed_at)}</span>
          <span aria-hidden="true">·</span>
          <a
            href={`/api/public/monitors/${snapshot.slug}`}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 rounded-sm font-medium text-zinc-600 underline-offset-4 transition hover:text-zinc-900 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
          >
            <CodeIcon className="size-3.5" />
            JSON snapshot
          </a>
        </div>
      </section>

      <section aria-labelledby="incidents-heading">
        <div className="flex items-baseline justify-between gap-3">
          <h2
            id="incidents-heading"
            className="text-sm font-semibold text-zinc-900"
          >
            Incidents
          </h2>
          <span className="text-xs tabular-nums text-zinc-500">
            {entries.length}
          </span>
        </div>
        <div className="mt-3">
          {entries.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-zinc-300 bg-white/60 px-5 py-10 text-center">
              <p className="text-sm font-medium text-zinc-700">
                No incidents recorded
              </p>
              <p className="mt-1 text-xs text-zinc-500">
                This monitor has no open or resolved incidents.
              </p>
            </div>
          ) : (
            <IncidentList entries={entries} />
          )}
        </div>
      </section>
    </div>
  );
}
