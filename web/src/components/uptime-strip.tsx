import { formatDateTime, formatMs } from "@/lib/format";
import type { Check } from "@/lib/types";

const MAX_BARS = 60;

/** Chronological strip of recent checks: oldest on the left, newest right. */
export function UptimeStrip({ checks }: { checks: Check[] }) {
  const recent = checks.slice(0, MAX_BARS).reverse();

  if (recent.length === 0) {
    return (
      <div className="flex h-8 items-center justify-center rounded-md bg-zinc-50 text-[11px] text-zinc-400 ring-1 ring-zinc-100">
        No checks recorded yet
      </div>
    );
  }

  const upCount = recent.filter((check) => check.is_up).length;

  return (
    <div>
      <div
        role="img"
        aria-label={`${recent.length} most recent checks, ${upCount} successful`}
        className="flex h-8 items-stretch gap-0.5"
      >
        {recent.map((check) => {
          const detail = check.is_up
            ? `Up${check.status_code ? ` · ${check.status_code}` : ""} · ${formatMs(check.response_time_ms)}`
            : `Failed${check.status_code ? ` · ${check.status_code}` : ""}${check.error ? ` · ${check.error}` : ""}`;
          return (
            <span
              key={check.id}
              title={`${formatDateTime(check.checked_at)} · ${detail}`}
              className={`min-w-0.5 flex-1 rounded-[2px] ${
                check.is_up
                  ? "bg-emerald-500/80 hover:bg-emerald-600"
                  : "bg-rose-500/85 hover:bg-rose-600"
              }`}
            />
          );
        })}
      </div>
      <div className="mt-1.5 flex items-center justify-between text-[10px] font-medium uppercase tracking-wider text-zinc-400">
        <span>Older</span>
        <span>
          {recent.length} {recent.length === 1 ? "check" : "checks"} · newest right
        </span>
      </div>
    </div>
  );
}
