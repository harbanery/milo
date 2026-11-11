"use client";

import type { Bubble, Citation, QuickChat, QuickChatGroup } from "@/types";
import { AnswerText } from "./AnswerText";
import { CitationChips } from "./CitationChips";
import { CiloAvatar } from "./CiloAvatar";
import { QuickChatChips } from "./QuickChatChips";
import { QuickChatGroupsBlock } from "./QuickChatGroupsBlock";

/**
 * Renders one assistant message as an ordered stack of separate bubbles
 * (DROID.md): each text part is its own bubble, the quick-chat part is a
 * "Fitur Quick Chat" block outside the bubble (two-level: picking a category
 * opens the backend topic bubbles, DROID.md conversations item 1), and the
 * contact part carries an inline Kontak button. Citation chips follow below.
 */
export function AssistantBubbles({
  bubbles,
  citations,
  onPickPrompt,
  onPickGroup,
  onOpenContacts,
}: {
  bubbles: Bubble[];
  citations: Citation[];
  onPickPrompt: (prompt: string) => void;
  /** Opens a quick-chat category via the backend topic endpoint. */
  onPickGroup: (group: QuickChatGroup) => void;
  onOpenContacts: () => void;
}) {
  const hasCitations = citations.length > 0;

  return (
    <div className="flex items-end gap-3">
      <CiloAvatar className="size-8" />
      <div className="max-w-[85%] space-y-3">
        {bubbles.map((bubble, index) => {
          if (bubble.type === "quick_chat_groups") {
            return (
              <QuickChatGroupsBlock
                key={index}
                groups={bubble.quick_chat_groups ?? []}
                onPickGroup={onPickGroup}
              />
            );
          }

          if (bubble.type === "quick_chats") {
            return (
              <QuickChatBlock
                key={index}
                chips={bubble.quick_chats ?? []}
                text={bubble.text}
                onPickPrompt={onPickPrompt}
              />
            );
          }

          if (bubble.type === "contact") {
            return (
              <div
                key={index}
                className="rounded-2xl rounded-tl-sm border border-slate-200 bg-white px-4 py-3 shadow-sm"
              >
                <p className="text-sm leading-relaxed text-slate-700">
                  {bubble.text}{" "}
                  <button
                    type="button"
                    onClick={onOpenContacts}
                    className="inline-flex items-center rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 text-xs font-semibold text-indigo-700 transition-colors hover:border-indigo-300 hover:bg-indigo-100"
                  >
                    Kontak
                  </button>
                </p>
                {bubble.contact ? (
                  <div className="mt-3 rounded-xl bg-slate-50 px-3.5 py-2.5">
                    <p className="text-sm font-semibold text-slate-800">
                      {bubble.contact.category_name}
                    </p>
                    <p className="text-xs text-slate-500">
                      {bubble.contact.contact_name}
                      {bubble.contact.service_hours
                        ? ` · ${bubble.contact.service_hours}`
                        : ""}
                    </p>
                    {bubble.contact.phone ? (
                      <a
                        href={`tel:${bubble.contact.phone}`}
                        className="mt-0.5 inline-block text-xs font-medium text-indigo-600 hover:underline"
                      >
                        {bubble.contact.phone}
                      </a>
                    ) : null}
                  </div>
                ) : null}
              </div>
            );
          }

          // Default: text bubble. The quick-chat hint renders its labels as
          // inline links when the bubble carries quick chats.
          return (
            <div
              key={index}
              className="rounded-2xl rounded-tl-sm border border-slate-200 bg-white px-4 py-3 shadow-sm"
            >
              {bubble.quick_chats && bubble.quick_chats.length > 0 ? (
                <HintWithLinks
                  template={bubble.text ?? ""}
                  chats={bubble.quick_chats}
                  onPickPrompt={onPickPrompt}
                />
              ) : (
                <AnswerText content={bubble.text ?? ""} />
              )}
            </div>
          );
        })}

        {hasCitations && (
          <CitationChips citations={citations} onOpenContacts={onOpenContacts} />
        )}
      </div>
    </div>
  );
}

/**
 * "Fitur Quick Chat" block rendered outside the bubble. When the bubble
 * carries text (DROID.md conversations item 1: "Kamu dapat menanyakan ... :")
 * it renders as its own bubble right above the chips.
 */
function QuickChatBlock({
  chips,
  text,
  onPickPrompt,
}: {
  chips: QuickChat[];
  text?: string;
  onPickPrompt: (prompt: string) => void;
}) {
  if (chips.length === 0) return null;
  return (
    <div className="space-y-3">
      {text ? (
        <div className="rounded-2xl rounded-tl-sm border border-slate-200 bg-white px-4 py-3 shadow-sm">
          <AnswerText content={text} />
        </div>
      ) : null}
      <div>
        <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-slate-400">
          Fitur Quick Chat
        </p>
        {/* DROID.md item 3: a pick sends the quick chat TITLE — the bubble
            shows what is asked; message/shortcut only work as typed text. */}
        <QuickChatChips
          chips={chips}
          onPick={(chat) => onPickPrompt(chat.title)}
        />
      </div>
    </div>
  );
}

/**
 * Render a hint template with the {quick_chats} placeholder replaced by the
 * actual quick-chat labels as inline links spanning their own bubbles.
 */
function HintWithLinks({
  template,
  chats,
  onPickPrompt,
}: {
  template: string;
  chats: QuickChat[];
  onPickPrompt: (prompt: string) => void;
}) {
  const [prefix, suffix] = template.split("{quick_chats}");
  if (suffix === undefined) {
    return <AnswerText content={template} />;
  }

  return (
    <p className="text-sm leading-relaxed text-slate-700">
      {prefix?.trimEnd()}{" "}
      {chats.map((chat, index) => (
        <span key={chat.id}>
          <button
            type="button"
            onClick={() => onPickPrompt(chat.title)}
            className="font-semibold text-indigo-600 underline decoration-indigo-300 underline-offset-2 transition-colors hover:text-indigo-700"
          >
            {chat.title}
          </button>
          {index < chats.length - 1 ? ", " : ""}
        </span>
      ))}{" "}
      {suffix?.trimStart()}
    </p>
  );
}
