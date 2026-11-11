"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { MessagesSquare, Plus, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { EmptyState } from "@/components/ui/EmptyState";
import { Spinner } from "@/components/ui/Spinner";
import { useChatStore } from "@/features/chat/store";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { ConversationSummary } from "@/types";
import { cn, formatRelativeTime } from "@/utils/helpers";

const HISTORY_PAGE_SIZE = 10;

/**
 * Left drawer listing the user's conversation history
 * (GET /v1/chat/conversations, paginated for infinite scroll — DROID.md);
 * clicking one loads its messages, the trash button deletes it
 * (DELETE /v1/chat/conversations/:id). The content remounts each time the
 * drawer opens, so every open starts from a fresh page-1 fetch.
 */
export function HistoryDrawer({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  if (!open) return null;
  return <HistoryDrawerContent onClose={onClose} />;
}

function HistoryDrawerContent({ onClose }: { onClose: () => void }) {
  const conversationId = useChatStore((state) => state.conversationId);
  const loadConversation = useChatStore((state) => state.loadConversation);
  const resetConversation = useChatStore((state) => state.resetConversation);
  const deleteConversation = useChatStore((state) => state.deleteConversation);

  const [items, setItems] = useState<ConversationSummary[]>([]);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const listRef = useRef<HTMLDivElement>(null);

  const loadPage = useCallback(async (targetPage: number) => {
    try {
      const { data, meta } = await chatService.conversations(
        targetPage,
        HISTORY_PAGE_SIZE,
      );
      setItems((current) =>
        targetPage === 1
          ? (data ?? [])
          : [...current, ...(data ?? []).filter(
              (item) => !current.some((existing) => existing.id === item.id),
            )],
      );
      setPage(targetPage);
      setHasMore(targetPage < (meta?.total_pages ?? 1));
      setError(null);
      setStatus("ready");
    } catch (err) {
      setError(getApiErrorMessage(err, "Gagal memuat riwayat percakapan."));
      setStatus("error");
    }
  }, []);

  // Mount-time fetch of the first history page.
  useEffect(() => {
    let active = true;
    chatService
      .conversations(1, HISTORY_PAGE_SIZE)
      .then((result) => {
        if (!active) return;
        setItems(result.data ?? []);
        setPage(1);
        setHasMore(1 < (result.meta?.total_pages ?? 1));
        setError(null);
        setStatus("ready");
      })
      .catch((err) => {
        if (!active) return;
        setError(getApiErrorMessage(err, "Gagal memuat riwayat percakapan."));
        setStatus("error");
      });
    return () => {
      active = false;
    };
  }, []);

  // Infinite scroll: load the next page when the list nears its bottom.
  const handleScroll = () => {
    const el = listRef.current;
    if (!el || !hasMore || loadingMore || status !== "ready") return;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 120) {
      setLoadingMore(true);
      void loadPage(page + 1).finally(() => setLoadingMore(false));
    }
  };

  const handlePick = (id: string) => {
    void loadConversation(id);
    onClose();
  };

  const handleNew = () => {
    resetConversation();
    onClose();
  };

  const handleDelete = async (id: string) => {
    if (deletingId) return;
    if (!window.confirm("Hapus percakapan ini? Tindakan ini tidak dapat dibatalkan.")) {
      return;
    }
    setDeletingId(id);
    try {
      await deleteConversation(id);
      setItems((current) => current.filter((item) => item.id !== id));
    } catch (err) {
      setError(getApiErrorMessage(err, "Gagal menghapus percakapan."));
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <div className="fixed inset-0 z-40">
      <div
        className="absolute inset-0 bg-slate-900/40"
        onClick={onClose}
        aria-hidden
      />
      <aside className="absolute left-0 top-0 flex h-full w-80 max-w-[85vw] flex-col bg-white shadow-xl">
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3.5">
          <h2 className="text-sm font-semibold text-slate-900">
            Riwayat Percakapan
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup riwayat"
            className="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600"
          >
            <X className="size-5" aria-hidden />
          </button>
        </div>

        <div className="p-3">
          <Button size="sm" className="w-full" onClick={handleNew}>
            <Plus className="size-4" aria-hidden />
            Percakapan Baru
          </Button>
        </div>

        <div
          ref={listRef}
          onScroll={handleScroll}
          className="flex-1 overflow-y-auto px-3 pb-4"
        >
          {status === "loading" ? (
            <div className="flex justify-center py-12">
              <Spinner className="size-6 text-indigo-500" />
            </div>
          ) : status === "error" && items.length === 0 ? (
            <EmptyState
              icon={<MessagesSquare className="size-6" />}
              title="Gagal memuat riwayat"
              description={error ?? undefined}
            />
          ) : items.length === 0 ? (
            <EmptyState
              icon={<MessagesSquare className="size-6" />}
              title="Belum ada percakapan"
              description="Riwayat percakapan Anda akan tampil di sini."
            />
          ) : (
            <>
              {status === "error" && (
                <p role="alert" className="px-1 pb-2 text-xs text-red-500">
                  {error}
                </p>
              )}
              <ul className="space-y-1">
                {items.map((item) => {
                  const active = item.id === conversationId;
                  return (
                    <li key={item.id} className="group relative">
                      <button
                        type="button"
                        onClick={() => handlePick(item.id)}
                        className={cn(
                          "w-full rounded-xl px-3 py-2.5 pr-11 text-left transition-colors",
                          active ? "bg-indigo-50" : "hover:bg-slate-50",
                        )}
                      >
                        <p
                          className={cn(
                            "truncate text-sm font-medium",
                            active ? "text-indigo-700" : "text-slate-800",
                          )}
                        >
                          {item.title || item.code || "Percakapan baru"}
                        </p>
                        {item.message ? (
                          <p className="mt-0.5 truncate text-xs text-slate-500">
                            {item.message}
                          </p>
                        ) : null}
                        <p className="mt-0.5 flex items-center gap-1.5 text-xs text-slate-400">
                          <span>{formatRelativeTime(item.last_message_at)}</span>
                          <span aria-hidden>·</span>
                          <span>{item.message_count} pesan</span>
                        </p>
                      </button>
                      <button
                        type="button"
                        onClick={() => void handleDelete(item.id)}
                        disabled={deletingId === item.id}
                        aria-label={`Hapus percakapan ${item.title || item.code}`}
                        className="absolute right-2 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-slate-300 opacity-0 transition-all hover:bg-red-50 hover:text-red-500 focus-visible:opacity-100 group-hover:opacity-100 disabled:opacity-50"
                      >
                        {deletingId === item.id ? (
                          <Spinner className="size-4 text-red-400" />
                        ) : (
                          <Trash2 className="size-4" aria-hidden />
                        )}
                      </button>
                    </li>
                  );
                })}
              </ul>
              {loadingMore && (
                <div className="flex justify-center py-3">
                  <Spinner className="size-5 text-indigo-400" />
                </div>
              )}
            </>
          )}
        </div>
      </aside>
    </div>
  );
}
