import { NextResponse } from "next/server";

import { isAdminEmail, isRateLimited, signAdminToken } from "@/server/auth";
import { ensureAdminUser } from "@/server/db/adminUser";
import { recordAudit } from "@/server/audit";
import { fail, guard, requestIP } from "@/server/http";

// POST /api/v1/auth/admin/login — email-only admin login (no password,
// DROID.md fix-list): the email must match ADMIN_EMAIL and the users row
// role=ADMIN with sso_id=ADMIN_EMAIL (seeded by milo-api) provides the
// identity for audit entries.

export async function POST(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const ip = requestIP(req);

    let body: { email?: unknown };
    try {
      body = (await req.json()) as { email?: unknown };
    } catch {
      return fail(400, "Body permintaan tidak valid");
    }

    const email = typeof body.email === "string" ? body.email.trim().toLowerCase() : "";
    if (!email || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      return fail(400, "Format email tidak valid");
    }

    if (await isRateLimited(ip)) {
      await recordAudit({
        module: "SISTEM",
        action: "admin_login",
        entityId: email,
        status: "failed",
        detail: { reason: "rate_limited" },
        ip,
      });
      return fail(429, "Terlalu banyak percobaan login. Silakan coba lagi dalam 15 menit.");
    }

    if (!isAdminEmail(email)) {
      await recordAudit({
        module: "SISTEM",
        action: "admin_login",
        entityId: email,
        status: "failed",
        detail: { reason: "invalid_email" },
        ip,
      });
      return fail(401, "Email admin tidak valid");
    }

    const admin = await ensureAdminUser(email);

    const token = signAdminToken({
      sub: admin.id,
      role: "admin",
      email: admin.sso_id,
      name: admin.name,
    });

    await recordAudit({
      module: "SISTEM",
      action: "admin_login",
      entityId: admin.id,
      actor: { sub: admin.id, role: "admin", email: admin.sso_id, name: admin.name },
      detail: { email },
      ip,
    });

    return NextResponse.json({
      success: true,
      message: "Login berhasil",
      data: {
        token,
        admin: { id: admin.id, name: admin.name, email: admin.sso_id, role: "admin" },
      },
    });
  });
}
