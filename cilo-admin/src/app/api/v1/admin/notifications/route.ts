import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as notifications from "@/server/db/notifications";
import { buildMeta, getPagination, guard, ok } from "@/server/http";

// GET /api/v1/admin/notifications?unread=1 — paged system notices.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const url = new URL(req.url);
    const { page, pageSize } = await getPagination(url);
    const unreadParam = url.searchParams.get("unread");
    const unreadOnly = unreadParam === "1" || unreadParam === "true";

    const { items, total } = await notifications.findAll({ unreadOnly, page, pageSize });

    return ok(
      { notifications: items, meta: buildMeta(page, pageSize, total) },
      "ok"
    );
  });
}
