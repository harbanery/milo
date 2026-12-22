import { NextResponse } from "next/server";

import { clip, logAccess } from "@/lib/logger";

// POST /api/v1/logs — client log ingestion (DROID.md: monitoring log di
// Dokploy). The browser ships batches of access events here (see
// lib/clientLogger.ts); each is reprinted on stdout with source "client" so
// browser-side request/response lines appear in the same container log as
// the server error lines from src/instrumentation.ts.
//
// This endpoint must never fail the caller — it answers 204 even when the
// payload is dropped. Unlike milo-portal (which rate-limits via the shared
// Redis), the portal keeps a small in-memory per-IP counter: good enough for
// a single container and zero extra dependencies.

const MAX_BODY_BYTES = 64_000; // ~64 KB per beacon
const MAX_EVENTS = 50; // per request
const MAX_EVENTS_PER_MINUTE = 300; // per IP
const RATE_WINDOW_MS = 60_000;

export async function POST(req: Request): Promise<NextResponse> {
  try {
    const ip = clientIP(req);
    if (!withinRateLimit(ip)) return noContent();

    const raw = await req.text();
    if (raw.length > MAX_BODY_BYTES) return noContent();

    let parsed: unknown;
    try {
      parsed = JSON.parse(raw);
    } catch {
      return noContent();
    }
    const events = (parsed as { events?: unknown[] }).events;
    if (!Array.isArray(events)) return noContent();

    for (const item of events.slice(0, MAX_EVENTS)) {
      const event = sanitize(item);
      if (!event) continue;
      logAccess({
        source: "client",
        method: event.method,
        path: event.path,
        status: event.status,
        duration_ms: event.duration_ms,
        request_id: event.request_id ?? crypto.randomUUID(),
        ip: ip || undefined,
        message: event.message,
        page: event.page,
      });
    }
    return noContent();
  } catch {
    return noContent();
  }
}

// Method Not Allowed for anything else — without a GET/PUT export Next
// answers 405 on its own; kept explicit for clarity.
export async function GET(): Promise<NextResponse> {
  return NextResponse.json({ success: false, message: "Metode tidak didukung" }, { status: 405 });
}

function noContent(): NextResponse {
  return new NextResponse(null, { status: 204 });
}

/** Request IP for the log line (x-forwarded-for first — behind Dokploy/Traefik). */
function clientIP(req: Request): string {
  const forwarded = req.headers.get("x-forwarded-for");
  return forwarded?.split(",")[0].trim() || req.headers.get("x-real-ip") || "";
}

/** Validate + truncate one client event; null drops it. */
function sanitize(raw: unknown): ClientEvent | null {
  if (typeof raw !== "object" || raw === null) return null;
  const e = raw as Record<string, unknown>;
  const method = clip(e.method, 10);
  const path = clip(e.path, 200);
  const status = Number(e.status);
  const duration = Number(e.duration_ms);
  if (!method || !path || !Number.isFinite(status) || !Number.isFinite(duration)) return null;
  return {
    method,
    path,
    status: Math.trunc(status),
    duration_ms: Math.max(0, Math.min(duration, 600_000)),
    request_id: clip(e.request_id, 64),
    message: clip(e.message, 300),
    page: clip(e.page, 200),
  };
}

interface ClientEvent {
  method: string;
  path: string;
  status: number;
  duration_ms: number;
  request_id?: string;
  message?: string;
  page?: string;
}

/**
 * In-memory fixed-window counter per IP. One map entry per recent IP, pruned
 * lazily on write; worst case (many spoofed XFF values) it is still bounded
 * by MAX_EVENTS_PER_MINUTE prints per IP and routine garbage collection.
 */
const hits = new Map<string, { count: number; resetAt: number }>();

function withinRateLimit(ip: string): boolean {
  if (!ip) return true;
  const now = Date.now();
  const entry = hits.get(ip);
  if (!entry || entry.resetAt <= now) {
    if (hits.size > 1_000) {
      for (const [key, value] of hits) {
        if (value.resetAt <= now) hits.delete(key);
      }
    }
    hits.set(ip, { count: 1, resetAt: now + RATE_WINDOW_MS });
    return true;
  }
  entry.count += 1;
  return entry.count <= MAX_EVENTS_PER_MINUTE;
}
