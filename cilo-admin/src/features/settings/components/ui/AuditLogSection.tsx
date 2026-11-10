"use client";

import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input } from "@/components/ui/Input";
import { Pagination } from "@/components/ui/Pagination";
import { Select, type SelectOption } from "@/components/ui/Select";
import { Spinner } from "@/components/ui/Spinner";
import { StatusBadge } from "@/components/ui/Badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
} from "@/components/ui/Table";
import { getErrorMessage } from "@/lib/http";
import { listAuditLogs } from "@/services/auditLogs";
import type { AuditLog, PaginationMeta } from "@/types";
import { PAGE_SIZE } from "@/utils/config/variables";
import { formatTanggal } from "@/utils/helpers";

// cilo.audit_logs.module enum.
const MODULE_OPTIONS: SelectOption[] = [
  { value: "PERCAKAPAN", label: "Percakapan" },
  { value: "KNOWLEDGE_BASE", label: "Knowledge Base" },
  { value: "PENGATURAN", label: "Pengaturan" },
  { value: "SISTEM", label: "Sistem" },
];

// cilo.audit_logs.result enum.
const RESULT_OPTIONS: SelectOption[] = [
  { value: "BERHASIL", label: "Berhasil" },
  { value: "GAGAL", label: "Gagal" },
];

const moduleLabels = new Map(
  MODULE_OPTIONS.map((option) => [option.value, option.label])
);

function auditTarget(log: AuditLog): string {
  if (!log.entity_type && !log.entity_id) return "-";
  return [log.entity_type, log.entity_id].filter(Boolean).join(" · ");
}

export function AuditLogSection() {
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [query, setQuery] = useState({
    module: "",
    result: "",
    start: "",
    end: "",
    page: 1,
  });

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    listAuditLogs({
      module: query.module || undefined,
      result: query.result || undefined,
      start: query.start || undefined,
      end: query.end || undefined,
      page: query.page,
      page_size: PAGE_SIZE,
    })
      .then((result) => {
        if (!active) return;
        setLogs(result.items);
        setMeta(result.meta);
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
  }, [query, reloadKey]);

  function refresh() {
    setError(null);
    setLoading(true);
    setReloadKey((key) => key + 1);
  }

  return (
    <div className="rounded-2xl border border-slate-200 bg-white shadow-sm">
      <div className="border-b border-slate-100 p-4">
        <div className="mb-4">
          <h2 className="text-sm font-semibold text-slate-900">Audit Log</h2>
          <p className="text-xs text-slate-500">
            Jejak aktivitas admin pada sistem
          </p>
        </div>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Select
            name="audit-module"
            placeholder="Semua Modul"
            options={MODULE_OPTIONS}
            value={query.module}
            onChange={(event) =>
              setQuery((prev) => ({ ...prev, module: event.target.value, page: 1 }))
            }
          />
          <Select
            name="audit-result"
            placeholder="Semua Hasil"
            options={RESULT_OPTIONS}
            value={query.result}
            onChange={(event) =>
              setQuery((prev) => ({ ...prev, result: event.target.value, page: 1 }))
            }
          />
          <Input
            label="Dari Tanggal"
            name="audit-start"
            type="date"
            value={query.start}
            onChange={(event) =>
              setQuery((prev) => ({ ...prev, start: event.target.value, page: 1 }))
            }
          />
          <Input
            label="Sampai Tanggal"
            name="audit-end"
            type="date"
            value={query.end}
            onChange={(event) =>
              setQuery((prev) => ({ ...prev, end: event.target.value, page: 1 }))
            }
          />
        </div>
      </div>

      {error ? (
        <div className="flex flex-col items-center gap-3 px-4 py-12 text-center">
          <p className="text-sm text-rose-600">{error}</p>
          <Button variant="secondary" size="sm" onClick={refresh}>
            <RefreshCw className="h-3.5 w-3.5" />
            Coba Lagi
          </Button>
        </div>
      ) : loading ? (
        <div className="flex items-center justify-center gap-2 py-16 text-sm text-slate-500">
          <Spinner />
          Memuat audit log...
        </div>
      ) : logs.length === 0 ? (
        <EmptyState
          title="Belum ada aktivitas"
          description="Aktivitas admin akan tercatat di sini."
        />
      ) : (
        <>
          <Table>
            <TableHead
              columns={["Waktu", "Aksi", "Modul", "Target", "IP", "Hasil"]}
            />
            <TableBody>
              {logs.map((log) => (
                <TableRow key={log.id}>
                  <TableCell className="whitespace-nowrap text-slate-500">
                    {formatTanggal(log.created_at)}
                  </TableCell>
                  <TableCell className="font-mono text-xs text-slate-600">
                    {log.action}
                  </TableCell>
                  <TableCell className="text-slate-500">
                    {moduleLabels.get(log.module) ?? log.module}
                  </TableCell>
                  <TableCell className="max-w-[16rem] truncate text-xs text-slate-500">
                    {auditTarget(log)}
                  </TableCell>
                  <TableCell className="whitespace-nowrap text-xs text-slate-400">
                    {log.ip ?? "-"}
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={log.result} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <Pagination
            meta={meta}
            disabled={loading}
            onPageChange={(page) => setQuery((prev) => ({ ...prev, page }))}
          />
        </>
      )}
    </div>
  );
}
