"use client";

import { useEffect, useState } from "react";
import { MessagesSquare, Plus, X } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { EmptyState } from "@/components/ui/EmptyState";
import { Spinner } from "@/components/ui/Spinner";
import { useChatStore } from "@/features/chat/store";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { ConversationSummary } from "@/types";
import { cn, formatRelativeTime } from "@/utils/helpers";

/**
 * Left drawer listing the user's conversation history
 * (GET /v1/chat/conversations); clicking one loads its messages.
 */
export function HistoryDrawer({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const conversationId = useChatStore((state) => state.conversationId);
  const loadConversation = useChatStore((state) => state.loadConversation);
  const resetConversation = useChatStore((state) => state.resetConversation);

  const [items, setItems] = useState<ConversationSummary[]>([]);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    let active = true;
    const load = async () => {
      try {
        const data = await chatService.conversations();
        if (!active) return;
        setItems(data ?? []);
        setError(null);
        setStatus("ready");
      } catch (err) {
        if (!active) return;
        setError(getApiErrorMessage(err, "Gagal memuat riwayat percakapan."));
        setStatus("error");
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [open]);

  if (!open) return null;

  const handlePick = (id: string) => {
    void loadConversation(id);
    onClose();
  };

  const handleNew = () => {
    resetConversation();
    onClose();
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

        <div className="flex-1 overflow-y-auto px-3 pb-4">
          {status === "loading" ? (
            <div className="flex justify-center py-12">
              <Spinner className="size-6 text-indigo-500" />
            </div>
          ) : error ? (
            <EmptyState
              icon={<MessagesSquare className="size-6" />}
              title="Gagal memuat riwayat"
              description={error}
            />
          ) : items.length === 0 ? (
            <EmptyState
              icon={<MessagesSquare className="size-6" />}
              title="Belum ada percakapan"
              description="Riwayat percakapan Anda akan tampil di sini."
            />
          ) : (
            <ul className="space-y-1">
              {items.map((item) => {
                const active = item.id === conversationId;
                return (
                  <li key={item.id}>
                    <button
                      type="button"
                      onClick={() => handlePick(item.id)}
                      className={cn(
                        "w-full rounded-xl px-3 py-2.5 text-left transition-colors",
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
                      <p className="mt-0.5 flex items-center gap-1.5 text-xs text-slate-400">
                        <span>{formatRelativeTime(item.last_message_at)}</span>
                        <span aria-hidden>·</span>
                        <span>{item.message_count} pesan</span>
                      </p>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </aside>
    </div>
  );
}
