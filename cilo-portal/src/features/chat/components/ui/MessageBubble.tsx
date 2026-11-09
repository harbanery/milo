"use client";

import type { ChatMessage } from "@/types";
import { AnswerText } from "./AnswerText";
import { CitationChips } from "./CitationChips";
import { CiloAvatar } from "./CiloAvatar";
import { FeedbackRow } from "./FeedbackRow";

/**
 * Chat bubble: user on the right (indigo), Cilo on the left (white card)
 * with citations, collapsible source panels and feedback buttons.
 */
export function MessageBubble({
  message,
  onOpenContacts,
}: {
  message: ChatMessage;
  onOpenContacts: () => void;
}) {
  if (message.role === "user") {
    return (
      <div className="flex justify-end">
        <div className="max-w-[85%] whitespace-pre-wrap rounded-2xl rounded-tr-sm bg-indigo-600 px-4 py-2.5 text-sm leading-relaxed text-white shadow-sm shadow-indigo-600/20">
          {message.content}
        </div>
      </div>
    );
  }

  return (
    <div className="flex items-end gap-3">
      <CiloAvatar className="size-8" />
      <div className="max-w-[85%] space-y-3">
        <div className="rounded-2xl rounded-tl-sm border border-slate-200 bg-white px-4 py-3 shadow-sm">
          <AnswerText content={message.content} />
        </div>
        {(message.citations?.length ?? 0) > 0 && (
          <CitationChips
            citations={message.citations ?? []}
            onOpenContacts={onOpenContacts}
          />
        )}
        <FeedbackRow message={message} />
      </div>
    </div>
  );
}
