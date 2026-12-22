"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Sparkles } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { useSession } from "@/features/web/hooks/useSession";
import { useMounted } from "@/features/web/hooks/useMounted";
import { usePortalConfig } from "@/features/web/hooks/usePortalConfig";
import { useQuickChats } from "@/features/web/hooks/useQuickChats";
import { getApiErrorMessage } from "@/lib/http";
import { authService } from "@/services/auth";

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function LoginView() {
  const router = useRouter();
  const token = useSession((state) => state.token);
  const setSession = useSession((state) => state.setSession);
  const { appDescription } = usePortalConfig();
  const { chips, loading: chipsLoading } = useQuickChats();
  const mounted = useMounted();

  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [nik, setNik] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Wait for zustand persist hydration before deciding to redirect.
  useEffect(() => {
    if (mounted && token) router.replace("/");
  }, [mounted, token, router]);

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (submitting) return;
    if (!name.trim()) {
      setError("Nama lengkap wajib diisi.");
      return;
    }
    if (!EMAIL_PATTERN.test(email.trim())) {
      setError("Masukkan email kantor yang valid.");
      return;
    }
    // NIK kini wajib: identitas pegawai dibypass langsung dari token JWT
    // (tabel users hanya untuk admin), percakapan & feedback berkunci NIK.
    if (!nik.trim()) {
      setError("NIK wajib diisi.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const session = await authService.sso({
        name: name.trim(),
        email: email.trim(),
        nik: nik.trim(),
      });
      setSession(session.token, session.user);
      router.replace("/");
    } catch (err) {
      setError(getApiErrorMessage(err, "Gagal masuk. Silakan coba lagi."));
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-dvh flex-1 items-center justify-center bg-slate-50 px-4 py-10">
      <div className="w-full max-w-md space-y-6">
        <div className="rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
          <div className="mx-auto flex size-14 items-center justify-center rounded-2xl bg-gradient-to-br from-indigo-500 to-violet-600 shadow-lg shadow-indigo-500/25">
            <Sparkles className="size-7 text-white" aria-hidden />
          </div>
          <div className="mt-5 text-center">
            <h1 className="text-xl font-bold tracking-tight text-slate-900">
              Milo — Asisten HR
            </h1>
            <p className="mt-1 text-sm text-slate-500">
              {appDescription ?? "Masuk untuk mulai bertanya seputar kepegawaian."}
            </p>
          </div>

          <form className="mt-7 space-y-4" onSubmit={handleSubmit} noValidate>
            <Input
              label="Nama Lengkap"
              name="name"
              placeholder="cth. Budi Santoso"
              autoComplete="name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              disabled={submitting}
            />
            <Input
              label="Email Kantor"
              name="email"
              type="email"
              placeholder="nama@perusahaan.id"
              autoComplete="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              disabled={submitting}
            />
            <Input
              label="NIK"
              name="nik"
              placeholder="cth. 1990"
              autoComplete="off"
              value={nik}
              onChange={(event) => setNik(event.target.value)}
              disabled={submitting}
            />
            {error && (
              <div
                role="alert"
                className="rounded-xl border border-red-100 bg-red-50 px-3.5 py-2.5 text-sm text-red-600"
              >
                {error}
              </div>
            )}
            <Button type="submit" className="w-full" loading={submitting}>
              {submitting ? "Memproses…" : "Masuk"}
            </Button>
          </form>
        </div>

        <div>
          <p className="text-center text-sm text-slate-500">
            Yang bisa ditanyakan kepada Milo:
          </p>
          <div className="mt-3 flex flex-wrap justify-center gap-2">
            {chipsLoading ? (
              <>
                {[64, 96, 80, 72].map((width, index) => (
                  <span
                    key={index}
                    style={{ width }}
                    className="h-8 animate-pulse rounded-full bg-slate-200/70"
                  />
                ))}
              </>
            ) : (
              chips.map((chip) => (
                <span
                  key={chip.id}
                  className="inline-flex items-center rounded-full border border-slate-200 bg-white px-3.5 py-1.5 text-xs font-medium text-slate-600 shadow-sm"
                >
                  {chip.title}
                </span>
              ))
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
