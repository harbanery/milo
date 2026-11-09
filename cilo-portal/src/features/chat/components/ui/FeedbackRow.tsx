"use client";

import { useState } from "react";
import { ThumbsDown, ThumbsUp } from "lucide-react";
import { useChatStore } from "@/features/chat/store";
import type { ChatMessage } from "@/types";
import { cn } from "@/utils/helpers";

/** 👍/👎 feedback under each assistant message (POST /v1/chat/feedback). */
export function FeedbackRow({ message }: { message: ChatMessage }) {
  const rateMessage = useChatStore((state) => state.rateMessage);
  const [pending, setPending] = useState(false);
  const rating = message.feedback ?? null;

  const handle = async (value: "up" | "down") => {
    if (pending || rating) return;
    setPending(true);
    await rateMessage(message.id, value);
    setPending(false);
  };

  return (
    <div className="flex items-center gap-1.5">
      <span className="mr-1 text-xs text-slate-400">
        Apakah jawaban ini membantu?
      </span>
      <button
        type="button"
        onClick={() => handle("up")}
        disabled={pending || rating !== null}
        aria-label="Jawaban membantu"
        aria-pressed={rating === "up"}
        className={cn(
          "rounded-lg border border-transparent p-1.5 transition-colors disabled:pointer-events-none",
          rating === "up"
            ? "bg-indigo-50 text-indigo-600"
            : "text-slate-400 hover:bg-slate-100 hover:text-slate-600",
        )}
      >
        <ThumbsUp className="size-4" aria-hidden />
      </button>
      <button
        type="button"
        onClick={() => handle("down")}
        disabled={pending || rating !== null}
        aria-label="Jawaban tidak membantu"
        aria-pressed={rating === "down"}
        className={cn(
          "rounded-lg border border-transparent p-1.5 transition-colors disabled:pointer-events-none",
          rating === "down"
            ? "bg-indigo-50 text-indigo-600"
            : "text-slate-400 hover:bg-slate-100 hover:text-slate-600",
        )}
      >
        <ThumbsDown className="size-4" aria-hidden />
      </button>
    </div>
  );
}
