import type { Metadata } from "next";

import { AuthForm } from "@/components/auth-form";

export const metadata: Metadata = { title: "Create account" };

export default function RegisterPage() {
  return (
    <>
      <div className="mb-6">
        <h1 className="text-xl font-semibold tracking-tight text-zinc-950">
          Create your account
        </h1>
        <p className="mt-1 text-sm text-zinc-500">
          Start monitoring endpoints in under a minute.
        </p>
      </div>
      <AuthForm mode="register" />
    </>
  );
}
