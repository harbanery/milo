"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Bot } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { useSession } from "@/features/web/hooks/useSession";
import { getErrorMessage } from "@/lib/http";
import { loginAdmin } from "@/services/auth";
import { APP_NAME } from "@/utils/config/variables";

export function LoginView() {
  const router = useRouter();
  const login = useSession((state) => state.login);
  const token = useSession((state) => state.token);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (token) router.replace("/");
  }, [token, router]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    if (!email.trim() || !password) {
      setError("Email dan kata sandi wajib diisi.");
      return;
    }
    setLoading(true);
    try {
      const result = await loginAdmin({ email: email.trim(), password });
      login(result);
      router.replace("/");
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50 px-4 py-10">
      <div className="w-full max-w-md">
        <div className="mb-6 flex flex-col items-center gap-3 text-center">
          <div className="rounded-2xl bg-[#1E3A8A] p-3 shadow-sm">
            <Bot className="h-7 w-7 text-white" />
          </div>
          <div>
            <h1 className="text-xl font-semibold text-slate-900">{APP_NAME}</h1>
            <p className="text-sm text-slate-500">
              Masuk untuk mengelola chatbot HR internal
            </p>
          </div>
        </div>
        <form
          onSubmit={handleSubmit}
          className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          {error ? (
            <p className="mb-4 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
              {error}
            </p>
          ) : null}
          <div className="space-y-4">
            <Input
              label="Email"
              name="email"
              type="email"
              autoComplete="email"
              placeholder="admin@cilo.id"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              required
            />
            <Input
              label="Kata Sandi"
              name="password"
              type="password"
              autoComplete="current-password"
              placeholder="********"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              required
            />
            <Button type="submit" loading={loading} className="w-full">
              Masuk
            </Button>
          </div>
        </form>
        <p className="mt-6 text-center text-xs text-slate-400">
          Cilo &mdash; Chatbot HR Internal
        </p>
      </div>
    </div>
  );
}
