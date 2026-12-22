"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { LogOut, PanelLeft, Phone } from "lucide-react";
import { useSession } from "@/features/web/hooks/useSession";
import { initials } from "@/utils/helpers";
import { MiloAvatar } from "./MiloAvatar";

/**
 * Navy app header: Milo avatar + "Online 24/7" status, history toggle,
 * contact button and the user menu with logout.
 */
export function ChatHeader({
  appName,
  onToggleHistory,
  onOpenContacts,
}: {
  appName: string;
  onToggleHistory: () => void;
  onOpenContacts: () => void;
}) {
  const router = useRouter();
  const user = useSession((state) => state.user);
  const logout = useSession((state) => state.logout);
  const [menuOpen, setMenuOpen] = useState(false);

  const handleLogout = () => {
    logout();
    router.replace("/login");
  };

  return (
    <header className="bg-[#1E3A8A] text-white">
      <div className="mx-auto flex h-16 w-full max-w-5xl items-center gap-3 px-4">
        <button
          type="button"
          onClick={onToggleHistory}
          aria-label="Buka riwayat percakapan"
          className="flex size-9 shrink-0 items-center justify-center rounded-xl text-white/70 transition-colors hover:bg-white/10 hover:text-white"
        >
          <PanelLeft className="size-5" aria-hidden />
        </button>

        <MiloAvatar className="size-10 rounded-2xl" />
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="truncate text-sm font-bold">{appName}</span>
            <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-white/10 px-2 py-0.5 text-[11px] font-medium text-emerald-300">
              <span className="size-1.5 rounded-full bg-emerald-400" aria-hidden />
              Online 24/7
            </span>
          </div>
          <p className="text-xs text-white/60">Asisten HR</p>
        </div>

        <div className="relative ml-auto flex items-center gap-2">
          <button
            type="button"
            onClick={onOpenContacts}
            className="inline-flex h-9 items-center gap-2 rounded-xl border border-white/20 bg-white/10 px-3.5 text-sm font-medium text-white transition-colors hover:bg-white/20"
          >
            <Phone className="size-4" aria-hidden />
            <span className="hidden sm:inline">Kontak</span>
          </button>

          <button
            type="button"
            onClick={() => setMenuOpen((open) => !open)}
            aria-label="Menu pengguna"
            aria-expanded={menuOpen}
            className="flex size-9 shrink-0 items-center justify-center rounded-full border border-white/20 bg-white/15 text-xs font-semibold text-white transition-colors hover:bg-white/25"
          >
            {initials(user?.name)}
          </button>

          {menuOpen && (
            <>
              <div
                className="fixed inset-0 z-40"
                onClick={() => setMenuOpen(false)}
                aria-hidden
              />
              <div className="absolute right-0 top-11 z-50 w-64 overflow-hidden rounded-xl border border-slate-200 bg-white text-slate-900 shadow-lg">
                <div className="border-b border-slate-100 px-4 py-3">
                  <p className="truncate text-sm font-semibold text-slate-900">
                    {user?.name ?? "Pengguna"}
                  </p>
                  <p className="truncate text-xs text-slate-500">
                    {user?.nik ? `NIK ${user.nik}` : user?.unit || "-"}
                  </p>
                </div>
                <div className="p-1.5">
                  <button
                    type="button"
                    onClick={handleLogout}
                    className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-sm font-medium text-red-600 transition-colors hover:bg-red-50"
                  >
                    <LogOut className="size-4" aria-hidden />
                    Keluar
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      </div>
    </header>
  );
}
