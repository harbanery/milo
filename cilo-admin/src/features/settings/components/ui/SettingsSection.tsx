"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Bot, Info, Zap } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { Notice } from "@/components/ui/Notice";
import { Spinner } from "@/components/ui/Spinner";
import { getErrorMessage } from "@/lib/http";
import { getSettings, updateSettings } from "@/services/settings";
import type { SystemSettings } from "@/types";
import { formatTanggal } from "@/utils/helpers";

/** Read-only highlights of the parameters this single row drives. */
const NOTES: { icon: typeof Info; title: string; body: string }[] = [
  {
    icon: Bot,
    title: "Ambang Akurasi",
    body:
      "Skor kemiripan minimum (0-100) agar jawaban RAG dianggap cukup. Di bawah ambang ini chatbot tidak menebak dan menampilkan kartu kontak.",
  },
  {
    icon: Zap,
    title: "Batas Waktu Respons",
    body:
      "Waktu tunggu maksimum (detik) saat LLM menyusun jawaban sebelum permintaan dihentikan.",
  },
  {
    icon: Info,
    title: "Ukuran Halaman",
    body:
      "Jumlah baris data per halaman pada daftar di panel admin dan portal.",
  },
];

export function SettingsSection() {
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);
  const [updatedAt, setUpdatedAt] = useState<string | null>(null);

  const [threshold, setThreshold] = useState("50");
  const [timeoutSeconds, setTimeoutSeconds] = useState("5");
  const [pageSize, setPageSize] = useState("10");

  const [reloadKey, setReloadKey] = useState(0);

  function applySettings(settings: SystemSettings) {
    setThreshold(String(settings.threshold ?? 50));
    setTimeoutSeconds(String(settings.timeout_seconds ?? 5));
    setPageSize(String(settings.page_size ?? 10));
  }

  useEffect(() => {
    let active = true;
    getSettings()
      .then((settings) => {
        if (!active) return;
        applySettings(settings);
        setError(null);
      })
      .catch((err: unknown) => {
        if (active) setError(getErrorMessage(err));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [reloadKey]);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(null), 4000);
    return () => clearTimeout(timer);
  }, [notice]);

  function refresh() {
    setError(null);
    setLoading(true);
    setReloadKey((key) => key + 1);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(null);

    const parsedThreshold = Number.parseInt(threshold, 10);
    if (Number.isNaN(parsedThreshold) || parsedThreshold < 0 || parsedThreshold > 100) {
      setFormError("Ambang akurasi harus berupa angka 0 sampai 100.");
      return;
    }
    const parsedTimeout = Number.parseInt(timeoutSeconds, 10);
    if (Number.isNaN(parsedTimeout) || parsedTimeout < 1 || parsedTimeout > 300) {
      setFormError("Batas waktu respons harus antara 1 dan 300 detik.");
      return;
    }
    const parsedPageSize = Number.parseInt(pageSize, 10);
    if (Number.isNaN(parsedPageSize) || parsedPageSize < 1 || parsedPageSize > 100) {
      setFormError("Ukuran halaman harus antara 1 dan 100.");
      return;
    }

    setSaving(true);
    try {
      const updated = await updateSettings({
        threshold: parsedThreshold,
        timeout_seconds: parsedTimeout,
        page_size: parsedPageSize,
      });
      applySettings(updated);
      setUpdatedAt(new Date().toISOString());
      setNotice({ type: "success", message: "Pengaturan berhasil disimpan." });
    } catch (err) {
      setFormError(getErrorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-3">
        {NOTES.map((note) => (
          <div
            key={note.title}
            className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm"
          >
            <div className="flex items-center gap-2">
              <span className="rounded-lg bg-indigo-50 p-1.5">
                <note.icon className="h-4 w-4 text-indigo-600" />
              </span>
              <p className="text-sm font-semibold text-slate-900">{note.title}</p>
            </div>
            <p className="mt-2 text-xs leading-relaxed text-slate-500">
              {note.body}
            </p>
          </div>
        ))}
      </div>

      <form
        onSubmit={handleSubmit}
        className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm"
      >
        <div className="mb-4 flex items-start justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">
              Pengaturan Sistem
            </h2>
            <p className="text-xs text-slate-500">
              Parameter global chatbot (satu baris system_settings)
            </p>
          </div>
          {updatedAt ? (
            <p className="text-xs text-slate-400">
              Diperbarui {formatTanggal(updatedAt)}
            </p>
          ) : null}
        </div>

        {notice ? (
          <Notice
            type={notice.type}
            message={notice.message}
            onClose={() => setNotice(null)}
          />
        ) : null}
        {error ? (
          <div className="flex flex-col items-center gap-3 py-10 text-center">
            <p className="text-sm text-rose-600">{error}</p>
            <Button variant="secondary" size="sm" onClick={refresh}>
              Coba Lagi
            </Button>
          </div>
        ) : null}
        {formError ? (
          <p className="mb-4 rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-700">
            {formError}
          </p>
        ) : null}

        {loading ? (
          <div className="flex items-center justify-center gap-2 py-10 text-sm text-slate-500">
            <Spinner />
            Memuat pengaturan...
          </div>
        ) : (
          <div className="space-y-5">
            <div className="grid gap-4 sm:grid-cols-3">
              <Input
                label="Ambang Akurasi (%)"
                name="threshold"
                type="number"
                min={0}
                max={100}
                placeholder="50"
                value={threshold}
                onChange={(event) => setThreshold(event.target.value)}
              />
              <Input
                label="Batas Waktu Respons (detik)"
                name="timeout_seconds"
                type="number"
                min={1}
                max={300}
                placeholder="5"
                value={timeoutSeconds}
                onChange={(event) => setTimeoutSeconds(event.target.value)}
              />
              <Input
                label="Ukuran Halaman"
                name="page_size"
                type="number"
                min={1}
                max={100}
                placeholder="10"
                value={pageSize}
                onChange={(event) => setPageSize(event.target.value)}
              />
            </div>
            <p className="text-xs leading-relaxed text-slate-500">
              Ambang akurasi memakai skala kemiripan cosine (0–100): konteks
              relevan umumnya berada di kisaran 45–80, sedangkan pertanyaan di
              luar konteks di bawah 40. Nilai 50 seimbang — jika dinaikkan
              terlalu tinggi (mis. 85), hampir semua pertanyaan dianggap
              tidak terjawab dan turun ke kartu kontak tanpa sitasi.
            </p>
            <div className="flex justify-end">
              <Button type="submit" loading={saving}>
                Simpan Perubahan
              </Button>
            </div>
          </div>
        )}
      </form>
    </div>
  );
}
