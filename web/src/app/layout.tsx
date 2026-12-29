import type { Metadata } from "next";

import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "PulseWatch",
    template: "%s · PulseWatch",
  },
  description:
    "Uptime and latency monitoring with incident timelines and clean public status pages.",
  openGraph: {
    title: "PulseWatch",
    description:
      "Uptime and latency monitoring with incident timelines and clean public status pages.",
    siteName: "PulseWatch",
    type: "website",
  },
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en">
      <body className="min-h-dvh bg-zinc-50 font-sans text-zinc-950 antialiased">
        {children}
      </body>
    </html>
  );
}
