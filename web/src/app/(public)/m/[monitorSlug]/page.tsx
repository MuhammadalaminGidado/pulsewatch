import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { AutoRefresh } from "@/components/auto-refresh";
import { PublicMonitorDetail } from "@/components/public-monitor-detail";
import { ApiError } from "@/lib/api";
import { getPublicMonitor } from "@/lib/public";

type Props = {
  params: Promise<{ monitorSlug: string }>;
};

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { monitorSlug } = await params;
  try {
    const snapshot = await getPublicMonitor(monitorSlug);
    const description = `Live status, uptime, and incident history for ${snapshot.name}.`;
    return {
      title: snapshot.name,
      description,
      openGraph: {
        title: `${snapshot.name} · PulseWatch`,
        description,
        type: "website",
      },
    };
  } catch {
    return { title: "Monitor status" };
  }
}

export default async function PublicMonitorPage({ params }: Props) {
  const { monitorSlug } = await params;

  let snapshot;
  try {
    snapshot = await getPublicMonitor(monitorSlug);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      notFound();
    }
    throw err;
  }

  return (
    <>
      <PublicMonitorDetail snapshot={snapshot} />
      <AutoRefresh />
    </>
  );
}
