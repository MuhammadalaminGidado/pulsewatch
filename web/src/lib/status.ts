import type { Check, Incident, Monitor } from "./types";

export type StatusKey = "up" | "degraded" | "down" | "paused" | "pending";

export const STATUS_META: Record<
  StatusKey,
  { label: string; dot: string; badge: string; text: string }
> = {
  up: {
    label: "Up",
    dot: "bg-emerald-500",
    badge: "bg-emerald-50 text-emerald-700 ring-emerald-600/20",
    text: "text-emerald-700",
  },
  degraded: {
    label: "Degraded",
    dot: "bg-amber-500",
    badge: "bg-amber-50 text-amber-800 ring-amber-600/20",
    text: "text-amber-700",
  },
  down: {
    label: "Down",
    dot: "bg-rose-500",
    badge: "bg-rose-50 text-rose-700 ring-rose-600/20",
    text: "text-rose-700",
  },
  paused: {
    label: "Paused",
    dot: "bg-zinc-400",
    badge: "bg-zinc-100 text-zinc-600 ring-zinc-500/20",
    text: "text-zinc-600",
  },
  pending: {
    label: "Pending",
    dot: "bg-sky-500",
    badge: "bg-sky-50 text-sky-700 ring-sky-600/20",
    text: "text-sky-700",
  },
};

/**
 * Mirrors the snapshot status derivation used by the public API:
 * paused > pending > open incident (down) > failing check (degraded) > up.
 */
export function monitorStatus(
  monitor: Monitor,
  latestCheck: Check | null,
  hasOpenIncident: boolean,
): StatusKey {
  if (!monitor.is_active) return "paused";
  if (!latestCheck) return "pending";
  if (hasOpenIncident) return "down";
  if (!latestCheck.is_up) return "degraded";
  return "up";
}

export function hasOpenIncident(incidents: Incident[]): boolean {
  return incidents.some((incident) => incident.resolved_at === null);
}
