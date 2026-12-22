"use client";

import { useEffect, useState } from "react";
import { useWelcome } from "@/features/web/hooks/useWelcome";
import { useSession } from "@/features/web/hooks/useSession";
import type { QuickChatGroup } from "@/types";
import { MiloAvatar } from "./MiloAvatar";
import { QuickChatChips } from "./QuickChatChips";
import { QuickChatGroupsBlock } from "./QuickChatGroupsBlock";
import { TypingIndicator } from "./TypingIndicator";
import { firstName } from "@/utils/helpers";

/** Compact bouncing-dots bubble for the staged welcome reveal. */
function StagedDots() {
  return (
    <div
      className="mt-3 flex items-center gap-1.5"
      aria-label="Milo sedang mengetik"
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
  onPickGroup,
  sending = false,
}: {
  onPickPrompt: (prompt: string) => void;
  /** Opens a quick-chat category via the backend topic bubbles. */
  onPickGroup: (group: QuickChatGroup) => void;
  /** True while a topic pick is being answered (typing dots). */
  sending?: boolean;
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
    "Aku Milo, asisten kepegawaianmu. Ada yang bisa aku bantu seputar kepegawaian hari ini? Kamu juga bisa kirim foto atau dokumen ya! 😊";

  if (loading) {
    return (
      <div className="flex flex-col items-center pt-8 text-center sm:pt-14">
        <MiloAvatar className="size-14 rounded-2xl shadow-lg shadow-indigo-500/25" />
        <StagedDots />
      </div>
    );
  }

  return (
    <div className="flex flex-col items-center pt-8 text-center sm:pt-14">
      <MiloAvatar className="size-14 rounded-2xl shadow-lg shadow-indigo-500/25" />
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
            <QuickChatGroupsBlock
              groups={groups}
              onPickGroup={onPickGroup}
              title=""
            />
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

      {/* Picking a category asks the backend for the topic bubbles
          (DROID.md conversations item 1) — show the typing dots meanwhile. */}
      {!loading && sending && (
        <div className="mt-6 flex w-full justify-start pl-4">
          <TypingIndicator />
        </div>
      )}
    </div>
  );
}
