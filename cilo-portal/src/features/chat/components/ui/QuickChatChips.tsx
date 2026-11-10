"use client";

import type { QuickChat } from "@/types";
import { cn } from "@/utils/helpers";

/**
 * Capsule quick-chat prompt chips (rounded-full).
 * With `onPick` they are interactive buttons; otherwise static preview pills.
 */
export function QuickChatChips({
  chips,
  loading,
  onPick,
  className,
}: {
  chips: QuickChat[];
  loading?: boolean;
  onPick?: (chat: QuickChat) => void;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "-mx-4 flex gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden",
        className,
      )}
    >
      {loading ? (
        <>
          {[96, 128, 112, 104].map((width, index) => (
            <span
              key={index}
              style={{ width }}
              className="h-9 shrink-0 animate-pulse rounded-full bg-slate-200/70"
            />
          ))}
        </>
      ) : onPick ? (
        chips.map((chip) => (
          <button
            key={chip.id}
            type="button"
            onClick={() => onPick(chip)}
            title={chip.message}
            className="shrink-0 whitespace-nowrap rounded-full border border-indigo-100 bg-white px-4 py-2 text-xs font-medium text-indigo-700 shadow-sm transition-colors hover:border-indigo-300 hover:bg-indigo-50"
          >
            {chip.title}
          </button>
        ))
      ) : (
        chips.map((chip) => (
          <span
            key={chip.id}
            className="shrink-0 whitespace-nowrap rounded-full border border-slate-200 bg-white px-4 py-2 text-xs font-medium text-slate-600 shadow-sm"
          >
            {chip.title}
          </span>
        ))
      )}
    </div>
  );
}
