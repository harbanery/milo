"use client";

import { useEffect, useState } from "react";
import { portalService } from "@/services/portal";
import type { QuickChat, QuickChatGroup } from "@/types";

/**
 * Load the backend-served new-conversation opening (GET /v1/portal/welcome,
 * DROID.md): greeting + intro texts and the two-level quick-chat chips
 * (categories first, item 9). Falls back to the public quick-chats list
 * (flat, wrapped into a single group) when the welcome endpoint fails.
 */
export function useWelcome() {
  const [greeting, setGreeting] = useState<string | null>(null);
  const [intro, setIntro] = useState<string | null>(null);
  const [chips, setChips] = useState<QuickChat[]>([]);
  const [groups, setGroups] = useState<QuickChatGroup[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    portalService
      .welcome()
      .then((data) => {
        if (!active) return;
        setGreeting(data.greeting ?? null);
        setIntro(data.intro ?? null);
        setChips(data.quick_chats ?? []);
        setGroups(data.quick_chat_groups ?? []);
      })
      .catch(() => {
        // Fallback: keep chips working via the public endpoint.
        if (!active) return;
        portalService
          .quickChats()
          .then((fallbackChips) => {
            if (!active) return;
            setChips(fallbackChips ?? []);
            if ((fallbackChips ?? []).length > 0) {
              setGroups([
                { id: null, name: "Quick Chat", quick_chats: fallbackChips },
              ]);
            }
          })
          .catch(() => undefined);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  return { greeting, intro, chips, groups, loading };
}
