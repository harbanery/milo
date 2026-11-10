"use client";

import type { ChatMessage } from "@/types";
import { AssistantBubbles } from "./AssistantBubbles";

/**
 * One chat turn: user messages render as a single indigo bubble on the right;
 * Cilo's replies render as an ordered stack of separate bubbles on the left
 * (DROID.md), with citations and the optional quick-chat block.
 */
export function MessageBubble({
  message,
  onPickPrompt,
  onOpenContacts,
}: {
  message: ChatMessage;
  onPickPrompt: (prompt: string) => void;
  onOpenContacts: () => void;
}) {
  if (message.sender === "USER") {
    return (
      <div className="flex justify-end">
        <div className="max-w-[85%] whitespace-pre-wrap rounded-2xl rounded-tr-sm bg-indigo-600 px-4 py-2.5 text-sm leading-relaxed text-white shadow-sm shadow-indigo-600/20">
          {message.text}
        </div>
      </div>
    );
  }

  const bubbles =
    message.bubbles && message.bubbles.length > 0
      ? message.bubbles
      : [{ type: "text" as const, text: message.text }];

  return (
    <AssistantBubbles
      bubbles={bubbles}
      citations={message.citations ?? []}
      onPickPrompt={onPickPrompt}
      onOpenContacts={onOpenContacts}
    />
  );
}
