"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Send } from "lucide-react";
import { useChatStore } from "@/features/chat/store";

/**
 * Sticky bottom composer: auto-growing textarea, Enter sends,
 * Shift+Enter inserts a newline. Disabled while awaiting a reply.
 */
export function ChatInput() {
  const sending = useChatStore((state) => state.sending);
  const sendMessage = useChatStore((state) => state.sendMessage);
  const [value, setValue] = useState("");
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const resize = useCallback(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, []);

  useEffect(() => {
    resize();
  }, [value, resize]);

  const submit = () => {
    const text = value.trim();
    if (!text || sending) return;
    setValue("");
    void sendMessage(text);
  };

  return (
    <div className="border-t border-slate-200 bg-white/80 backdrop-blur">
      <form
        className="mx-auto w-full max-w-3xl px-4 py-3"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <div className="flex items-end gap-2 rounded-2xl border border-slate-200 bg-white p-2 shadow-sm transition-colors focus-within:border-indigo-300">
          <textarea
            ref={textareaRef}
            rows={1}
            value={value}
            onChange={(event) => setValue(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                submit();
              }
            }}
            placeholder="Tulis pertanyaan Anda tentang kepegawaian…"
            aria-label="Pesan untuk Cilo"
            className="max-h-40 min-h-10 flex-1 resize-none bg-transparent px-2 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none"
          />
          <button
            type="submit"
            disabled={sending || !value.trim()}
            aria-label="Kirim pesan"
            className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-r from-indigo-500 to-violet-600 text-white shadow-sm shadow-indigo-500/25 transition-opacity hover:opacity-90 disabled:opacity-40"
          >
            <Send className="size-4.5" aria-hidden />
          </button>
        </div>
        <p className="mt-2 text-center text-[11px] text-slate-400">
          Tekan Enter untuk mengirim, Shift+Enter untuk baris baru.
        </p>
      </form>
    </div>
  );
}
