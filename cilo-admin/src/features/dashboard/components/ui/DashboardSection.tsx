"use client";

import { useEffect, useState, type ReactNode } from "react";
import {
  BookOpen,
  CircleCheck,
  CircleHelp,
  Command,
  Cpu,
  MessagesSquare,
  PhoneForwarded,
  ThumbsDown,
  ThumbsUp,
  Zap,
} from "lucide-react";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { EmptyState } from "@/components/ui/EmptyState";
import { Notice } from "@/components/ui/Notice";
import { Spinner } from "@/components/ui/Spinner";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
} from "@/components/ui/Table";
import { getDashboard } from "@/services/dashboard";
import { getWorkerStatus } from "@/services/worker";
import type { DashboardData, WorkerStatus } from "@/types";
import { getErrorMessage } from "@/lib/http";
import { formatTanggal, formatTanggalPendek } from "@/utils/helpers";

function MetricCard({
  label,
  value,
  sub,
  icon,
  tone,
}: {
  label: string;
  value: ReactNode;
  sub?: string;
  icon: ReactNode;
  tone: string;
}) {
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
      <div className="flex items-start justify-between gap-3">
        <div>
          <p className="text-sm text-slate-500">{label}</p>
          <p className="mt-1 text-2xl font-semibold text-slate-900">{value}</p>
          {sub ? <p className="mt-1 text-xs text-slate-400">{sub}</p> : null}
        </div>
        <div className={`rounded-xl p-2.5 ${tone}`}>{icon}</div>
      </div>
    </div>
  );
}

export function DashboardSection() {
  const [data, setData] = useState<DashboardData | null>(null);
  const [worker, setWorker] = useState<WorkerStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    getDashboard()
      .then((result) => {
        if (!active) return;
        setData(result);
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
    let active = true;
    getWorkerStatus()
      .then((result) => {
        if (active) setWorker(result);
      })
      .catch(() => {
        // Worker stats are supplementary; ignore failures.
      });
    return () => {
      active = false;
    };
  }, [reloadKey]);

  function refresh() {
    setError(null);
    setLoading(true);
    setReloadKey((key) => key + 1);
  }

  const dailyStats = data?.daily_stats ?? [];
  const maxDaily = Math.max(
    1,
    ...dailyStats.map((stat) =>
      Math.max(stat.total_conversations, stat.total_messages)
    )
  );

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-slate-900">Dashboard</h1>
        <p className="text-sm text-slate-500">
          Ringkasan performa chatbot 7 hari terakhir
        </p>
      </div>

      {error ? (
        <Notice
          type="error"
          message={error}
          onClose={() => setError(null)}
        />
      ) : null}

      {loading ? (
        <div className="flex items-center justify-center rounded-2xl border border-slate-200 bg-white py-24 shadow-sm">
          <Spinner className="h-8 w-8" />
        </div>
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard
              label="Total Percakapan"
              value={data?.total_conversations ?? 0}
              sub={`${data?.total_users ?? 0} pengguna terdaftar`}
              icon={<MessagesSquare className="h-5 w-5 text-indigo-600" />}
              tone="bg-indigo-50"
            />
            <MetricCard
              label="Jawaban Berhasil"
              value={data?.answered ?? 0}
              icon={<CircleCheck className="h-5 w-5 text-emerald-600" />}
              tone="bg-emerald-50"
            />
            <MetricCard
              label="Tidak Terjawab"
              value={data?.unanswered ?? 0}
              icon={<CircleHelp className="h-5 w-5 text-rose-600" />}
              tone="bg-rose-50"
            />
            <MetricCard
              label="Dokumen & FAQ Aktif"
              value={(data?.active_documents ?? 0) + (data?.active_faqs ?? 0)}
              sub={`${data?.active_documents ?? 0} dokumen · ${
                data?.active_faqs ?? 0
              } FAQ`}
              icon={<BookOpen className="h-5 w-5 text-violet-600" />}
              tone="bg-violet-50"
            />
          </div>

          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            <MetricCard
              label="Jawaban dari Cache"
              value={data?.cache_hits ?? 0}
              sub="Jawaban disajikan ulang dari cache Redis"
              icon={<Zap className="h-5 w-5 text-amber-600" />}
              tone="bg-amber-50"
            />
            <MetricCard
              label="Balasan Pintasan"
              value={data?.shortcut_answers ?? 0}
              sub="Jawaban instan dari chat cepat (/pintasan)"
              icon={<Command className="h-5 w-5 text-sky-600" />}
              tone="bg-sky-50"
            />
            <MetricCard
              label="Fallback Kartu Kontak"
              value={data?.fallback_answers ?? 0}
              sub="Pertanyaan tanpa jawaban dialihkan ke kontak"
              icon={<PhoneForwarded className="h-5 w-5 text-rose-600" />}
              tone="bg-rose-50"
            />
            <MetricCard
              label="Worker Indeks"
              value={worker?.processed ?? 0}
              sub={
                worker
                  ? `${worker.failed} gagal · terakhir ${
                      worker.last_job_at
                        ? formatTanggal(worker.last_job_at)
                        : "belum ada job"
                    }`
                  : "Status worker tidak tersedia"
              }
              icon={<Cpu className="h-5 w-5 text-slate-600" />}
              tone="bg-slate-100"
            />
            {/* DROID.md fix-list: kepuasan/ketidakpuasan dari feedback chat
                (bermanfaat/tidak bermanfaat atas jawaban). */}
            <MetricCard
              label="Kepuasan Pengguna"
              value={`${Math.round(data?.feedback_rate ?? 0)}%`}
              sub={`${data?.feedback_helpful ?? 0} jawaban dinilai bermanfaat`}
              icon={<ThumbsUp className="h-5 w-5 text-emerald-600" />}
              tone="bg-emerald-50"
            />
            <MetricCard
              label="Ketidakpuasan"
              value={data?.feedback_not_helpful ?? 0}
              sub={`Dari total ${data?.feedback_total ?? 0} feedback jawaban`}
              icon={<ThumbsDown className="h-5 w-5 text-rose-600" />}
              tone="bg-rose-50"
            />
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold text-slate-900">
                  Aktivitas Harian
                </h2>
                <p className="text-xs text-slate-500">
                  Percakapan dan pesan 7 hari terakhir
                </p>
              </div>
              <div className="flex items-center gap-4 text-xs text-slate-500">
                <span className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-[#1E3A8A]" />
                  Percakapan
                </span>
                <span className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-indigo-400" />
                  Pesan
                </span>
              </div>
            </div>
            {dailyStats.length === 0 ? (
              <EmptyState
                title="Belum ada aktivitas"
                description="Data aktivitas harian akan muncul setelah chatbot digunakan."
              />
            ) : (
              <div className="flex h-44 items-end gap-3">
                {dailyStats.map((stat) => {
                  const conversationHeight = Math.max(
                    2,
                    Math.round((stat.total_conversations / maxDaily) * 100)
                  );
                  const messageHeight = Math.max(
                    2,
                    Math.round((stat.total_messages / maxDaily) * 100)
                  );
                  return (
                    <div
                      key={stat.date}
                      className="flex flex-1 flex-col items-center gap-1.5"
                      title={`${formatTanggalPendek(stat.date)}: ${stat.total_conversations} percakapan, ${stat.total_messages} pesan`}
                    >
                      <div className="flex h-36 w-full items-end justify-center gap-1">
                        <div
                          className="w-1/3 rounded-t bg-[#1E3A8A]"
                          style={{ height: `${conversationHeight}%` }}
                        />
                        <div
                          className="w-1/3 rounded-t bg-indigo-400"
                          style={{ height: `${messageHeight}%` }}
                        />
                      </div>
                      <span className="text-[10px] text-slate-500">
                        {formatTanggalPendek(stat.date)}
                      </span>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white shadow-sm">
            <div className="flex items-center justify-between gap-2 border-b border-slate-100 px-4 py-4">
              <div>
                <h2 className="text-sm font-semibold text-slate-900">
                  Pertanyaan Terbaru
                </h2>
                <p className="text-xs text-slate-500">
                  Pertanyaan terakhir dari pengguna portal
                </p>
              </div>
              <Button variant="ghost" size="sm" onClick={refresh}>
                Muat Ulang
              </Button>
            </div>
            {(data?.recent_questions ?? []).length === 0 ? (
              <EmptyState
                title="Belum ada pertanyaan"
                description="Pertanyaan pengguna akan tampil di sini."
              />
            ) : (
              <Table>
                <TableHead
                  columns={[
                    "Pertanyaan",
                    "Kategori",
                    "Waktu",
                    "Status",
                  ]}
                />
                <TableBody>
                  {(data?.recent_questions ?? []).map((question) => (
                    <TableRow key={question.id}>
                      <TableCell className="max-w-md">
                        <p className="line-clamp-2 text-slate-800">
                          {question.question}
                        </p>
                      </TableCell>
                      <TableCell className="text-slate-500">
                        {question.category ?? "-"}
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-slate-500">
                        {formatTanggal(question.time)}
                      </TableCell>
                      <TableCell>
                        {question.answered ? (
                          <Badge tone="emerald">Terjawab</Badge>
                        ) : (
                          <Badge tone="rose">Tidak Terjawab</Badge>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </div>
        </>
      )}
    </div>
  );
}
