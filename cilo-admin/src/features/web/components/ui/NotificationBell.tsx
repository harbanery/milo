"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Bell, CheckCheck, CircleAlert, CircleCheck, Info } from "lucide-react";
import { Spinner } from "@/components/ui/Spinner";
import {
  getUnreadCount,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
} from "@/services/notifications";
import type { Notification } from "@/types";
import { formatTanggal } from "@/utils/helpers";

const POLL_INTERVAL_MS = 60_000;

function typeIcon(type: Notification["type"]) {
  if (type === "INDEKS_SELESAI")
    return <CircleCheck className="h-4 w-4 text-emerald-600" />;
  if (type === "INDEKS_GAGAL")
    return <CircleAlert className="h-4 w-4 text-rose-600" />;
  if (type === "FAQ_PERLU_TINJAUAN")
    return <CircleAlert className="h-4 w-4 text-amber-600" />;
  return <Info className="h-4 w-4 text-indigo-600" />;
}

/** Admin header bell: unread badge, recent notifications, mark-as-read. */
export function NotificationBell() {
  const [open, setOpen] = useState(false);
  const [unread, setUnread] = useState(0);
  const [items, setItems] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(false);
  const [marking, setMarking] = useState(false);
  const panelRef = useRef<HTMLDivElement | null>(null);

  const refreshUnread = useCallback(() => {
    getUnreadCount()
      .then(setUnread)
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    refreshUnread();
    const timer = setInterval(refreshUnread, POLL_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [refreshUnread]);

  useEffect(() => {
    function handleMouseDown(event: MouseEvent) {
      if (panelRef.current && !panelRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", handleMouseDown);
    return () => document.removeEventListener("mousedown", handleMouseDown);
  }, []);

  useEffect(() => {
    if (!open) return;
    let active = true;
    listNotifications({ page: 1, page_size: 10 })
      .then((result) => {
        if (active) setItems(result.notifications);
      })
      .catch(() => {
        if (active) setItems([]);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [open]);

  async function handleMarkRead(id: string) {
    setMarking(true);
    try {
      await markNotificationRead(id);
      setItems((prev) =>
        prev.map((item) => (item.id === id ? { ...item, is_read: true } : item))
      );
      setUnread((prev) => Math.max(0, prev - 1));
    } finally {
      setMarking(false);
    }
  }

  async function handleMarkAllRead() {
    setMarking(true);
    try {
      await markAllNotificationsRead();
      setItems((prev) => prev.map((item) => ({ ...item, is_read: true })));
      setUnread(0);
    } finally {
      setMarking(false);
    }
  }

  /** Toggle the panel; opening it shows the loading state until the fetch
   *  inside the effect resolves (setState lives here, not in the effect). */
  function togglePanel() {
    const next = !open;
    setOpen(next);
    if (next) setLoading(true);
  }

  return (
    <div ref={panelRef} className="relative">
      <button
        type="button"
        onClick={togglePanel}
        className="relative rounded-lg p-2 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700"
        aria-label="Notifikasi"
        aria-haspopup="menu"
        aria-expanded={open}
      >
        <Bell className="h-5 w-5" />
        {unread > 0 ? (
          <span className="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-rose-500 px-1 text-[10px] font-semibold text-white">
            {unread > 99 ? "99+" : unread}
          </span>
        ) : null}
      </button>

      {open ? (
        <div
          role="menu"
          className="absolute right-0 z-40 mt-2 w-80 overflow-hidden rounded-xl border border-slate-200 bg-white shadow-lg sm:w-96"
        >
          <div className="flex items-center justify-between border-b border-slate-100 px-4 py-3">
            <p className="text-sm font-semibold text-slate-900">Notifikasi</p>
            {unread > 0 ? (
              <button
                type="button"
                onClick={() => void handleMarkAllRead()}
                disabled={marking}
                className="flex items-center gap-1 text-xs font-medium text-indigo-600 transition-colors hover:text-indigo-700 disabled:opacity-50"
              >
                <CheckCheck className="h-3.5 w-3.5" />
                Tandai semua dibaca
              </button>
            ) : null}
          </div>

          <div className="max-h-80 overflow-y-auto">
            {loading ? (
              <div className="flex items-center justify-center gap-2 py-10 text-sm text-slate-500">
                <Spinner />
                Memuat notifikasi...
              </div>
            ) : items.length === 0 ? (
              <p className="px-4 py-10 text-center text-sm text-slate-500">
                Belum ada notifikasi.
              </p>
            ) : (
              items.map((item) => (
                <div
                  key={item.id}
                  className={`flex gap-3 border-b border-slate-50 px-4 py-3 last:border-b-0 ${
                    item.is_read ? "" : "bg-indigo-50/40"
                  }`}
                >
                  <div className="mt-0.5 shrink-0">{typeIcon(item.type)}</div>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium leading-snug text-slate-800">
                      {item.title}
                    </p>
                    {item.body ? (
                      <p className="mt-0.5 line-clamp-2 text-xs leading-relaxed text-slate-500">
                        {item.body}
                      </p>
                    ) : null}
                    <p className="mt-1 text-[11px] text-slate-400">
                      {formatTanggal(item.created_at)}
                    </p>
                  </div>
                  {!item.is_read ? (
                    <button
                      type="button"
                      onClick={() => void handleMarkRead(item.id)}
                      disabled={marking}
                      title="Tandai dibaca"
                      className="self-start rounded-md px-1.5 py-0.5 text-[11px] font-medium text-indigo-600 transition-colors hover:bg-indigo-100 disabled:opacity-50"
                    >
                      Tandai
                    </button>
                  ) : null}
                </div>
              ))
            )}
          </div>
        </div>
      ) : null}
    </div>
  );
}
