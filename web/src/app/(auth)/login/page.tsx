import type { Metadata } from "next";

import { AuthForm } from "@/components/auth-form";

export const metadata: Metadata = { title: "Sign in" };

export default function LoginPage() {
  return (
    <>
      <div className="mb-6">
        <h1 className="text-xl font-semibold tracking-tight text-zinc-950">
          Welcome back
        </h1>
        <p className="mt-1 text-sm text-zinc-500">
          Sign in to see how your endpoints are doing.
        </p>
      </div>
      <AuthForm mode="login" />
    </>
  );
}
