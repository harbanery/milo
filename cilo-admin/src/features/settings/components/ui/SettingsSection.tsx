"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { Notice } from "@/components/ui/Notice";
import { Spinner } from "@/components/ui/Spinner";
import { Textarea } from "@/components/ui/Textarea";
import { Toggle } from "@/components/ui/Toggle";
import { getErrorMessage } from "@/lib/http";
import { getSettings, updateSettings, type SettingInput } from "@/services/settings";
import type { Setting } from "@/types";

export function SettingsSection() {
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [appName, setAppName] = useState("");
  const [appDescription, setAppDescription] = useState("");
  const [timezone, setTimezone] = useState("Asia/Jakarta");
  const [answerThreshold, setAnswerThreshold] = useState("55");
  const [responseTimeout, setResponseTimeout] = useState("30");
  const [logUnanswered, setLogUnanswered] = useState(true);
  const [qualityAlert, setQualityAlert] = useState(true);

  const applySettings = useCallback((settings: Setting[]) => {
    const byKey = new Map(settings.map((setting) => [setting.key, setting]));
    setAppName(byKey.get("app_name")?.value ?? "");
    setAppDescription(byKey.get("app_description")?.value ?? "");
    setTimezone(byKey.get("timezone")?.value ?? "Asia/Jakarta");
    setAnswerThreshold(byKey.get("answer_threshold")?.value ?? "55");
    setResponseTimeout(byKey.get("response_timeout")?.value ?? "30");
    setLogUnanswered((byKey.get("log_unanswered")?.value ?? "true") === "true");
    setQualityAlert((byKey.get("quality_alert")?.value ?? "true") === "true");
  }, []);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    getSettings()
      .then((settings) => {
        if (active) applySettings(settings);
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
  }, [applySettings, reloadKey]);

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

    const threshold = Number.parseInt(answerThreshold, 10);
    if (Number.isNaN(threshold) || threshold < 0 || threshold > 100) {
      setFormError("Ambang batas kepercayaan harus berupa angka 0 sampai 100.");
      return;
    }
    const timeout = Number.parseInt(responseTimeout, 10);
    if (Number.isNaN(timeout) || timeout <= 0) {
      setFormError("Batas waktu respons harus berupa angka lebih dari 0.");
      return;
    }

    const settings: SettingInput[] = [
      { key: "app_name", value: appName.trim() || "Cilo" },
      { key: "app_description", value: appDescription.trim() },
      { key: "timezone", value: timezone.trim() || "Asia/Jakarta" },
      { key: "answer_threshold", value: String(threshold) },
      { key: "response_timeout", value: String(timeout) },
      { key: "log_unanswered", value: String(logUnanswered) },
      { key: "quality_alert", value: String(qualityAlert) },
    ];

    setSaving(true);
    try {
      await updateSettings(settings);
      setNotice({ type: "success", message: "Pengaturan berhasil disimpan." });
    } catch (err) {
      setFormError(getErrorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm"
    >
      <div className="mb-4">
        <h2 className="text-sm font-semibold text-slate-900">Pengaturan Portal</h2>
        <p className="text-xs text-slate-500">
          Konfigurasi tampilan dan perilaku chatbot di portal karyawan
        </p>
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
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label="Nama Aplikasi Portal"
              name="app_name"
              placeholder="Cilo"
              value={appName}
              onChange={(event) => setAppName(event.target.value)}
            />
            <Input
              label="Zona Waktu"
              name="timezone"
              placeholder="Asia/Jakarta"
              value={timezone}
              onChange={(event) => setTimezone(event.target.value)}
            />
            <Input
              label="Ambang Batas Kepercayaan Jawaban (%)"
              name="answer_threshold"
              type="number"
              min={0}
              max={100}
              placeholder="55"
              value={answerThreshold}
              onChange={(event) => setAnswerThreshold(event.target.value)}
            />
            <Input
              label="Batas Waktu Respons (detik)"
              name="response_timeout"
              type="number"
              min={1}
              placeholder="30"
              value={responseTimeout}
              onChange={(event) => setResponseTimeout(event.target.value)}
            />
          </div>
          <Textarea
            label="Deskripsi"
            name="app_description"
            rows={3}
            placeholder="Deskripsi singkat yang tampil di portal (opsional)"
            value={appDescription}
            onChange={(event) => setAppDescription(event.target.value)}
          />
          <div className="grid gap-4 rounded-xl border border-slate-100 bg-slate-50/60 p-4 sm:grid-cols-2">
            <Toggle
              label="Catat Pertanyaan Tidak Terjawab"
              description="Simpan pertanyaan tanpa jawaban untuk evaluasi"
              checked={logUnanswered}
              onChange={setLogUnanswered}
              disabled={saving}
            />
            <Toggle
              label="Notifikasi Kualitas"
              description="Peringatan ketika kualitas jawaban menurun"
              checked={qualityAlert}
              onChange={setQualityAlert}
              disabled={saving}
            />
          </div>
          <div className="flex justify-end">
            <Button type="submit" loading={saving}>
              Simpan Perubahan
            </Button>
          </div>
        </div>
      )}
    </form>
  );
}
