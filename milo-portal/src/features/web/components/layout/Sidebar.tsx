"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Bot, X } from "lucide-react";
import {
  isMenuLinkActive,
  panelMenu,
  type MenuLink,
} from "@/features/web/utils/menu";
import { APP_NAME } from "@/utils/config/variables";
import { cn } from "@/utils/helpers";

function NavLink({ item, onClose }: { item: MenuLink; onClose: () => void }) {
  const pathname = usePathname();
  const active = isMenuLinkActive(item.href, pathname);
  const Icon = item.icon;
  return (
    <Link
      href={item.href}
      onClick={onClose}
      className={cn(
        "flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors",
        active
          ? "bg-white/10 font-medium text-white"
          : "text-indigo-100/80 hover:bg-white/5 hover:text-white"
      )}
    >
      <Icon className="h-4 w-4 shrink-0" />
      {item.label}
    </Link>
  );
}

export function Sidebar({ open, onClose }: { open: boolean; onClose: () => void }) {
  return (
    <>
      {open ? (
        <div
          className="fixed inset-0 z-30 bg-slate-900/50 lg:hidden"
          onClick={onClose}
          aria-hidden="true"
        />
      ) : null}
      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-40 flex w-64 flex-col bg-[#1E3A8A] text-white transition-transform duration-200",
          open ? "translate-x-0" : "-translate-x-full",
          "lg:translate-x-0"
        )}
      >
        <div className="flex items-center justify-between gap-2 px-4 py-5">
          <div className="flex items-center gap-3">
            <div className="rounded-xl bg-indigo-500 p-2">
              <Bot className="h-5 w-5" />
            </div>
            <div>
              <p className="text-sm font-semibold leading-tight">{APP_NAME}</p>
              <p className="text-xs text-indigo-200/70">Chatbot HR Internal</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-indigo-200/70 hover:bg-white/10 hover:text-white lg:hidden"
            aria-label="Tutup menu"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <nav className="flex-1 space-y-1 overflow-y-auto px-3 pb-4">
          {panelMenu.map((node) =>
            node.kind === "link" ? (
              <NavLink key={node.href} item={node} onClose={onClose} />
            ) : (
              <div key={node.label} className="pt-4">
                <p className="flex items-center gap-3 px-3 pb-2 text-[11px] font-semibold uppercase tracking-wider text-indigo-200/60">
                  <node.icon className="h-4 w-4 shrink-0" />
                  {node.label}
                </p>
                <div className="space-y-1">
                  {node.children.map((child) => (
                    <div key={child.href} className="pl-4">
                      <NavLink item={child} onClose={onClose} />
                    </div>
                  ))}
                </div>
              </div>
            )
          )}
        </nav>
        <div className="border-t border-white/10 px-4 py-3 text-xs text-indigo-200/60">
          Milo Portal v1.0.0
        </div>
      </aside>
    </>
  );
}
