"use client";

import { useEffect, useState } from "react";
import { portalService } from "@/services/portal";
import type { QuickChat } from "@/types";

/**
 * Load public quick-chat prompts (GET /v1/portal/quick-chats).
 * Used on the login screen (preview) and the chat welcome state.
 */
export function useQuickChats() {
  const [chips, setChips] = useState<QuickChat[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    portalService
      .quickChats()
      .then((data) => {
        if (active) setChips(data ?? []);
      })
      .catch(() => {
        // Silent: the chip list is decorative.
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  return { chips, loading };
}
