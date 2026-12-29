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

/** Narrows a status string from a public snapshot to a known status key. */
export function asStatusKey(value: string): StatusKey {
  switch (value) {
    case "up":
    case "degraded":
    case "down":
    case "paused":
    case "pending":
      return value;
    default:
      return "pending";
  }
}

/** Headline + supporting copy for an aggregate status page. */
export function overallStatusCopy(status: StatusKey): {
  headline: string;
  description: string;
} {
  switch (status) {
    case "up":
      return {
        headline: "All systems operational",
        description: "Every service on this page is responding normally.",
      };
    case "degraded":
      return {
        headline: "Some systems are experiencing issues",
        description: "At least one service is failing checks or running slowly.",
      };
    case "down":
      return {
        headline: "Active incident in progress",
        description: "One or more services are down. Updates appear as checks complete.",
      };
    case "paused":
      return {
        headline: "Monitoring paused",
        description: "Checks are paused for every service on this page.",
      };
    case "pending":
      return {
        headline: "Awaiting first results",
        description: "This page has no checks yet or monitors were just added.",
      };
  }
}

/** Headline + supporting copy for a single public monitor view. */
export function monitorStatusCopy(status: StatusKey): {
  headline: string;
  description: string;
} {
  switch (status) {
    case "up":
      return {
        headline: "Operational",
        description: "The endpoint is responding normally.",
      };
    case "degraded":
      return {
        headline: "Degraded performance",
        description: "Recent checks are failing, but no incident is open yet.",
      };
    case "down":
      return {
        headline: "Service outage",
        description: "An incident is open while the endpoint is failing checks.",
      };
    case "paused":
      return {
        headline: "Monitoring paused",
        description: "Checks are paused for this monitor.",
      };
    case "pending":
      return {
        headline: "Awaiting first check",
        description: "This monitor has not recorded a check yet.",
      };
  }
}
