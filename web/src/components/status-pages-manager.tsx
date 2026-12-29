"use client";

import { useMemo, useState, type FormEvent } from "react";
import Link from "next/link";

import { apiRequest } from "@/lib/client";
import { hostname } from "@/lib/format";
import type { Monitor, StatusPage } from "@/lib/types";
import {
  cardClass,
  dangerButtonClass,
  errorAlertClass,
  inputClass,
  labelClass,
  primaryButtonClass,
  secondaryButtonClass,
  selectClass,
} from "@/lib/ui";

import {
  CheckIcon,
  CodeIcon,
  CopyIcon,
  ExternalLinkIcon,
  PencilIcon,
  PlusIcon,
  TrashIcon,
  XIcon,
} from "./icons";

export function StatusPagesManager({
  initialPages,
  monitors,
}: {
  initialPages: StatusPage[];
  monitors: Monitor[];
}) {
  const [pages, setPages] = useState<StatusPage[]>(initialPages);
  const [name, setName] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [createError, setCreateError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const [actionError, setActionError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [addSelection, setAddSelection] = useState<Record<string, string>>({});
  const [confirmingDeleteId, setConfirmingDeleteId] = useState<string | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const monitorsById = useMemo(
    () => new Map(monitors.map((monitor) => [monitor.id, monitor])),
    [monitors],
  );

  function toggleSelected(id: string) {
    setSelected((current) =>
      current.includes(id)
        ? current.filter((value) => value !== id)
        : [...current, id],
    );
  }

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setCreateError(null);
    if (!name.trim()) {
      setCreateError("Give the status page a name.");
      return;
    }
    setCreating(true);
    try {
      const page = await apiRequest<StatusPage>("/api/status-pages", {
        method: "POST",
        body: { name: name.trim(), monitor_ids: selected },
      });
      setPages((current) => [page, ...current]);
      setName("");
      setSelected([]);
    } catch (err) {
      setCreateError(err instanceof Error ? err.message : "Could not create the status page.");
    } finally {
      setCreating(false);
    }
  }

  async function handleRename(pageId: string) {
    const nextName = renameValue.trim();
    if (!nextName) {
      setActionError("Name cannot be empty.");
      return;
    }
    setActionError(null);
    setBusy(`rename:${pageId}`);
    try {
      const updated = await apiRequest<StatusPage>(`/api/status-pages/${pageId}`, {
        method: "PATCH",
        body: { name: nextName },
      });
      setPages((current) => current.map((page) => (page.id === pageId ? updated : page)));
      setRenamingId(null);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not rename the status page.");
    } finally {
      setBusy(null);
    }
  }

  async function handleDelete(page: StatusPage) {
    setActionError(null);
    setBusy(`delete:${page.id}`);
    try {
      await apiRequest<void>(`/api/status-pages/${page.id}`, { method: "DELETE" });
      setPages((current) => current.filter((item) => item.id !== page.id));
      setConfirmingDeleteId(null);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not delete the status page.");
    } finally {
      setBusy(null);
    }
  }

  async function copyPageLink(page: StatusPage) {
    try {
      await navigator.clipboard.writeText(
        `${window.location.origin}/status/${page.slug}`,
      );
      setCopiedId(page.id);
      window.setTimeout(() => {
        setCopiedId((current) => (current === page.id ? null : current));
      }, 2000);
    } catch {
      setActionError("Could not copy the public link. Copy it from the address bar instead.");
    }
  }

  async function handleAddMonitor(pageId: string) {
    const monitorId = addSelection[pageId];
    if (!monitorId) return;
    setActionError(null);
    setBusy(`add:${pageId}`);
    try {
      const updated = await apiRequest<StatusPage>(`/api/status-pages/${pageId}/monitors`, {
        method: "POST",
        body: { monitor_id: monitorId },
      });
      setPages((current) => current.map((page) => (page.id === pageId ? updated : page)));
      setAddSelection((current) => ({ ...current, [pageId]: "" }));
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not add the monitor.");
    } finally {
      setBusy(null);
    }
  }

  async function handleRemoveMonitor(pageId: string, monitorId: string) {
    setActionError(null);
    setBusy(`remove:${pageId}:${monitorId}`);
    try {
      await apiRequest<void>(`/api/status-pages/${pageId}/monitors/${monitorId}`, {
        method: "DELETE",
      });
      setPages((current) =>
        current.map((page) =>
          page.id === pageId
            ? { ...page, monitor_ids: page.monitor_ids.filter((id) => id !== monitorId) }
            : page,
        ),
      );
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Could not remove the monitor.");
    } finally {
      setBusy(null);
    }
  }

  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight text-zinc-950">Status pages</h1>
        <p className="mt-1 max-w-2xl text-sm text-zinc-500">
          Group monitors into a shareable page. The overall status is the worst
          member status, and each page serves a cached public JSON snapshot.
        </p>
      </div>

      <section className={`${cardClass} p-6`}>
        <h2 className="text-sm font-semibold text-zinc-900">Create a status page</h2>
        <p className="mt-0.5 text-xs text-zinc-500">
          You can add or remove monitors later.
        </p>

        {monitors.length === 0 ? (
          <div className="mt-5 rounded-xl bg-zinc-50 p-4 text-sm text-zinc-600 ring-1 ring-zinc-100">
            You have no monitors yet.{" "}
            <Link
              href="/monitors/new"
              className="rounded-sm font-medium text-zinc-900 underline-offset-4 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
            >
              Create a monitor
            </Link>{" "}
            first, then come back to publish a status page.
          </div>
        ) : (
          <form onSubmit={handleCreate} className="mt-5 space-y-5">
            {createError ? (
              <p role="alert" className={errorAlertClass}>
                {createError}
              </p>
            ) : null}

            <div>
              <label htmlFor="page-name" className={labelClass}>
                Page name
              </label>
              <input
                id="page-name"
                name="name"
                type="text"
                required
                maxLength={100}
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="Acme Status"
                className={`mt-1.5 ${inputClass}`}
              />
              <p className="mt-1.5 text-xs text-zinc-500">
                A shareable slug is generated from the name.
              </p>
            </div>

            <fieldset>
              <legend className={labelClass}>Monitors</legend>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
                {monitors.map((monitor) => {
                  const checked = selected.includes(monitor.id);
                  return (
                    <label
                      key={monitor.id}
                      className={`flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition focus-within:ring-2 focus-within:ring-emerald-500/30 ${
                        checked
                          ? "border-emerald-500 bg-emerald-50/60"
                          : "border-zinc-200 hover:border-zinc-300"
                      }`}
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => toggleSelected(monitor.id)}
                        className="mt-0.5 size-4 accent-emerald-600"
                      />
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-medium text-zinc-900">
                          {monitor.name}
                        </span>
                        <span className="mt-0.5 block truncate text-xs text-zinc-500">
                          {hostname(monitor.url)}
                        </span>
                      </span>
                    </label>
                  );
                })}
              </div>
            </fieldset>

            <div className="flex justify-end">
              <button type="submit" disabled={creating} className={primaryButtonClass}>
                <PlusIcon />
                {creating ? "Creating…" : "Create status page"}
              </button>
            </div>
          </form>
        )}
      </section>

      <section className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-sm font-semibold text-zinc-900">
            Your pages
            <span className="ml-2 text-xs font-normal tabular-nums text-zinc-500">
              {pages.length}
            </span>
          </h2>
        </div>

        {actionError ? (
          <p role="alert" className={errorAlertClass}>
            {actionError}
          </p>
        ) : null}

        {pages.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-zinc-300 bg-white/60 px-6 py-14 text-center">
            <p className="text-sm font-medium text-zinc-800">No status pages yet</p>
            <p className="mx-auto mt-1 max-w-sm text-xs text-zinc-500">
              Create one above to publish a public view of the monitors your users care about.
            </p>
          </div>
        ) : (
          <div className="space-y-4">
            {pages.map((page) => {
              const members = page.monitor_ids
                .map((id) => monitorsById.get(id))
                .filter((monitor): monitor is Monitor => Boolean(monitor));
              const available = monitors.filter(
                (monitor) => !page.monitor_ids.includes(monitor.id),
              );
              const isRenaming = renamingId === page.id;
              const isConfirmingDelete = confirmingDeleteId === page.id;
              const selection = addSelection[page.id] ?? "";
              const copied = copiedId === page.id;
              return (
                <article key={page.id} className={`${cardClass} overflow-hidden`}>
                  <div className="flex flex-col gap-3 border-b border-zinc-100 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
                    <div className="min-w-0">
                      {isRenaming ? (
                        <form
                          onSubmit={(event) => {
                            event.preventDefault();
                            handleRename(page.id);
                          }}
                          className="flex flex-wrap items-center gap-2"
                        >
                          <label htmlFor={`rename-${page.id}`} className="sr-only">
                            Page name
                          </label>
                          <input
                            id={`rename-${page.id}`}
                            type="text"
                            value={renameValue}
                            maxLength={100}
                            onChange={(event) => setRenameValue(event.target.value)}
                            className={`w-56 ${inputClass}`}
                          />
                          <button
                            type="submit"
                            disabled={busy === `rename:${page.id}`}
                            className={primaryButtonClass}
                          >
                            Save
                          </button>
                          <button
                            type="button"
                            onClick={() => setRenamingId(null)}
                            className={secondaryButtonClass}
                          >
                            Cancel
                          </button>
                        </form>
                      ) : (
                        <>
                          <div className="flex flex-wrap items-center gap-2">
                            <h3 className="truncate text-sm font-semibold text-zinc-900">
                              {page.name}
                            </h3>
                            <code className="rounded-md bg-zinc-100 px-1.5 py-0.5 text-[11px] text-zinc-600">
                              {page.slug}
                            </code>
                          </div>
                          <p className="mt-1 truncate text-xs text-zinc-500">
                            Public page:{" "}
                            <code className="text-zinc-600">
                              /status/{page.slug}
                            </code>
                          </p>
                        </>
                      )}
                    </div>

                    {isRenaming ? null : isConfirmingDelete ? (
                      <div
                        role="group"
                        aria-label="Confirm status page deletion"
                        className="flex shrink-0 flex-wrap items-center gap-2 rounded-xl bg-rose-50 p-2 ring-1 ring-rose-200"
                      >
                        <span className="px-1.5 text-xs font-medium text-rose-800">
                          Delete “{page.name}”?
                        </span>
                        <button
                          type="button"
                          onClick={() => handleDelete(page)}
                          disabled={busy === `delete:${page.id}`}
                          className={dangerButtonClass}
                        >
                          <TrashIcon />
                          {busy === `delete:${page.id}` ? "Deleting…" : "Delete"}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmingDeleteId(null)}
                          disabled={busy === `delete:${page.id}`}
                          className={secondaryButtonClass}
                        >
                          Cancel
                        </button>
                      </div>
                    ) : (
                      <div className="flex shrink-0 flex-wrap items-center gap-2">
                        <Link
                          href={`/status/${page.slug}`}
                          target="_blank"
                          rel="noreferrer"
                          className={secondaryButtonClass}
                        >
                          View page
                          <ExternalLinkIcon />
                        </Link>
                        <button
                          type="button"
                          onClick={() => copyPageLink(page)}
                          aria-label={
                            copied
                              ? `Public link for ${page.name} copied`
                              : `Copy public link for ${page.name}`
                          }
                          className="inline-flex size-9 items-center justify-center rounded-lg bg-white text-zinc-600 shadow-xs ring-1 ring-zinc-300 transition hover:bg-zinc-50 hover:text-zinc-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
                        >
                          {copied ? (
                            <CheckIcon className="size-4 text-emerald-600" />
                          ) : (
                            <CopyIcon className="size-4" />
                          )}
                        </button>
                        <a
                          href={`/api/public/status/${page.slug}`}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-zinc-600 underline-offset-4 transition hover:text-zinc-900 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900"
                          title="Public JSON snapshot"
                        >
                          <CodeIcon className="size-3.5" />
                          JSON
                        </a>
                        <button
                          type="button"
                          onClick={() => {
                            setRenamingId(page.id);
                            setRenameValue(page.name);
                          }}
                          className={secondaryButtonClass}
                        >
                          <PencilIcon />
                          Rename
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmingDeleteId(page.id)}
                          disabled={busy === `delete:${page.id}`}
                          className={dangerButtonClass}
                        >
                          <TrashIcon />
                          Delete
                        </button>
                      </div>
                    )}
                  </div>

                  <div className="px-5 py-4">
                    <h4 className="text-[11px] font-medium uppercase tracking-wider text-zinc-500">
                      Monitors on this page
                    </h4>
                    {members.length === 0 ? (
                      <p className="mt-2 text-sm text-zinc-500">
                        No monitors on this page yet. Add one below.
                      </p>
                    ) : (
                      <ul className="mt-2 divide-y divide-zinc-100">
                        {members.map((monitor) => (
                          <li
                            key={monitor.id}
                            className="flex items-center justify-between gap-3 py-2.5"
                          >
                            <div className="min-w-0">
                              <p className="truncate text-sm font-medium text-zinc-900">
                                {monitor.name}
                              </p>
                              <p className="truncate text-xs text-zinc-500">{monitor.url}</p>
                            </div>
                            <button
                              type="button"
                              onClick={() => handleRemoveMonitor(page.id, monitor.id)}
                              disabled={busy === `remove:${page.id}:${monitor.id}`}
                              className="inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-zinc-500 transition hover:bg-rose-50 hover:text-rose-700 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900 disabled:opacity-50"
                            >
                              <XIcon className="size-3.5" />
                              {busy === `remove:${page.id}:${monitor.id}` ? "Removing…" : "Remove"}
                            </button>
                          </li>
                        ))}
                      </ul>
                    )}

                    {monitors.length > 0 ? (
                      available.length > 0 ? (
                        <div className="mt-4 flex flex-col gap-2 border-t border-zinc-100 pt-4 sm:flex-row">
                          <label htmlFor={`add-${page.id}`} className="sr-only">
                            Add a monitor
                          </label>
                          <select
                            id={`add-${page.id}`}
                            value={selection}
                            onChange={(event) =>
                              setAddSelection((current) => ({
                                ...current,
                                [page.id]: event.target.value,
                              }))
                            }
                            className={`${selectClass} sm:flex-1`}
                          >
                            <option value="">Add a monitor…</option>
                            {available.map((monitor) => (
                              <option key={monitor.id} value={monitor.id}>
                                {monitor.name} · {hostname(monitor.url)}
                              </option>
                            ))}
                          </select>
                          <button
                            type="button"
                            onClick={() => handleAddMonitor(page.id)}
                            disabled={!selection || busy === `add:${page.id}`}
                            className={secondaryButtonClass}
                          >
                            <PlusIcon />
                            {busy === `add:${page.id}` ? "Adding…" : "Add monitor"}
                          </button>
                        </div>
                      ) : (
                        <p className="mt-4 border-t border-zinc-100 pt-4 text-xs text-zinc-500">
                          Every monitor you own is already on this page.
                        </p>
                      )
                    ) : null}
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}
