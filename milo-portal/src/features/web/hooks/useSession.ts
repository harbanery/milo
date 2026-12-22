"use client";

import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { Admin, LoginResult } from "@/types";

interface SessionState {
  token: string | null;
  admin: Admin | null;
  hasHydrated: boolean;
  login: (result: LoginResult) => void;
  logout: () => void;
  setHasHydrated: (value: boolean) => void;
}

export const useSession = create<SessionState>()(
  persist(
    (set) => ({
      token: null,
      admin: null,
      hasHydrated: false,
      login: (result) => set({ token: result.token, admin: result.admin }),
      logout: () => set({ token: null, admin: null }),
      setHasHydrated: (value) => set({ hasHydrated: value }),
    }),
    {
      name: "milo-portal-auth",
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({ token: state.token, admin: state.admin }),
      onRehydrateStorage: () => (state) => {
        state?.setHasHydrated(true);
      },
    }
  )
);
