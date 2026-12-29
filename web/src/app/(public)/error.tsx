"use client";

import { useEffect } from "react";

import { primaryButtonClass } from "@/lib/ui";

export default function PublicError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);

  return (
    <div className="mx-auto max-w-md rounded-2xl bg-white p-8 text-center shadow-sm ring-1 ring-zinc-200/80">
      <div className="mx-auto flex size-11 items-center justify-center rounded-full bg-amber-50 ring-1 ring-amber-100">
        <svg
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
          className="size-5 text-amber-600"
        >
          <path
            d="M12 8v5m0 3.5v.01M10.3 3.9 2.6 17.1A2 2 0 0 0 4.3 20h15.4a2 2 0 0 0 1.7-2.9L13.7 3.9a2 2 0 0 0-3.4 0Z"
            stroke="currentColor"
            strokeWidth="1.7"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      </div>
      <h1 className="mt-4 text-lg font-semibold tracking-tight text-zinc-950">
        Status page unavailable
      </h1>
      <p className="mt-1.5 text-sm text-zinc-500">
        We could not load the latest status snapshot. Please try again in a
        moment.
      </p>
      <button type="button" onClick={reset} className={`mt-6 ${primaryButtonClass}`}>
        Try again
      </button>
    </div>
  );
}
