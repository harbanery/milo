"use client";

import { useEffect, useState } from "react";
import { useWelcome } from "@/features/web/hooks/useWelcome";
import { useSession } from "@/features/web/hooks/useSession";
import { CiloAvatar } from "./CiloAvatar";
import { QuickChatChips } from "./QuickChatChips";
import { QuickChatGroupsBlock } from "./QuickChatGroupsBlock";
import { firstName } from "@/utils/helpers";

/** Compact bouncing-dots bubble for the staged welcome reveal. */
function StagedDots() {
  return (
    <div
      className="mt-3 flex items-center gap-1.5"
      aria-label="Cilo sedang mengetik"
    >
      {[0, 1, 2].map((index) => (
        <span
          key={index}
          className="typing-dot"
          style={{ animationDelay: `${index * 0.15}s` }}
        />
      ))}
    </div>
  );
}

/**
 * Empty-state opening of a new conversation (DROID.md flow): the greeting
 * "Halo, Arif! 👋" appears first, a brief loading, then the intro text,
 * another loading, then the quick-chat chips. Greeting, intro, and chips are
 * served by the backend (GET /v1/portal/welcome or /v1/mobile/welcome); the
 * session name is only a display fallback when the endpoint fails.
 */
export function WelcomeState({
  onPickPrompt,
}: {
  onPickPrompt: (prompt: string) => void;
}) {
  const user = useSession((state) => state.user);
  const { greeting, intro, chips, groups, loading } = useWelcome();

  // Fallback mode (welcome endpoint failed): render everything at once.
  const fallback = !loading && greeting == null;

  const [showIntro, setShowIntro] = useState(false);
  const [showChips, setShowChips] = useState(false);

  useEffect(() => {
    if (fallback || loading || greeting == null) return;
    const timer = setTimeout(() => setShowIntro(true), 700);
    return () => clearTimeout(timer);
  }, [fallback, loading, greeting]);

  useEffect(() => {
    if (fallback || !showIntro) return;
    const timer = setTimeout(() => setShowChips(true), 700);
    return () => clearTimeout(timer);
  }, [fallback, showIntro]);

  const greetingText =
    greeting ?? `Halo${user?.name ? `, ${firstName(user.name)}` : ""}! 👋`;
  const introText =
    intro ??
    "Aku Cilo, asisten kepegawaianmu. Ada yang bisa aku bantu seputar kepegawaian hari ini? Kamu juga bisa kirim foto atau dokumen ya! 😊";

  if (loading) {
    return (
      <div className="flex flex-col items-center pt-8 text-center sm:pt-14">
        <CiloAvatar className="size-14 rounded-2xl shadow-lg shadow-indigo-500/25" />
        <StagedDots />
      </div>
    );
  }

  return (
    <div className="flex flex-col items-center pt-8 text-center sm:pt-14">
      <CiloAvatar className="size-14 rounded-2xl shadow-lg shadow-indigo-500/25" />
      <h1 className="mt-5 text-2xl font-bold tracking-tight text-slate-900">
        {greetingText}
      </h1>

      {fallback || showIntro ? (
        <p className="mt-1.5 max-w-md text-sm leading-relaxed text-slate-500">
          {introText}
        </p>
      ) : (
        <StagedDots />
      )}

      {(fallback || showChips) && (
        <div className="mt-9 w-full text-left">
          <p className="mb-3 ml-4 text-xs font-semibold uppercase tracking-wider text-slate-400">
            Coba tanyakan
          </p>
          {groups.length > 0 ? (
            <QuickChatGroupsBlock groups={groups} onPickPrompt={onPickPrompt} title="" />
          ) : (
            <QuickChatChips
              chips={chips}
              loading={loading}
              // DROID.md item 3: a pick sends the quick chat TITLE.
              onPick={(chat) => onPickPrompt(chat.title)}
            />
          )}
        </div>
      )}
    </div>
  );
}
