import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as notifications from "@/server/db/notifications";
import { guard, ok } from "@/server/http";

// PUT /api/v1/admin/notifications/read-all.
export async function PUT(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    await notifications.markAllRead();
    return ok(null, "Semua notifikasi ditandai dibaca");
  });
}
