import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { AutoRefresh } from "@/components/auto-refresh";
import { PublicStatusPageView } from "@/components/public-status-page";
import { ApiError } from "@/lib/api";
import { getPublicStatusPage } from "@/lib/public";

type Props = {
  params: Promise<{ pageSlug: string }>;
};

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { pageSlug } = await params;
  try {
    const snapshot = await getPublicStatusPage(pageSlug);
    const description = `Live status and incident history for ${snapshot.name}.`;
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
    return { title: "Status page" };
  }
}

export default async function PublicStatusPage({ params }: Props) {
  const { pageSlug } = await params;

  let snapshot;
  try {
    snapshot = await getPublicStatusPage(pageSlug);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      notFound();
    }
    throw err;
  }

  return (
    <>
      <PublicStatusPageView snapshot={snapshot} />
      <AutoRefresh />
    </>
  );
}
