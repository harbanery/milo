import jwt, { type JwtPayload } from "jsonwebtoken";
import { NextResponse } from "next/server";

import { ADMIN_EMAIL, JWT_SECRET, JWT_TTL_HOURS } from "./env";
import { fail } from "./http";
import { KEYS, redis } from "./redis";

// Admin auth moved into this fullstack app (DROID.md): the login is
// email-only (no password) — the email just has to match ADMIN_EMAIL, the
// same convention cilo-api used. HS256 claims mirror helper.JwtClaims:
// {sub, role, email, name, exp, iat}.

export interface AdminClaims {
  sub: string;
  role: string;
  email: string;
  name: string;
}

/** Sign the admin JWT (same shape as helper.GenerateToken in cilo-api). */
export function signAdminToken(claims: AdminClaims): string {
  return jwt.sign({ ...claims }, JWT_SECRET, {
    algorithm: "HS256",
    expiresIn: JWT_TTL_HOURS * 3600,
  });
}

/** Verify a Bearer token and return the claims when it is an admin token. */
export function verifyAdminToken(token: string): AdminClaims | null {
  try {
    const decoded = jwt.verify(token, JWT_SECRET, { algorithms: ["HS256"] });
    if (typeof decoded === "string") return null;
    const payload = decoded as JwtPayload & Partial<AdminClaims>;
    if (payload.role !== "admin" || !payload.sub) return null;
    return {
      sub: payload.sub,
      role: payload.role,
      email: payload.email ?? "",
      name: payload.name ?? "",
    };
  } catch {
    return null;
  }
}

/**
 * Extract + verify the admin Bearer token. Returns the claims, or a 401
 * envelope response the caller must return verbatim.
 */
export function requireAdmin(
  req: Request
): { claims: AdminClaims; response?: undefined } | { claims?: undefined; response: NextResponse } {
  const header = req.headers.get("authorization") ?? "";
  const token = header.startsWith("Bearer ") ? header.slice(7).trim() : "";
  if (!token) return { response: fail(401, "Token tidak ditemukan") };
  const claims = verifyAdminToken(token);
  if (!claims) return { response: fail(401, "Token tidak valid") };
  return { claims };
}

/**
 * The configured admin identity: users row role=ADMIN whose sso_id equals
 * ADMIN_EMAIL (seeded by cilo-api's ensureAdminUser bootstrap). Kept
 * email-only per the DROID.md fix-list — no password check.
 */
export function isAdminEmail(email: string): boolean {
  return email.trim().toLowerCase() === ADMIN_EMAIL.trim().toLowerCase();
}

/**
 * 10 login attempts / 15 minutes / IP via Redis — the same limiter cilo-api
 * ran before the admin moved here.
 */
export async function isRateLimited(ip: string): Promise<boolean> {
  if (!ip || ip === "unknown") return false;
  try {
    const key = KEYS.loginRateLimit(ip);
    const count = await redis.incr(key);
    if (count === 1) await redis.expire(key, 15 * 60);
    return count > 10;
  } catch {
    return false; // fail open: Redis down must not lock the admin out
  }
}
