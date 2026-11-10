import type { ReactNode } from "react";

export type BadgeTone = "emerald" | "amber" | "rose" | "slate" | "indigo" | "sky";

const toneClasses: Record<BadgeTone, string> = {
  emerald: "bg-emerald-50 text-emerald-700 ring-emerald-600/20",
  amber: "bg-amber-50 text-amber-700 ring-amber-600/20",
  rose: "bg-rose-50 text-rose-700 ring-rose-600/20",
  slate: "bg-slate-100 text-slate-600 ring-slate-500/20",
  indigo: "bg-indigo-50 text-indigo-700 ring-indigo-600/20",
  sky: "bg-sky-50 text-sky-700 ring-sky-600/20",
};

export function Badge({
  tone = "slate",
  children,
}: {
  tone?: BadgeTone;
  children: ReactNode;
}) {
  return (
    <span
      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ring-1 ring-inset ${toneClasses[tone]}`}
    >
      {children}
    </span>
  );
}

// Status labels for the DROID.md enums (categories, documents, faqs,
// conversations, audit_logs and notifications).
const statusConfig: Record<string, { tone: BadgeTone; label: string }> = {
  // categories.status, quick_chats.status
  AKTIF: { tone: "emerald", label: "Aktif" },
  NONAKTIF: { tone: "slate", label: "Tidak Aktif" },
  // documents.status
  PERLU_DIPROSES: { tone: "amber", label: "Perlu Diproses" },
  DIPROSES: { tone: "sky", label: "Diproses" },
  GAGAL: { tone: "rose", label: "Gagal" },
  // faqs.status
  PERLU_TINJAUAN: { tone: "amber", label: "Perlu Tinjauan" },
  // conversations.status
  TERJAWAB: { tone: "emerald", label: "Terjawab" },
  SEBAGIAN: { tone: "amber", label: "Sebagian" },
  TIDAK_TERJAWAB: { tone: "rose", label: "Tidak Terjawab" },
  // audit_logs.result
  BERHASIL: { tone: "emerald", label: "Berhasil" },
  // notifications.type
  INDEKS_SELESAI: { tone: "emerald", label: "Indeks Selesai" },
  INDEKS_GAGAL: { tone: "rose", label: "Indeks Gagal" },
  FAQ_PERLU_TINJAUAN: { tone: "amber", label: "FAQ Perlu Tinjauan" },
  SISTEM: { tone: "slate", label: "Sistem" },
  // ingest_jobs.status
  ANTRE: { tone: "amber", label: "Antre" },
  BERJALAN: { tone: "sky", label: "Berjalan" },
  SELESAI: { tone: "emerald", label: "Selesai" },
};

export function StatusBadge({ status }: { status?: string | null }) {
  const key = status ?? "";
  const config =
    statusConfig[key] ?? ({ tone: "slate" as BadgeTone, label: key || "-" });
  return <Badge tone={config.tone}>{config.label}</Badge>;
}
