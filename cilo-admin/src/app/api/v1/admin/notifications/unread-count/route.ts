import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as notifications from "@/server/db/notifications";
import { guard, ok } from "@/server/http";

// GET /api/v1/admin/notifications/unread-count.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    return ok({ unread: await notifications.countUnread() }, "ok");
  });
}
