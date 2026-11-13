import { NextResponse } from "next/server";

import { query } from "./pool";
import { KEYS, redis } from "./redis";
import type { PaginationMeta } from "@/types";

// The {success, message, data, meta} envelope contract shared with cilo-api
// so the existing lib/http.ts unwrapping keeps working unchanged.

/** Build the pagination meta (SPEC section 3). */
export function buildMeta(page: number, pageSize: number, total: number): PaginationMeta {
  return {
    page,
    page_size: pageSize,
    total,
    total_pages: Math.max(1, Math.ceil(total / Math.max(1, pageSize))),
  };
}

export function ok<T>(data: T, message = "ok", meta?: PaginationMeta): NextResponse {
  return NextResponse.json({ success: true, message, data, ...(meta ? { meta } : {}) });
}

export function created<T>(data: T, message: string): NextResponse {
  return NextResponse.json({ success: true, message, data }, { status: 201 });
}

/** Error envelope: {success:false, message} with the given HTTP status. */
export function fail(status: number, message: string): NextResponse {
  return NextResponse.json({ success: false, message }, { status });
}

/** Wrap a handler so unexpected errors become a 500 envelope, never HTML. */
export async function guard(fn: () => Promise<NextResponse>): Promise<NextResponse> {
  try {
    return await fn();
  } catch (err) {
    console.error("[api] unhandled:", err);
    return fail(500, "Terjadi kesalahan pada server");
  }
}

/**
 * Read the 1-based `page` query param; the page size comes from
 * system_settings (DROID.md fix-list: page_size milik settings, bukan query
 * param) clamped to 1..100 — mirroring helper.GetPagination in cilo-api.
 * The hot copy lives in Redis (cache:system_settings, written by this app on
 * every settings PUT); on a cache miss the DB row is read and the cache is
 * primed so the next request stays Redis-only.
 */
export async function getPagination(url: URL): Promise<{ page: number; pageSize: number }> {
  const raw = url.searchParams.get("page") ?? "1";
  let page = Number.parseInt(raw, 10);
  if (!Number.isFinite(page) || page < 1) page = 1;

  let pageSize = 0;
  try {
    const cached = await redis.get(KEYS.settingsCache);
    if (cached) {
      const parsed = JSON.parse(cached) as { page_size?: number };
      const value = Number(parsed.page_size);
      if (Number.isFinite(value) && value > 0) pageSize = value;
    }
  } catch {
    // fall through to the DB row
  }

  if (!pageSize) {
    try {
      const row = await query<{ threshold: number; timeout_seconds: number; page_size: number }>(
        `SELECT threshold, timeout_seconds, page_size FROM cilo.system_settings WHERE id = 1`
      );
      pageSize = Number(row.rows[0]?.page_size ?? 10);
      if (pageSize > 0) {
        await redis
          .set(
            KEYS.settingsCache,
            JSON.stringify({
              threshold: Number(row.rows[0]?.threshold ?? 50),
              timeout_seconds: Number(row.rows[0]?.timeout_seconds ?? 5),
              page_size: pageSize,
            })
          )
          .catch(() => undefined);
      }
    } catch {
      // DB unavailable: keep the documented default
    }
  }

  if (!Number.isFinite(pageSize) || pageSize < 1) pageSize = 10;
  if (pageSize > 100) pageSize = 100;

  return { page, pageSize };
}

/** Escape LIKE wildcards in user search input (helper.EscapeLike). */
export function escapeLike(input: string): string {
  return input.replace(/[%_\\]/g, (c) => `\\${c}`);
}

/**
 * The request IP for audit rows (x-forwarded-for first, then x-real-ip),
 * normalized to a PostgreSQL-inet-compatible string ("" when unknown).
 * A bare IPv6 such as "::1" must NOT run through a ":port" strip — the port
 * only exists in "[IPv6]:port" or "IPv4:port" forms; stripping "::1" would
 * leave "::", which the inet column rejects (audit inserts then fail).
 */
export function requestIP(req: Request): string {
  const forwarded = req.headers.get("x-forwarded-for");
  const candidate = forwarded?.split(",")[0].trim() || req.headers.get("x-real-ip") || "";
  return normalizeInet(candidate);
}

function normalizeInet(candidate: string): string {
  const ip = candidate.trim();
  if (!ip) return "";

  // [IPv6]:port or [IPv6] → bare IPv6.
  const bracket = ip.match(/^\[([0-9a-fA-F:.]+)\](?::\d+)?$/);
  if (bracket) return bracket[1];

  // IPv4:port or IPv4 → bare IPv4.
  const v4 = ip.match(/^(\d{1,3}(?:\.\d{1,3}){3})(?::\d+)?$/);
  if (v4) return v4[1];

  // Bare IPv6 (has colons, no dots, no port suffix without brackets).
  if (ip.includes(":")) return /^[0-9a-fA-F:]+$/.test(ip) ? ip : "";

  return "";
}
