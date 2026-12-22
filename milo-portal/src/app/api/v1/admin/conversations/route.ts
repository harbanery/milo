import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as conversations from "@/server/db/conversations";
import { buildMeta, getPagination, guard, ok } from "@/server/http";

// GET /api/v1/admin/conversations — paged transcript index (search on user
// name, NIK or conversation code).
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const url = new URL(req.url);
    const { page, pageSize } = await getPagination(url);
    const { items, total } = await conversations.findAll({
      search: url.searchParams.get("search")?.trim() ?? "",
      page,
      pageSize,
    });

    return ok(items, "ok", buildMeta(page, pageSize, total));
  });
}
