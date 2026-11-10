"use client";

import type { ChatMessage } from "@/types";
import { MessageBubble } from "./MessageBubble";
import { TypingIndicator } from "./TypingIndicator";

export function MessageList({
  messages,
  sending,
  onPickPrompt,
  onOpenContacts,
}: {
  messages: ChatMessage[];
  sending: boolean;
  onPickPrompt: (prompt: string) => void;
  onOpenContacts: () => void;
}) {
  return (
    <div className="space-y-6">
      {messages.map((message) => (
        <MessageBubble
          key={message.id}
          message={message}
          onPickPrompt={onPickPrompt}
          onOpenContacts={onOpenContacts}
        />
      ))}
      {sending && <TypingIndicator />}
    </div>
  );
}
