"use client";

import { useWelcome } from "@/features/web/hooks/useWelcome";
import { useSession } from "@/features/web/hooks/useSession";
import { CiloAvatar } from "./CiloAvatar";
import { QuickChatChips } from "./QuickChatChips";
import { firstName } from "@/utils/helpers";

/**
 * Empty-state opening of a new conversation. Greeting, intro, and chips are
 * served by the backend (GET /v1/portal/welcome, DROID.md); the session name
 * is only a display fallback when the endpoint fails.
 */
export function WelcomeState({
  onPickPrompt,
}: {
  onPickPrompt: (prompt: string) => void;
}) {
  const user = useSession((state) => state.user);
  const { greeting, intro, chips, loading } = useWelcome();

  const greetingText = greeting ?? `Halo${user?.name ? `, ${firstName(user.name)}` : ""}! 👋`;
  const introText =
    intro ??
    "Aku Cilo, asisten kepegawaianmu. Ada yang bisa aku bantu seputar kepegawaian hari ini? Kamu juga bisa kirim foto atau dokumen ya! 😊";

  return (
    <div className="flex flex-col items-center pt-8 text-center sm:pt-14">
      <CiloAvatar className="size-14 rounded-2xl shadow-lg shadow-indigo-500/25" />
      <h1 className="mt-5 text-2xl font-bold tracking-tight text-slate-900">
        {greetingText}
      </h1>
      <p className="mt-1.5 max-w-md text-sm leading-relaxed text-slate-500">
        {introText}
      </p>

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
