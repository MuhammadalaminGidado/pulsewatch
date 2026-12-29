import { formatDateTime, formatDuration } from "@/lib/format";
import type { Incident } from "@/lib/types";

import { AlertTriangleIcon, CheckCircleIcon } from "./icons";

export type IncidentEntry = {
  incident: Incident;
  monitorName?: string;
};

/** Timeline of incidents, open ones highlighted. Works on the server. */
export function IncidentList({ entries }: { entries: IncidentEntry[] }) {
  return (
    <ol className="space-y-3">
      {entries.map(({ incident, monitorName }) => {
        const open = incident.resolved_at === null;
        return (
          <li
            key={incident.id}
            className={`rounded-xl px-4 py-3.5 ring-1 ${
              open
                ? "bg-rose-50/60 ring-rose-200/80"
                : "bg-white ring-zinc-200/80"
            }`}
          >
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span
                className={`inline-flex items-center gap-1.5 text-xs font-semibold ${
                  open ? "text-rose-700" : "text-zinc-600"
                }`}
              >
                {open ? (
                  <AlertTriangleIcon className="size-3.5 motion-safe:animate-pulse" />
                ) : (
                  <CheckCircleIcon className="size-3.5 text-emerald-600" />
                )}
                {open ? "Ongoing" : "Resolved"}
              </span>
              {monitorName ? (
                <span className="truncate text-xs font-medium text-zinc-600">
                  · {monitorName}
                </span>
              ) : null}
              <span className="ml-auto text-xs tabular-nums text-zinc-500">
                {formatDateTime(incident.started_at)}
                {incident.resolved_at
                  ? ` · lasted ${formatDuration(incident.started_at, incident.resolved_at)}`
                  : ` · ongoing for ${formatDuration(incident.started_at)}`}
              </span>
            </div>
            <p className="mt-1.5 text-sm text-zinc-800">{incident.summary}</p>
          </li>
        );
      })}
    </ol>
  );
}
