"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";

import { apiRequest } from "@/lib/client";
import { secondaryButtonClass } from "@/lib/ui";

import { RefreshIcon } from "./icons";

const POLL_INTERVAL_MS = 1000;
const POLL_TIMEOUT_MS = 10000;

type CheckNowButtonProps = {
  monitorId: string;
  lastCheckedAt: string | null;
  disabled?: boolean;
  compact?: boolean;
};

/**
 * Queues an immediate probe and briefly polls the server-rendered page until
 * the monitor's last_checked_at changes (or the wait times out). Used on the
 * dashboard and monitor detail page so a manual check appears without waiting
 * for the background refresh interval.
 */
export function CheckNowButton({
  monitorId,
  lastCheckedAt,
  disabled = false,
  compact = false,
}: CheckNowButtonProps) {
  const router = useRouter();
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const baseline = useRef(lastCheckedAt);
  const timer = useRef<number | null>(null);

  function stopPolling() {
    if (timer.current !== null) {
      window.clearTimeout(timer.current);
      timer.current = null;
    }
  }

  useEffect(() => stopPolling, []);

  useEffect(() => {
    if (!checking) return;
    if (lastCheckedAt !== baseline.current) {
      stopPolling();
      setChecking(false);
    }
  }, [checking, lastCheckedAt]);

  async function checkNow() {
    setError(null);
    setChecking(true);
    baseline.current = lastCheckedAt;

    try {
      await apiRequest<{ status: string }>(`/api/monitors/${monitorId}/check`, {
        method: "POST",
      });
    } catch (err) {
      setChecking(false);
      setError(err instanceof Error ? err.message : "Could not start a check.");
      return;
    }

    router.refresh();
    const deadline = Date.now() + POLL_TIMEOUT_MS;
    const tick = () => {
      if (Date.now() >= deadline) {
        stopPolling();
        setChecking(false);
        setError("The check is still running. It will appear on the next refresh.");
        return;
      }
      router.refresh();
      timer.current = window.setTimeout(tick, POLL_INTERVAL_MS);
    };
    timer.current = window.setTimeout(tick, POLL_INTERVAL_MS);
  }

  const buttonClass = compact
    ? "relative z-10 inline-flex items-center gap-1 rounded-md bg-white px-2 py-1 text-[11px] font-medium text-zinc-600 shadow-xs ring-1 ring-zinc-200 transition hover:bg-zinc-50 hover:text-zinc-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-zinc-900 disabled:cursor-not-allowed disabled:opacity-50"
    : secondaryButtonClass;

  return (
    <span className="relative z-10 inline-flex flex-wrap items-center gap-2">
      <button
        type="button"
        onClick={checkNow}
        disabled={disabled || checking}
        aria-busy={checking}
        title={disabled ? "Resume the monitor to run a check" : undefined}
        className={buttonClass}
      >
        <RefreshIcon
          className={`${compact ? "size-3" : "size-3.5"} ${
            checking ? "motion-safe:animate-spin" : ""
          }`}
        />
        {checking ? "Checking…" : "Check now"}
      </button>
      {error ? (
        <span role="alert" className="text-xs font-normal text-rose-700">
          {error}
        </span>
      ) : null}
    </span>
  );
}
