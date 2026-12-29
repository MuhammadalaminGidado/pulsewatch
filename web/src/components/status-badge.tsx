import { STATUS_META, type StatusKey } from "@/lib/status";

export function StatusDot({
  status,
  pulse = false,
}: {
  status: StatusKey;
  pulse?: boolean;
}) {
  const meta = STATUS_META[status];
  return (
    <span className="relative flex size-2 shrink-0">
      {pulse ? (
        <span
          className={`absolute inline-flex size-full rounded-full opacity-60 motion-safe:animate-ping ${meta.dot}`}
        />
      ) : null}
      <span className={`relative inline-flex size-2 rounded-full ${meta.dot}`} />
    </span>
  );
}

export function StatusBadge({
  status,
  label,
}: {
  status: StatusKey;
  label?: string;
}) {
  const meta = STATUS_META[status];
  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium ring-1 ${meta.badge}`}
    >
      <span className={`size-1.5 rounded-full ${meta.dot}`} />
      {label ?? meta.label}
    </span>
  );
}
