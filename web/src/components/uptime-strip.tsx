"use client";

import { useRef, useState, type KeyboardEvent } from "react";

import { formatDateTime, formatMs } from "@/lib/format";
import type { Check } from "@/lib/types";

const MAX_BARS = 60;

function checkDetail(check: Check): string {
  return check.is_up
    ? `Up${check.status_code ? ` · ${check.status_code}` : ""} · ${formatMs(check.response_time_ms)}`
    : `Failed${check.status_code ? ` · ${check.status_code}` : ""}${check.error ? ` · ${check.error}` : ""}`;
}

/** Chronological strip of recent checks: oldest on the left, newest right. */
export function UptimeStrip({ checks }: { checks: Check[] }) {
  const recent = checks.slice(0, MAX_BARS).reverse();
  const [activeIndex, setActiveIndex] = useState(Math.max(0, recent.length - 1));
  const barRefs = useRef<Array<HTMLButtonElement | null>>([]);

  if (recent.length === 0) {
    return (
      <div className="flex h-8 items-center justify-center rounded-md bg-zinc-50 text-[11px] text-zinc-500 ring-1 ring-zinc-100">
        No checks recorded yet
      </div>
    );
  }

  const upCount = recent.filter((check) => check.is_up).length;
  const clampedIndex = Math.min(activeIndex, recent.length - 1);
  const activeCheck = recent[clampedIndex];

  function focusBar(index: number) {
    const next = Math.max(0, Math.min(recent.length - 1, index));
    setActiveIndex(next);
    barRefs.current[next]?.focus();
  }

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    switch (event.key) {
      case "ArrowLeft":
        event.preventDefault();
        focusBar(index - 1);
        break;
      case "ArrowRight":
        event.preventDefault();
        focusBar(index + 1);
        break;
      case "Home":
        event.preventDefault();
        focusBar(0);
        break;
      case "End":
        event.preventDefault();
        focusBar(recent.length - 1);
        break;
    }
  }

  return (
    <div>
      <div
        role="group"
        aria-label={`${recent.length} most recent checks, ${upCount} successful. Use arrow keys to inspect each check.`}
        className="flex h-8 items-stretch gap-0.5"
      >
        {recent.map((check, index) => {
          const label = `${formatDateTime(check.checked_at)} · ${checkDetail(check)}`;
          return (
            <button
              key={check.id}
              ref={(element) => {
                barRefs.current[index] = element;
              }}
              type="button"
              tabIndex={index === clampedIndex ? 0 : -1}
              aria-label={label}
              onFocus={() => setActiveIndex(index)}
              onMouseEnter={() => setActiveIndex(index)}
              onKeyDown={(event) => handleKeyDown(event, index)}
              className={`min-w-0.5 flex-1 cursor-default rounded-[2px] transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-zinc-900 motion-reduce:transition-none ${
                check.is_up
                  ? "bg-emerald-500/80 hover:bg-emerald-600"
                  : "bg-rose-500/85 hover:bg-rose-600"
              }`}
            />
          );
        })}
      </div>
      <div className="mt-1.5 flex items-center justify-between gap-3 text-[10px] font-medium uppercase tracking-wider text-zinc-600">
        <span>Older</span>
        <span>
          {recent.length} {recent.length === 1 ? "check" : "checks"} · newest right
        </span>
      </div>
      <p
        className="mt-1 min-h-4 truncate text-[11px] tabular-nums text-zinc-600"
        aria-live="polite"
      >
        {formatDateTime(activeCheck.checked_at)} · {checkDetail(activeCheck)}
      </p>
    </div>
  );
}
