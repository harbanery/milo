import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { User } from "@/types";
import { AUTH_STORAGE_KEY } from "@/utils/config/variables";

/**
 * Auth session store, persisted to localStorage ("cilo-portal-auth").
 * Consumed by lib/http.ts (token attach + 401 logout) and the shell guards.
 */
interface SessionState {
  token: string | null;
  user: User | null;
  setSession: (token: string, user: User) => void;
  logout: () => void;
}

export const useSession = create<SessionState>()(
  persist(
    (set) => ({
      token: null,
      user: null,
      setSession: (token, user) => set({ token, user }),
      logout: () => set({ token: null, user: null }),
    }),
    {
      name: AUTH_STORAGE_KEY,
      storage: createJSONStorage(() => localStorage),
    },
  ),
);
