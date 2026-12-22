"use client";

import type { ChatMessage, QuickChatGroup } from "@/types";
import { AnswerText } from "./AnswerText";
import { AssistantBubbles } from "./AssistantBubbles";
import { MiloAvatar } from "./MiloAvatar";

/**
 * One chat turn: user messages render as a single indigo bubble on the right;
 * Milo's replies render as an ordered stack of separate bubbles on the left
 * (DROID.md), with citations and the optional quick-chat block. The
 * synthesized welcome turn (DROID.md conversations item 2) renders centered
 * like the live welcome screen.
 */
export function MessageBubble({
  message,
  onPickPrompt,
  onPickGroup,
  onOpenContacts,
}: {
  message: ChatMessage;
  onPickPrompt: (prompt: string) => void;
  onPickGroup: (group: QuickChatGroup) => void;
  onOpenContacts: () => void;
}) {
  if (message.is_welcome) {
    const greeting = message.bubbles?.[0]?.text ?? message.text;
    const intro = message.bubbles?.[1]?.text ?? "";
    return (
      <div className="flex flex-col items-center pt-2 text-center">
        <MiloAvatar className="size-11 rounded-2xl shadow-lg shadow-indigo-500/25" />
        <p className="mt-3 text-lg font-bold tracking-tight text-slate-900">
          {greeting}
        </p>
        {intro ? (
          <p className="mt-1 max-w-md text-sm leading-relaxed text-slate-500">
            <AnswerText content={intro} />
          </p>
        ) : null}
      </div>
    );
  }

  if (message.sender === "USER") {
    return (
      <div className="flex justify-end">
        <div className="flex max-w-[85%] flex-col items-end gap-1.5">
          {message.image_url && (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={message.image_url}
              alt="Gambar terlampir"
              className="max-h-64 rounded-2xl rounded-tr-sm border border-indigo-200 object-cover shadow-sm"
            />
          )}
          {message.text && (
            <div className="whitespace-pre-wrap rounded-2xl rounded-tr-sm bg-indigo-600 px-4 py-2.5 text-sm leading-relaxed text-white shadow-sm shadow-indigo-600/20">
              {message.text}
            </div>
          )}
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
      onPickGroup={onPickGroup}
      onOpenContacts={onOpenContacts}
    />
  );
}
