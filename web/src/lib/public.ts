import { cache } from "react";

import { publicFetch } from "./api";
import type { PublicMonitorSnapshot, PublicStatusPageSnapshot } from "./types";

/** Memoized per request so metadata and page share one API call. */
export const getPublicMonitor = cache(
  (slug: string): Promise<PublicMonitorSnapshot> =>
    publicFetch<PublicMonitorSnapshot>(
      `/api/public/monitors/${encodeURIComponent(slug)}`,
    ),
);

export const getPublicStatusPage = cache(
  (slug: string): Promise<PublicStatusPageSnapshot> =>
    publicFetch<PublicStatusPageSnapshot>(
      `/api/public/status/${encodeURIComponent(slug)}`,
    ),
);
