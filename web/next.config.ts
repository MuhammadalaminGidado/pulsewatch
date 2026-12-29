import type { NextConfig } from "next";

// The Go API is the single source of truth. The browser only ever talks to the
// Next.js origin; /api/* is proxied to the API so the httpOnly session cookie
// and the Origin guard behave as if both processes shared one origin.
const apiURL = process.env.PULSEWATCH_API_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  // Emit a minimal self-contained server for the production Docker image.
  output: "standalone",
  // Keep generated agent-instruction files out of the repository.
  agentRules: false,
  experimental: {
    agentUpgrade: false,
  },
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${apiURL}/api/:path*`,
      },
    ];
  },
};

export default nextConfig;
