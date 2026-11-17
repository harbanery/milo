import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as notifications from "@/server/db/notifications";
import { guard, ok } from "@/server/http";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// PUT /api/v1/admin/notifications/:id/read.
export async function PUT(
  req: Request,
  ctx: RouteContext<"/api/v1/admin/notifications/[id]/read">
): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID notifikasi tidak valid" }, { status: 400 });
    }

    if (!(await notifications.findByID(id))) {
      return NextResponse.json({ success: false, message: "Notifikasi tidak ditemukan" }, { status: 404 });
    }

    await notifications.markRead(id);
    return ok(null, "Notifikasi ditandai dibaca");
  });
}
