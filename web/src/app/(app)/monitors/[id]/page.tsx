import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { AutoRefresh } from "@/components/auto-refresh";
import { MonitorDetail } from "@/components/monitor-detail";
import { ApiError, apiFetch, rethrowAuth } from "@/lib/api";
import type {
  Check,
  Incident,
  Monitor,
  SeriesResponse,
  Summary,
} from "@/lib/types";

export const metadata: Metadata = { title: "Monitor" };

export default async function MonitorPage({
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

  let summary: Summary;
  let initialSeries: SeriesResponse;
  let checks: Check[];
  let incidents: Incident[];
  try {
    [summary, initialSeries, checks, incidents] = await Promise.all([
      apiFetch<Summary>(`/api/monitors/${id}/summary`),
      apiFetch<SeriesResponse>(`/api/monitors/${id}/series?window=24h`),
      apiFetch<Check[]>(`/api/monitors/${id}/checks?limit=12`),
      apiFetch<Incident[]>(`/api/monitors/${id}/incidents?limit=25`),
    ]);
  } catch (err) {
    rethrowAuth(err);
  }

  return (
    <>
      <MonitorDetail
        monitor={monitor}
        summary={summary}
        initialSeries={initialSeries}
        checks={checks ?? []}
        incidents={incidents ?? []}
      />
      <AutoRefresh />
    </>
  );
}
