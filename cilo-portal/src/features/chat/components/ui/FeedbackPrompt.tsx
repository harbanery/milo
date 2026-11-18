"use client";

import { ThumbsDown, ThumbsUp, X } from "lucide-react";
import { useChatStore } from "@/features/chat/store";

/**
 * DROID.md fix-list: rating puas/tidak puas sebagai BOOLEAN (true/false).
 * The prompt only renders when the store armed it — a BOT reply (answered
 * or unanswered/fallback) that sat without any user response for over 2
 * minutes. Voting posts POST /v1/chat/feedback; the aggregated
 * kepuasan/ketidakpuasan shows on the admin dashboard.
 */
export function FeedbackPrompt() {
  const promptMessageId = useChatStore((state) => state.feedbackPromptMessageId);
  const submitting = useChatStore((state) => state.feedbackSubmitting);
  const submitFeedback = useChatStore((state) => state.submitFeedback);
  const dismissFeedback = useChatStore((state) => state.dismissFeedback);

  if (!promptMessageId) return null;

  return (
    <div className="mx-auto w-full max-w-3xl px-4 pb-2">
      <div
        role="group"
        aria-label="Feedback jawaban"
        className="flex items-center justify-between gap-3 rounded-xl border border-indigo-100 bg-indigo-50/80 px-3.5 py-2.5"
      >
        <span className="min-w-0 text-sm text-indigo-900">
          Apakah jawaban ini memuaskan?
        </span>
        <div className="flex shrink-0 items-center gap-1.5">
          <button
            type="button"
            disabled={submitting}
            onClick={() => void submitFeedback(promptMessageId, true)}
            className="flex items-center gap-1.5 rounded-lg border border-indigo-200 bg-white px-2.5 py-1.5 text-xs font-medium text-indigo-700 transition-colors hover:bg-indigo-100 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <ThumbsUp className="size-3.5" aria-hidden />
            Puas
          </button>
          <button
            type="button"
            disabled={submitting}
            onClick={() => void submitFeedback(promptMessageId, false)}
            className="flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <ThumbsDown className="size-3.5" aria-hidden />
            Tidak Puas
          </button>
          <button
            type="button"
            disabled={submitting}
            onClick={dismissFeedback}
            aria-label="Tutup feedback"
            className="rounded-lg p-1.5 text-slate-400 transition-colors hover:text-slate-600 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <X className="size-4" aria-hidden />
          </button>
        </div>
      </div>
    </div>
  );
}
