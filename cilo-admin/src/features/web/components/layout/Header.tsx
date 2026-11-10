"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { ChevronDown, LogOut, Menu } from "lucide-react";
import { useSession } from "@/features/web/hooks/useSession";
import { NotificationBell } from "@/features/web/components/ui/NotificationBell";
import { APP_NAME } from "@/utils/config/variables";
import { initials } from "@/utils/helpers";

export function Header({ onMenuClick }: { onMenuClick: () => void }) {
  const router = useRouter();
  const admin = useSession((state) => state.admin);
  const logout = useSession((state) => state.logout);
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    function handleMouseDown(event: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    }
    document.addEventListener("mousedown", handleMouseDown);
    return () => document.removeEventListener("mousedown", handleMouseDown);
  }, []);

  function handleLogout() {
    setMenuOpen(false);
    logout();
    router.replace("/login");
  }

  const roleLabel =
    admin?.role?.toUpperCase() === "ADMIN" || admin?.role === "superadmin"
      ? "Admin"
      : (admin?.role ?? "-");

  return (
    <header className="sticky top-0 z-30 flex h-16 shrink-0 items-center justify-between gap-3 border-b border-slate-200 bg-white/90 px-4 backdrop-blur sm:px-6">
      <div className="flex items-center gap-3">
        <button
          type="button"
          onClick={onMenuClick}
          className="rounded-lg p-2 text-slate-500 transition-colors hover:bg-slate-100 lg:hidden"
          aria-label="Buka menu"
        >
          <Menu className="h-5 w-5" />
        </button>
        <p className="text-sm font-semibold text-slate-900">{APP_NAME}</p>
      </div>
      <div className="flex items-center gap-1">
        <NotificationBell />
        <div ref={menuRef} className="relative">
          <button
            type="button"
            onClick={() => setMenuOpen((prev) => !prev)}
            className="flex items-center gap-2 rounded-xl px-2 py-1.5 transition-colors hover:bg-slate-100"
            aria-haspopup="menu"
            aria-expanded={menuOpen}
          >
            <span className="flex h-8 w-8 items-center justify-center rounded-full bg-indigo-100 text-xs font-semibold text-indigo-700">
              {initials(admin?.name)}
            </span>
            <span className="hidden text-left sm:block">
              <span className="block text-sm font-medium leading-tight text-slate-800">
                {admin?.name ?? "Admin"}
              </span>
              <span className="block text-xs leading-tight text-slate-400">
                {roleLabel}
              </span>
            </span>
            <ChevronDown className="h-4 w-4 text-slate-400" />
          </button>
          {menuOpen ? (
            <div
              role="menu"
              className="absolute right-0 mt-2 w-56 overflow-hidden rounded-xl border border-slate-200 bg-white py-1 shadow-lg"
            >
              <div className="border-b border-slate-100 px-4 py-3">
                <p className="text-sm font-medium text-slate-800">
                  {admin?.name ?? "Admin"}
                </p>
                <p className="truncate text-xs text-slate-400">
                  {admin?.email ?? "-"}
                </p>
              </div>
              <button
                type="button"
                role="menuitem"
                onClick={handleLogout}
                className="flex w-full items-center gap-2 px-4 py-2.5 text-sm text-rose-600 transition-colors hover:bg-rose-50"
              >
                <LogOut className="h-4 w-4" />
                Keluar
              </button>
            </div>
          ) : null}
        </div>
      </div>
    </header>
  );
}
