"use client";

import { useState } from "react";
import type { QuickChat, QuickChatGroup } from "@/types";
import { QuickChatChips } from "./QuickChatChips";

/**
 * Two-level quick chat (DROID.md item 9): the first chip row renders the
 * quick-chat CATEGORIES; clicking one reveals that category's quick chats
 * (with a back link to the category row). Used by the welcome state and the
 * quick_chat_groups bubble of assistant replies.
 */
export function QuickChatGroupsBlock({
  groups,
  onPickPrompt,
  title = "Fitur Quick Chat",
  className,
}: {
  groups: QuickChatGroup[];
  onPickPrompt: (prompt: string) => void;
  /** Section label; pass "" to render the chips without a heading. */
  title?: string;
  className?: string;
}) {
  const [activeId, setActiveId] = useState<string | null>(null);

  if (groups.length === 0) return null;

  // Single category with chats: skip the extra hop, show the chats directly.
  if (groups.length === 1) {
    return (
      <div className={className}>
        {title ? (
          <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-slate-400">
            {title} · {groups[0].name}
          </p>
        ) : null}
        {/* Item 12: send the quick chat QUESTION (chat.message), not the
            shortcut — same RAG/fallback flow as mobile. */}
        <QuickChatChips
          chips={groups[0].quick_chats}
          onPick={(chat) => onPickPrompt(chat.message)}
        />
      </div>
    );
  }

  const keyOf = (group: QuickChatGroup) => group.id ?? `name:${group.name}`;
  const active = groups.find((group) => keyOf(group) === activeId) ?? null;

  // Item 12: send the quick chat QUESTION (chat.message), not the shortcut.
  const pick = (chat: QuickChat) => onPickPrompt(chat.message);

  return (
    <div className={className}>
      {title ? (
        <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-slate-400">
          {title}
        </p>
      ) : null}
      {active ? (
        <div className="space-y-2">
          <button
            type="button"
            onClick={() => setActiveId(null)}
            className="inline-flex items-center gap-1 text-xs font-medium text-slate-400 transition-colors hover:text-indigo-600"
          >
            <span aria-hidden>‹</span> Semua kategori
          </button>
          <p className="text-xs font-semibold text-indigo-700">{active.name}</p>
          <QuickChatChips chips={active.quick_chats} onPick={pick} />
        </div>
      ) : (
        <div className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
          {groups.map((group) => (
            <button
              key={keyOf(group)}
              type="button"
              onClick={() => setActiveId(keyOf(group))}
              className="flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border border-indigo-200 bg-indigo-50/60 px-4 py-2 text-xs font-semibold text-indigo-700 shadow-sm transition-colors hover:border-indigo-400 hover:bg-indigo-100"
            >
              {group.name}
              <span className="text-[10px] font-medium text-indigo-400">
                {group.quick_chats.length}
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
