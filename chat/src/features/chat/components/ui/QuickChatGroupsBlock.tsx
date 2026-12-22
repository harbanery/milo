"use client";

import type { QuickChatGroup } from "@/types";

/**
 * Two-level quick chat (DROID.md conversations item 1 + item 9): the chip
 * row renders the quick-chat CATEGORIES — even when only one category
 * exists. Picking a category does not expand inline: it sends the category
 * NAME through POST /v1/chat (shown as the user's bubble), and the backend
 * answers with the topic bubbles — a greeting plus the category's quick
 * chats as chips when it has any (or text-only bubbles when it has none).
 * Used by the welcome state and the quick_chat_groups bubble of assistant
 * replies.
 */
export function QuickChatGroupsBlock({
  groups,
  onPickGroup,
  title = "Fitur Quick Chat",
  className,
}: {
  groups: QuickChatGroup[];
  /** Called with the picked category; opens the backend topic bubbles. */
  onPickGroup: (group: QuickChatGroup) => void;
  /** Section label; pass "" to render the chips without a heading. */
  title?: string;
  className?: string;
}) {
  if (groups.length === 0) return null;

  const keyOf = (group: QuickChatGroup) => group.id ?? `name:${group.name}`;

  return (
    <div className={className}>
      {title ? (
        <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-slate-400">
          {title}
        </p>
      ) : null}
      <div className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        {groups.map((group) => (
          <button
            key={keyOf(group)}
            type="button"
            onClick={() => onPickGroup(group)}
            className="flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border border-indigo-200 bg-indigo-50/60 px-4 py-2 text-xs font-semibold text-indigo-700 shadow-sm transition-colors hover:border-indigo-400 hover:bg-indigo-100"
          >
            {group.name}
            <span className="text-[10px] font-medium text-indigo-400">
              {group.quick_chats.length}
            </span>
          </button>
        ))}
      </div>
    </div>
  );
}
