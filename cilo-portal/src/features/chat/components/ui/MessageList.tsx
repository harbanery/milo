"use client";

import type { ChatMessage } from "@/types";
import { MessageBubble } from "./MessageBubble";
import { TypingIndicator } from "./TypingIndicator";

export function MessageList({
  messages,
  sending,
  onOpenContacts,
}: {
  messages: ChatMessage[];
  sending: boolean;
  onOpenContacts: () => void;
}) {
  return (
    <div className="space-y-6">
      {messages.map((message) => (
        <MessageBubble
          key={message.id}
          message={message}
          onOpenContacts={onOpenContacts}
        />
      ))}
      {sending && <TypingIndicator />}
    </div>
  );
}
