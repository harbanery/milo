"use client";

import { useEffect, useState } from "react";
import { portalService } from "@/services/portal";
import type { QuickChat } from "@/types";

/**
 * Load the backend-served new-conversation opening (GET /v1/portal/welcome,
 * DROID.md): greeting + intro texts and the quick-chat chips. Falls back to
 * the public quick-chats list when the welcome endpoint fails.
 */
export function useWelcome() {
  const [greeting, setGreeting] = useState<string | null>(null);
  const [intro, setIntro] = useState<string | null>(null);
  const [chips, setChips] = useState<QuickChat[]>([]);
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
      })
      .catch(() => {
        // Fallback: keep chips working via the public endpoint.
        if (!active) return;
        portalService
          .quickChats()
          .then((fallbackChips) => {
            if (active) setChips(fallbackChips ?? []);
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

  return { greeting, intro, chips, loading };
}
