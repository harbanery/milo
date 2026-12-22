"use client";

import { useEffect, useRef, useState } from "react";
import { X } from "lucide-react";
import { Spinner } from "@/components/ui/Spinner";
import { ContactModal } from "@/features/contacts/components/ui/ContactModal";
import { usePortalConfig } from "@/features/web/hooks/usePortalConfig";
import { useChatStore } from "@/features/chat/store";
import { ChatHeader } from "./ChatHeader";
import { ChatInput } from "./ChatInput";
import { FeedbackPrompt } from "./FeedbackPrompt";
import { HistoryDrawer } from "./HistoryDrawer";
import { MessageList } from "./MessageList";
import { WelcomeState } from "./WelcomeState";

/** Main chat screen: header, scrollable messages, composer, drawer, contacts. */
export function ChatView() {
  const { appName } = usePortalConfig();
  const messages = useChatStore((state) => state.messages);
  const sending = useChatStore((state) => state.sending);
  const loadingConversation = useChatStore((state) => state.loadingConversation);
  const loadingOlder = useChatStore((state) => state.loadingOlder);
  const hasOlder = useChatStore((state) => state.hasOlder);
  const error = useChatStore((state) => state.error);
  const anchor = useChatStore((state) => state.anchor);
  const clearError = useChatStore((state) => state.clearError);
  const sendMessage = useChatStore((state) => state.sendMessage);
  const loadOlderMessages = useChatStore((state) => state.loadOlderMessages);

  const [historyOpen, setHistoryOpen] = useState(false);
  const [contactsOpen, setContactsOpen] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const previousHeightRef = useRef(0);

  const canLoadOlder = hasOlder && !loadingOlder && !loadingConversation && !sending;

  // Infinite scroll upward (DROID.md): near the top, load the previous page.
  const handleScroll = () => {
    const el = scrollRef.current;
    if (!el || !canLoadOlder) return;
    if (el.scrollTop <= 80) {
      previousHeightRef.current = el.scrollHeight;
      void loadOlderMessages();
    }
  };

  // Keep the latest message in view, or restore the reading position after
  // older messages were prepended.
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    if (anchor === "preserve") {
      el.scrollTop = el.scrollHeight - previousHeightRef.current;
    } else {
      el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
    }
  }, [messages.length, sending, anchor]);

  return (
    <div className="flex h-dvh flex-col bg-slate-50">
      <ChatHeader
        appName={appName}
        onToggleHistory={() => setHistoryOpen(true)}
        onOpenContacts={() => setContactsOpen(true)}
      />

      <div
        ref={scrollRef}
        onScroll={handleScroll}
        className="flex-1 overflow-y-auto"
      >
        <div className="mx-auto w-full max-w-3xl px-4 py-6">
          {loadingConversation ? (
            <div className="flex justify-center py-16">
              <Spinner className="size-6 text-indigo-500" />
            </div>
          ) : messages.length === 0 ? (
            <WelcomeState
              onPickPrompt={(prompt) => void sendMessage(prompt)}
              onPickGroup={(group) => {
                // DROID.md conversations item 1: picking a category sends
                // the category NAME through POST /v1/chat — the user bubble
                // shows it and the backend answers with the topic bubbles.
                void sendMessage(group.name);
              }}
              sending={sending}
            />
          ) : (
            <MessageList
              messages={messages}
              sending={sending}
              loadingOlder={loadingOlder}
              onPickPrompt={(prompt) => void sendMessage(prompt)}
              onPickGroup={(group) => {
                void sendMessage(group.name);
              }}
              onOpenContacts={() => setContactsOpen(true)}
            />
          )}
        </div>
      </div>

      {/* DROID.md fix-list: feedback prompt — armed by the store after an
          answered reply sits 2 minutes without a user response. */}
      <FeedbackPrompt />

      {error && (
        <div className="mx-auto w-full max-w-3xl px-4 pb-2">
          <div
            role="alert"
            className="flex items-center justify-between gap-3 rounded-xl border border-red-100 bg-red-50 px-3.5 py-2.5 text-sm text-red-600"
          >
            <span className="min-w-0 truncate">{error}</span>
            <button
              type="button"
              onClick={clearError}
              aria-label="Tutup pesan error"
              className="shrink-0 text-red-400 transition-colors hover:text-red-600"
            >
              <X className="size-4" aria-hidden />
            </button>
          </div>
        </div>
      )}

      <ChatInput />

      <HistoryDrawer open={historyOpen} onClose={() => setHistoryOpen(false)} />
      <ContactModal open={contactsOpen} onClose={() => setContactsOpen(false)} />
    </div>
  );
}
