"use client";

import { useQuickChats } from "@/features/web/hooks/useQuickChats";
import { CiloAvatar } from "./CiloAvatar";
import { QuickChatChips } from "./QuickChatChips";

/** Empty-state greeting with horizontally scrollable quick-chat chips. */
export function WelcomeState({
  userName,
  onPickPrompt,
}: {
  userName: string;
  onPickPrompt: (prompt: string) => void;
}) {
  const { chips, loading } = useQuickChats();

  return (
    <div className="flex flex-col items-center pt-8 text-center sm:pt-14">
      <CiloAvatar className="size-14 rounded-2xl shadow-lg shadow-indigo-500/25" />
      <h1 className="mt-5 text-2xl font-bold tracking-tight text-slate-900">
        Halo{userName ? `, ${userName}` : ""}! <span aria-hidden>👋</span>
      </h1>
      <p className="mt-1.5 text-sm text-slate-500">Ada yang bisa saya bantu?</p>

      <div className="mt-9 w-full text-left">
        <p className="mb-3 ml-4 text-xs font-semibold uppercase tracking-wider text-slate-400">
          Coba tanyakan
        </p>
        <QuickChatChips
          chips={chips}
          loading={loading}
          onPick={(chat) => onPickPrompt(chat.shortcut || chat.prompt)}
        />
      </div>
    </div>
  );
}
