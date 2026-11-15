// Browser-side access logger (DROID.md: portal logging seperti cilo-admin).
// Every axios call in lib/http.ts produces one line in the browser console AND
// is shipped in small batches to POST /api/v1/logs on the portal's own origin,
// which reprints it on stdout — that way the browser view of every cilo-api
// request (including the network round trip) is visible in the Dokploy log
// viewer of the cilo-portal container.

import { warnIfApiMisconfigured } from "@/utils/config/variables";

export interface ClientAccessEvent {
  method: string;
  path: string;
  status: number;
  duration_ms: number;
  request_id?: string;
  message?: string;
}

const FLUSH_AFTER_MS = 2_000; // batch window
const FLUSH_BATCH = 50; // max events per beacon (server caps at 50 too)
const MAX_QUEUED = 200; // beyond this the newest events are dropped
const INGEST_URL = "/api/v1/logs";

/** NEXT_PUBLIC_CLIENT_LOGS=false disables shipping (console keeps working). */
const shippingEnabled = process.env.NEXT_PUBLIC_CLIENT_LOGS !== "false";

const queue: ClientAccessEvent[] = [];
let flushTimer: ReturnType<typeof setTimeout> | null = null;

/** Print + enqueue one access event. Never throws. */
export function logClientAccess(event: ClientAccessEvent): void {
  try {
    // status 0 = the request never got a response (network/timeout/CORS) — warn.
    const level =
      event.status >= 500 ? "error" : event.status >= 400 || event.status === 0 ? "warn" : "info";
    const line = JSON.stringify({
      ts: new Date().toISOString(),
      level,
      source: "client",
      method: event.method,
      path: event.path,
      status: event.status,
      duration_ms: Math.round(event.duration_ms * 10) / 10,
      ...(event.request_id ? { request_id: event.request_id } : {}),
      ...(event.message ? { message: event.message } : {}),
      ...(typeof window !== "undefined" ? { page: window.location.pathname } : {}),
    });
    if (level === "error") console.error(line);
    else if (level === "warn") console.warn(line);
    else console.log(line);
  } catch {
    // console unavailable — still try to ship
  }

  if (!shippingEnabled || typeof window === "undefined") return;
  if (queue.length >= MAX_QUEUED) return; // shed load, never block the app
  queue.push({ ...event, message: event.message?.slice(0, 300) });
  if (flushTimer === null) {
    flushTimer = setTimeout(flushClientLogs, FLUSH_AFTER_MS);
  }
}

/** Send the queued events; called by the batch timer and on page hide. */
export function flushClientLogs(): void {
  if (flushTimer !== null) {
    clearTimeout(flushTimer);
    flushTimer = null;
  }
  if (queue.length === 0 || typeof window === "undefined") return;

  const batch = queue.splice(0, FLUSH_BATCH);
  const body = JSON.stringify({ events: batch });
  try {
    // sendBeacon survives page navigation; keepalive fetch is the fallback.
    if (typeof navigator.sendBeacon === "function") {
      const blob = new Blob([body], { type: "application/json" });
      if (navigator.sendBeacon(INGEST_URL, blob)) {
        reschedule();
        return;
      }
    }
    void fetch(INGEST_URL, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body,
      keepalive: true,
    }).catch(() => undefined);
  } catch {
    // best effort only
  }
  reschedule();
}

function reschedule(): void {
  if (queue.length > 0 && flushTimer === null && typeof window !== "undefined") {
    flushTimer = setTimeout(flushClientLogs, FLUSH_AFTER_MS);
  }
}

// Flush what is left when the tab goes away so the last requests are logged,
// and surface a loud warning when the bundle's API URL cannot be right for
// this origin (localhost baked into a public deployment).
if (typeof window !== "undefined") {
  void warnIfApiMisconfigured();
  window.addEventListener("pagehide", flushClientLogs);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") flushClientLogs();
  });
}
