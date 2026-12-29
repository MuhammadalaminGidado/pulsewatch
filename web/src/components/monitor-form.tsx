"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { apiRequest } from "@/lib/client";
import { formatInterval } from "@/lib/format";
import type { Monitor } from "@/lib/types";
import {
  cardClass,
  errorAlertClass,
  hintClass,
  inputClass,
  labelClass,
  primaryButtonClass,
  secondaryButtonClass,
  selectClass,
} from "@/lib/ui";

import { CheckIcon, LinkIcon, PlusIcon } from "./icons";

const intervalOptions: Array<{ value: number; label: string }> = [
  { value: 30, label: "Every 30 seconds" },
  { value: 60, label: "Every minute" },
  { value: 300, label: "Every 5 minutes" },
  { value: 900, label: "Every 15 minutes" },
  { value: 1800, label: "Every 30 minutes" },
  { value: 3600, label: "Every hour" },
  { value: 21600, label: "Every 6 hours" },
  { value: 86400, label: "Every 24 hours" },
];

const timeoutOptions: Array<{ value: number; label: string }> = [
  { value: 2000, label: "2 seconds" },
  { value: 5000, label: "5 seconds" },
  { value: 10000, label: "10 seconds" },
  { value: 20000, label: "20 seconds" },
  { value: 30000, label: "30 seconds" },
];

function withCurrent(
  options: Array<{ value: number; label: string }>,
  current: number,
  describe: (value: number) => string,
) {
  if (options.some((option) => option.value === current)) return options;
  return [
    ...options,
    { value: current, label: `${describe(current)} (current)` },
  ].sort((a, b) => a.value - b.value);
}

export function MonitorForm({ monitor }: { monitor?: Monitor }) {
  const router = useRouter();
  const isEdit = Boolean(monitor);

  const [name, setName] = useState(monitor?.name ?? "");
  const [url, setUrl] = useState(monitor?.url ?? "");
  const [intervalSeconds, setIntervalSeconds] = useState(
    String(monitor?.interval_seconds ?? 60),
  );
  const [timeoutMs, setTimeoutMs] = useState(String(monitor?.timeout_ms ?? 10000));
  const [isActive, setIsActive] = useState(monitor?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const intervals = withCurrent(intervalOptions, Number(intervalSeconds), (value) =>
    `Every ${formatInterval(value)}`,
  );
  const timeouts = withCurrent(timeoutOptions, Number(timeoutMs), (value) =>
    `${value / 1000} seconds`,
  );

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);

    const payload = {
      name: name.trim(),
      url: url.trim(),
      interval_seconds: Number(intervalSeconds),
      timeout_ms: Number(timeoutMs),
      is_active: isActive,
    };

    try {
      if (isEdit && monitor) {
        await apiRequest<Monitor>(`/api/monitors/${monitor.id}`, {
          method: "PATCH",
          body: payload,
        });
        router.push(`/monitors/${monitor.id}`);
        router.refresh();
      } else {
        const created = await apiRequest<Monitor>("/api/monitors", {
          method: "POST",
          body: payload,
        });
        router.push(`/monitors/${created.id}`);
        router.refresh();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save the monitor.");
      setSubmitting(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} className={`${cardClass} p-6`}>
      <div className="space-y-5">
        {error ? (
          <p role="alert" className={errorAlertClass}>
            {error}
          </p>
        ) : null}

        <div>
          <label htmlFor="monitor-name" className={labelClass}>
            Name
          </label>
          <input
            id="monitor-name"
            name="name"
            type="text"
            required
            maxLength={100}
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="Payments API"
            className={`mt-1.5 ${inputClass}`}
          />
          <p className={hintClass}>Shown on your dashboard and public status pages.</p>
        </div>

        <div>
          <label htmlFor="monitor-url" className={labelClass}>
            URL
          </label>
          <div className="relative mt-1.5">
            <LinkIcon className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-zinc-500" />
            <input
              id="monitor-url"
              name="url"
              type="url"
              required
              value={url}
              onChange={(event) => setUrl(event.target.value)}
              placeholder="https://api.example.com/health"
              className={`${inputClass} pl-9`}
            />
          </div>
          <p className={hintClass}>
            Probes issue a GET request. Any 2xx–3xx response is counted as up.
          </p>
        </div>

        <div className="grid gap-5 sm:grid-cols-2">
          <div>
            <label htmlFor="monitor-interval" className={labelClass}>
              Check interval
            </label>
            <select
              id="monitor-interval"
              name="interval_seconds"
              value={intervalSeconds}
              onChange={(event) => setIntervalSeconds(event.target.value)}
              className={`mt-1.5 ${selectClass}`}
            >
              {intervals.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="monitor-timeout" className={labelClass}>
              Request timeout
            </label>
            <select
              id="monitor-timeout"
              name="timeout_ms"
              value={timeoutMs}
              onChange={(event) => setTimeoutMs(event.target.value)}
              className={`mt-1.5 ${selectClass}`}
            >
              {timeouts.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
        </div>

        {isEdit ? (
          <label className="flex cursor-pointer items-start gap-3 rounded-xl bg-zinc-50 p-4 ring-1 ring-zinc-100 transition focus-within:ring-2 focus-within:ring-emerald-500/40">
            <input
              type="checkbox"
              checked={isActive}
              onChange={(event) => setIsActive(event.target.checked)}
              className="mt-0.5 size-4 accent-emerald-600"
            />
            <span>
              <span className="block text-sm font-medium text-zinc-800">Probing enabled</span>
              <span className="mt-0.5 block text-xs text-zinc-500">
                Pausing stops scheduled checks but keeps your history and incidents.
              </span>
            </span>
          </label>
        ) : null}
      </div>

      <div className="mt-6 flex items-center justify-end gap-2 border-t border-zinc-100 pt-5">
        <Link
          href={isEdit && monitor ? `/monitors/${monitor.id}` : "/"}
          className={secondaryButtonClass}
        >
          Cancel
        </Link>
        <button type="submit" disabled={submitting} className={primaryButtonClass}>
          {isEdit ? <CheckIcon /> : <PlusIcon />}
          {submitting
            ? "Saving…"
            : isEdit
              ? "Save changes"
              : "Create monitor"}
        </button>
      </div>
    </form>
  );
}
