import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as settings from "@/server/db/settings";
import { guard, ok, requestIP } from "@/server/http";

// GET /api/v1/admin/settings — the single system_settings row.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    return ok(await settings.getSettings(), "ok");
  });
}

// PUT /api/v1/admin/settings — validated partial update; also rewrites the
// no-TTL chatbot:cache:system_settings copy read by the cilo-api setting middleware
// (DROID.md fix-list: cache hanya berubah ketika settings diubah lagi).
export async function PUT(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    let body: {
      threshold?: number;
      timeout_seconds?: number;
      page_size?: number;
    };
    try {
      body = (await req.json()) as typeof body;
    } catch {
      return NextResponse.json(
        { success: false, message: "Body permintaan tidak valid" },
        { status: 400 },
      );
    }

    if (
      body.threshold !== undefined &&
      (body.threshold < 0 || body.threshold > 100)
    ) {
      return NextResponse.json(
        { success: false, message: "Threshold harus antara 0 dan 100" },
        { status: 400 },
      );
    }
    if (
      body.timeout_seconds !== undefined &&
      (body.timeout_seconds < 1 || body.timeout_seconds > 300)
    ) {
      return NextResponse.json(
        { success: false, message: "Timeout harus antara 1 dan 300 detik" },
        { status: 400 },
      );
    }
    if (
      body.page_size !== undefined &&
      (body.page_size < 1 || body.page_size > 100)
    ) {
      return NextResponse.json(
        { success: false, message: "Page size harus antara 1 dan 100" },
        { status: 400 },
      );
    }

    const updated = await settings.updateSettings({
      ...body,
      updatedBy: claims.sub,
    });

    await recordAudit({
      module: "PENGATURAN",
      action: "update_settings",
      actor: claims,
      detail: {
        threshold: updated.threshold,
        timeout_seconds: updated.timeout_seconds,
        page_size: updated.page_size,
      },
      ip: requestIP(req),
    });

    return ok(updated, "Pengaturan berhasil diperbarui");
  });
}
