export type User = {
  id: string;
  email: string;
  created_at: string;
};

export type Monitor = {
  id: string;
  user_id: string;
  name: string;
  slug: string;
  url: string;
  interval_seconds: number;
  timeout_ms: number;
  is_active: boolean;
  last_checked_at: string | null;
  next_check_at: string;
  created_at: string;
  updated_at: string;
};

export type WindowStats = {
  checks: number;
  uptime_pct: number;
  avg_response_ms: number;
  p50_response_ms: number;
  p95_response_ms: number;
};

export type Summary = {
  monitor_id: string;
  windows: Record<string, WindowStats>;
};

/** One dashboard card from GET /api/monitors/overview. */
export type OverviewItem = {
  monitor: Monitor;
  summary_24h: WindowStats;
  latest_check: Check | null;
  open_incident: Incident | null;
};

export type Check = {
  id: number;
  monitor_id: string;
  status_code: number | null;
  response_time_ms: number;
  is_up: boolean;
  error?: string;
  checked_at: string;
};

export type Bucket = {
  bucket_start: string;
  checks: number;
  uptime_pct: number;
  avg_response_ms: number;
  p95_response_ms: number;
};

export type SeriesResponse = {
  monitor_id: string;
  window: string;
  from: string;
  to: string;
  bucket_seconds: number;
  buckets: Bucket[];
};

export type Incident = {
  id: string;
  monitor_id: string;
  started_at: string;
  resolved_at: string | null;
  summary: string;
};

export type StatusPage = {
  id: string;
  user_id: string;
  name: string;
  slug: string;
  monitor_ids: string[];
  created_at: string;
  updated_at: string;
};

export type PublicLastCheck = {
  is_up: boolean;
  status_code: number | null;
  response_time_ms: number;
  error?: string;
  checked_at: string;
};

/** Precomputed snapshot served by /api/public/monitors/{slug}. */
export type PublicMonitorSnapshot = {
  monitor_id: string;
  name: string;
  slug: string;
  url: string;
  interval_seconds: number;
  is_active: boolean;
  status: string;
  last_check: PublicLastCheck | null;
  summary: Summary;
  checks: Check[];
  incidents: Incident[];
  refreshed_at: string;
};

/** Precomputed snapshot served by /api/public/status/{slug}. */
export type PublicStatusPageSnapshot = {
  page_id: string;
  name: string;
  slug: string;
  overall_status: string;
  monitors: PublicMonitorSnapshot[];
  refreshed_at: string;
};

export type WindowKey = "24h" | "7d" | "30d" | "90d";

export const WINDOW_KEYS: WindowKey[] = ["24h", "7d", "30d", "90d"];
