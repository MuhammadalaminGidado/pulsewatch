"use client";

import { useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";

import { apiRequest } from "@/lib/client";
import {
  formatBucketTick,
  formatBucketTooltip,
  formatDateTime,
  formatDuration,
  formatInterval,
  formatMs,
  formatUptime,
} from "@/lib/format";
import { hasOpenIncident, monitorStatus } from "@/lib/status";
import {
  WINDOW_KEYS,
  type Check,
  type Incident,
  type Monitor,
  type SeriesResponse,
  type Summary,
  type WindowKey,
} from "@/lib/types";
import {
  cardClass,
  dangerButtonClass,
  errorAlertClass,
  secondaryButtonClass,
} from "@/lib/ui";

import {
  AlertTriangleIcon,
  ArrowLeftIcon,
  CheckIcon,
  CodeIcon,
  CopyIcon,
  ExternalLinkIcon,
  PauseIcon,
  PencilIcon,
  PlayIcon,
  TrashIcon,
} from "./icons";
import { CheckNowButton } from "./check-now-button";
import { StatusBadge, StatusDot } from "./status-badge";

type ChartPoint = {
  label: string;
  fullLabel: string;
  // null when a bucket only has failed checks, so the line shows a gap
  // instead of dropping to a misleading 0 ms.
  avg: number | null;
  p95: number | null;
  uptime: number;
  checks: number;
};

type TooltipPayload = {
  payload?: ChartPoint;
};

const windowSubtitles: Record<WindowKey, string> = {
  "24h": "Last 24 hours",
  "7d": "Last 7 days",
  "30d": "Last 30 days",
  "90d": "Last 90 days",
};

function ChartTooltip({
  active,
  payload,
}: {
  active?: boolean;
  payload?: ReadonlyArray<TooltipPayload>;
}) {
  const point = active && payload && payload.length > 0 ? payload[0].payload : undefined;
  if (!point) return null;
  return (
    <div className="rounded-xl bg-zinc-900 px-3.5 py-2.5 text-xs text-zinc-100 shadow-lg">
      <p className="font-medium text-white">{point.fullLabel}</p>
      <dl className="mt-2 space-y-1 tabular-nums">
        <div className="flex justify-between gap-8">
          <dt className="text-zinc-300">Avg</dt>
          <dd>{formatMs(point.avg)}</dd>
        </div>
        <div className="flex justify-between gap-8">
          <dt className="text-zinc-300">P95</dt>
          <dd>{formatMs(point.p95)}</dd>
        </div>
        <div className="flex justify-between gap-8">
          <dt className="text-zinc-300">Uptime</dt>
          <dd>{formatUptime(point.uptime)}</dd>
        </div>
        <div className="flex justify-between gap-8">
          <dt className="text-zinc-300">Checks</dt>
          <dd>{point.checks}</dd>
        </div>
      </dl>
    </div>
  );
}

export function MonitorDetail({
  monitor,
  summary,
  initialSeries,
  checks,
  incidents,
}: {
  monitor: Monitor;
  summary: Summary;
  initialSeries: SeriesResponse;
  checks: Check[];
  incidents: Incident[];
}) {
  const router = useRouter();
  const [windowKey, setWindowKey] = useState<WindowKey>("24h");
  const [displayedWindow, setDisplayedWindow] = useState<WindowKey>("24h");
  const [seriesByWindow, setSeriesByWindow] = useState<
    Partial<Record<WindowKey, SeriesResponse>>
  >({ "24h": initialSeries });
  const [loadingWindow, setLoadingWindow] = useState<WindowKey | null>(null);
  const [chartError, setChartError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyAction, setBusyAction] = useState<"toggle" | "delete" | null>(null);
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [copied, setCopied] = useState(false);
  const requestWindow = useRef<WindowKey | null>(null);

  const latest = checks.length > 0 ? checks[0] : null;
  const openIncident = incidents.find((incident) => incident.resolved_at === null) ?? null;
  const status = monitorStatus(monitor, latest, hasOpenIncident(incidents));
  const stats = summary.windows[windowKey] ?? {
    checks: 0,
    uptime_pct: 0,
    avg_response_ms: 0,
    p50_response_ms: 0,
    p95_response_ms: 0,
  };
  const series = seriesByWindow[displayedWindow];
  const chartLoading = loadingWindow !== null;

  const chartData = useMemo<ChartPoint[]>(() => {
    return (series?.buckets ?? []).map((bucket) => {
      const noSuccessfulChecks =
        bucket.checks > 0 && bucket.avg_response_ms === 0 && bucket.p95_response_ms === 0;
      return {
        label: formatBucketTick(bucket.bucket_start, displayedWindow),
        fullLabel: formatBucketTooltip(bucket.bucket_start),
        avg: noSuccessfulChecks ? null : Math.round(bucket.avg_response_ms * 10) / 10,
        p95: noSuccessfulChecks ? null : Math.round(bucket.p95_response_ms * 10) / 10,
        uptime: bucket.uptime_pct,
        checks: bucket.checks,
      };
    });
  }, [series, displayedWindow]);

  async function selectWindow(next: WindowKey) {
    setWindowKey(next);
    setChartError(null);
    if (seriesByWindow[next]) {
      requestWindow.current = null;
      setLoadingWindow(null);
      setDisplayedWindow(next);
      return;
    }
    requestWindow.current = next;
    setLoadingWindow(next);
    try {
      const data = await apiRequest<SeriesResponse>(
        `/api/monitors/${monitor.id}/series?window=${next}`,
      );
      setSeriesByWindow((prev) => ({ ...prev, [next]: data }));
      if (requestWindow.current === next) {
        setDisplayedWindow(next);
      }
    } catch (err) {
      if (requestWindow.current === next) {
        setChartError(err instanceof Error ? err.message : "Could not load series.");
      }
    } finally {
      if (requestWindow.current === next) {
        setLoadingWindow(null);
      }
    }
  }

  async function copyPublicLink() {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/m/${monitor.slug}`);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setActionError("Could not copy the public link. Copy it from the address bar instead.");
    }
  }

  async function toggleActive() {
    setActionError(null);
    setBusyAction("toggle");
    try {
      await apiRequest<Monitor>(`/api/monitors/${monitor.id}`, {
        method: "PATCH",
        body: { is_active: !monitor.is_active },
      });
      router.refresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not update monitor.");
    } finally {
      setBusyAction(null);
    }
  }

  async function deleteMonitor() {
    setActionError(null);
    setBusyAction("delete");
    try {
      await apiRequest<void>(`/api/monitors/${monitor.id}`, { method: "DELETE" });
      router.push("/");
      router.refresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not delete monitor.");
      setBusyAction(null);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <Link
          href="/"
          className="inline-flex items-center gap-1 rounded-sm text-xs font-medium text-zinc-500 transition hover:text-zinc-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
        >
          <ArrowLeftIcon className="size-3.5" />
          All monitors
        </Link>

        <div className="mt-3 flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2.5">
              <StatusDot status={status} pulse={status === "up"} />
              <h1 className="truncate text-2xl font-semibold tracking-tight text-zinc-950">
                {monitor.name}
              </h1>
              <StatusBadge status={status} />
            </div>
            <a
              href={monitor.url}
              target="_blank"
              rel="noreferrer"
              className="mt-1.5 inline-flex max-w-full items-center gap-1.5 rounded-sm text-sm text-zinc-500 transition hover:text-zinc-900 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
            >
              <span className="truncate">{monitor.url}</span>
              <ExternalLinkIcon className="size-3.5 shrink-0" />
            </a>
            <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-zinc-500">
              <span>Checked every {formatInterval(monitor.interval_seconds)}</span>
              <span>Timeout {monitor.timeout_ms / 1000}s</span>
              <span>
                Last check {latest ? formatDateTime(latest.checked_at) : "never"}
              </span>
              <span className="inline-flex items-center gap-1.5">
                <Link
                  href={`/m/${monitor.slug}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 rounded-sm font-medium text-zinc-600 underline-offset-4 transition hover:text-zinc-900 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
                >
                  Public page
                  <ExternalLinkIcon className="size-3" />
                </Link>
                <button
                  type="button"
                  onClick={copyPublicLink}
                  aria-label={copied ? "Public link copied" : "Copy public link"}
                  className="inline-flex size-6 items-center justify-center rounded-md text-zinc-500 transition hover:bg-zinc-100 hover:text-zinc-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-zinc-900"
                >
                  {copied ? (
                    <CheckIcon className="size-3.5 text-emerald-600" />
                  ) : (
                    <CopyIcon className="size-3.5" />
                  )}
                </button>
              </span>
              <a
                href={`/api/public/monitors/${monitor.slug}`}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 rounded-sm font-medium text-zinc-500 underline-offset-4 transition hover:text-zinc-900 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
              >
                <CodeIcon className="size-3.5" />
                JSON
              </a>
            </div>
          </div>

          {confirmingDelete ? (
            <div
              role="group"
              aria-label="Confirm monitor deletion"
              className="flex flex-wrap items-center gap-2 rounded-xl bg-rose-50 p-2 ring-1 ring-rose-200"
            >
              <span className="px-1.5 text-xs font-medium text-rose-800">
                Delete “{monitor.name}” and its history?
              </span>
              <button
                type="button"
                onClick={deleteMonitor}
                disabled={busyAction !== null}
                className={dangerButtonClass}
              >
                <TrashIcon />
                {busyAction === "delete" ? "Deleting…" : "Delete"}
              </button>
              <button
                type="button"
                onClick={() => setConfirmingDelete(false)}
                disabled={busyAction !== null}
                className={secondaryButtonClass}
              >
                Cancel
              </button>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              <CheckNowButton
                monitorId={monitor.id}
                lastCheckedAt={monitor.last_checked_at}
                disabled={!monitor.is_active}
              />
              <Link
                href={`/monitors/${monitor.id}/edit`}
                className={secondaryButtonClass}
              >
                <PencilIcon />
                Edit
              </Link>
              <button
                type="button"
                onClick={toggleActive}
                disabled={busyAction !== null}
                className={secondaryButtonClass}
              >
                {monitor.is_active ? <PauseIcon /> : <PlayIcon />}
                {busyAction === "toggle"
                  ? "Saving…"
                  : monitor.is_active
                    ? "Pause"
                    : "Resume"}
              </button>
              <button
                type="button"
                onClick={() => setConfirmingDelete(true)}
                disabled={busyAction !== null}
                className={dangerButtonClass}
              >
                <TrashIcon />
                Delete
              </button>
            </div>
          )}
        </div>
      </div>

      {actionError ? (
        <p role="alert" className={errorAlertClass}>
          {actionError}
        </p>
      ) : null}

      {openIncident ? (
        <div className="flex items-start gap-3 rounded-2xl bg-rose-50 p-4 ring-1 ring-rose-200">
          <AlertTriangleIcon className="mt-0.5 size-5 shrink-0 text-rose-600" />
          <div className="min-w-0">
            <p className="flex items-center gap-2 text-sm font-medium text-rose-900">
              <span className="size-2 shrink-0 rounded-full bg-rose-500 motion-safe:animate-pulse" />
              Ongoing incident
            </p>
            <p className="mt-0.5 text-sm text-rose-800">{openIncident.summary}</p>
            <p className="mt-1 text-xs text-rose-700">
              Started {formatDateTime(openIncident.started_at)} ·{" "}
              <span suppressHydrationWarning>
                {formatDuration(openIncident.started_at)}
              </span>{" "}
              so far
            </p>
          </div>
        </div>
      ) : null}

      {monitor.is_active ? null : (
        <div className="flex items-start gap-3 rounded-2xl bg-zinc-100 p-4 text-sm text-zinc-600 ring-1 ring-zinc-200">
          <PauseIcon className="mt-0.5 size-5 shrink-0 text-zinc-500" />
          <p>Probing is paused. Resume the monitor to collect new checks.</p>
        </div>
      )}

      <section className={cardClass}>
        <div className="flex flex-wrap items-start justify-between gap-3 border-b border-zinc-100 px-5 py-4">
          <div>
            <h2 className="text-sm font-semibold text-zinc-900">Performance</h2>
            <p className="mt-0.5 text-xs text-zinc-500">
              Uptime and response latency · {windowSubtitles[windowKey].toLowerCase()}
            </p>
          </div>
          <div
            role="group"
            aria-label="Time window"
            className="inline-flex rounded-lg bg-zinc-100 p-0.5"
          >
            {WINDOW_KEYS.map((key) => {
              const active = key === windowKey;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => selectWindow(key)}
                  aria-pressed={active}
                  className={`rounded-md px-2.5 py-1 text-xs font-medium transition focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-zinc-900 ${
                    active
                      ? "bg-white text-zinc-900 shadow-xs ring-1 ring-zinc-200"
                      : "text-zinc-600 hover:text-zinc-900"
                  }`}
                >
                  {key}
                </button>
              );
            })}
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 p-5 sm:grid-cols-4">
          <div className="rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-100">
            <p className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
              Uptime
            </p>
            <p className="mt-1.5 text-xl font-semibold tracking-tight tabular-nums text-zinc-950">
              {stats.checks === 0 ? "—" : formatUptime(stats.uptime_pct)}
            </p>
            <p className="mt-0.5 text-[11px] text-zinc-500">
              {stats.checks} {stats.checks === 1 ? "check" : "checks"}
            </p>
          </div>
          <div className="rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-100">
            <p className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
              Avg response
            </p>
            <p className="mt-1.5 text-xl font-semibold tracking-tight tabular-nums text-zinc-950">
              {stats.checks === 0 ? "—" : formatMs(stats.avg_response_ms)}
            </p>
            <p className="mt-0.5 text-[11px] text-zinc-500">Successful checks</p>
          </div>
          <div className="rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-100">
            <p className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
              P95 response
            </p>
            <p className="mt-1.5 text-xl font-semibold tracking-tight tabular-nums text-zinc-950">
              {stats.checks === 0 ? "—" : formatMs(stats.p95_response_ms)}
            </p>
            <p className="mt-0.5 text-[11px] text-zinc-500">
              P50 {stats.checks === 0 ? "—" : formatMs(stats.p50_response_ms)}
            </p>
          </div>
          <div className="rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-100">
            <p className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
              Checks
            </p>
            <p className="mt-1.5 text-xl font-semibold tracking-tight tabular-nums text-zinc-950">
              {stats.checks}
            </p>
            <p className="mt-0.5 text-[11px] text-zinc-500">{windowSubtitles[windowKey]}</p>
          </div>
        </div>

        <div className="px-5 pb-5">
          <div className="mb-3 flex items-center gap-4 text-xs text-zinc-500">
            <span className="inline-flex items-center gap-1.5">
              <span className="h-0.5 w-4 rounded-full bg-emerald-600" />
              Avg response
            </span>
            <span className="inline-flex items-center gap-1.5">
              <svg width="16" height="2" viewBox="0 0 16 2" aria-hidden="true">
                <line
                  x1="0"
                  y1="1"
                  x2="16"
                  y2="1"
                  stroke="#a1a1aa"
                  strokeWidth="1.5"
                  strokeDasharray="3 3"
                />
              </svg>
              P95 response
            </span>
          </div>

          {chartError ? (
            <p role="alert" className={`mb-3 ${errorAlertClass}`}>
              {chartError}
            </p>
          ) : null}

          {!series ? (
            <div className="flex h-72 items-center justify-center rounded-xl bg-zinc-50 text-sm text-zinc-500 ring-1 ring-zinc-100">
              Loading response time…
            </div>
          ) : chartData.length === 0 && !chartLoading ? (
            <div className="flex h-72 flex-col items-center justify-center rounded-xl bg-zinc-50 text-center ring-1 ring-zinc-100">
              <p className="text-sm font-medium text-zinc-700">No checks in this window</p>
              <p className="mt-1 text-xs text-zinc-500">
                {monitor.is_active
                  ? "Data will appear here as soon as the prober records results."
                  : "Probing is paused. Resume the monitor to collect results."}
              </p>
            </div>
          ) : chartData.length === 0 && chartLoading ? (
            <div className="flex h-72 items-center justify-center rounded-xl bg-zinc-50 text-sm text-zinc-500 ring-1 ring-zinc-100">
              Loading {loadingWindow}…
            </div>
          ) : (
            <div className="relative" aria-busy={chartLoading}>
              {chartLoading ? (
                <div className="absolute inset-0 z-10 flex items-center justify-center">
                  <span className="rounded-full bg-white/95 px-3 py-1 text-xs font-medium text-zinc-600 shadow-xs ring-1 ring-zinc-200">
                    Loading {loadingWindow}…
                  </span>
                </div>
              ) : null}
              <div
                className={`h-72 w-full transition-opacity duration-200 motion-reduce:transition-none ${
                  chartLoading ? "pointer-events-none opacity-40" : "opacity-100"
                }`}
              >
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart data={chartData} margin={{ top: 8, right: 12, bottom: 0, left: -8 }}>
                    <CartesianGrid stroke="#f4f4f5" vertical={false} />
                    <XAxis
                      dataKey="label"
                      tickLine={false}
                      axisLine={false}
                      minTickGap={48}
                      tick={{ fill: "#71717a", fontSize: 11 }}
                      dy={8}
                    />
                    <YAxis
                      tickLine={false}
                      axisLine={false}
                      width={58}
                      tick={{ fill: "#71717a", fontSize: 11 }}
                      tickFormatter={(value: number) => `${Math.round(value)} ms`}
                    />
                    <Tooltip
                      content={<ChartTooltip />}
                      cursor={{ stroke: "#d4d4d8", strokeWidth: 1 }}
                    />
                    <Line
                      type="monotone"
                      dataKey="p95"
                      stroke="#a1a1aa"
                      strokeWidth={1.5}
                      strokeDasharray="4 4"
                      dot={false}
                      activeDot={{ r: 3 }}
                      connectNulls={false}
                      isAnimationActive={false}
                    />
                    <Line
                      type="monotone"
                      dataKey="avg"
                      stroke="#059669"
                      strokeWidth={2}
                      dot={false}
                      activeDot={{ r: 4 }}
                      connectNulls={false}
                      isAnimationActive={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </div>
          )}
        </div>
      </section>

      <div className="grid items-start gap-6 lg:grid-cols-5">
        <section className={`${cardClass} lg:col-span-3`}>
          <div className="flex items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
            <div>
              <h2 className="text-sm font-semibold text-zinc-900">Recent checks</h2>
              <p className="mt-0.5 text-xs text-zinc-500">Latest probe results, newest first.</p>
            </div>
            <span className="text-xs tabular-nums text-zinc-500">
              Latest {checks.length}
            </span>
          </div>
          {checks.length === 0 ? (
            <div className="px-5 py-12 text-center">
              <p className="text-sm font-medium text-zinc-700">No checks recorded yet</p>
              <p className="mt-1 text-xs text-zinc-500">
                {monitor.is_active
                  ? "The prober will run the first check on the next scheduler tick."
                  : "Probing is paused for this monitor."}
              </p>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-zinc-100 text-[11px] uppercase tracking-wider text-zinc-500">
                    <th className="px-5 py-2.5 font-medium">Time (UTC)</th>
                    <th className="px-3 py-2.5 font-medium">Result</th>
                    <th className="px-3 py-2.5 font-medium">Code</th>
                    <th className="px-3 py-2.5 text-right font-medium">Latency</th>
                    <th className="px-5 py-2.5 font-medium">Error</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-zinc-100">
                  {checks.map((check) => (
                    <tr key={check.id} className="transition hover:bg-zinc-50/70">
                      <td className="whitespace-nowrap px-5 py-2.5 text-xs tabular-nums text-zinc-600">
                        {formatDateTime(check.checked_at)}
                      </td>
                      <td className="px-3 py-2.5">
                        <StatusBadge
                          status={check.is_up ? "up" : "down"}
                          label={check.is_up ? "Up" : "Down"}
                        />
                      </td>
                      <td className="px-3 py-2.5 text-xs tabular-nums text-zinc-700">
                        {check.status_code ?? "—"}
                      </td>
                      <td className="px-3 py-2.5 text-right text-xs tabular-nums text-zinc-700">
                        {formatMs(check.response_time_ms)}
                      </td>
                      <td
                        className="max-w-52 truncate px-5 py-2.5 text-xs text-zinc-500"
                        title={check.error || undefined}
                      >
                        {check.error || "—"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>

        <section className={`${cardClass} lg:col-span-2`}>
          <div className="flex items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
            <div>
              <h2 className="text-sm font-semibold text-zinc-900">Incidents</h2>
              <p className="mt-0.5 text-xs text-zinc-500">Downtime timeline, newest first.</p>
            </div>
            <span className="text-xs tabular-nums text-zinc-500">{incidents.length}</span>
          </div>
          {incidents.length === 0 ? (
            <div className="px-5 py-12 text-center">
              <p className="text-sm font-medium text-zinc-700">No incidents recorded</p>
              <p className="mt-1 text-xs text-zinc-500">
                Incidents open after repeated failed checks and resolve after
                successful ones.
              </p>
            </div>
          ) : (
            <ul className="divide-y divide-zinc-100">
              {incidents.map((incident) => {
                const ongoing = incident.resolved_at === null;
                return (
                  <li key={incident.id} className="px-5 py-4">
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex min-w-0 items-start gap-2.5">
                        <span
                          className={`mt-1.5 size-2 shrink-0 rounded-full ${
                            ongoing ? "bg-rose-500" : "bg-zinc-300"
                          }`}
                        />
                        <p className="min-w-0 text-sm font-medium text-zinc-900">
                          {incident.summary}
                        </p>
                      </div>
                      <StatusBadge
                        status={ongoing ? "down" : "paused"}
                        label={ongoing ? "Ongoing" : "Resolved"}
                      />
                    </div>
                    <p className="mt-1.5 pl-[18px] text-xs text-zinc-500">
                      {formatDateTime(incident.started_at)}
                      {incident.resolved_at
                        ? ` → ${formatDateTime(incident.resolved_at)}`
                        : ""}
                      {" · "}
                      <span suppressHydrationWarning>
                        {formatDuration(incident.started_at, incident.resolved_at)}
                      </span>
                    </p>
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}
