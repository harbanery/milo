"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Eye, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input } from "@/components/ui/Input";
import { Notice } from "@/components/ui/Notice";
import { Pagination } from "@/components/ui/Pagination";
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
import { listConversations } from "@/services/conversations";
import type { Conversation, PaginationMeta } from "@/types";
import { PAGE_SIZE } from "@/utils/config/variables";
import { formatTanggal } from "@/utils/helpers";

function conversationUserName(conversation: Conversation): string {
  return conversation.user_name ?? "-";
}

export function ConversationListSection() {
  const router = useRouter();
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [searchInput, setSearchInput] = useState("");
  const [query, setQuery] = useState({ search: "", page: 1 });

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    listConversations({
      search: query.search || undefined,
      page: query.page,
      page_size: PAGE_SIZE,
    })
      .then((result) => {
        if (!active) return;
        setConversations(result.items);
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

  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery((prev) => ({ ...prev, search: searchInput.trim(), page: 1 }));
    }, 400);
    return () => clearTimeout(timer);
  }, [searchInput]);

  function refresh() {
    setError(null);
    setLoading(true);
    setReloadKey((key) => key + 1);
  }

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold text-slate-900">Percakapan</h1>
        <p className="text-sm text-slate-500">
          Riwayat percakapan antara pengguna dan chatbot
        </p>
      </div>
      <div className="rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-100 p-4">
          {error ? (
            <Notice type="error" message={error} onClose={() => setError(null)} />
          ) : null}
          <div className="w-full max-w-sm">
            <Input
              name="conversation-search"
              placeholder="Cari kode, nama, atau NIK pengguna..."
              value={searchInput}
              onChange={(event) => setSearchInput(event.target.value)}
            />
          </div>
        </div>

        {loading ? (
          <div className="flex items-center justify-center gap-2 py-16 text-sm text-slate-500">
            <Spinner />
            Memuat percakapan...
          </div>
        ) : error && conversations.length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-4 py-12 text-center">
            <p className="text-sm text-rose-600">{error}</p>
            <Button variant="secondary" size="sm" onClick={refresh}>
              <RefreshCw className="h-3.5 w-3.5" />
              Coba Lagi
            </Button>
          </div>
        ) : conversations.length === 0 ? (
          <EmptyState
            title="Belum ada percakapan"
            description="Riwayat percakapan akan tampil di sini setelah pengguna mulai menggunakan portal."
          />
        ) : (
          <>
            <Table>
              <TableHead
                columns={[
                  "Kode",
                  "Pengguna",
                  "Unit",
                  "Mulai",
                  "Jumlah Pesan",
                  "Status",
                  "Aksi",
                ]}
              />
              <TableBody>
                {conversations.map((conversation) => (
                  <TableRow key={conversation.id}>
                    <TableCell>
                      <span className="rounded-md bg-slate-100 px-2 py-1 font-mono text-xs font-medium text-slate-600">
                        {conversation.code || "-"}
                      </span>
                    </TableCell>
                    <TableCell className="font-medium text-slate-800">
                      <p>{conversationUserName(conversation)}</p>
                      <p className="text-xs font-normal text-slate-400">
                        {conversation.user_nik ?? "-"}
                      </p>
                    </TableCell>
                    <TableCell className="text-slate-500">
                      {conversation.user_unit ?? "-"}
                    </TableCell>
                    <TableCell className="whitespace-nowrap text-slate-500">
                      {formatTanggal(
                        conversation.started_at ?? conversation.created_at
                      )}
                    </TableCell>
                    <TableCell className="text-slate-500">
                      {conversation.total_messages}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={conversation.status} />
                    </TableCell>
                    <TableCell>
                      <button
                        type="button"
                        title="Lihat detail"
                        onClick={() =>
                          router.push(`/conversations/${conversation.id}`)
                        }
                        className="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700"
                      >
                        <Eye className="h-4 w-4" />
                      </button>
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
    </div>
  );
}
