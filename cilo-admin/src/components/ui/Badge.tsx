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

const statusConfig: Record<string, { tone: BadgeTone; label: string }> = {
  active: { tone: "emerald", label: "Aktif" },
  inactive: { tone: "slate", label: "Tidak Aktif" },
  pending: { tone: "amber", label: "Menunggu" },
  processing: { tone: "sky", label: "Memproses" },
  indexed: { tone: "emerald", label: "Terindeks" },
  failed: { tone: "rose", label: "Gagal" },
  success: { tone: "emerald", label: "Berhasil" },
  open: { tone: "emerald", label: "Terbuka" },
  closed: { tone: "slate", label: "Selesai" },
};

export function StatusBadge({ status }: { status?: string | null }) {
  const key = status ?? "";
  const config =
    statusConfig[key] ?? ({ tone: "slate" as BadgeTone, label: key || "-" });
  return <Badge tone={config.tone}>{config.label}</Badge>;
}
