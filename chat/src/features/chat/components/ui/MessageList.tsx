"use client";

import type { ChatMessage, QuickChatGroup } from "@/types";
import { Spinner } from "@/components/ui/Spinner";
import { MessageBubble } from "./MessageBubble";
import { TypingIndicator } from "./TypingIndicator";

export function MessageList({
  messages,
  sending,
  loadingOlder = false,
  onPickPrompt,
  onPickGroup,
  onOpenContacts,
}: {
  messages: ChatMessage[];
  sending: boolean;
  loadingOlder?: boolean;
  onPickPrompt: (prompt: string) => void;
  onPickGroup: (group: QuickChatGroup) => void;
  onOpenContacts: () => void;
}) {
  return (
    <div className="space-y-6">
      {loadingOlder && (
        <div className="flex justify-center py-2">
          <Spinner className="size-5 text-indigo-400" />
        </div>
      )}
      {messages.map((message) => (
        <MessageBubble
          key={message.id}
          message={message}
          onPickPrompt={onPickPrompt}
          onPickGroup={onPickGroup}
          onOpenContacts={onOpenContacts}
        />
      ))}
      {sending && <TypingIndicator />}
    </div>
  );
}
