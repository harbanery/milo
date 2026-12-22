import { NextResponse } from "next/server";

import { clip, logAccess } from "@/server/logger";
import { requestIP } from "@/server/http";
import { redis } from "@/server/redis";

// POST /api/v1/logs — client log ingestion (DROID.md: monitoring log di
// Dokploy). The browser ships batches of access events here (see
// lib/clientLogger.ts); each is reprinted on stdout with source "client" so
// browser-side request/response lines appear in the same container log as
// the server lines, correlated by request_id.
//
// Deliberately NOT wrapped in guard(): this endpoint must not log its own
// arrival (feedback loop) and must never fail the caller — it answers 204
// even when the payload is dropped.

const MAX_BODY_BYTES = 64_000; // ~64 KB per beacon
const MAX_EVENTS = 50; // per request
const MAX_EVENTS_PER_MINUTE = 300; // per IP, Redis counter, fail-open

interface ClientEvent {
  method: string;
  path: string;
  status: number;
  duration_ms: number;
  request_id?: string;
  message?: string;
  page?: string;
}

export async function POST(req: Request): Promise<NextResponse> {
  try {
    const ip = requestIP(req);
    if (!(await withinRateLimit(ip))) return noContent();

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

/**
 * Soft per-IP quota so a hostile loop cannot flood stdout. Fail-open: when
 * Redis is down the events pass (this endpoint prints text only, the admin
 * app is the only intended poster).
 */
async function withinRateLimit(ip: string): Promise<boolean> {
  if (!ip) return true;
  try {
    const key = `clientlog:${ip}`;
    const count = await redis.incr(key);
    if (count === 1) await redis.expire(key, 60);
    return count <= MAX_EVENTS_PER_MINUTE;
  } catch {
    return true;
  }
}
