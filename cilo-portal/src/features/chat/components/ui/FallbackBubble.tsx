"use client";

import { useQuickChats } from "@/features/web/hooks/useQuickChats";
import type { ChatMessage, QuickChat } from "@/types";
import { QuickChatChips } from "./QuickChatChips";

/**
 * Unanswered (fallback) reply, DROID.md layout. The bubble itself holds:
 * 1. Apology quoting the question ("... mengenai \"yaiya\" saat ini belum
 *    tersedia di sistem basis data Cilo.").
 * 2. The quick-chat hint embedding the ACTUAL quick-chat data as inline
 *    links (not the literal words "Quick Chat").
 * 4. Human Capital hint with an inline Kontak button.
 * Part 3 ("Fitur Quick Chat") is NOT part of the bubble — it renders below
 * via <FallbackQuickChats /> like the citation chips.
 */
export function FallbackBubble({
  message,
  onPickPrompt,
  onOpenContacts,
}: {
  message: ChatMessage;
  onPickPrompt: (prompt: string) => void;
  onOpenContacts: () => void;
}) {
  const fallback = message.fallback ?? null;
  const paragraphs = (message.content ?? "").split(/\n{2,}/);
  const apology = fallback?.apology ?? paragraphs[0] ?? "";
  const contactHint =
    fallback?.contact_hint ??
    (paragraphs[2] ?? "").replace(/\.$/, "") ??
    "Jika informasi yang Anda cari memerlukan konfirmasi khusus dari bagian Human Capital, Anda dapat langsung mengajukan tiket ke tim SDM";
  const hintText = fallback?.quick_chat_hint ?? null;
  const hintChats = fallback?.quick_chats ?? [];

  return (
    <div className="space-y-3">
      <p className="text-sm leading-relaxed text-slate-700">{apology}</p>

      <p className="text-sm leading-relaxed text-slate-700">
        {hintText ? (
          <>
            {renderHintWithLinks(hintText, hintChats, onPickPrompt)}
          </>
        ) : (
          paragraphs[1]
        )}
      </p>

      <p className="text-sm leading-relaxed text-slate-700">
        {contactHint}{" "}
        <button
          type="button"
          onClick={onOpenContacts}
          className="inline-flex items-center rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 text-xs font-semibold text-indigo-700 transition-colors hover:border-indigo-300 hover:bg-indigo-100"
        >
          Kontak
        </button>
      </p>
    </div>
  );
}

/**
 * Part 3 of the fallback layout (DROID.md): the "Fitur Quick Chat" block,
 * rendered OUTSIDE the bubble (below it, next to the citation chips).
 * Falls back to the public quick-chats endpoint for history messages that
 * carry no payload.
 */
export function FallbackQuickChats({
  chips,
  onPickPrompt,
}: {
  chips?: QuickChat[];
  onPickPrompt: (prompt: string) => void;
}) {
  const { chips: fetchedChips } = useQuickChats();
  const list = chips && chips.length > 0 ? chips : fetchedChips;

  return (
    <div>
      <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-slate-400">
        Fitur Quick Chat
      </p>
      <QuickChatChips
        chips={list}
        onPick={(chat) => onPickPrompt(chat.shortcut || chat.prompt)}
      />
    </div>
  );
}

/**
 * Render the hint template with the {quick_chats} placeholder replaced by
 * the actual quick-chat labels as inline links ("data-data Quick Chat",
 * DROID.md) that send the prompt when clicked.
 */
function renderHintWithLinks(
  template: string,
  chats: QuickChat[],
  onPickPrompt: (prompt: string) => void,
) {
  const [prefix, suffix] = template.split("{quick_chats}");
  if (suffix === undefined) return template;

  return (
    <>
      {prefix?.trimEnd()}{" "}
      {chats.map((chat, index) => (
        <span key={chat.id}>
          <button
            type="button"
            onClick={() => onPickPrompt(chat.shortcut || chat.prompt)}
            className="font-semibold text-indigo-600 underline decoration-indigo-300 underline-offset-2 transition-colors hover:text-indigo-700"
          >
            {chat.label}
          </button>
          {index < chats.length - 1 ? ", " : ""}
        </span>
      ))}{" "}
      {suffix?.trimStart()}
    </>
  );
}
