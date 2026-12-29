export type ApiRequestOptions = {
  method?: string;
  body?: unknown;
};

/**
 * Browser-side request helper. Always targets the Next.js origin so the
 * /api/* rewrite proxies to the Go API with cookies and Origin intact.
 */
export async function apiRequest<T>(
  path: string,
  options: ApiRequestOptions = {},
): Promise<T> {
  const method = options.method ?? "GET";
  const hasBody = options.body !== undefined;

  let res: Response;
  try {
    res = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        ...(hasBody ? { "Content-Type": "application/json" } : {}),
      },
      body: hasBody ? JSON.stringify(options.body) : undefined,
    });
  } catch {
    throw new Error("Could not reach the server. Check your connection and try again.");
  }

  if (res.status === 204) {
    return undefined as T;
  }

  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    // Ignore non-JSON bodies and fall through to the status-based error.
  }

  if (!res.ok) {
    // An expired or missing session on an authenticated call sends the user
    // back to the sign-in screen. Credential errors on auth routes are shown
    // inline instead.
    if (res.status === 401 && !path.startsWith("/api/auth/")) {
      if (typeof window !== "undefined") {
        // Full navigation clears any stale client state along with the session.
        window.location.replace("/login");
      }
    }
    const message =
      data && typeof data === "object" && "error" in data
        ? String((data as { error: unknown }).error)
        : `Request failed (${res.status})`;
    throw new Error(message);
  }

  return data as T;
}
